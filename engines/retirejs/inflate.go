package retirejs

import "hash/crc32"

func crc32IEEE(data []byte) uint32 {
	return crc32.ChecksumIEEE(data)
}

// inflateErrorMessage decodes raw deflate data that compress/flate
// rejected and returns the message zlib (and so Node.js) reports for it,
// such as "invalid distance too far back".  The decoder follows the
// structure of zlib's puff.c, with the checks of zlib's inflate.
func inflateErrorMessage(data []byte) string {
	s := &inflateState{in: data}
	if msg := s.run(); msg != "" {
		return msg
	}
	return "invalid deflate data"
}

const (
	maxBits  = 15
	maxLCode = 286
	maxDCode = 30
	fixLCode = 288
)

type inflateState struct {
	in      []byte
	inPos   int
	bitBuf  uint32
	bitCnt  uint
	outSize int
	eof     bool
}

type huffman struct {
	count  [maxBits + 1]int
	symbol []int
}

const msgUnexpectedEnd = "unexpected end of file"

func (s *inflateState) bits(need uint) int {
	val := s.bitBuf
	for s.bitCnt < need {
		if s.inPos >= len(s.in) {
			s.eof = true
			return 0
		}
		val |= uint32(s.in[s.inPos]) << s.bitCnt
		s.inPos++
		s.bitCnt += 8
	}
	s.bitBuf = val >> need
	s.bitCnt -= need
	return int(val & (1<<need - 1))
}

func (s *inflateState) run() string {
	for {
		last := s.bits(1)
		kind := s.bits(2)
		if s.eof {
			return msgUnexpectedEnd
		}
		var msg string
		switch kind {
		case 0:
			msg = s.stored()
		case 1:
			msg = s.fixed()
		case 2:
			msg = s.dynamic()
		default:
			msg = "invalid block type"
		}
		if msg != "" {
			return msg
		}
		if last == 1 {
			return ""
		}
	}
}

func (s *inflateState) stored() string {
	s.bitBuf, s.bitCnt = 0, 0
	if s.inPos+4 > len(s.in) {
		return msgUnexpectedEnd
	}
	length := int(s.in[s.inPos]) | int(s.in[s.inPos+1])<<8
	complement := int(s.in[s.inPos+2]) | int(s.in[s.inPos+3])<<8
	s.inPos += 4
	if length != ^complement&0xffff {
		return "invalid stored block lengths"
	}
	if s.inPos+length > len(s.in) {
		return msgUnexpectedEnd
	}
	s.inPos += length
	s.outSize += length
	return ""
}

// construct builds a canonical Huffman code from code lengths.  It returns
// false for an over-subscribed code, and for an incomplete code unless
// incompleteAllowed and the code has a single length-1 symbol, which zlib
// accepts for literal/length and distance codes.
func construct(h *huffman, lengths []int, incompleteAllowed bool) bool {
	h.count = [maxBits + 1]int{}
	for _, l := range lengths {
		h.count[l]++
	}
	if h.count[0] == len(lengths) {
		h.symbol = nil
		return true
	}
	left := 1
	maxLength := 0
	for l := 1; l <= maxBits; l++ {
		left <<= 1
		left -= h.count[l]
		if left < 0 {
			return false
		}
		if h.count[l] > 0 {
			maxLength = l
		}
	}
	var offs [maxBits + 1]int
	for l := 1; l < maxBits; l++ {
		offs[l+1] = offs[l] + h.count[l]
	}
	h.symbol = make([]int, len(lengths))
	for sym, l := range lengths {
		if l != 0 {
			h.symbol[offs[l]] = sym
			offs[l]++
		}
	}
	if left > 0 && !(incompleteAllowed && maxLength == 1) {
		return false
	}
	return true
}

// decode returns the next symbol, or -1 for a code that is not in the
// table.
func (s *inflateState) decode(h *huffman) int {
	code, first, index := 0, 0, 0
	for l := 1; l <= maxBits; l++ {
		code |= s.bits(1)
		if s.eof {
			return -1
		}
		count := h.count[l]
		if code-count < first {
			return h.symbol[index+(code-first)]
		}
		index += count
		first += count
		first <<= 1
		code <<= 1
	}
	return -1
}

