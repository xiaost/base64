package base64

import (
	"bytes"
	stdb64 "encoding/base64"
	"fmt"
	"io"
	"math/rand"
	"strings"
	"testing"

	"github.com/xiaost/base64/internal/simd"
)

const cryptAlpha = "./0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// Pathological alphabets encoding/base64.NewEncoding accepts: '=' as a
// data character (decodeMap beats the padding check in the stdlib's
// decoder) and high bytes.
var (
	equalsAlpha = encodeStd[:63] + "="
	highAlpha   = encodeStd[:62] + "\x80\xFF"
)

type pair struct {
	name string
	our  *Encoding
	std  *stdb64.Encoding
}

func pairs() []pair {
	return []pair{
		{"std", StdEncoding, stdb64.StdEncoding},
		{"url", URLEncoding, stdb64.URLEncoding},
		{"rawstd", RawStdEncoding, stdb64.RawStdEncoding},
		{"rawurl", RawURLEncoding, stdb64.RawURLEncoding},
		{"strict", StdEncoding.Strict(), stdb64.StdEncoding.Strict()},
		{"rawstrict", RawStdEncoding.Strict(), stdb64.RawStdEncoding.Strict()},
		{"custom", NewEncoding(cryptAlpha), stdb64.NewEncoding(cryptAlpha)},
		{"custompad", NewEncoding(cryptAlpha).WithPadding('*'), stdb64.NewEncoding(cryptAlpha).WithPadding('*')},
		{"customraw", NewEncoding(cryptAlpha).WithPadding(NoPadding), stdb64.NewEncoding(cryptAlpha).WithPadding(stdb64.NoPadding)},
		{"equals63", NewEncoding(equalsAlpha), stdb64.NewEncoding(equalsAlpha)},
		{"highbytes", NewEncoding(highAlpha), stdb64.NewEncoding(highAlpha)},
		{"highraw", NewEncoding(highAlpha).WithPadding(NoPadding), stdb64.NewEncoding(highAlpha).WithPadding(stdb64.NoPadding)},
		{"highpad", StdEncoding.WithPadding(0xFE), stdb64.StdEncoding.WithPadding(0xFE)},
	}
}

// noSIMD returns a copy of e with SIMD disabled, to exercise fallback.
func noSIMD(e *Encoding) *Encoding {
	e2 := *e
	e2.enc, e2.dec = nil, nil
	return &e2
}

func sizes() []int {
	s := make([]int, 0, 200)
	for i := 0; i <= 130; i++ {
		s = append(s, i)
	}
	for _, i := range []int{191, 192, 193, 255, 256, 257, 1023, 1024, 1025, 4096, 1 << 16, 1<<16 + 7} {
		s = append(s, i)
	}
	return s
}

func TestEncodeCompat(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for _, p := range pairs() {
		t.Run(p.name, func(t *testing.T) {
			for _, n := range sizes() {
				src := make([]byte, n)
				r.Read(src)
				want := p.std.EncodeToString(src)
				if got := p.our.EncodeToString(src); got != want {
					t.Fatalf("n=%d: EncodeToString mismatch\ngot  %q\nwant %q", n, got, want)
				}
				if got := noSIMD(p.our).EncodeToString(src); got != want {
					t.Fatalf("n=%d: fallback EncodeToString mismatch", n)
				}
				// Encode must write exactly EncodedLen bytes.
				dst := bytes.Repeat([]byte{0xA5}, p.our.EncodedLen(n)+16)
				p.our.Encode(dst, src)
				if string(dst[:len(want)]) != want {
					t.Fatalf("n=%d: Encode mismatch", n)
				}
				for i := len(want); i < len(dst); i++ {
					if dst[i] != 0xA5 {
						t.Fatalf("n=%d: Encode wrote past EncodedLen at +%d", n, i-len(want))
					}
				}
			}
		})
	}
}

