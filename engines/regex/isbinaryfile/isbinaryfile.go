// Package isbinaryfile is a port of the isbinaryfile npm package 5.0.7,
// which guesses whether a file holds binary data from its first bytes.
package isbinaryfile

import (
	"errors"
	"io"
	"os"
)

const (
	maxBytes            = 512
	utf8BoundaryReserve = 3
)

// File reports whether the file at path looks binary.  It reads at most
// the first 515 bytes.  It fails when path is not a regular file.
func File(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, errors.New("Path provided was not a file!")
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	buf := make([]byte, maxBytes+utf8BoundaryReserve)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return false, err
	}
	return check(buf, n), nil
}

// Bytes reports whether data looks binary, as isBinaryFile does when given
// a Buffer.
func Bytes(data []byte) bool {
	return check(data, len(data))
}

type reader struct {
	buf    []byte
	size   int
	offset int
	err    bool
}

func (r *reader) nextByte() int32 {
	if r.offset == r.size || r.err {
		r.err = true
		return 0xff
	}
	b := r.at(r.offset)
	r.offset++
	return b
}

// at returns the byte at i, or 0 where JavaScript would read undefined
// from the Buffer; undefined behaves as 0 in the bitwise operations that
// use it.
func (r *reader) at(i int) int32 {
	if i < len(r.buf) {
		return int32(r.buf[i])
	}
	return 0
}

func (r *reader) next(n int32) {
	for i := int32(0); i < n; i++ {
		if r.err {
			return
		}
		r.nextByte()
	}
}

// readProtoVarInt reads a protobuf variable length integer with the 32 bit
// arithmetic of the JavaScript original.
func readProtoVarInt(r *reader) int32 {
	idx := 0
	var varInt int32
	for !r.err {
		b := r.nextByte()
		varInt |= (b & 0x7f) << uint((7*idx)&31)
		if b&0x80 == 0 {
			break
		}
		if idx >= 10 {
			r.err = true
			break
		}
		idx++
	}
	return varInt
}

func readProtoMessage(r *reader) bool {
	varInt := readProtoVarInt(r)
	switch varInt & 0x7 {
	case 0:
		readProtoVarInt(r)
		return true
	case 1:
		r.next(8)
		return true
	case 2:
		r.next(readProtoVarInt(r))
		return true
	case 5:
		r.next(4)
		return true
	}
	return false
}

func isBinaryProto(buf []byte, totalBytes int) bool {
	r := &reader{buf: buf, size: totalBytes}
	numMessages := 0
	for {
		if !readProtoMessage(r) && !r.err {
			return false
		}
		if r.err {
			break
		}
		numMessages++
	}
	return numMessages > 0
}

func check(buf []byte, bytesRead int) bool {
	if bytesRead == 0 {
		return false
	}
	at := func(i int) int {
		if i >= 0 && i < len(buf) {
			return int(buf[i])
		}
		return -1
	}
	totalBytes := min(bytesRead, maxBytes+utf8BoundaryReserve)
	scanBytes := min(totalBytes, maxBytes)
	suspicious := 0

	if bytesRead >= 3 && at(0) == 0xef && at(1) == 0xbb && at(2) == 0xbf {
		return false
	}
	if bytesRead >= 4 && at(0) == 0x00 && at(1) == 0x00 && at(2) == 0xfe && at(3) == 0xff {
		return false
	}
	if bytesRead >= 4 && at(0) == 0xff && at(1) == 0xfe && at(2) == 0x00 && at(3) == 0x00 {
		return false
	}
	if bytesRead >= 4 && at(0) == 0x84 && at(1) == 0x31 && at(2) == 0x95 && at(3) == 0x33 {
		return false
	}
	if totalBytes >= 5 && string(buf[:5]) == "%PDF-" {
		return true
	}
	if bytesRead >= 2 && at(0) == 0xfe && at(1) == 0xff {
		return false
	}
	if bytesRead >= 2 && at(0) == 0xff && at(1) == 0xfe {
		return false
	}
	inRange := func(v, lo, hi int) bool { return v >= lo && v <= hi }
	for i := 0; i < scanBytes; i++ {
		b := at(i)
		if b == 0 {
			return true
		}
		if (b < 7 || b > 14) && (b < 32 || b > 127) {
			if inRange(b, 0xc0, 0xdf) && i+1 < totalBytes {
				i++
				if inRange(at(i), 0x80, 0xbf) {
					continue
				}
			} else if inRange(b, 0xe0, 0xef) && i+2 < totalBytes {
				i++
				if inRange(at(i), 0x80, 0xbf) && inRange(at(i+1), 0x80, 0xbf) {
					i++
					continue
				}
			} else if inRange(b, 0xf0, 0xf7) && i+3 < totalBytes {
				i++
				if inRange(at(i), 0x80, 0xbf) && inRange(at(i+1), 0x80, 0xbf) && inRange(at(i+2), 0x80, 0xbf) {
					i += 2
					continue
				}
			}
			suspicious++
			if i >= 32 && suspicious*100 > 10*scanBytes {
				return true
			}
		}
	}
	if suspicious*100 > 10*scanBytes {
		return true
	}
	if suspicious > 1 && isBinaryProto(buf, scanBytes) {
		return true
	}
	return false
}
