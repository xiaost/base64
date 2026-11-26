package base64

import (
	"bytes"
	stdb64 "encoding/base64"
	"fmt"
	"io"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

func TestStreamEncoder(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	for _, p := range pairs() {
		for _, n := range []int{0, 1, 2, 3, 4, 100, 767, 768, 769, 1535, 1536, 1537, 5000} {
			src := make([]byte, n)
			r.Read(src)
			for _, chunk := range []int{1, 2, 3, 7, 64, 1000, n + 1} {
				var got, want bytes.Buffer

				w := NewEncoder(p.our, &got)
				sw := stdb64.NewEncoder(p.std, &want)
				for i := 0; i < n; i += chunk {
					end := min(i+chunk, n)
					if _, err := w.Write(src[i:end]); err != nil {
						t.Fatal(err)
					}
					if _, err := sw.Write(src[i:end]); err != nil {
						t.Fatal(err)
					}
				}
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
				if err := sw.Close(); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got.Bytes(), want.Bytes()) {
					t.Fatalf("%s n=%d chunk=%d: encoder output mismatch", p.name, n, chunk)
				}
			}
		}
	}
}

type errWriter struct {
	remaining int
	out       bytes.Buffer
}

func (w *errWriter) Write(p []byte) (int, error) {
	n := min(w.remaining, len(p))
	w.out.Write(p[:n])
	w.remaining -= n
	if n < len(p) {
		return n, io.ErrShortWrite
	}
	return n, nil
}

func TestStreamEncoderError(t *testing.T) {
	for _, p := range pairs() {
		for _, tc := range []struct{ lead, n, limit int }{
			{0, 2000, 1500}, {1, 2000, 1500}, {2, 2000, 1500},
			{0, 767, 1022}, {0, 768, 1023}, {0, 769, 1024},
			{1, 3, 1}, {2, 3, 1}, {0, 1, 1}, {0, 2, 2},
		} {
			t.Run(fmt.Sprintf("%s/lead%d/n%d/limit%d", p.name, tc.lead, tc.n, tc.limit), func(t *testing.T) {
				got := &errWriter{remaining: tc.limit}
				want := &errWriter{remaining: tc.limit}
				w := NewEncoder(p.our, got)
				sw := stdb64.NewEncoder(p.std, want)
				write := func(src []byte) error {
					t.Helper()
					gn, gerr := w.Write(src)
					wn, werr := sw.Write(src)
					if gn != wn || gerr != werr || !bytes.Equal(got.out.Bytes(), want.out.Bytes()) {
						t.Fatalf("Write(%d bytes): got (%d, %v), want (%d, %v)", len(src), gn, gerr, wn, werr)
					}
					return gerr
				}
				write(bytes.Repeat([]byte{0xa5}, tc.lead))
				if err := write(bytes.Repeat([]byte{0x5a}, tc.n)); err != nil {
					if next := write([]byte("x")); next != err {
						t.Fatalf("Write lost sticky error: got %v, want %v", next, err)
					}
				}
				for i := 0; i < 2; i++ {
					gerr, werr := w.Close(), sw.Close()
					if gerr != io.ErrShortWrite || gerr != werr || !bytes.Equal(got.out.Bytes(), want.out.Bytes()) {
						t.Fatalf("Close: got %v, want %v", gerr, werr)
					}
				}
			})
		}
	}
}

func TestStreamDecoder(t *testing.T) {
	r := rand.New(rand.NewSource(8))
	src := make([]byte, 4000)
	r.Read(src)
	for _, p := range pairs() {
		enc := p.our.EncodeToString(src)
		got, gerr := io.ReadAll(NewDecoder(p.our, bytes.NewReader([]byte(enc))))
		want, werr := io.ReadAll(stdb64.NewDecoder(p.std, bytes.NewReader([]byte(enc))))
		if gerr != werr || !bytes.Equal(got, want) {
			t.Fatalf("%s: stream decode parity mismatch: %v vs %v", p.name, gerr, werr)
		}
		// Sane alphabets must round-trip ('=' in the alphabet does not,
		// even in the stdlib).
		if p.name != "equals63" && (gerr != nil || !bytes.Equal(got, src)) {
			t.Fatalf("%s: stream decode mismatch: %v", p.name, gerr)
		}
	}
}

type panicOnceWriter struct {
	panicked bool
	bytes.Buffer
}

func (w *panicOnceWriter) Write(p []byte) (int, error) {
	if !w.panicked {
		w.panicked = true
		panic("boom")
	}
	return w.Buffer.Write(p)
}

// Close keeps its pending bytes until the write returns, like the stdlib,
// so a Close retried after a panicking writer flushes them.
func TestStreamEncoderCloseAfterPanic(t *testing.T) {
	var got, want panicOnceWriter
	ge, we := NewEncoder(StdEncoding, &got), stdb64.NewEncoder(stdb64.StdEncoding, &want)
	ge.Write([]byte("ab"))
	we.Write([]byte("ab"))
	for _, c := range []io.WriteCloser{ge, we} {
		func() {
			defer func() { recover() }()
			c.Close()
		}()
	}
	gerr, werr := ge.Close(), we.Close()
	if gerr != werr || got.String() != want.String() {
		t.Fatalf("Close after panic: (%q, %v), want (%q, %v)", got.String(), gerr, want.String(), werr)
	}
}