// wrapLines splits s into lines of width bytes, each ended by nl.
func wrapLines(s string, width int, nl string) string {
	var b strings.Builder
	for i := 0; i < len(s); i += width {
		b.WriteString(s[i:min(i+width, len(s))])
		b.WriteString(nl)
	}
	return b.String()
}

func decodeBoth(t *testing.T, p pair, in string) {
	t.Helper()
	wd := make([]byte, p.std.DecodedLen(len(in))+16)
	gd := make([]byte, len(wd))
	wn, werr := p.std.Decode(wd, []byte(in))
	gn, gerr := p.our.Decode(gd, []byte(in))
	if gn != wn || gerr != werr || !bytes.Equal(gd[:gn], wd[:wn]) {
		t.Fatalf("Decode(%q): got (%d, %v), want (%d, %v)", in, gn, gerr, wn, werr)
	}
	fn, ferr := noSIMD(p.our).Decode(gd, []byte(in))
	if fn != wn || ferr != werr {
		t.Fatalf("fallback Decode(%q): got (%d, %v), want (%d, %v)", in, fn, ferr, wn, werr)
	}
	gb, gerr := p.our.DecodeString(in)
	wb, werr := p.std.DecodeString(in)
	if gerr != werr || !bytes.Equal(gb, wb) {
		t.Fatalf("DecodeString(%q): got (%q, %v), want (%q, %v)", in, gb, gerr, wb, werr)
	}
}

func TestDecodeCompat(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	for _, p := range pairs() {
		t.Run(p.name, func(t *testing.T) {
			for _, n := range sizes() {
				src := make([]byte, n)
				r.Read(src)
				decodeBoth(t, p, p.std.EncodeToString(src))
			}
		})
	}
}

func TestDecodeNewlines(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	src := make([]byte, 600)
	r.Read(src)
	for _, p := range pairs() {
		enc := p.std.EncodeToString(src)
		for _, nl := range []string{"\n", "\r\n", "\r"} {
			for _, width := range []int{1, 4, 63, 64, 76} {
				decodeBoth(t, p, strings.TrimSuffix(wrapLines(enc, width, nl), nl))
			}
			decodeBoth(t, p, nl+enc+nl)
		}
	}
}

func TestDecodeCorrupt(t *testing.T) {
	r := rand.New(rand.NewSource(4))
	src := make([]byte, 300)
	r.Read(src)
	for _, p := range pairs() {
		t.Run(p.name, func(t *testing.T) {
			enc := p.std.EncodeToString(src)
			for i := 0; i < len(enc); i++ {
				// Invalid bytes, pads, cross-alphabet chars ('+' into URL
				// input, '-' into std), and valid-char substitution.
				for _, bad := range []byte{'!', '=', 0x80, 0xFF, ' ', '\t', '+', '/', '-', '_', '*', 'A'} {
					b := []byte(enc)
					b[i] = bad
					decodeBoth(t, p, string(b))
				}
			}
			// Truncations.
			for i := 0; i <= len(enc); i++ {
				decodeBoth(t, p, enc[:i])
			}
		})
	}
}

// mime76 is one MIME-style 76-char line of plain quanta.
var mime76 = strings.Repeat("QUJD", 19)