var (
	lengthBase  = []int{3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 15, 17, 19, 23, 27, 31, 35, 43, 51, 59, 67, 83, 99, 115, 131, 163, 195, 227, 258}
	lengthExtra = []uint{0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 0}
	distBase    = []int{1, 2, 3, 4, 5, 7, 9, 13, 17, 25, 33, 49, 65, 97, 129, 193, 257, 385, 513, 769, 1025, 1537, 2049, 3073, 4097, 6145, 8193, 12289, 16385, 24577}
	distExtra   = []uint{0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13}
)

func (s *inflateState) codes(lencode, distcode *huffman) string {
	for {
		symbol := s.decode(lencode)
		if s.eof {
			return msgUnexpectedEnd
		}
		if symbol < 0 || symbol >= maxLCode {
			return "invalid literal/length code"
		}
		if symbol < 256 {
			s.outSize++
			continue
		}
		if symbol == 256 {
			return ""
		}
		symbol -= 257
		length := lengthBase[symbol] + s.bits(lengthExtra[symbol])
		if s.eof {
			return msgUnexpectedEnd
		}
		symbol = s.decode(distcode)
		if s.eof {
			return msgUnexpectedEnd
		}
		if symbol < 0 || symbol >= maxDCode {
			return "invalid distance code"
		}
		dist := distBase[symbol] + s.bits(distExtra[symbol])
		if s.eof {
			return msgUnexpectedEnd
		}
		if dist > s.outSize {
			return "invalid distance too far back"
		}
		s.outSize += length
	}
}

func (s *inflateState) fixed() string {
	var lencode, distcode huffman
	lengths := make([]int, fixLCode)
	for sym := 0; sym < fixLCode; sym++ {
		switch {
		case sym < 144:
			lengths[sym] = 8
		case sym < 256:
			lengths[sym] = 9
		case sym < 280:
			lengths[sym] = 7
		default:
			lengths[sym] = 8
		}
	}
	construct(&lencode, lengths, false)
	dists := make([]int, maxDCode+2)
	for i := range dists {
		dists[i] = 5
	}
	construct(&distcode, dists, false)
	return s.codes(&lencode, &distcode)
}

var codeLengthOrder = []int{16, 17, 18, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15}

func (s *inflateState) dynamic() string {
	nlen := s.bits(5) + 257
	ndist := s.bits(5) + 1
	ncode := s.bits(4) + 4
	if s.eof {
		return msgUnexpectedEnd
	}
	if nlen > maxLCode || ndist > maxDCode {
		return "too many length or distance symbols"
	}
	lengths := make([]int, 19)
	for i := 0; i < ncode; i++ {
		lengths[codeLengthOrder[i]] = s.bits(3)
	}
	if s.eof {
		return msgUnexpectedEnd
	}
	var lencode, distcode huffman
	if !construct(&lencode, lengths, false) || lencode.symbol == nil {
		return "invalid code lengths set"
	}
	all := make([]int, nlen+ndist)
	for index := 0; index < nlen+ndist; {
		symbol := s.decode(&lencode)
		if s.eof {
			return msgUnexpectedEnd
		}
		if symbol < 0 {
			return "invalid code lengths set"
		}
		if symbol < 16 {
			all[index] = symbol
			index++
			continue
		}
		length := 0
		var repeat int
		switch symbol {
		case 16:
			if index == 0 {
				return "invalid bit length repeat"
			}
			length = all[index-1]
			repeat = 3 + s.bits(2)
		case 17:
			repeat = 3 + s.bits(3)
		default:
			repeat = 11 + s.bits(7)
		}
		if s.eof {
			return msgUnexpectedEnd
		}
		if index+repeat > nlen+ndist {
			return "invalid bit length repeat"
		}
		for ; repeat > 0; repeat-- {
			all[index] = length
			index++
		}
	}
	if all[256] == 0 {
		return "invalid code -- missing end-of-block"
	}
	if !construct(&lencode, all[:nlen], true) {
		return "invalid literal/lengths set"
	}
	if !construct(&distcode, all[nlen:], true) {
		return "invalid distances set"
	}
	return s.codes(&lencode, &distcode)
}