// Each Read of the stream decoder, a port of the stdlib's, must return
// exactly what the stdlib's returns, over corrupt input, readers that
// return little data or data with errors, and varying buffer sizes.
func TestStreamDecoderReads(t *testing.T) {
	r := rand.New(rand.NewSource(15))
	readers := []func(io.Reader) io.Reader{
		func(r io.Reader) io.Reader { return r },
		iotest.OneByteReader, iotest.HalfReader, iotest.DataErrReader, iotest.TimeoutReader,
	}
	for _, p := range pairs() {
		for it := 0; it < 60; it++ {
			raw := make([]byte, r.Intn(2000))
			r.Read(raw)
			in := []byte(p.std.EncodeToString(raw))
			if width := []int{0, 64, 76, 77}[r.Intn(4)]; width > 0 {
				nl := []string{"\n", "\r\n"}[r.Intn(2)]
				var w []byte
				for i := 0; i < len(in); i += width {
					w = append(append(w, in[i:min(i+width, len(in))]...), nl...)
				}
				in = w
			}
			for k := r.Intn(4); k > 0; k-- {
				i := r.Intn(len(in) + 1)
				junk := []byte{'\n', '\r', '=', '!', byte(r.Intn(256))}[r.Intn(5)]
				in = append(in[:i], append([]byte{junk}, in[i:]...)...)
			}
			if r.Intn(4) == 0 {
				in = in[:r.Intn(len(in)+1)]
			}
			wrap := readers[r.Intn(len(readers))]
			gd := NewDecoder(p.our, wrap(bytes.NewReader(in)))
			wd := stdb64.NewDecoder(p.std, wrap(bytes.NewReader(in)))
			for call := 0; call < 200; call++ {
				size := []int{0, 1, 2, 3, 5, 64, 700, 4000}[r.Intn(8)]
				gb, wb := make([]byte, size), make([]byte, size)
				gn, gerr := gd.Read(gb)
				wn, werr := wd.Read(wb)
				if gn != wn || gerr != werr || !bytes.Equal(gb[:gn], wb[:wn]) {
					t.Fatalf("%s %q call %d size %d: (%d, %v), want (%d, %v)", p.name, in, call, size, gn, gerr, wn, werr)
				}
				if werr != nil && werr != iotest.ErrTimeout {
					break
				}
			}
		}
	}
}

// The stdlib's stream decoder reads its *Encoding during each Read, so
// assigning to *enc after NewDecoder, even from the source mid-Read,
// changes the alphabet; so must ours.
func TestStreamDecoderEncodingChange(t *testing.T) {
	ours, std := *StdEncoding, *stdb64.StdEncoding
	gd := NewDecoder(&ours, strings.NewReader("-w=="))
	wd := stdb64.NewDecoder(&std, strings.NewReader("-w=="))
	ours, std = *URLEncoding, *stdb64.URLEncoding
	gb, gerr := io.ReadAll(gd)
	wb, werr := io.ReadAll(wd)
	if !bytes.Equal(gb, wb) || gerr != werr {
		t.Fatalf("after NewDecoder: (%x, %v), want (%x, %v)", gb, gerr, wb, werr)
	}
	ours, std = *StdEncoding, *stdb64.StdEncoding
	gd = NewDecoder(&ours, readerFunc(func(p []byte) (int, error) {
		ours = *URLEncoding
		return copy(p, "-w=="), io.EOF
	}))
	wd = stdb64.NewDecoder(&std, readerFunc(func(p []byte) (int, error) {
		std = *stdb64.URLEncoding
		return copy(p, "-w=="), io.EOF
	}))
	gb, gerr = io.ReadAll(gd)
	wb, werr = io.ReadAll(wd)
	if !bytes.Equal(gb, wb) || gerr != werr {
		t.Fatalf("from the source: (%x, %v), want (%x, %v)", gb, gerr, wb, werr)
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// NewDecoder(nil, r) works until Read needs the encoding: like the
// stdlib's, Read consumes input and then panics.
func TestStreamDecoderNilEncoding(t *testing.T) {
	r := strings.NewReader("QUJD")
	d := NewDecoder(nil, r)
	if !panics(func() { d.Read(make([]byte, 8)) }) || r.Len() != 0 {
		t.Fatal("nil enc: Read did not consume input and then panic like the stdlib")
	}
}

// dropNewlines must match the stdlib's byte loop exactly.
func TestDropNewlines(t *testing.T) {
	r := rand.New(rand.NewSource(16))
	for it := 0; it < 3000; it++ {
		// From sparse newlines (segment copies) to dense (byte loop).
		b := make([]byte, r.Intn(1100))
		density := []int{2, 20, 100, 1000}[r.Intn(4)]
		for i := range b {
			b[i] = byte('A' + r.Intn(26))
			if r.Intn(density) == 0 {
				b[i] = []byte{'\n', '\r'}[r.Intn(2)]
			}
		}
		want := slices.DeleteFunc(bytes.Clone(b), func(c byte) bool { return c == '\n' || c == '\r' })
		got := bytes.Clone(b)
		if n := dropNewlines(got); !bytes.Equal(got[:n], want) {
			t.Fatalf("dropNewlines(%q) = %q, want %q", b, got[:n], want)
		}
	}
}