func TestDecodeVectors(t *testing.T) {
	vectors := []string{
		"", "A", "AA", "AAA", "AAAA", "AAAAA", "AAAAAA",
		"=", "==", "A=", "A==", "AA=", "AA==", "AAA=", "AAAA====",
		"QQ==", "QQ=", "Q===", "A==A", "QQ==QQ==", "QQ==\n", "\nQQ==",
		"Q\n\nQ==", "QUJD", "QUJDRA==", "ab-_", "ab+/",
		strings.Repeat("QUJD", 16), strings.Repeat("QUJD", 16) + "RA==",
		strings.Repeat("QUJD", 16) + "=AAA", strings.Repeat("QUJD", 15) + "QQ==RA==",
		strings.Repeat("A", 64) + "=" + strings.Repeat("A", 63),
		// Non-zero trailing padding bits ('B' = 1): strict mode rejects.
		"QB==", strings.Repeat("QUJD", 16) + "QB==", strings.Repeat("QUJD", 16) + "QUJB",
		// Whitespace-only and padding at SIMD block boundaries.
		strings.Repeat("\n", 200), strings.Repeat("\r\n", 100),
		strings.Repeat("QUJD", 15) + "QQ==", strings.Repeat("QUJD", 16) + "\nQQ==",
		strings.Repeat("QUJD", 16) + "QQ==" + strings.Repeat("QUJD", 16),
		"====" + strings.Repeat("QUJD", 16),
		// Kernel re-entry across newline runs (line-wrapped base64).
		strings.Repeat("QUJD\n", 50),                         // lines shorter than a block
		"QUJD\n" + strings.Repeat("QUJD", 32),                // short first line, long rest
		strings.Repeat(strings.Repeat("QUJD", 19)+"\r\n", 4), // MIME-style 76-char lines
		strings.Repeat("QUJD", 16) + "\n\r\n\n" + strings.Repeat("QUJD", 32) + "\nQQ==\n",
		strings.Repeat("QUJD", 16) + "\n!" + strings.Repeat("QUJD", 16),
		strings.Repeat("QUJD", 16) + "\nQU!D\n" + strings.Repeat("QUJD", 16),
		// Line width changes after 76-char lines taught the newline offset.
		strings.Repeat(mime76+"\n", 3) + strings.Repeat(strings.Repeat("QUJD", 25)+"\n", 3),
		strings.Repeat(mime76+"\n", 3) + strings.Repeat("QUJD\n", 20),
		// A newline at the learned offset, with an earlier one before it
		// at a quantum boundary, then mid-quantum.
		mime76 + "\n" + strings.Repeat("QUJD", 17) + "\r\nQUJDQU\nJD" + mime76 + "\n",
		mime76 + "\n" + strings.Repeat("QUJD", 16) + "QU\nJDQUJDQUJ\nD" + mime76 + "\n",
	}
	for _, p := range pairs() {
		t.Run(p.name, func(t *testing.T) {
			for _, v := range vectors {
				decodeBoth(t, p, v)
			}
		})
	}
}

// Wrapped (PEM/MIME-style) input with corruption at every position must
// keep exact stdlib parity through the kernel re-entry path, including
// the learned newline offset of 76-char lines.
func TestDecodeWrappedCorrupt(t *testing.T) {
	r := rand.New(rand.NewSource(10))
	src := make([]byte, 256)
	r.Read(src)
	for _, p := range pairs() {
		t.Run(p.name, func(t *testing.T) {
			enc := p.std.EncodeToString(src)
			for _, c := range []struct {
				width int
				nl    string
			}{{64, "\n"}, {64, "\r\n"}, {76, "\n"}, {76, "\r\n"}} {
				wrapped := wrapLines(enc, c.width, c.nl)
				decodeBoth(t, p, wrapped)
				for i := 0; i < len(wrapped); i++ {
					for _, bad := range []byte{'!', '=', '\n', 0xFF} {
						w := []byte(wrapped)
						w[i] = bad
						decodeBoth(t, p, string(w))
					}
				}
			}
		})
	}
}

func TestRoundTrip1MB(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	src := make([]byte, 1<<20)
	r.Read(src)
	for _, p := range pairs() {
		enc := p.our.EncodeToString(src)
		if want := p.std.EncodeToString(src); enc != want {
			t.Fatalf("%s: 1MB encode mismatch", p.name)
		}
		got, gerr := p.our.DecodeString(enc)
		want, werr := p.std.DecodeString(enc)
		if gerr != werr || !bytes.Equal(got, want) {
			t.Fatalf("%s: 1MB decode parity failed: %v vs %v", p.name, gerr, werr)
		}
		// With '=' in the alphabet even the stdlib does not round-trip
		// (padding decodes as data); for sane alphabets it must.
		if p.name != "equals63" && !bytes.Equal(got, src) {
			t.Fatalf("%s: 1MB round trip failed", p.name)
		}
	}
}

