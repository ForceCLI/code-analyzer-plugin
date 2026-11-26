package retirejs

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"regexp"
	"strconv"

	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// This file reads zip archives the way node-stream-zip 1.16.0 does, with
// its checks and error messages, so that the same archives are accepted
// and rejected.

const (
	locHeaderSize   = 30
	locSignature    = 0x04034b50
	cenHeaderSize   = 46
	cenSignature    = 0x02014b50
	endHeaderSize   = 22
	endSignature    = 0x06054b50
	maxFileComment  = 0xffff
	end64LocSize    = 20
	end64LocSig     = 0x07064b50
	end64HeaderSize = 56
	end64Signature  = 0x06064b50
	zip64Marker32   = 0xffffffff
	zip64Marker16   = 0xffff
	methodStored    = 0
	methodDeflated  = 8
	flagEncrypted   = 1
	flagDescriptor  = 8
	zip64ExtraID    = 0x0001
)

type zipEntry struct {
	name           string
	isDirectory    bool
	flags          uint16
	method         uint16
	crc            uint32
	compressedSize uint64
	size           uint64
	offset         uint64
	diskStart      uint32
}

type zipArchive struct {
	file string
	data []byte
	// entries are in the order of Object.values of the entries object of
	// node-stream-zip: names that are array indices first, in numeric
	// order, then the others in central directory order.  A later entry
	// with the same name replaces an earlier one in its position.
	entries []*zipEntry
}

var maliciousEntryName = regexp.MustCompile(`\\|^\w+:|^/|(^|/)\.\.(/|$)`)

func readUint64(b []byte) uint64 {
	return binary.LittleEndian.Uint64(b)
}

// lastIndexOfSignature returns the last position p in [minPos, len(data)-4]
// where sig starts, or -1.
func lastIndexOfSignature(data []byte, sig uint32, minPos int) int {
	var pattern [4]byte
	binary.LittleEndian.PutUint32(pattern[:], sig)
	for p := len(data) - 4; p >= minPos && p >= 0; p-- {
		if bytes.Equal(data[p:p+4], pattern[:]) {
			return p
		}
	}
	return -1
}

func openZip(file string) (*zipArchive, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	z := &zipArchive{file: file, data: data}
	if err := z.readEntries(); err != nil {
		return nil, err
	}
	return z, nil
}

func (z *zipArchive) readEntries() error {
	size := len(z.data)
	if size == 0 {
		return errors.New("Archive read error")
	}
	totalReadLength := min(endHeaderSize+maxFileComment, size)
	endPos := lastIndexOfSignature(z.data, endSignature, size-totalReadLength)
	if endPos < 0 {
		return errors.New("Bad archive")
	}
	if endPos+endHeaderSize > size {
		return errors.New("Invalid central directory")
	}
	end := z.data[endPos : endPos+endHeaderSize]
	volumeEntries := uint64(binary.LittleEndian.Uint16(end[8:]))
	totalEntries := uint64(binary.LittleEndian.Uint16(end[10:]))
	cdSize := uint64(binary.LittleEndian.Uint32(end[12:]))
	cdOffset := uint64(binary.LittleEndian.Uint32(end[16:]))
	if volumeEntries == zip64Marker16 && totalEntries == zip64Marker16 || cdSize == zip64Marker32 || cdOffset == zip64Marker32 {
		locPos := endPos - end64LocSize
		if locPos < 0 || binary.LittleEndian.Uint32(z.data[locPos:]) != end64LocSig {
			return errors.New("Invalid zip64 central directory locator")
		}
		headerOffset := readUint64(z.data[locPos+8:])
		if headerOffset > uint64(size) {
			return errors.New("Bad archive")
		}
		pos := lastIndexOfSignature(z.data, end64Signature, int(headerOffset))
		if pos < 0 {
			return errors.New("Bad archive")
		}
		if pos+end64HeaderSize > size {
			return errors.New("Invalid central directory")
		}
		h := z.data[pos : pos+end64HeaderSize]
		volumeEntries = readUint64(h[24:])
		cdOffset = readUint64(h[48:])
	}
	pos := cdOffset
	byName := map[string]int{}
	for i := uint64(0); i < volumeEntries; i++ {
		if pos >= uint64(size) {
			return errors.New("Entries read error")
		}
		if pos+cenHeaderSize > uint64(size) || binary.LittleEndian.Uint32(z.data[pos:]) != cenSignature {
			return errors.New("Invalid entry header")
		}
		h := z.data[pos : pos+cenHeaderSize]
		e := &zipEntry{
			flags:          binary.LittleEndian.Uint16(h[8:]),
			method:         binary.LittleEndian.Uint16(h[10:]),
			crc:            binary.LittleEndian.Uint32(h[16:]),
			compressedSize: uint64(binary.LittleEndian.Uint32(h[20:])),
			size:           uint64(binary.LittleEndian.Uint32(h[24:])),
			diskStart:      uint32(binary.LittleEndian.Uint16(h[34:])),
			offset:         uint64(binary.LittleEndian.Uint32(h[42:])),
		}
		nameLen := uint64(binary.LittleEndian.Uint16(h[28:]))
		extraLen := uint64(binary.LittleEndian.Uint16(h[30:]))
		commentLen := uint64(binary.LittleEndian.Uint16(h[32:]))
		pos += cenHeaderSize
		if pos+nameLen+extraLen+commentLen > uint64(size) {
			return errors.New("Entries read error")
		}
		nameData := z.data[pos : pos+nameLen]
		e.name = jsregex.UnitsToString(jsregex.DecodeUTF8(nameData))
		if nameLen > 0 {
			last := nameData[nameLen-1]
			e.isDirectory = last == '/' || last == '\\'
		}
		e.readExtra(z.data[pos+nameLen : pos+nameLen+extraLen])
		pos += nameLen + extraLen + commentLen
		if maliciousEntryName.MatchString(e.name) {
			return errors.New("Malicious entry: " + e.name)
		}
		if index, ok := byName[e.name]; ok {
			z.entries[index] = e
			continue
		}
		byName[e.name] = len(z.entries)
		z.entries = append(z.entries, e)
	}
	z.entries = orderLikeObjectKeys(z.entries)
	return nil
}

