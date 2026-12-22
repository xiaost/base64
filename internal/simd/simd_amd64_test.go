//go:build amd64 && !purego

package simd

import (
	"bytes"
	stdb64 "encoding/base64"
	"math/rand"
	"testing"
)

// Encode must consume every whole 12-byte block, up to the end of src, and
// not write past the bytes it reports.
func TestEncodeBlocks(t *testing.T) {
	a := [64]byte([]byte(StdAlphabet))
	e := NewEncoder(&a)
	if e == nil {
		t.Skip("no amd64 SIMD support")
	}
	src := make([]byte, 100)
	rand.New(rand.NewSource(1)).Read(src)
	for n := 0; n <= len(src); n++ {
		want := stdb64.StdEncoding.EncodeToString(src[:n/12*12])
		dst := bytes.Repeat([]byte{0xAA}, len(want)+16)
		nd, ns := e.Encode(dst[:len(want)], src[:n])
		if nd != len(want) || ns != n/12*12 {
			t.Fatalf("n=%d: Encode = (%d, %d), want (%d, %d)", n, nd, ns, len(want), n/12*12)
		}
		if string(dst[:nd]) != want {
			t.Fatalf("n=%d: got %q, want %q", n, dst[:nd], want)
		}
		if !bytes.Equal(dst[nd:], bytes.Repeat([]byte{0xAA}, 16)) {
			t.Fatalf("n=%d: wrote past %d bytes", n, nd)
		}
	}
}