// The amd64 kernels take inputs from 96 KiB plain or 128 KiB encoded in
// chunks of half that, which must not show at their edges. As in
// TestDecodeInPlace, the decoded bytes are alphabet chars themselves.
func TestChunkEdges(t *testing.T) {
	const plain, chars = 48 << 10, 64 << 10
	r := rand.New(rand.NewSource(13))
	raw := make([]byte, 2*plain+13)
	for i := range raw {
		raw[i] = encodeStd[r.Intn(62)]
	}
	for _, p := range pairs() {
		for _, n := range []int{2*plain - 1, 2 * plain, len(raw)} {
			enc := p.std.EncodeToString(raw[:n])
			if p.our.EncodeToString(raw[:n]) != enc {
				t.Fatalf("%s n=%d: Encode differs", p.name, n)
			}
			check := func(name, in string, m int) {
				want, got := decodeResult(p.std.Decode, m, in), decodeResult(p.our.Decode, m, in)
				if got != want {
					t.Fatalf("%s n=%d %s: Decode = (%d, %v) panic %s, want (%d, %v) panic %s, same output: %v",
						p.name, n, name, got.n, got.err, got.val, want.n, want.err, want.val, got.out == want.out)
				}
			}
			check("whole", enc, len(enc))
			for _, i := range []int{5, chars - 1, chars, 2*chars - 5} {
				check(fmt.Sprint("bad char at ", i), enc[:i]+"!"+enc[i+1:], len(enc))
				check(fmt.Sprint("newline at ", i), enc[:i]+"\n"+enc[i:], len(enc))
			}
			for _, m := range []int{plain - 1, plain, plain + 1, n - 1} {
				check(fmt.Sprint("dst of ", m), enc, m)
			}
			want, got := []byte(enc), []byte(enc)
			wn, werr := p.std.Decode(want, want)
			gn, gerr := p.our.Decode(got, got)
			if gn != wn || gerr != werr || !bytes.Equal(got[:gn], want[:wn]) {
				t.Fatalf("%s n=%d: in-place Decode = (%d, %v), want (%d, %v)", p.name, n, gn, gerr, wn, werr)
			}
		}
	}
}

func TestAppend(t *testing.T) {
	r := rand.New(rand.NewSource(6))
	for _, p := range pairs() {
		for _, n := range []int{0, 1, 2, 3, 47, 48, 100, 1000} {
			src := make([]byte, n)
			r.Read(src)
			pre := []byte("prefix")

			want := p.std.AppendEncode(append([]byte{}, pre...), src)
			got := p.our.AppendEncode(append([]byte{}, pre...), src)
			if !bytes.Equal(got, want) {
				t.Fatalf("%s n=%d: AppendEncode mismatch", p.name, n)
			}

			enc := p.std.EncodeToString(src)
			appendDecodeBoth(t, p, pre, enc)

			// Corrupt input must keep dst/err parity too.
			if len(enc) > 10 {
				bad := []byte(enc)
				bad[len(bad)/2] = '!'
				appendDecodeBoth(t, p, nil, string(bad))
			}
		}
	}
}

// recovered returns the value f panics with, or nil.
func recovered(f func()) (v any) {
	defer func() { v = recover() }()
	f()
	return nil
}

func panics(f func()) bool { return recovered(f) != nil }

// result is all that a Decode call shows: its returns, output and panic value.
type result struct {
	n        int
	err      error
	out, val string
}

// decodeResult decodes in into a dst of m bytes.
func decodeResult(decode func(dst, src []byte) (int, error), m int, in string) (r result) {
	dst := make([]byte, m)
	r.val = fmt.Sprint(recovered(func() { r.n, r.err = decode(dst, []byte(in)) }))
	r.out = string(dst[:r.n])
	return r
}

