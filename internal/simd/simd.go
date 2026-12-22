// Package simd provides SIMD-accelerated base64 block kernels.
//
// Kernels process whole quanta in blocks and never touch padding, newlines
// or invalid bytes; callers must handle the remainder with encoding/base64.
// A nil *Encoder / *Decoder means the alphabet or CPU is not supported by
// the kernels and the caller must fall back entirely.
package simd

import "unsafe"

const (
	StdAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	URLAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
)

// DecodeMap returns the reverse of alphabet: char -> 6-bit value, with
// 0xFF marking non-alphabet bytes.
func DecodeMap(alphabet *[64]byte) (m [256]byte) {
	for i := range m {
		m[i] = 0xFF
	}
	for i, c := range alphabet {
		m[c] = byte(i)
	}
	return m
}

// overlaps reports whether a and b share memory. Decoding in place is
// valid (output trails input), but an overlapping final block would
// re-read chars that earlier output already replaced.
func overlaps(a, b []byte) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	pa, pb := uintptr(unsafe.Pointer(&a[0])), uintptr(unsafe.Pointer(&b[0]))
	return pa < pb+uintptr(len(b)) && pb < pa+uintptr(len(a))
}
