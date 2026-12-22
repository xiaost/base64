//go:build (amd64 || arm64) && !purego

package simd

import (
	"bytes"
	stdb64 "encoding/base64"
	"math/rand"
	"testing"
)

// Decode must consume every whole quantum of valid input of at least one
// block, through the overlapping final block, and on invalid input stop
// before the bad char without writing past the bytes it reports.
func TestDecodeQuanta(t *testing.T) {
	const cryptAlpha = "./0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	r := rand.New(rand.NewSource(1))
	raw := make([]byte, 300)
	r.Read(raw)
	for _, alpha := range []string{
		StdAlphabet, URLAlphabet, cryptAlpha,
		StdAlphabet[:62] + "~!",       // arm64: highest char for 16-char blocks
		StdAlphabet[:62] + "!\x7f",    // arm64: first char that needs 64-char blocks
		StdAlphabet[:62] + "\x80\xff", // arm64: high bytes, 64-char blocks
	} {
		a := [64]byte([]byte(alpha))
		d := NewDecoder(&a)
		if d == nil {
			continue
		}
		enc := stdb64.NewEncoding(alpha).WithPadding(stdb64.NoPadding)
		for n := 4; n <= 400; n += 4 {
			src := []byte(enc.EncodeToString(raw[:n/4*3]))
			want := 0
			if n >= d.MinDecode() {
				want = n
			}
			check := func(src []byte, dstLen, minNS, maxNS int) {
				t.Helper()
				dst := bytes.Repeat([]byte{0xAA}, dstLen+16)
				nd, ns := d.Decode(dst[:dstLen], src)
				if ns < minNS || ns > maxNS || ns%4 != 0 || nd != ns/4*3 {
					t.Fatalf("%q n=%d dst=%d: Decode = (%d, %d), want ns in [%d, %d]",
						alpha[62:], n, dstLen, nd, ns, minNS, maxNS)
				}
				if !bytes.Equal(dst[:nd], raw[:nd]) {
					t.Fatalf("%q n=%d dst=%d: wrong output", alpha[62:], n, dstLen)
				}
				if !bytes.Equal(dst[nd:], bytes.Repeat([]byte{0xAA}, len(dst)-nd)) {
					t.Fatalf("%q n=%d dst=%d: wrote past %d bytes", alpha[62:], n, dstLen, nd)
				}
			}
			check(src, n/4*3, want, want)
			check(append(src, "A="...), n/4*3+3, want, want)
			check(src, n/4*3-1, 0, max(0, n-4))
			for i := range src {
				bad := bytes.Clone(src)
				bad[i] = '='
				check(bad, n/4*3, 0, i&^3)
			}
		}
	}
}