// appendDecodeBoth checks AppendDecode parity, including panic parity:
// with '=' in the alphabet, the stdlib's own AppendDecode under-allocates
// (it strips trailing '=' as padding although it decodes as data) and
// panics; ours must do exactly the same.
func appendDecodeBoth(t *testing.T, p pair, pre []byte, enc string) {
	t.Helper()
	var wd, gd []byte
	var werr, gerr error
	wp := panics(func() { wd, werr = p.std.AppendDecode(append([]byte{}, pre...), []byte(enc)) })
	gp := panics(func() { gd, gerr = p.our.AppendDecode(append([]byte{}, pre...), []byte(enc)) })
	if gp != wp {
		t.Fatalf("%s: AppendDecode panic mismatch: %v vs %v", p.name, gp, wp)
	}
	if !wp && (gerr != werr || !bytes.Equal(gd, wd)) {
		t.Fatalf("%s: AppendDecode mismatch: (%q, %v) vs (%q, %v)", p.name, gd, gerr, wd, werr)
	}
}

func TestEncodingValueMethods(t *testing.T) {
	for _, p := range pairs() {
		t.Run(p.name, func(t *testing.T) {
			value := func() Encoding { return *p.our }
			stdValue := func() stdb64.Encoding { return *p.std }
			variants := []pair{
				{"raw", value().WithPadding(NoPadding), stdValue().WithPadding(stdb64.NoPadding)},
				{"padding", value().WithPadding('!'), stdValue().WithPadding('!')},
				{"strict", value().Strict(), stdValue().Strict()},
				p,
			}
			for _, v := range variants {
				if v.our.enc != p.our.enc || v.our.dec != p.our.dec {
					t.Fatalf("%s: SIMD encoder/decoder not carried over", v.name)
				}
				for _, n := range []int{1, 100} {
					src := bytes.Repeat([]byte{0xa5}, n)
					want := v.std.EncodeToString(src)
					if got := v.our.EncodeToString(src); got != want {
						t.Fatalf("%s: EncodeToString(%d bytes) = %q, want %q", v.name, n, got, want)
					}
					decodeBoth(t, v, want)
				}
				for _, in := range []string{"QB==", "QB", "QB!!"} {
					decodeBoth(t, v, in)
				}
			}
		})
	}
}

// Invalid constructor arguments must panic exactly like the stdlib.
func TestConstructorPanics(t *testing.T) {
	for _, alpha := range []string{
		"", "short", encodeStd + "x", // wrong length
		encodeStd[:63] + "\n", encodeStd[:63] + "\r", // newline
		encodeStd[:63] + "A", // duplicate symbol
	} {
		if !panics(func() { stdb64.NewEncoding(alpha) }) {
			t.Fatalf("stdlib NewEncoding(%q) did not panic", alpha)
		}
		if !panics(func() { NewEncoding(alpha) }) {
			t.Fatalf("NewEncoding(%q) did not panic", alpha)
		}
	}
	for _, pad := range []rune{'\n', '\r', 'A', '+', rune(0x100), -2} {
		if !panics(func() { stdb64.StdEncoding.WithPadding(pad) }) {
			t.Fatalf("stdlib WithPadding(%q) did not panic", pad)
		}
		if !panics(func() { StdEncoding.WithPadding(pad) }) {
			t.Fatalf("WithPadding(%q) did not panic", pad)
		}
	}
}

// A too-short dst is a contract violation that panics in the stdlib; it
// must panic with the same value here, whether it runs out in a kernel,
// while bridging quanta before a newline or in the stdlib tail.
func TestDecodeShortDstPanicValue(t *testing.T) {
	src := make([]byte, 150)
	for _, p := range pairs() {
		enc := p.std.EncodeToString(src)
		for _, in := range []string{enc, wrapLines(enc, 76, "\n")} {
			for m := range src {
				want := recovered(func() { p.std.Decode(make([]byte, m), []byte(in)) })
				got := recovered(func() { p.our.Decode(make([]byte, m), []byte(in)) })
				if want == nil || fmt.Sprint(got) != fmt.Sprint(want) {
					t.Fatalf("%s %q dst=%d: panic %v, want %v", p.name, in, m, got, want)
				}
			}
		}
	}
}

