//go:build (!amd64 && !arm64) || purego

package simd

// Active returns the name of the kernel set in use, for diagnostics.
func Active() string { return "" }

// MinEncode is unused when SIMD is unavailable.
const MinEncode = 0

// Encoder is unavailable on this platform.
type Encoder struct{}

// Decoder is unavailable on this platform.
type Decoder struct{}

// MinDecode is unused when SIMD is unavailable.
func (*Decoder) MinDecode() int { return 0 }

func NewEncoder(*[64]byte) *Encoder { return nil }
func NewDecoder(*[64]byte) *Decoder { return nil }

func (*Encoder) Encode(dst, src []byte) (nd, ns int) { return 0, 0 }
func (*Decoder) Decode(dst, src []byte) (nd, ns int) { return 0, 0 }
