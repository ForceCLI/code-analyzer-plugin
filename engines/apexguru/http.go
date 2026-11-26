package apexguru

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
)

type header struct {
	name, value string
}

type httpResponse struct {
	status     int
	statusText string
	body       []byte
}

func (r *httpResponse) ok() bool {
	return r.status >= 200 && r.status <= 299
}

// httpCaller sends requests and reports failures with the messages of
// Node's fetch, which upstream uses.
type httpCaller struct {
	client *http.Client
}

// do sends a request and reads the whole response.  A request that cannot
// be sent fails with "fetch failed", fetch's message for every network
// error, unless ctx is done, in which case it fails with the error of ctx.
func (c *httpCaller) do(ctx context.Context, method, url string, headers []header, body []byte) (*httpResponse, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil || request.URL.Scheme == "" || request.URL.Host == "" {
		return nil, errors.New("Failed to parse URL from " + url)
	}
	for _, h := range headers {
		request.Header.Set(h.name, h.value)
	}
	response, err := c.client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("fetch failed")
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("terminated")
	}
	return &httpResponse{
		status:     response.StatusCode,
		statusText: strings.TrimPrefix(strings.TrimPrefix(response.Status, strconv.Itoa(response.StatusCode)), " "),
		body:       data,
	}, nil
}
