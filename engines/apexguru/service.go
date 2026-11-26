package apexguru

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

const maxZipSizeBytes = 20 * 1024 * 1024

// apexGuruClientHeader identifies Code Analyzer as the caller of the scan
// API.  It is not sent to the /ide/auth endpoint, which is a separate
// service.
var apexGuruClientHeader = header{"x-apexguru-client", "CodeAnalyzer"}

// apexGuruViolation is a violation in the decoded report of a scan.
// Pointer fields are nil when the report leaves them out or sets them to
// null.
type apexGuruViolation struct {
	Rule                 *string              `json:"rule"`
	Message              string               `json:"message"`
	Locations            []apexGuruLocation   `json:"locations"`
	PrimaryLocationIndex *float64             `json:"primaryLocationIndex"`
	Resources            []string             `json:"resources"`
	Severity             *float64             `json:"severity"`
	Suggestions          []apexGuruSuggestion `json:"suggestions,omitempty"`
	Metadata             *apexGuruMetadata    `json:"metadata,omitempty"`
}

type apexGuruLocation struct {
	StartLine   *float64 `json:"startLine"`
	StartColumn *float64 `json:"startColumn,omitempty"`
	EndLine     *float64 `json:"endLine,omitempty"`
	EndColumn   *float64 `json:"endColumn,omitempty"`
	Comment     *string  `json:"comment,omitempty"`
	File        *string  `json:"file,omitempty"`
}

type apexGuruSuggestion struct {
	Location apexGuruLocation `json:"location"`
	Message  string           `json:"message"`
}

type apexGuruMetadata struct {
	OriginalCode string `json:"original_code"`
	ClassName    string `json:"class_name"`
	File         string `json:"file"`
}

// scanResult is what a workspace scan returns.  ScanMetadata and
// AnalysisMode are the values of the poll response, nil when it has none.
type scanResult struct {
	Violations   []apexGuruViolation
	ScanMetadata any
	AnalysisMode any
}

// service runs workspace scans with the ApexGuru scan API.
type service struct {
	auth              *authService
	http              *httpCaller
	log               logFunc
	clock             clock
	sfapBaseURL       string
	maxTimeoutMs      float64
	initialRetryMs    float64
	maxRetryMs        float64
	backoffMultiplier float64
	maxZipSizeBytes   int
	progress          func(percent float64)
}

func newService(config Config, orgs OrgProvider, log logFunc, o options) *service {
	caller := &httpCaller{client: o.httpClient}
	return &service{
		auth:              newAuthService(orgs, log, caller),
		http:              caller,
		log:               log,
		clock:             o.clock,
		sfapBaseURL:       o.sfapBaseURL,
		maxTimeoutMs:      config.APITimeoutMs,
		initialRetryMs:    config.APIInitialRetryMs,
		maxRetryMs:        config.APIMaxRetryMs,
		backoffMultiplier: config.APIBackoffMultiplier,
		maxZipSizeBytes:   maxZipSizeBytes,
	}
}

// initialize obtains the org and mints an Org JWT, which checks that the
// org's session is valid.
func (s *service) initialize(ctx context.Context, targetOrg string) error {
	if err := s.auth.initialize(ctx, targetOrg); err != nil {
		return err
	}
	_, err := s.auth.mintOrgJwt(ctx)
	return err
}

func (s *service) setProgressCallback(callback func(percent float64)) {
	s.progress = callback
}

// cleanup releases the resources of the service.  It has none; upstream
// keeps the method for the same reason.
func (s *service) cleanup() {}

// scanWorkspace zips pathsToZip, submits the zip, and polls for the
// results.  Zip entries are named relative to workspaceRoot.  The scan
// fails when it takes longer than the configured timeout.
func (s *service) scanWorkspace(ctx context.Context, workspaceRoot string, pathsToZip []string) (scanResult, error) {
	scanCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	type outcome struct {
		result scanResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := s.performScan(scanCtx, workspaceRoot, pathsToZip)
		done <- outcome{result, err}
	}()
	select {
	case o := <-done:
		return o.result, o.err
	case <-s.clock.After(milliseconds(s.maxTimeoutMs)):
		cancel()
		<-done
		return scanResult{}, fmt.Errorf("Workspace scan timed out after %sms", engineapi.JSString(s.maxTimeoutMs))
	}
}

