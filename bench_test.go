package base64

import (
	stdb64 "encoding/base64"
	"fmt"
	"io"
	"math/rand"
	"strings"
	"testing"
)

var benchSizes = []int{32, 128, 256, 1 << 10, 4 << 10, 64 << 10}

func label(n int) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%dM", n>>20)
	}
	if n >= 1<<10 {
		return fmt.Sprintf("%dK", n>>10)
	}
	return fmt.Sprintf("%dB", n)
}

func BenchmarkEncode(b *testing.B) {
	r := rand.New(rand.NewSource(42))
	for _, n := range benchSizes {
		src := make([]byte, n)
		r.Read(src)
		dst := make([]byte, StdEncoding.EncodedLen(n))
		b.Run("simd/"+label(n), func(b *testing.B) {
			b.SetBytes(int64(n))
			for i := 0; i < b.N; i++ {
				StdEncoding.Encode(dst, src)
			}
		})
		b.Run("std/"+label(n), func(b *testing.B) {
			b.SetBytes(int64(n))
			for i := 0; i < b.N; i++ {
				stdb64.StdEncoding.Encode(dst, src)
			}
		})
	}
}

func BenchmarkDecodeWrapped(b *testing.B) {
	r := rand.New(rand.NewSource(44))
	src := make([]byte, 1<<20)
	r.Read(src)
	enc := []byte(StdEncoding.EncodeToString(src))
	for _, c := range []struct {
		name string
		n    int
		nl   string
	}{{"pem64", 64, "\n"}, {"mime76", 76, "\r\n"}} {
		var in []byte
		for i := 0; i < len(enc); i += c.n {
			in = append(in, enc[i:min(i+c.n, len(enc))]...)
			in = append(in, c.nl...)
		}
		dst := make([]byte, StdEncoding.DecodedLen(len(in)))
		b.Run("simd/"+c.name, func(b *testing.B) {
			b.SetBytes(int64(len(in)))
			for i := 0; i < b.N; i++ {
				if _, err := StdEncoding.Decode(dst, in); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run("std/"+c.name, func(b *testing.B) {
			b.SetBytes(int64(len(in)))
			for i := 0; i < b.N; i++ {
				if _, err := stdb64.StdEncoding.Decode(dst, in); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkDecode(b *testing.B) {
	r := rand.New(rand.NewSource(43))
	for _, n := range benchSizes {
		src := make([]byte, n)
		r.Read(src)
		enc := []byte(StdEncoding.EncodeToString(src))
		dst := make([]byte, StdEncoding.DecodedLen(len(enc)))
		b.Run("simd/"+label(n), func(b *testing.B) {
			b.SetBytes(int64(len(enc)))
			for i := 0; i < b.N; i++ {
				if _, err := StdEncoding.Decode(dst, enc); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run("std/"+label(n), func(b *testing.B) {
			b.SetBytes(int64(len(enc)))
			for i := 0; i < b.N; i++ {
				if _, err := stdb64.StdEncoding.Decode(dst, enc); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkDecodeBlocks covers complete SIMD blocks without a stdlib tail.
func BenchmarkDecodeBlocks(b *testing.B) {
	for _, n := range []int{16, 32, 64} {
		src := []byte(stdb64.StdEncoding.EncodeToString(make([]byte, n/4*3)))
		dst := make([]byte, StdEncoding.DecodedLen(len(src)))
		b.Run("simd/"+label(n), func(b *testing.B) {
			b.SetBytes(int64(len(src)))
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := StdEncoding.Decode(dst, src); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkDecodeCustom covers the 64-character LUT block and its tails;
// 60 chars stays below the block and measures the stdlib fallback.
func BenchmarkDecodeCustom(b *testing.B) {
	e := NewEncoding(cryptAlpha)
	if e.dec == nil {
		b.Skip("no SIMD decoder for custom alphabets")
	}
	for _, n := range []int{60, 64, 80, 1024} {
		src := []byte(e.std.EncodeToString(make([]byte, n/4*3)))
		dst := make([]byte, e.DecodedLen(len(src)))
		b.Run("simd/"+label(n), func(b *testing.B) {
			b.SetBytes(int64(len(src)))
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := e.Decode(dst, src); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkStreamDecode covers NewDecoder on plain input and on lines of
// 76 chars (MIME) and 4 chars (dense newlines).
func BenchmarkStreamDecode(b *testing.B) {
	raw := make([]byte, 192<<10)
	rand.New(rand.NewSource(45)).Read(raw)
	plain := StdEncoding.EncodeToString(raw)
	wrap := func(width int) string {
		var w strings.Builder
		for i := 0; i < len(plain); i += width {
			w.WriteString(plain[i:min(i+width, len(plain))])
			w.WriteString("\r\n")
		}
		return w.String()
	}
	run := func(b *testing.B, r func(string) io.Reader, in string) {
		b.SetBytes(int64(len(in)))
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if n, err := io.Copy(io.Discard, r(in)); err != nil || n != int64(len(raw)) {
				b.Fatalf("decoded %d bytes, err %v", n, err)
			}
		}
	}
	for _, in := range []struct{ name, s string }{{"plain", plain}, {"mime76", wrap(76)}, {"lines4", wrap(4)}} {
		b.Run("simd/"+in.name, func(b *testing.B) {
			run(b, func(s string) io.Reader { return NewDecoder(StdEncoding, strings.NewReader(s)) }, in.s)
		})
		b.Run("std/"+in.name, func(b *testing.B) {
			run(b, func(s string) io.Reader { return stdb64.NewDecoder(stdb64.StdEncoding, strings.NewReader(s)) }, in.s)
		})
	}
}