func (e *zipEntry) readExtra(extra []byte) {
	for offset := 0; offset+4 <= len(extra); {
		signature := binary.LittleEndian.Uint16(extra[offset:])
		size := int(binary.LittleEndian.Uint16(extra[offset+2:]))
		offset += 4
		if signature == zip64ExtraID {
			data := extra[offset:min(offset+size, len(extra))]
			if len(data) >= 8 && e.size == zip64Marker32 {
				e.size = readUint64(data)
				data = data[8:]
			}
			if len(data) >= 8 && e.compressedSize == zip64Marker32 {
				e.compressedSize = readUint64(data)
				data = data[8:]
			}
			if len(data) >= 8 && e.offset == zip64Marker32 {
				e.offset = readUint64(data)
				data = data[8:]
			}
			if len(data) >= 4 && e.diskStart == zip64Marker16 {
				e.diskStart = binary.LittleEndian.Uint32(data)
			}
		}
		offset += size
	}
}

// isArrayIndex reports whether a property name is an array index, which
// JavaScript objects list before their other keys.
func isArrayIndex(name string) (uint64, bool) {
	if name == "" || len(name) > 10 || name != "0" && name[0] == '0' {
		return 0, false
	}
	n, err := strconv.ParseUint(name, 10, 64)
	if err != nil || n >= 1<<32-1 {
		return 0, false
	}
	return n, true
}

func orderLikeObjectKeys(entries []*zipEntry) []*zipEntry {
	var indexed, others []*zipEntry
	for _, e := range entries {
		if _, ok := isArrayIndex(e.name); ok {
			indexed = append(indexed, e)
		} else {
			others = append(others, e)
		}
	}
	for i := 1; i < len(indexed); i++ {
		for j := i; j > 0; j-- {
			a, _ := isArrayIndex(indexed[j-1].name)
			b, _ := isArrayIndex(indexed[j].name)
			if a <= b {
				break
			}
			indexed[j-1], indexed[j] = indexed[j], indexed[j-1]
		}
	}
	return append(indexed, others...)
}

// entryData returns the uncompressed contents of a file entry.
func (z *zipArchive) entryData(e *zipEntry) ([]byte, error) {
	if e.isDirectory {
		return nil, errors.New("Entry is not file")
	}
	header := make([]byte, locHeaderSize)
	if e.offset < uint64(len(z.data)) {
		copy(header, z.data[e.offset:])
	}
	if binary.LittleEndian.Uint32(header) != locSignature {
		return nil, errors.New("Invalid local header")
	}
	flags := binary.LittleEndian.Uint16(header[6:])
	method := binary.LittleEndian.Uint16(header[8:])
	crc := binary.LittleEndian.Uint32(header[14:])
	if crc == 0 {
		crc = e.crc
	}
	compressedSize := binary.LittleEndian.Uint32(header[18:])
	if compressedSize != 0 && compressedSize != zip64Marker32 && uint64(compressedSize) != e.compressedSize {
		return nil, errors.New("Invalid compressed size")
	}
	size := binary.LittleEndian.Uint32(header[22:])
	if size != 0 && size != zip64Marker32 && uint64(size) != e.size {
		return nil, errors.New("Invalid size")
	}
	nameLen := uint64(binary.LittleEndian.Uint16(header[26:]))
	extraLen := uint64(binary.LittleEndian.Uint16(header[28:]))
	if flags&flagEncrypted != 0 {
		return nil, errors.New("Entry encrypted")
	}
	start := e.offset + locHeaderSize + nameLen + extraLen
	end := start + e.compressedSize
	if start > uint64(len(z.data)) {
		start = uint64(len(z.data))
	}
	if end > uint64(len(z.data)) {
		end = uint64(len(z.data))
	}
	compressed := z.data[start:end]
	var data []byte
	switch method {
	case methodStored:
		data = append([]byte(nil), compressed...)
	case methodDeflated:
		inflated, err := io.ReadAll(flate.NewReader(bytes.NewReader(compressed)))
		if err != nil {
			return nil, errors.New(inflateErrorMessage(compressed))
		}
		data = inflated
	default:
		return nil, errors.New("Unknown compression method: " + strconv.Itoa(int(method)))
	}
	if flags&flagDescriptor == 0 && uint64(len(data)) >= e.size {
		if crc32IEEE(data) != crc {
			return nil, errors.New("Invalid CRC")
		}
		if uint64(len(data)) != e.size {
			return nil, errors.New("Invalid size")
		}
	}
	return data, nil
}