func (s *service) performScan(ctx context.Context, workspaceRoot string, pathsToZip []string) (scanResult, error) {
	zipData, err := s.createWorkspaceZip(ctx, workspaceRoot, pathsToZip)
	if err != nil {
		return scanResult{}, err
	}
	if len(zipData) > s.maxZipSizeBytes {
		actualMb := strconv.FormatFloat(float64(len(zipData))/(1024*1024), 'f', 2, 64)
		limitMb := engineapi.JSString(float64(s.maxZipSizeBytes) / (1024 * 1024))
		return scanResult{}, fmt.Errorf("Project is too large to scan: zipped Apex sources are %s MB, "+
			"which exceeds the %s MB limit. Please scan a smaller subset of the workspace.", actualMb, limitMb)
	}

	submitResponse, err := s.submitScan(ctx, zipData)
	if err != nil {
		return scanResult{}, err
	}
	if submitResponse == nil {
		return scanResult{}, errors.New("Cannot destructure property 'scanId' of 'submitResponse' as it is null.")
	}
	scanID, present := optionalProperty(submitResponse, "scanId")
	scanIDText := "undefined"
	if present {
		scanIDText = engineapi.JSString(scanID)
	}

	pollResponse, err := s.pollForResults(ctx, scanIDText)
	if err != nil {
		return scanResult{}, err
	}
	return decodeResults(pollResponse)
}

// createWorkspaceZip zips the Apex source files (.cls and .trigger) among
// pathsToZip.  A folder among the paths is walked and only its Apex source
// files are added.  Entry names are relative to workspaceRoot, so that the
// zip mirrors the project layout.  Like archiver at level 9, the entries
// are deflated with the best compression.
func (s *service) createWorkspaceZip(ctx context.Context, workspaceRoot string, pathsToZip []string) ([]byte, error) {
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	writer.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(w, flate.BestCompression)
	})

	for _, absPath := range pathsToZip {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		info, err := os.Stat(absPath)
		if err != nil {
			return nil, err
		}
		entryName := ""
		if absPath != workspaceRoot {
			if rel, err := filepath.Rel(workspaceRoot, absPath); err == nil {
				entryName = rel
			} else {
				entryName = absPath
			}
		}
		if info.IsDir() {
			if err := addFolderToZip(ctx, writer, absPath, entryName); err != nil {
				return nil, err
			}
		} else if isApexSourceFile(absPath) {
			name := entryName
			if name == "" {
				name = filepath.Base(absPath)
			}
			if err := addFileToZip(writer, absPath, info, name); err != nil {
				return nil, err
			}
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// addFolderToZip adds the Apex source files under folder, named by their
// path relative to folder after prefix.  As in archiver, a folder whose
// own name ends in .cls or .trigger is added as a folder entry.
func addFolderToZip(ctx context.Context, writer *zip.Writer, folder, prefix string) error {
	return filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == folder {
			return nil
		}
		rel, err := filepath.Rel(folder, path)
		if err != nil {
			return err
		}
		if !isApexSourceFile(rel) {
			return nil
		}
		name := rel
		if prefix != "" {
			name = filepath.Join(prefix, rel)
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if info.IsDir() {
			header, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			header.Name = zipEntryName(name) + "/"
			_, err = writer.CreateHeader(header)
			return err
		}
		return addFileToZip(writer, path, info, name)
	})
}

func addFileToZip(writer *zip.Writer, path string, info fs.FileInfo, name string) error {
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = zipEntryName(name)
	header.Method = zip.Deflate
	w, err := writer.CreateHeader(header)
	if err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(w, file)
	return err
}

// zipEntryName writes name with forward slashes and without leading
// slashes, as archiver normalizes entry names.
func zipEntryName(name string) string {
	return strings.TrimLeft(filepath.ToSlash(name), "/")
}

// isApexSourceFile reports whether path names an Apex source file.  Every
// other file type, such as -meta.xml files, is left out of the zip.
func isApexSourceFile(path string) bool {
	if path == "" {
		return false
	}
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".cls") || strings.HasSuffix(lower, ".trigger")
}