// The final quantum after a SIMD-decoded prefix is decoded in Go when the
// stdlib would accept it; every other shape must reach the stdlib with
// the same results, errors and panic values.
func TestDecodeFinalQuantum(t *testing.T) {
	finals := []string{
		"", "QQ==", "QUI=", "QUJD", "QB==", "QUJ=", "QR==", "QUK=",
		"QQ", "QUI", "QB", "QUJ", "Q", "Q=", "Q==", "Q===", "QQ=", "QQ=A",
		"====", "A===", "=QQ=", "QQ==\n", "QQ\n==", "QQ==QQ==", "QQ!=", "Q\xffI=",
	}
	r := rand.New(rand.NewSource(11))
	raw := make([]byte, 96)
	r.Read(raw)
	for _, p := range pairs() {
		plain := p.std.WithPadding(stdb64.NoPadding).EncodeToString(raw)
		pad := "="
		if p.our.pad != NoPadding {
			pad = string([]byte{byte(p.our.pad)}) // the byte, not its UTF-8
		}
		for _, n := range []int{0, 4, 12, 16, 20, 28, 32, 48, 60, 64, 76, 124, 128} {
			for _, f := range finals {
				in := plain[:n] + strings.ReplaceAll(f, "=", pad)
				decodeBoth(t, p, in)
				full := p.std.DecodedLen(len(in))
				for m := max(0, full-4); m < full; m++ {
					want, got := decodeResult(p.std.Decode, m, in), decodeResult(p.our.Decode, m, in)
					if got != want {
						t.Fatalf("%s %q dst=%d: got %+v, want %+v", p.name, in, m, got, want)
					}
				}
			}
		}
	}
}

// Decoding in place, with dst at or behind src in the same buffer, works
// in the stdlib because output trails input; it must work here too,
// where kernels never re-read chars that earlier output replaced. The
// decoded bytes are alphanumeric, valid chars in every alphabet here, so
// such a re-read would decode them instead of stopping. With dst ahead
// of src the stdlib corrupts its own input; the result must still match.
func TestDecodeInPlace(t *testing.T) {
	r := rand.New(rand.NewSource(12))
	raw := make([]byte, 200)
	for i := range raw {
		raw[i] = encodeStd[r.Intn(62)]
	}
	for _, p := range pairs() {
		for n := 0; n <= len(raw); n++ {
			enc := p.std.EncodeToString(raw[:n])
			for _, k := range []int{0, 1, 4, 13} {
				want := []byte(strings.Repeat("\x00", k) + enc)
				wn, werr := p.std.Decode(want, want[k:])
				got := []byte(strings.Repeat("\x00", k) + enc)
				gn, gerr := p.our.Decode(got, got[k:])
				// Bytes past n are unspecified: the stdlib's 8-byte stores
				// leave junk there.
				if gn != wn || gerr != werr || !bytes.Equal(got[:gn], want[:wn]) {
					t.Fatalf("%s n=%d k=%d: in-place Decode = (%d, %v), want (%d, %v)", p.name, n, k, gn, gerr, wn, werr)
				}
			}
			// dst starting inside src: the stdlib overwrites chars it has
			// yet to read, so the exact (corrupt) result depends on its
			// read/write order, which only the stdlib itself reproduces.
			for _, k := range []int{1, 2, 3, 13} {
				m := p.std.DecodedLen(len(enc))
				want := make([]byte, max(len(enc), k+m))
				copy(want, enc)
				got := bytes.Clone(want)
				wn, werr := p.std.Decode(want[k:k+m], want[:len(enc)])
				gn, gerr := p.our.Decode(got[k:k+m], got[:len(enc)])
				if gn != wn || gerr != werr || !bytes.Equal(got[k:k+gn], want[k:k+wn]) {
					t.Fatalf("%s n=%d k=-%d: overlapping Decode = (%d, %v), want (%d, %v)", p.name, n, k, gn, gerr, wn, werr)
				}
			}
			// equals63 panics in the stdlib's AppendDecode too; see
			// appendDecodeBoth.
			var wd, gd []byte
			var werr, gerr error
			want, got := []byte(enc), []byte(enc)
			wp := panics(func() { wd, werr = p.std.AppendDecode(want[:0], want) })
			gp := panics(func() { gd, gerr = p.our.AppendDecode(got[:0], got) })
			if gp != wp || gerr != werr || !bytes.Equal(gd, wd) {
				t.Fatalf("%s n=%d: in-place AppendDecode = (%q, %v, panic %v), want (%q, %v, panic %v)",
					p.name, n, gd, gerr, gp, wd, werr, wp)
			}
		}
	}
}

