//go:build (amd64 || arm64) && !purego

package simd

// Assembly is not preemptible: one kernel call for a whole large input would
// hold up everything that stops the world, such as the garbage collector.
// Encode and Decode therefore split inputs of two chunks or more, like
// crypto/md5 does (only on amd64 so far). A chunk is a multiple of every
// kernel's block, and the last call gets one to two chunks, so that Decode's
// overlapping final block still covers the tail.
const (
	encodeChunk = 48 << 10
	decodeChunk = 64 << 10
)

func (e *Encoder) encodeChunks(dst, src []byte) (nd, ns int) {
	for len(src)-ns >= 2*encodeChunk {
		d, s := e.Encode(dst[nd:], src[ns:ns+encodeChunk])
		nd += d
		ns += s
		if s < encodeChunk {
			return nd, ns // dst is full
		}
	}
	d, s := e.Encode(dst[nd:], src[ns:])
	return nd + d, ns + s
}

func (d *Decoder) decodeChunks(dst, src []byte) (nd, ns int) {
	for len(src)-ns >= 2*decodeChunk {
		n, s := d.Decode(dst[nd:], src[ns:ns+decodeChunk])
		nd += n
		ns += s
		if s < decodeChunk {
			return nd, ns // dst is full or a block is invalid
		}
	}
	n, s := d.Decode(dst[nd:], src[ns:])
	return nd + n, ns + s
}