// resolveProductionOrgID asks the org for its production org, whose id is
// sent with the scan.  The id is optional, so a failure is logged as a
// warning and the id is empty.
func (s *service) resolveProductionOrgID(ctx context.Context) (string, error) {
	token, err := s.auth.accessToken()
	if err != nil {
		return "", err
	}
	instanceURL, _ := s.auth.instanceURL()
	apiVersion, _ := s.auth.apiVersion()
	url := instanceURL + "/services/data/v" + apiVersion + "/apexguru/org/resolve"

	id, err := func() (string, error) {
		response, err := s.http.do(ctx, "POST", url, []header{
			{"Accept", "application/json"},
			{"Authorization", "Bearer " + token},
		}, nil)
		if err != nil {
			return "", err
		}
		if !response.ok() {
			return "", errors.New(formatHTTPError(response.status, bodyText(response.body)))
		}
		data, err := parseJSONBody(response.body)
		if err != nil {
			return "", err
		}
		id, _, err := property(data, "productionOrgId")
		if err != nil {
			return "", err
		}
		if !truthy(id) {
			return "", errors.New("Org resolve response missing productionOrgId field")
		}
		return engineapi.JSString(id), nil
	}()
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		s.log(engineapi.LogLevelWarn, "Failed to resolve production org id: "+err.Error())
		return "", nil
	}
	return id, nil
}

// submitScan sends the zip to the scan API and returns the parsed
// response.
func (s *service) submitScan(ctx context.Context, zipData []byte) (any, error) {
	orgJwt, err := s.auth.mintOrgJwt(ctx)
	if err != nil {
		return nil, err
	}
	productionOrgID, err := s.resolveProductionOrgID(ctx)
	if err != nil {
		return nil, err
	}
	url := s.sfapBaseURL + "/apex-guru/scan"

	fields := []formField{
		{name: "file", filename: "project.zip", contentType: "application/zip", value: zipData},
		{name: "analysisModeHint", value: []byte("full")},
	}
	if productionOrgID != "" {
		fields = append(fields, formField{name: "productionOrgId", value: []byte(productionOrgID)})
	}
	boundary := newFormBoundary()
	body := multipartBody(boundary, fields)

	response, err := s.http.do(ctx, "POST", url, []header{
		{"Authorization", "Bearer " + orgJwt},
		apexGuruClientHeader,
		{"Content-Type", "multipart/form-data; boundary=" + boundary},
	}, body)
	if err == nil && !response.ok() {
		err = errors.New(formatHTTPError(response.status, bodyText(response.body)))
	}
	var parsed any
	if err == nil {
		parsed, err = parseJSONBody(response.body)
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("Failed to submit scan: %s", err.Error())
	}
	return parsed, nil
}

type formField struct {
	name        string
	filename    string
	contentType string
	value       []byte
}

// newFormBoundary returns a boundary in the form the form-data package
// makes them: 26 dashes and 24 random hexadecimal digits.
func newFormBoundary() string {
	random := make([]byte, 12)
	_, _ = rand.Read(random)
	return strings.Repeat("-", 26) + hex.EncodeToString(random)
}

// multipartBody writes a multipart/form-data body byte for byte as the
// form-data package's getBuffer() does.
func multipartBody(boundary string, fields []formField) []byte {
	var b bytes.Buffer
	for _, field := range fields {
		b.WriteString("--" + boundary + "\r\n")
		b.WriteString(`Content-Disposition: form-data; name="` + field.name + `"`)
		if field.filename != "" {
			b.WriteString(`; filename="` + field.filename + `"`)
		}
		b.WriteString("\r\n")
		if field.contentType != "" {
			b.WriteString("Content-Type: " + field.contentType + "\r\n")
		}
		b.WriteString("\r\n")
		b.Write(field.value)
		b.WriteString("\r\n")
	}
	b.WriteString("--" + boundary + "--\r\n")
	return b.Bytes()
}