// The zero Encoding behaves like encoding/base64's: a NUL alphabet and
// NUL padding, with every byte decoding as 0.
func TestZeroEncoding(t *testing.T) {
	var ours Encoding
	var std stdb64.Encoding
	src := []byte("hello, world!")
	check := func(name string, got, want any) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	check("EncodeToString", ours.EncodeToString(src), std.EncodeToString(src))
	check("EncodedLen", ours.EncodedLen(13), std.EncodedLen(13))
	check("DecodedLen", ours.DecodedLen(13), std.DecodedLen(13))
	check("AppendEncode", ours.AppendEncode([]byte("x"), src), std.AppendEncode([]byte("x"), src))
	// Trailing NULs are padding to AppendDecode's sizing but decode as
	// data, so it panics like equals63 does; so must ours.
	try := func(f func() ([]byte, error)) string {
		var b []byte
		var err error
		v := recovered(func() { b, err = f() })
		return fmt.Sprint(b, err, " panic: ", v)
	}
	for _, in := range []string{"", "AAAA", "QUJD\n==\x00", strings.Repeat("QUJD", 40)} {
		check("DecodeString "+in, try(func() ([]byte, error) { return ours.DecodeString(in) }),
			try(func() ([]byte, error) { return std.DecodeString(in) }))
		check("AppendDecode "+in, try(func() ([]byte, error) { return ours.AppendDecode(nil, []byte(in)) }),
			try(func() ([]byte, error) { return std.AppendDecode(nil, []byte(in)) }))
	}
	check("WithPadding", ours.WithPadding(NoPadding).EncodeToString(src), std.WithPadding(stdb64.NoPadding).EncodeToString(src))
	// Every byte is in the zero alphabet, so any other padding panics.
	check("WithPadding panic", fmt.Sprint(panics(func() { ours.WithPadding('*') })), fmt.Sprint(panics(func() { std.WithPadding('*') })))
	gb, gerr := ours.Strict().DecodeString("QB==")
	wb, werr := std.Strict().DecodeString("QB==")
	check("Strict", fmt.Sprint(gb, gerr), fmt.Sprint(wb, werr))
	var gw, ww bytes.Buffer
	ge, we := NewEncoder(&ours, &gw), stdb64.NewEncoder(&std, &ww)
	ge.Write(src)
	we.Write(src)
	ge.Close()
	we.Close()
	check("NewEncoder", gw.String(), ww.String())
	gr, _ := io.ReadAll(NewDecoder(&ours, strings.NewReader("QUJD\nRA==")))
	wr, _ := io.ReadAll(stdb64.NewDecoder(&std, strings.NewReader("QUJD\nRA==")))
	check("NewDecoder", gr, wr)
}

