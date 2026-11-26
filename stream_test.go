package base64

import (
	"bytes"
	stdb64 "encoding/base64"
	"fmt"
	"io"
	"math/rand"
	"testing"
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
