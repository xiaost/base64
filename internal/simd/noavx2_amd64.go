//go:build noavx2 && !purego

package simd

// The noavx2 tag runs everything on the SSSE3 kernels, whose loops AVX2
// CPUs otherwise never enter: they only leave them a single block.
func init() { hasAVX2 = false }
