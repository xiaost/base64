package base64

import (
	"slices"
	"unsafe"

	"github.com/xiaost/base64/internal/simd"
)

// Encode encodes src using the encoding enc, writing EncodedLen(len(src))
// bytes to dst. The encoding pads the output to a multiple of 4 bytes, so
// Encode is not appropriate for use on individual blocks of a large data
// stream; use NewEncoder instead.
func (e *Encoding) Encode(dst, src []byte) {
	if len(src) == 0 {
		return
	}
	// A short dst panics in the stdlib at an index into the whole dst, and
	// overlapping buffers give a result that depends on its write order;
	// leave both to the stdlib.
	if e.enc != nil && len(src) >= simd.MinEncode {
		if need := e.std.EncodedLen(len(src)); len(dst) >= need && !clobbers(dst[:need], src) {
			nd, ns := e.enc.Encode(dst, src)
			if ns < len(src) {
				e.std.Encode(dst[nd:], src[ns:])
			}
			return
		}
	}
	e.stdEnc().Encode(dst, src)
}

// clobbers reports whether encoding src into dst may overwrite input
// before it is read: the two overlap, other than with dst starting and
// ending no later than src (src at the tail of dst), where output always
// trails input.
func clobbers(dst, src []byte) bool {
	d, s := uintptr(unsafe.Pointer(&dst[0])), uintptr(unsafe.Pointer(&src[0]))
	de, se := d+uintptr(len(dst)), s+uintptr(len(src))
	return d < se && s < de && !(d <= s && de <= se)
}

// AppendEncode appends the base64 encoded src to dst and returns the
// extended buffer.
func (e *Encoding) AppendEncode(dst, src []byte) []byte {
	n := e.EncodedLen(len(src))
	dst = slices.Grow(dst, n)
	e.Encode(dst[len(dst):][:n], src)
	return dst[:len(dst)+n]
}

// EncodeToString returns the base64 encoding of src.
func (e *Encoding) EncodeToString(src []byte) string {
	buf := make([]byte, e.EncodedLen(len(src)))
	if len(buf) == 0 {
		return ""
	}
	e.Encode(buf, src)
	return unsafe.String(&buf[0], len(buf))
}
