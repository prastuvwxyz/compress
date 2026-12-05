package usecase

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/prastuvwxyz/compress/internal/batch/domain"
	"github.com/prastuvwxyz/compress/internal/kernel"
)

const jpegHead = "\xff\xd8\xff\xe0 fake jpeg"

// memStore is an in-memory port.Store. Directories are implied by file paths.
type memStore struct {
	mu    sync.Mutex
	files map[string][]byte
	links map[string]bool // paths that are symlinks
}

func newMemStore(files map[string]string) *memStore {
	m := &memStore{files: map[string][]byte{}, links: map[string]bool{}}
	for p, c := range files {
		m.files[filepath.Clean(p)] = []byte(c)
	}
	return m
}

func (m *memStore) IsDir(p string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p = filepath.Clean(p)
	if _, ok := m.files[p]; ok {
		return false, nil
	}
	for f := range m.files {
		if strings.HasPrefix(f, p+string(filepath.Separator)) {
			return true, nil
		}
	}
	return false, errors.New("no such file: " + p)
}

func (m *memStore) List(dir string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for f := range m.files {
		if strings.HasPrefix(f, filepath.Clean(dir)+string(filepath.Separator)) {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (m *memStore) Head(p string, n int) ([]byte, error) {
	b, err := m.Read(p)
	return b[:min(n, len(b))], err
}

func (m *memStore) Read(p string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.files[filepath.Clean(p)]
	if !ok {
		return nil, errors.New("no such file: " + p)
	}
	return b, nil
}

func (m *memStore) CheckWritable(p string, overwrite bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.links[filepath.Clean(p)] {
		return domain.ErrUnsafeOutput
	}
	if _, ok := m.files[filepath.Clean(p)]; ok && !overwrite {
		return domain.ErrOutputExists
	}
	return nil
}

func (m *memStore) Write(p string, data []byte, overwrite bool) error {
	if err := m.CheckWritable(p, overwrite); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[filepath.Clean(p)] = data
	return nil
}

func (m *memStore) SameFile(a, b string) bool { return filepath.Clean(a) == filepath.Clean(b) }

// halfCompressor returns the first half of its input.
type halfCompressor struct{ ext string }

func (halfCompressor) Kind() kernel.Kind { return kernel.KindImage }
func (h halfCompressor) Ext() string     { return h.ext }
func (halfCompressor) Compress(_ context.Context, src []byte) (kernel.Result, error) {
	return kernel.Result{Data: src[:len(src)/2], InputBytes: len(src), Cap: kernel.CapFor(0, len(src)), TargetMet: true}, nil
}

func run(t *testing.T, st *memStore, req domain.Request) (domain.Report, error) {
	t.Helper()
	return NewBatch(st, halfCompressor{ext: ".jpg"}).Run(context.Background(), req)
}

func TestRunExpandsDirectoriesAndNamesOutputs(t *testing.T) {
	t.Parallel()
	st := newMemStore(map[string]string{
		"in/a.jpg":      jpegHead,
		"in/sub/b.JPEG": jpegHead,
		"in/notes.txt":  "text",
		"in/a.min.jpg":  jpegHead, // earlier output: skipped
	})
	rep, err := run(t, st, domain.Request{Inputs: []string{"in"}, OutDir: "out", Workers: 4})
	if err != nil {
		t.Fatal(err)
	}
	outs := make([]string, 0, len(rep.Items))
	for _, it := range rep.Items {
		if it.Err != nil {
			t.Fatalf("%s: %v", it.Input, it.Err)
		}
		outs = append(outs, it.Output)
	}
	want := []string{filepath.Join("out", "a.jpg"), filepath.Join("out", "sub", "b.jpg")}
	if !slices.Equal(outs, want) {
		t.Fatalf("outputs %v, want %v", outs, want)
	}
	if rep.Succeeded() != 2 || rep.Failed() != 0 || rep.OutputBytes()*2 != rep.InputBytes() {
		t.Fatalf("report totals wrong: ok=%d failed=%d in=%d out=%d", rep.Succeeded(), rep.Failed(), rep.InputBytes(), rep.OutputBytes())
	}
}

func TestRunPlanningErrors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		files map[string]string
		req   domain.Request
		want  error
	}{
		{"nothing supported", map[string]string{"d/x.txt": "t"}, domain.Request{Inputs: []string{"d"}}, domain.ErrNoInputs},
		{"explicit file of unknown content", map[string]string{"x.jpg": "%PDF-1.7"}, domain.Request{Inputs: []string{"x.jpg"}}, domain.ErrUnsupportedKind},
		{"output is input", map[string]string{"d/a.jpg": jpegHead}, domain.Request{Inputs: []string{"d/a.jpg"}, OutDir: "d"}, domain.ErrOutputIsInput},
		{"two inputs one output", map[string]string{"d/a.jpg": jpegHead, "d/a.png": jpegHead}, domain.Request{Inputs: []string{"d"}}, domain.ErrDuplicateOutput},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if _, err := run(t, newMemStore(c.files), c.req); !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}
}

func TestRunOverwritePolicy(t *testing.T) {
	t.Parallel()
	st := newMemStore(map[string]string{"a.jpg": jpegHead, "a.min.jpg": "old"})
	rep, err := run(t, st, domain.Request{Inputs: []string{"a.jpg"}})
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(rep.Items[0].Err, domain.ErrOutputExists) {
		t.Fatalf("existing output without overwrite: %v", rep.Items[0].Err)
	}
	if rep, _ = run(t, st, domain.Request{Inputs: []string{"a.jpg"}, Overwrite: true}); rep.Items[0].Err != nil {
		t.Fatalf("overwrite: %v", rep.Items[0].Err)
	}
	st.links["b.min.jpg"] = true
	st.files["b.jpg"] = []byte(jpegHead)
	if rep, _ = run(t, st, domain.Request{Inputs: []string{"b.jpg"}, Overwrite: true}); !errors.Is(rep.Items[0].Err, domain.ErrUnsafeOutput) {
		t.Fatalf("symlink output must be refused even with overwrite: %v", rep.Items[0].Err)
	}
}

func TestRunOneFailureDoesNotStopOthers(t *testing.T) {
	t.Parallel()
	st := newMemStore(map[string]string{"d/a.jpg": jpegHead, "d/b.jpg": jpegHead, "d/b.min.jpg": "old"})
	rep, err := run(t, st, domain.Request{Inputs: []string{"d/a.jpg", "d/b.jpg"}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Succeeded() != 1 || rep.Failed() != 1 {
		t.Fatalf("ok=%d failed=%d, want 1/1", rep.Succeeded(), rep.Failed())
	}
}

// panicCompressor panics on files whose content contains "boom".
type panicCompressor struct{ halfCompressor }

func (p panicCompressor) Compress(ctx context.Context, src []byte) (kernel.Result, error) {
	if strings.Contains(string(src), "boom") {
		panic("decoder bug")
	}
	return p.halfCompressor.Compress(ctx, src)
}

func TestRunPanicFailsOnlyThatFile(t *testing.T) {
	t.Parallel()
	st := newMemStore(map[string]string{"d/bad.jpg": jpegHead + "boom", "d/good.jpg": jpegHead})
	rep, err := NewBatch(st, panicCompressor{halfCompressor{ext: ".jpg"}}).Run(context.Background(),
		domain.Request{Inputs: []string{"d"}, Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Succeeded() != 1 || !errors.Is(rep.Items[0].Err, domain.ErrCompressorPanic) {
		t.Fatalf("want bad.jpg failed with ErrCompressorPanic and good.jpg written: %+v", rep.Items)
	}
	if _, err := st.Read("d/bad.min.jpg"); err == nil {
		t.Fatal("nothing may be written for the file that panicked")
	}
}