// pollForResults polls the scan until it succeeds or fails.  The wait
// between polls starts at the initial retry delay and is multiplied by the
// backoff multiplier after each poll, up to the maximum retry delay.
func (s *service) pollForResults(ctx context.Context, scanID string) (any, error) {
	orgJwt, err := s.auth.mintOrgJwt(ctx)
	if err != nil {
		return nil, err
	}
	url := s.sfapBaseURL + "/apex-guru/scan/" + scanID

	retryMs := s.initialRetryMs
	start := s.clock.Now()
	for ctx.Err() == nil {
		elapsedMs := float64(s.clock.Now().Sub(start).Milliseconds())

		// The progress approaches 95% as the scan nears its timeout.
		if s.progress != nil {
			s.progress(math.Min(95, 100*(1-math.Exp(-elapsedMs/(s.maxTimeoutMs*0.5)))))
		}

		pollResponse, status, err := s.poll(ctx, url, orgJwt)
		if err == nil {
			switch status {
			case "SUCCEEDED":
				if s.progress != nil {
					s.progress(100)
				}
				return pollResponse, nil
			case "FAILED":
				message := "Unknown error"
				if m, _ := optionalProperty(pollResponse, "message"); m != nil {
					message = engineapi.JSString(m)
				}
				err = errors.New("Scan failed: " + message)
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("Polling failed: %s", err.Error())
		}

		if err := s.clock.Sleep(ctx, milliseconds(retryMs)); err != nil {
			break
		}
		retryMs = math.Min(retryMs*s.backoffMultiplier, s.maxRetryMs)
	}
	return nil, errors.New("Scan was cancelled")
}

// poll requests the state of the scan once.  status is empty when the
// response has no string status.
func (s *service) poll(ctx context.Context, url, orgJwt string) (any, string, error) {
	response, err := s.http.do(ctx, "GET", url, []header{
		{"Authorization", "Bearer " + orgJwt},
		apexGuruClientHeader,
	}, nil)
	if err != nil {
		return nil, "", err
	}
	if !response.ok() {
		return nil, "", errors.New(formatHTTPError(response.status, bodyText(response.body)))
	}
	pollResponse, err := parseJSONBody(response.body)
	if err != nil {
		return nil, "", err
	}
	status, _, err := property(pollResponse, "status")
	if err != nil {
		return nil, "", err
	}
	text, _ := status.(string)
	return pollResponse, text, nil
}

// decodeResults decodes the base64 report of a successful poll response
// into violations.
func decodeResults(pollResponse any) (scanResult, error) {
	result := scanResult{Violations: []apexGuruViolation{}}
	result.ScanMetadata, _ = optionalProperty(pollResponse, "scanMetadata")
	result.AnalysisMode, _ = optionalProperty(pollResponse, "analysisMode")

	report, _ := optionalProperty(pollResponse, "report")
	if !truthy(report) {
		return result, nil
	}
	encoded, ok := report.(string)
	if !ok {
		return scanResult{}, fmt.Errorf("Failed to decode report: The first argument must be of type string or an instance of Buffer, ArrayBuffer, or Array or an Array-like Object. Received type %s", jsTypeName(report))
	}
	decoded := decodeUTF8(decodeBase64(encoded))
	var violations []apexGuruViolation
	if err := json.Unmarshal([]byte(decoded), &violations); err != nil {
		if strings.TrimSpace(decoded) == "" {
			err = errors.New("Unexpected end of JSON input")
		}
		return scanResult{}, fmt.Errorf("Failed to decode report: %s", err.Error())
	}
	if violations == nil {
		// The report is the JSON null, which upstream fails on when it
		// maps the violations.
		return scanResult{}, errors.New("Cannot read properties of null (reading 'map')")
	}
	result.Violations = violations
	return result, nil
}

func jsTypeName(value any) string {
	switch value.(type) {
	case float64:
		return "number"
	case bool:
		return "boolean"
	}
	return "object"
}

// decodeUTF8 decodes UTF-8 as Buffer.toString('utf-8') does, which
// keeps a byte order mark.
func decodeUTF8(data []byte) string {
	return strings.ToValidUTF8(string(data), "\uFFFD")
}

// decodeBase64 decodes as Node's Buffer.from(s, 'base64') does: both the
// standard and the URL-safe alphabets are accepted, other characters are
// skipped, and decoding stops at the first '='.
func decodeBase64(s string) []byte {
	var out []byte
	var bits uint32
	var count int
	for i := 0; i < len(s); i++ {
		c := s[i]
		var v byte
		switch {
		case c >= 'A' && c <= 'Z':
			v = c - 'A'
		case c >= 'a' && c <= 'z':
			v = c - 'a' + 26
		case c >= '0' && c <= '9':
			v = c - '0' + 52
		case c == '+' || c == '-':
			v = 62
		case c == '/' || c == '_':
			v = 63
		case c == '=':
			return out
		default:
			continue
		}
		bits = bits<<6 | uint32(v)
		count += 6
		if count >= 8 {
			count -= 8
			out = append(out, byte(bits>>count))
			bits &= (1 << count) - 1
		}
	}
	return out
}

var statusText = map[int]string{
	400: "Bad Request",
	401: "Unauthorized",
	403: "Forbidden",
	404: "Not Found",
	408: "Request Timeout",
	429: "Too Many Requests",
	500: "Internal Server Error",
	502: "Bad Gateway",
	503: "Service Unavailable",
	504: "Gateway Timeout",
}

const maxErrorDetailLength = 300

// formatHTTPError writes a failed response as one line.  Error pages of
// the scan API can be HTML, so markup is removed from the body.
func formatHTTPError(status int, body string) string {
	text, ok := statusText[status]
	if !ok {
		text = "Error"
	}
	detail := summarizeErrorBody(body)
	if detail != "" {
		return fmt.Sprintf("%d %s: %s", status, text, detail)
	}
	return fmt.Sprintf("%d %s", status, text)
}

var (
	scriptBlock  = regexp.MustCompile(`(?is)<script.*?</script>`)
	styleBlock   = regexp.MustCompile(`(?is)<style.*?</style>`)
	markupTag    = regexp.MustCompile(`<[^>]+>`)
	entityNbsp   = regexp.MustCompile(`(?i)&nbsp;`)
	entityAmp    = regexp.MustCompile(`(?i)&amp;`)
	entityLt     = regexp.MustCompile(`(?i)&lt;`)
	entityGt     = regexp.MustCompile(`(?i)&gt;`)
	entityQuotes = regexp.MustCompile(`(?i)&quot;`)
)

// summarizeErrorBody returns a short summary of an error response: the
// message of a JSON error, or the text of an HTML or plain text body with
// its whitespace collapsed, at most 300 characters long.
func summarizeErrorBody(body string) string {
	if body == "" {
		return ""
	}
	trimmed := jsTrim(body)

	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		if parsed, err := engineapi.ParseJSON([]byte(trimmed)); err == nil {
			var message any
			for _, key := range []string{"message", "error", "detail", "error_description"} {
				if v, _ := optionalProperty(parsed, key); v != nil {
					message = v
					break
				}
			}
			if m, ok := message.(string); ok && jsTrim(m) != "" {
				return truncate(jsTrim(m))
			}
		}
	}

	stripped := scriptBlock.ReplaceAllString(trimmed, "")
	stripped = styleBlock.ReplaceAllString(stripped, "")
	stripped = markupTag.ReplaceAllString(stripped, " ")
	stripped = entityNbsp.ReplaceAllString(stripped, " ")
	stripped = entityAmp.ReplaceAllString(stripped, "&")
	stripped = entityLt.ReplaceAllString(stripped, "<")
	stripped = entityGt.ReplaceAllString(stripped, ">")
	stripped = entityQuotes.ReplaceAllString(stripped, `"`)
	stripped = jsWhitespaceRun.ReplaceAllString(stripped, " ")
	return truncate(jsTrim(stripped))
}

func truncate(text string) string {
	if utf16Length(text) > maxErrorDetailLength {
		return utf16Prefix(text, maxErrorDetailLength) + "…"
	}
	return text
}
