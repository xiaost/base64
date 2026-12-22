//go:build !purego

package simd

var hasAVX2, hasSSSE3 = detectCPU()

// Active returns the name of the kernel set in use, for diagnostics.
func Active() string {
	switch {
	case hasAVX2:
		return "avx2"
	case hasSSSE3:
		return "ssse3"
	}
	return ""
}

// MinEncode is the minimum src length below which Encode is a no-op.
const MinEncode = 12

func detectCPU() (avx2, ssse3 bool) {
	maxID, _, _, _ := cpuidex(0, 0)
	_, _, c, _ := cpuidex(1, 0)
	ssse3 = c&(1<<9) != 0
	const osxsaveAVX = 1<<27 | 1<<28
	if maxID < 7 || c&osxsaveAVX != osxsaveAVX {
		return false, ssse3
	}
	if x, _ := xgetbv0(); x&6 != 6 { // XMM and YMM state enabled by OS
		return false, ssse3
	}
	_, b, _, _ := cpuidex(7, 0)
	return b&(1<<5) != 0, ssse3 // AVX2
}

// Encoder holds the translation table (Muła's range-shift scheme).
// It supports any alphabet whose first 62 chars match the standard one;
// chars 62 and 63 are free.
type Encoder struct {
	lut [16]byte
}

func NewEncoder(alphabet *[64]byte) *Encoder {
	if !hasSSSE3 || string(alphabet[:62]) != StdAlphabet[:62] {
		return nil
	}
	e := &Encoder{}
	e.lut[0] = alphabet[26] - 26 // 'a'-26, for indices 26..51
	for i := 1; i <= 10; i++ {
		e.lut[i] = alphabet[52] - 52 // '0'-52 (wraps), for indices 52..61
	}
	e.lut[11] = alphabet[62] - 62
	e.lut[12] = alphabet[63] - 63
	e.lut[13] = alphabet[0] // +'A', for indices 0..25
	return e
}

// Decoder holds the nibble table of the standard or URL alphabet.
type Decoder struct {
	tab *[64]byte
}

// MinDecode returns the minimum src length below which Decode is a no-op.
func (*Decoder) MinDecode() int { return 16 }

func NewDecoder(alphabet *[64]byte) *Decoder {
	tab := nibbleTab(alphabet)
	if !hasSSSE3 || tab == nil {
		return nil
	}
	return &Decoder{tab: tab}
}

// Encode converts whole blocks of src (24 bytes with AVX2, then 12) into
// blocks of dst (32 and 16 bytes). It returns the number of bytes written
// and consumed.
func (e *Encoder) Encode(dst, src []byte) (nd, ns int) {
	if len(src) >= 2*encodeChunk {
		return e.encodeChunks(dst, src)
	}
	n := min(len(src)/12, len(dst)/16)
	if hasAVX2 && n >= 2 {
		encodeAVX2(&dst[0], &src[0], n/2, &e.lut[0])
		nd, ns = n/2*32, n/2*24
		n %= 2
	}
	if n > 0 {
		encodeSSE(&dst[nd], &src[ns], n, &e.lut[0])
		nd += n * 16
		ns += n * 12
	}
	return nd, ns
}

// Decode converts whole blocks of src (32 chars with AVX2, then 16) into
// blocks of dst (24 and 12 bytes), plus one overlapping 16-char block for
// a remainder of 1-3 quanta unless dst and src overlap. It stops at the
// first block containing a byte that is not part of the alphabet (padding,
// newlines, garbage). It returns the number of bytes written and consumed.
func (d *Decoder) Decode(dst, src []byte) (nd, ns int) {
	if len(src) >= 2*decodeChunk {
		return d.decodeChunks(dst, src)
	}
	n := min(len(src)/16, len(dst)/12)
	if hasAVX2 && n >= 2 {
		ns = decodeAVX2(&dst[0], &src[0], n/2, &d.tab[0])
		nd = ns / 4 * 3
		if ns < n/2*32 || ns == len(src) {
			return nd, ns // stopped at an invalid byte, or done
		}
		n %= 2
	}
	if n > 0 {
		s := decodeSSE(&dst[nd], &src[ns], n, &d.tab[0])
		nd += s / 4 * 3
		ns += s
		if s < n*16 {
			return nd, ns
		}
	}
	// Re-run the 16-char block ending at the last whole quantum; the
	// chars it overlaps were decoded to the same output bytes.
	if r := (len(src) - ns) &^ 3; r > 0 && r < 16 && ns+r >= 16 && len(dst)-nd >= r/4*3 && !overlaps(dst, src) {
		o := 16 - r
		if decodeSSE(&dst[nd-o/4*3], &src[ns-o], 1, &d.tab[0]) == 16 {
			nd += r / 4 * 3
			ns += r
		}
	}
	return nd, ns
}

//go:noescape
func encodeAVX2(dst, src *byte, blocks int, lut *byte)

//go:noescape
func decodeAVX2(dst, src *byte, blocks int, tab *byte) int

//go:noescape
func encodeSSE(dst, src *byte, blocks int, lut *byte)

//go:noescape
func decodeSSE(dst, src *byte, blocks int, tab *byte) int

func cpuidex(eaxArg, ecxArg uint32) (eax, ebx, ecx, edx uint32)

func xgetbv0() (eax, edx uint32)
