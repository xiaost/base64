// The stream encoder and decoder are ports of encoding/base64's, kept
// line for line (but for marked fast paths) so that they behave
// identically: Copyright 2009 The Go Authors, under the BSD-style license
// in LICENSE-Go.

package base64

import (
	"bytes"
	"io"
)

// NewEncoder returns a new base64 stream encoder. Data written to the
// returned writer will be encoded using enc and then written to w.
// Base64 encodings operate in 4-byte blocks; when finished writing, the
// caller must Close the returned encoder to flush any partially written
// blocks. Output bytes are identical to encoding/base64's encoder.
func NewEncoder(enc *Encoding, w io.Writer) io.WriteCloser {
	return &encoder{enc: enc, w: w}
}

type encoder struct {
	err  error
	enc  *Encoding
	w    io.Writer
	buf  [3]byte    // buffered data waiting to be encoded
	nbuf int        // number of bytes in buf
	out  [1024]byte // match stdlib chunks for Write's error return count
}

func (e *encoder) Write(p []byte) (n int, err error) {
	if e.err != nil {
		return 0, e.err
	}

	// Leading fringe.
	if e.nbuf > 0 {
		var i int
		for i = 0; i < len(p) && e.nbuf < 3; i++ {
			e.buf[e.nbuf] = p[i]
			e.nbuf++
		}
		n += i
		p = p[i:]
		if e.nbuf < 3 {
			return
		}
		e.enc.Encode(e.out[:4], e.buf[:])
		if _, e.err = e.w.Write(e.out[:4]); e.err != nil {
			return n, e.err
		}
		e.nbuf = 0
	}

	// Large interior chunks.
	for len(p) >= 3 {
		nn := len(e.out) / 4 * 3
		if nn > len(p) {
			nn = len(p) - len(p)%3
		}
		no := nn / 3 * 4 // encoded length of this chunk
		e.enc.Encode(e.out[:no], p[:nn])
		if _, e.err = e.w.Write(e.out[:no]); e.err != nil {
			return n, e.err
		}
		n += nn
		p = p[nn:]
	}

	// Trailing fringe.
	copy(e.buf[:], p)
	e.nbuf = len(p)
	n += len(p)
	return
}

// Close flushes any pending output from the encoder. It is an error to
// call Write after calling Close.
func (e *encoder) Close() error {
	if e.err == nil && e.nbuf > 0 {
		size := e.enc.EncodedLen(e.nbuf)
		e.enc.Encode(e.out[:size], e.buf[:e.nbuf])
		_, e.err = e.w.Write(e.out[:size])
		e.nbuf = 0 // after Write, like the stdlib
	}
	return e.err
}

// NewDecoder constructs a new base64 stream decoder. Like the stdlib's,
// it uses *enc whenever a Read decodes, so assigning to *enc later takes
// effect exactly where it would there.
func NewDecoder(enc *Encoding, r io.Reader) io.Reader {
	return &decoder{enc: enc, r: &newlineFilteringReader{r}}
}

type decoder struct {
	err     error
	readErr error // error from r.Read
	enc     *Encoding
	r       io.Reader
	buf     [1024]byte // leftover input
	nbuf    int
	out     []byte // leftover decoded output
	outbuf  [1024 / 4 * 3]byte
}

func (d *decoder) Read(p []byte) (n int, err error) {
	// Use leftover decoded output from last read.
	if len(d.out) > 0 {
		n = copy(p, d.out)
		d.out = d.out[n:]
		return n, nil
	}

	if d.err != nil {
		return 0, d.err
	}

	// This code assumes that d.r strips supported whitespace ('\r' and '\n').

	// Refill buffer.
	for d.nbuf < 4 && d.readErr == nil {
		nn := len(p) / 3 * 4
		if nn < 4 {
			nn = 4
		}
		if nn > len(d.buf) {
			nn = len(d.buf)
		}
		nn, d.readErr = d.r.Read(d.buf[d.nbuf:nn])
		d.nbuf += nn
	}

	if d.nbuf < 4 {
		if d.enc.pad == NoPadding && d.nbuf > 0 {
			// Decode final fragment, without padding.
			var nw int
			nw, d.err = d.enc.Decode(d.outbuf[:], d.buf[:d.nbuf])
			d.nbuf = 0
			d.out = d.outbuf[:nw]
			n = copy(p, d.out)
			d.out = d.out[n:]
			if n > 0 || len(p) == 0 && len(d.out) > 0 {
				return n, nil
			}
			if d.err != nil {
				return 0, d.err
			}
		}
		d.err = d.readErr
		if d.err == io.EOF && d.nbuf > 0 {
			d.err = io.ErrUnexpectedEOF
		}
		return 0, d.err
	}

	// Decode chunk into p, or d.out and then p if p is too small.
	nr := d.nbuf / 4 * 4
	nw := d.nbuf / 4 * 3
	if nw > len(p) {
		nw, d.err = d.enc.Decode(d.outbuf[:], d.buf[:nr])
		d.out = d.outbuf[:nw]
		n = copy(p, d.out)
		d.out = d.out[n:]
	} else {
		n, d.err = d.enc.Decode(p, d.buf[:nr])
	}
	d.nbuf -= nr
	copy(d.buf[:d.nbuf], d.buf[nr:])
	return n, d.err
}

type newlineFilteringReader struct {
	wrapped io.Reader
}

func (r *newlineFilteringReader) Read(p []byte) (int, error) {
	n, err := r.wrapped.Read(p)
	for n > 0 {
		if offset := dropNewlines(p[:n]); offset > 0 {
			return offset, err
		}
		// Previous buffer entirely whitespace, read again
		n, err = r.wrapped.Read(p)
	}
	return n, err
}

// dropNewlines removes '\r' and '\n' from b in place and returns the
// length left, like the stdlib's byte loop but moving the runs between
// newlines with copy (a fast path, not in the stdlib). Dense newlines
// make the per-newline searches cost more than the loop, so it finishes
// with the loop once runs average under 16 bytes.
func dropNewlines(b []byte) int {
	next := func(i int, c byte) int {
		if k := bytes.IndexByte(b[i:], c); k >= 0 {
			return i + k
		}
		return len(b)
	}
	lf, cr := next(0, '\n'), next(0, '\r')
	n, i := 0, 0
	for k := 1; ; k++ {
		j := min(lf, cr)
		if n != i {
			copy(b[n:], b[i:j])
		}
		n += j - i
		if j == len(b) {
			return n
		}
		i = j + 1
		if k >= 8 && i < 16*k {
			for _, c := range b[i:] {
				if c != '\r' && c != '\n' {
					b[n] = c
					n++
				}
			}
			return n
		}
		if lf < i {
			lf = next(i, '\n')
		}
		if cr < i {
			cr = next(i, '\r')
		}
	}
}
