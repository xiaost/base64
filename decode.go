package base64

import (
	"slices"
	"unsafe"
)

// Decode decodes src using the encoding enc. It writes at most
// DecodedLen(len(src)) bytes to dst and returns the number of bytes
// written. The caller must ensure that dst is large enough to hold all
// the decoded data. If src contains invalid base64 data, it will return
// the number of bytes successfully written and CorruptInputError.
// Newline characters (\r and \n) are ignored.
func (e *Encoding) Decode(dst, src []byte) (n int, err error) {
	if len(src) == 0 {
		return 0, nil
	}
	if e.dec == nil || len(src) < e.dec.MinDecode() || startsInside(dst, src) {
		return e.std.Decode(dst, src)
	}
	// Keep a final padded quantum out of the kernel for decodeFinal.
	end := len(src)
	if rune(src[end-1]) == e.pad {
		end = (end - 1) &^ 3
	}
	nd, ns := e.dec.Decode(dst, src[:end])
	if len(src)-ns >= e.dec.MinDecode() {
		// Substantial remainder: maybe stopped by a newline.
		nd, ns = e.decodeSIMD(dst, src, nd, ns)
	}
	if ns == len(src) {
		return nd, nil
	}
	if len(src)-ns <= 4 {
		if d, ok := e.decodeFinal(dst[nd:], src[ns:]); ok {
			return nd + d, nil
		}
	}
	n, err = e.std.Decode(dst[nd:], src[ns:])
	n += nd
	if pos, ok := err.(CorruptInputError); ok {
		err = pos + CorruptInputError(ns)
	}
	return n, err
}

// startsInside reports whether dst starts within src past its first
// byte. Output then overtakes input and overwrites chars before they are
// read; only the stdlib's own read/write order gives its result.
func startsInside(dst, src []byte) bool {
	if len(dst) == 0 {
		return false
	}
	d, s := uintptr(unsafe.Pointer(&dst[0])), uintptr(unsafe.Pointer(&src[0]))
	return d > s && d < s+uintptr(len(src))
}

// decodeSIMD picks up after the caller's kernel call stopped with a
// substantial remainder. It decodes the plain quanta before the one that
// stopped the kernel and, if that one starts with newlines (line-wrapped
// base64: PEM, MIME), skips them and re-enters the kernel. It only ever
// consumes whole quanta of plain alphabet chars and the newlines between
// them, so the stdlib decodes the remainder src[ns:] exactly as it would
// have in place.
func (e *Encoding) decodeSIMD(dst, src []byte, nd, ns int) (int, int) {
	stalls := 0
	line := 0 // start of the current line
	s := ns   // progress of the last kernel call
	for len(src)-ns >= e.dec.MinDecode() {
		// Lines shorter than a kernel block make no SIMD progress;
		// after two stalled rounds hand the rest to the stdlib.
		if s > 0 {
			stalls = 0
		} else if stalls++; stalls == 2 {
			break
		}
		// Only plain quanta: a padded one decodes differently when
		// followed by more data ("trailing garbage"), so it must stay in
		// the stdlib tail with everything after it.
		for len(src)-ns >= 4 && !isNewline(src[ns]) {
			q := src[ns : ns+4]
			v0, v1, v2, v3 := e.dmap[q[0]], e.dmap[q[1]], e.dmap[q[2]], e.dmap[q[3]]
			if v0|v1|v2|v3 >= 0x40 {
				break
			}
			// Highest index first on the re-sliced dst: a too-short dst
			// panics before any partial write and with the same index
			// error as the stdlib's decodeQuantum(dst[n:], ...).
			d := dst[nd:]
			d[2] = v2<<6 | v3
			d[1] = v1<<4 | v2>>2
			d[0] = v0<<2 | v1>>4
			nd += 3
			ns += 4
		}
		end := ns // of the current line, if a newline follows
		for ns < len(src) && isNewline(src[ns]) {
			ns++
		}
		if ns == end {
			break
		}
		// Lines mostly share one width: end the kernel's input at the
		// newline expected there, so that it decodes the line's last
		// quanta instead of rejecting a block that crosses the newline.
		in := src[ns:]
		if w := end - line; w < len(in) && isNewline(in[w]) {
			in = in[:w]
		}
		line = ns
		var d int
		d, s = e.dec.Decode(dst[nd:], in)
		nd += d
		ns += s
	}
	return nd, ns
}

func isNewline(c byte) bool { return c == '\n' || c == '\r' }

// decodeFinal decodes src, the last at most 4 chars of the input, if
// the stdlib would decode it as a final quantum without error: 4
// alphabet chars, or 2-3 followed by padding (or by nothing, without
// padding). Otherwise it reports false and writes nothing, leaving src
// (and any panic for a short dst) to the stdlib.
func (e *Encoding) decodeFinal(dst, src []byte) (int, bool) {
	switch len(src) {
	case 2, 3:
		if e.pad != NoPadding {
			return 0, false
		}
	case 4:
		// A pad char that is also in the alphabet decodes as data.
		if rune(src[3]) == e.pad && e.dmap[src[3]] == 0xFF {
			src = src[:3]
			if rune(src[2]) == e.pad {
				src = src[:2]
			}
		}
	default:
		return 0, false
	}
	v0, v1 := e.dmap[src[0]], e.dmap[src[1]]
	switch len(src) {
	case 2:
		// Strict decoding rejects non-zero bits below the last byte.
		if v0|v1 >= 0x40 || len(dst) < 1 || e.strict && v1&0x0F != 0 {
			return 0, false
		}
		dst[0] = v0<<2 | v1>>4
		return 1, true
	case 3:
		v2 := e.dmap[src[2]]
		if v0|v1|v2 >= 0x40 || len(dst) < 2 || e.strict && v2&0x03 != 0 {
			return 0, false
		}
		dst[1], dst[0] = v1<<4|v2>>2, v0<<2|v1>>4
		return 2, true
	}
	v2, v3 := e.dmap[src[2]], e.dmap[src[3]]
	if v0|v1|v2|v3 >= 0x40 || len(dst) < 3 {
		return 0, false
	}
	dst[2], dst[1], dst[0] = v2<<6|v3, v1<<4|v2>>2, v0<<2|v1>>4
	return 3, true
}

// AppendDecode appends the base64 decoded src to dst and returns the
// extended buffer. If the input is malformed, it returns the partially
// decoded src and an error.
func (e *Encoding) AppendDecode(dst, src []byte) ([]byte, error) {
	// Compute the output size without padding to avoid over allocating.
	n := len(src)
	for n > 0 && rune(src[n-1]) == e.pad {
		n--
	}
	n = n/4*3 + n%4*6/8 // decoded length without padding, like the stdlib

	dst = slices.Grow(dst, n)
	n, err := e.Decode(dst[len(dst):][:n], src)
	return dst[:len(dst)+n], err
}

// DecodeString returns the bytes represented by the base64 string s.
func (e *Encoding) DecodeString(s string) ([]byte, error) {
	buf := make([]byte, e.DecodedLen(len(s)))
	src := unsafe.Slice(unsafe.StringData(s), len(s)) // read-only
	n, err := e.Decode(buf, src)
	return buf[:n], err
}
