//go:build !purego

package simd

// Active returns the name of the kernel set in use, for diagnostics.
func Active() string { return "neon" }

// MinEncode is the minimum src length below which Encode is a no-op.
const MinEncode = 24

// Encoder holds the NEON encode table: the 64-byte alphabet itself, looked
// up with TBL. Any alphabet is supported.
type Encoder struct {
	lut [64]byte
}

// Decoder holds the NEON decode tables. Standard and URL alphabets use
// the 64-byte nibble table; other alphabets below 0x7F use the 128-entry
// LUT and the rest the 256-byte LUT.
type Decoder struct {
	lut   [256]byte
	ascii [128]byte // lut[0:64], then lut[63+i] at 64+i for i in 1..63
	tab   *[64]byte
	asc   bool // all alphabet chars below 0x7F: use ascii
}

func NewEncoder(alphabet *[64]byte) *Encoder {
	return &Encoder{lut: *alphabet}
}

func NewDecoder(alphabet *[64]byte) *Decoder {
	d := &Decoder{lut: DecodeMap(alphabet), tab: nibbleTab(alphabet)}
	copy(d.ascii[:64], d.lut[:64])
	copy(d.ascii[65:], d.lut[64:127])
	if d.tab == nil {
		d.asc = true
		for _, c := range alphabet {
			d.asc = d.asc && c < 0x7F
		}
	}
	return d
}

// MinDecode returns the minimum src length below which Decode is a no-op.
func (d *Decoder) MinDecode() int {
	if d.tab == nil && !d.asc {
		return 64
	}
	return 16
}

// Encode converts whole 24-byte blocks of src into 32-byte blocks of dst.
// It returns the number of bytes written and consumed.
func (e *Encoder) Encode(dst, src []byte) (nd, ns int) {
	n := len(src) / 24
	if m := len(dst) / 32; m < n {
		n = m
	}
	if n == 0 {
		return 0, 0
	}
	encodeNEON(&dst[0], &src[0], n*24, &e.lut[0])
	return n * 32, n * 24
}

// Decode converts the whole quanta of src into dst, in 16-char blocks
// (64 for alphabets with bytes from 0x7F up) plus one overlapping block for a shorter
// remainder. It stops at the first block containing a byte that is not
// part of the alphabet (padding, newlines, garbage), and uses only whole
// blocks if dst cannot hold the whole quanta or overlaps src. It returns the number of
// bytes written and consumed.
func (d *Decoder) Decode(dst, src []byte) (nd, ns int) {
	bin, bout := 16, 12
	if d.tab == nil && !d.asc {
		bin, bout = 64, 48
	}
	n := len(src) &^ 3
	if len(dst) < n/4*3 {
		n = len(dst) / bout * bin
	} else if n&(bin-1) != 0 && overlaps(dst, src) {
		n &^= bin - 1 // no overlapping final block
	}
	if n < bin {
		return 0, 0
	}
	switch {
	case d.tab != nil:
		ns = decodeNEONFast(&dst[0], &src[0], n, &d.tab[0])
	case d.asc:
		ns = decodeNEONASCII(&dst[0], &src[0], n, &d.ascii[0])
	default:
		ns = decodeNEON(&dst[0], &src[0], n, &d.lut[0])
	}
	return ns / 4 * 3, ns
}

//go:noescape
func encodeNEON(dst, src *byte, n int, lut *byte)

//go:noescape
func decodeNEON(dst, src *byte, n int, lut *byte) int

//go:noescape
func decodeNEONFast(dst, src *byte, n int, tab *byte) int

//go:noescape
func decodeNEONASCII(dst, src *byte, n int, lut *byte) int