// A too-short dst makes the stdlib's Encode panic with an index into the
// whole dst after writing what fits; the same panic value and partial
// output must come out here, whether or not SIMD would have run.
func TestEncodeShortDstPanicValue(t *testing.T) {
	r := rand.New(rand.NewSource(13))
	raw := make([]byte, 130)
	r.Read(raw)
	run := func(encode func(dst, src []byte), m int, src []byte) (dst []byte, v any) {
		dst = make([]byte, m)
		return dst, recovered(func() { encode(dst, src) })
	}
	for _, p := range pairs() {
		for _, n := range []int{11, 12, 13, 23, 24, 25, 47, 48, 49, 72, 100, 130} {
			for m := 0; m < p.std.EncodedLen(n); m++ {
				wd, wv := run(p.std.Encode, m, raw[:n])
				gd, gv := run(p.our.Encode, m, raw[:n])
				if fmt.Sprint(gv) != fmt.Sprint(wv) || !bytes.Equal(gd, wd) {
					t.Fatalf("%s n=%d dst=%d: panic %v, want %v", p.name, n, m, gv, wv)
				}
			}
		}
	}
}

// Encoding between overlapping buffers gives whatever the stdlib's write
// order makes of it; it must give exactly that here. With src at the tail
// of dst, output trails input and the result is the plain encoding.
func TestEncodeOverlap(t *testing.T) {
	r := rand.New(rand.NewSource(14))
	for _, p := range pairs()[:4] {
		for _, n := range []int{12, 24, 25, 48, 49, 100, 300} {
			el := p.std.EncodedLen(n)
			tail := n - el // dst-src offset that puts src at the tail of dst
			for _, off := range []int{-el, tail - 1, tail, tail + 1, -1, 0, 1, 4, n} {
				base := n + el
				buf := make([]byte, 2*base+el)
				r.Read(buf)
				want, got := bytes.Clone(buf), bytes.Clone(buf)
				so, do := base, base+off
				p.std.Encode(want[do:do+el], want[so:so+n])
				p.our.Encode(got[do:do+el], got[so:so+n])
				if !bytes.Equal(got, want) {
					t.Fatalf("%s n=%d dst-src=%d: overlapping Encode differs", p.name, n, off)
				}
			}
		}
	}
}

// Decoding into a dst sized exactly to the output (which is smaller than
// DecodedLen for padded input) must work like the stdlib.
func TestDecodeExactDst(t *testing.T) {
	r := rand.New(rand.NewSource(9))
	for _, p := range pairs() {
		for _, n := range []int{1, 46, 47, 48, 49, 95, 96, 97, 300} {
			src := make([]byte, n)
			r.Read(src)
			enc := p.std.EncodeToString(src)
			// For equals63 even the stdlib panics here: padding '='
			// decodes as data and overflows the exact-size dst.
			want, got := decodeResult(p.std.Decode, n, enc), decodeResult(p.our.Decode, n, enc)
			if got != want {
				t.Fatalf("%s n=%d: exact-dst decode: got %+v, want %+v", p.name, n, got, want)
			}
		}
	}
}

// When a kernel set is active, the predefined std/URL encodings must engage
// it: if NewEncoder or NewDecoder wrongly returned nil, the whole library
// would silently fall back to the stdlib, and the differential tests stay
// green because the fallback also matches the stdlib.
func TestSIMDEngaged(t *testing.T) {
	t.Logf("kernels: %q", simd.Active())
	if simd.Active() == "" {
		t.Skip("no SIMD kernels on this platform")
	}
	for _, p := range []struct {
		name string
		e    *Encoding
	}{
		{"std", StdEncoding}, {"url", URLEncoding},
		{"rawstd", RawStdEncoding}, {"rawurl", RawURLEncoding},
	} {
		if p.e.enc == nil {
			t.Errorf("%s: encoder fell back to stdlib (SIMD %q active)", p.name, simd.Active())
		}
		if p.e.dec == nil {
			t.Errorf("%s: decoder fell back to stdlib (SIMD %q active)", p.name, simd.Active())
		}
	}
}
