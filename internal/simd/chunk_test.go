//go:build (amd64 || arm64) && !purego

package simd

import (
	stdb64 "encoding/base64"
	"testing"
)

// Chunks must end on block edges: otherwise the kernels stop short of the
// first one and silently leave the rest of a large input to the stdlib.
func TestChunksConsumeAll(t *testing.T) {
	raw := make([]byte, 5*encodeChunk)
	enc := make([]byte, 5*decodeChunk)
	for _, alpha := range []string{
		StdAlphabet,
		StdAlphabet[:62] + "\x80\xff", // arm64: 64-char blocks
	} {
		a := [64]byte([]byte(alpha))
		if e := NewEncoder(&a); e != nil {
			if nd, ns := e.Encode(enc, raw); nd != len(enc) || ns != len(raw) {
				t.Errorf("%q: Encode = (%d, %d), want (%d, %d)", alpha[62:], nd, ns, len(enc), len(raw))
			}
		}
		stdb64.NewEncoding(alpha).Encode(enc, raw)
		if d := NewDecoder(&a); d != nil {
			if nd, ns := d.Decode(raw, enc); nd != len(raw) || ns != len(enc) {
				t.Errorf("%q: Decode = (%d, %d), want (%d, %d)", alpha[62:], nd, ns, len(raw), len(enc))
			}
		}
	}
}
