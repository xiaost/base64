//go:build arm64 && !purego

package simd

import (
	"bytes"
	stdb64 "encoding/base64"
	"testing"
)

// BenchmarkDecodeKernels compares the nibble-classification kernel used
// for std/URL alphabets, the 128-entry LUT kernel used for other alphabets
// below 0x7F, and the chained-TBX 256-byte LUT kernel used for the rest,
// on identical std-alphabet input. Each 4-register TBL/TBX is slow on
// most cores, so the 256-byte chain of four trails the other two
// (Apple M5 Max: 18.4, 17.8 and 11.0 GB/s).
func BenchmarkDecodeKernels(b *testing.B) {
	src := make([]byte, 48<<10)
	for i := range src {
		src[i] = byte(i*131 + 7)
	}
	enc := make([]byte, stdb64.StdEncoding.EncodedLen(len(src)))
	stdb64.StdEncoding.Encode(enc, src)
	n := len(enc) / 64 * 64
	dst := make([]byte, n/4*3)
	var alpha [64]byte
	copy(alpha[:], stdAlphabet)
	d := NewDecoder(&alpha)
	b.Run("nibble", func(b *testing.B) {
		b.SetBytes(int64(n))
		for i := 0; i < b.N; i++ {
			if decodeNEONFast(&dst[0], &enc[0], n, &d.tab[0]) != n {
				b.Fatal("stopped early")
			}
		}
	})
	want := make([]byte, len(dst))
	decodeNEONFast(&want[0], &enc[0], n, &d.tab[0])
	b.Run("lut128", func(b *testing.B) {
		if decodeNEONASCII(&dst[0], &enc[0], n, &d.ascii[0]); !bytes.Equal(dst, want) {
			b.Fatal("lut128 output differs from the nibble kernel")
		}
		b.SetBytes(int64(n))
		for i := 0; i < b.N; i++ {
			if decodeNEONASCII(&dst[0], &enc[0], n, &d.ascii[0]) != n {
				b.Fatal("stopped early")
			}
		}
	})
	b.Run("lut256", func(b *testing.B) {
		b.SetBytes(int64(n))
		for i := 0; i < b.N; i++ {
			if decodeNEON(&dst[0], &enc[0], n, &d.lut[0]) != n {
				b.Fatal("stopped early")
			}
		}
	})
}

// Alphabets below 0x7F take the 128-entry LUT kernel; any char from 0x7F
// up needs the 256-byte LUT and its 64-char blocks.
func TestDecoderKernelChoice(t *testing.T) {
	for _, c := range []struct {
		alpha string
		asc   bool
		min   int
	}{
		{stdAlphabet, false, 16},
		{stdAlphabet[:62] + "~!", true, 16},
		{stdAlphabet[:62] + "!\x7f", false, 64},
		{stdAlphabet[:62] + "\x80\xff", false, 64},
	} {
		var a [64]byte
		copy(a[:], c.alpha)
		d := NewDecoder(&a)
		if d.asc != c.asc || d.MinDecode() != c.min {
			t.Errorf("%q: asc=%v MinDecode=%d, want %v %d", c.alpha[62:], d.asc, d.MinDecode(), c.asc, c.min)
		}
	}
}
