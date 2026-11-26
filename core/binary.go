package core

import (
	"errors"
	"io"
	"os"
)

// maxBinaryCheckBytes is the number of bytes at the start of a file that
// isBinaryFile examines.
const maxBinaryCheckBytes = 512

// isBinaryFile reports whether a file looks binary, using the checks of the
// isbinaryfile npm package (version 5): byte order marks, a PDF header, NUL
// bytes, the share of bytes that are neither printable ASCII nor valid UTF-8,
// and whether the bytes parse as a protobuf message.
func isBinaryFile(filePath string) (bool, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, errors.New("Path provided was not a file!")
	}
	f, err := os.Open(filePath)
	if err != nil {
		return false, err
	}
	defer f.Close()
	buffer := make([]byte, maxBinaryCheckBytes)
	n, err := io.ReadFull(f, buffer)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return false, err
	}
	return isBinaryCheck(buffer[:n]), nil
}

func isBinaryCheck(b []byte) bool {
	bytesRead := len(b)
	if bytesRead == 0 {
		return false
	}
	suspiciousBytes := 0
	totalBytes := bytesRead
	if totalBytes > maxBinaryCheckBytes {
		totalBytes = maxBinaryCheckBytes
	}
	if bytesRead >= 3 && b[0] == 0xef && b[1] == 0xbb && b[2] == 0xbf {
		return false
	}
	if bytesRead >= 4 && b[0] == 0x00 && b[1] == 0x00 && b[2] == 0xfe && b[3] == 0xff {
		return false
	}
	if bytesRead >= 4 && b[0] == 0xff && b[1] == 0xfe && b[2] == 0x00 && b[3] == 0x00 {
		return false
	}
	if bytesRead >= 4 && b[0] == 0x84 && b[1] == 0x31 && b[2] == 0x95 && b[3] == 0x33 {
		return false
	}
	if totalBytes >= 5 && string(b[:5]) == "%PDF-" {
		return true
	}
	if bytesRead >= 2 && b[0] == 0xfe && b[1] == 0xff {
		return false
	}
	if bytesRead >= 2 && b[0] == 0xff && b[1] == 0xfe {
		return false
	}
	at := func(i int) int {
		if i < len(b) {
			return int(b[i])
		}
		return -1
	}
	isContinuation := func(i int) bool {
		v := at(i)
		return v >= 0x80 && v <= 0xbf
	}
	for i := 0; i < totalBytes; i++ {
		c := b[i]
		if c == 0 {
			return true
		}
		if (c < 7 || c > 14) && (c < 32 || c > 127) {
			if c >= 0xc0 && c <= 0xdf && i+1 < totalBytes {
				i++
				if isContinuation(i) {
					continue
				}
			} else if c >= 0xe0 && c <= 0xef && i+2 < totalBytes {
				i++
				if isContinuation(i) && isContinuation(i+1) {
					i++
					continue
				}
			} else if c >= 0xf0 && c <= 0xf7 && i+3 < totalBytes {
				i++
				if isContinuation(i) && isContinuation(i+1) && isContinuation(i+2) {
					i += 2
					continue
				}
			}
			suspiciousBytes++
			if i >= 32 && float64(suspiciousBytes*100)/float64(totalBytes) > 10 {
				return true
			}
		}
	}
	if float64(suspiciousBytes*100)/float64(totalBytes) > 10 {
		return true
	}
	if suspiciousBytes > 1 && isBinaryProto(b, totalBytes) {
		return true
	}
	return false
}

type protoReader struct {
	buffer []byte
	size   int
	offset int
	err    bool
}

func (r *protoReader) nextByte() int32 {
	if r.offset == r.size || r.err {
		r.err = true
		return 0xff
	}
	v := r.buffer[r.offset]
	r.offset++
	return int32(v)
}

func (r *protoReader) next(n int32) {
	for i := int32(0); i < n; i++ {
		r.nextByte()
		if r.err {
			return
		}
	}
}

// readVarInt reads a protobuf varint with JavaScript's 32-bit bitwise
// arithmetic.
func (r *protoReader) readVarInt() int32 {
	idx := 0
	var varInt int32
	for !r.err {
		b := r.nextByte()
		varInt = varInt | ((b & 0x7f) << (uint(7*idx) & 31))
		if b&0x80 == 0 {
			break
		}
		idx++
	}
	return varInt
}

func (r *protoReader) readMessage() bool {
	varInt := r.readVarInt()
	switch varInt & 0x7 {
	case 0:
		r.readVarInt()
		return true
	case 1:
		r.next(8)
		return true
	case 2:
		r.next(r.readVarInt())
		return true
	case 5:
		r.next(4)
		return true
	}
	return false
}

func isBinaryProto(buffer []byte, totalBytes int) bool {
	reader := &protoReader{buffer: buffer, size: totalBytes}
	numMessages := 0
	for {
		if !reader.readMessage() && !reader.err {
			return false
		}
		if reader.err {
			break
		}
		numMessages++
	}
	return numMessages > 0
}
