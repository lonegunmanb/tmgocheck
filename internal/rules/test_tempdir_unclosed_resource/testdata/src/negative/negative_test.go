package negative

import (
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type Store struct{}

func (*Store) Close() error { return nil }

func OpenStore(p string) (*Store, error) { return &Store{}, nil }

func mustOpenStore(p string) *Store { return &Store{} }

type VoidCloser struct{}

func (*VoidCloser) Close() {}

func OpenVoidCloser(p string) *VoidCloser { return &VoidCloser{} }

type Repo struct {
	store *Store
}

func NewRepo(s *Store) *Repo { return &Repo{store: s} }

type Server struct {
	store *Store
	repo  *Repo
}

func NewServer(s *Store) *Server { return &Server{store: s} }

func NewServerFromRepo(r *Repo) *Server { return &Server{repo: r} }

func (s *Server) WithDir(dir string) *Server { return s }

func (*Server) Close() error { return nil }

type Config struct {
	Path string
}

func LoadConfig(p string) (*Config, error) { return &Config{Path: p}, nil }

type testEnv struct {
	Store *Store
}

func (e *testEnv) initStore(t *testing.T) {
	t.Helper()
	s, err := OpenStore(filepath.Join(t.TempDir(), "recv.db"))
	if err != nil {
		t.Fatal(err)
	}
	e.Store = s
}

func closeHelper(t *testing.T, c io.Closer) {
	t.Helper()
	_ = c.Close()
}

func newSelfCleaningStore(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := OpenStore(filepath.Join(dir, "clean.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestDeferClose(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
}

func TestDeferClosureClose(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = f.Close()
	}()
}

func TestCleanupClosureClose(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = s.Close()
	})
}

func TestCleanupMethodValue(t *testing.T) {
	vc := OpenVoidCloser(filepath.Join(t.TempDir(), "v.db"))
	t.Cleanup(vc.Close)
}

func TestDirectClose(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "direct.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDeferCloseHelper(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "helper.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeHelper(t, f)
}

func TestCleanupCloseHelper(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "helper2.txt"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		closeHelper(t, f)
	})
}

func helperReturningCloser(t *testing.T) *Store {
	t.Helper()
	s, err := OpenStore(filepath.Join(t.TempDir(), "ret.db"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func helperReturningNamedCloser(t *testing.T) (s *Store, err error) {
	t.Helper()
	s, err = OpenStore(filepath.Join(t.TempDir(), "named.db"))
	return
}

func helperReturningCleanupFunc(t *testing.T) func() {
	t.Helper()
	s, err := OpenStore(filepath.Join(t.TempDir(), "cleanup.db"))
	if err != nil {
		t.Fatal(err)
	}
	return func() {
		_ = s.Close()
	}
}

func helperReturningStructWithCloser(t *testing.T) *testEnv {
	t.Helper()
	s, err := OpenStore(filepath.Join(t.TempDir(), "env.db"))
	if err != nil {
		t.Fatal(err)
	}
	return &testEnv{Store: s}
}

func TestParentHandoffDeferClose(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(s)
	defer srv.Close()
}

func TestParentHandoffCleanupClose(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "srv2.db"))
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(s)
	t.Cleanup(func() {
		_ = srv.Close()
	})
}

func TestTransitiveParentHandoff(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "trans.db"))
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepo(s)
	srv := NewServerFromRepo(repo)
	defer srv.Close()
}

func TestInlineParentHandoffClosed(t *testing.T) {
	srv := NewServer(mustOpenStore(filepath.Join(t.TempDir(), "inline.db")))
	defer srv.Close()
}

func TestStructFieldClose(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "field.db"))
	if err != nil {
		t.Fatal(err)
	}
	env := &testEnv{Store: s}
	defer env.Store.Close()
}

func TestSelfCleaningHelper(t *testing.T) {
	s := newSelfCleaningStore(t, t.TempDir())
	_ = s
}

func TestNonCloserTypes(t *testing.T) {
	dir := t.TempDir()
	data, _ := os.ReadFile(filepath.Join(dir, "a.txt"))
	info, _ := os.Stat(filepath.Join(dir, "a.txt"))
	cfg, _ := LoadConfig(filepath.Join(dir, "cfg.json"))
	_, _, _ = data, info, cfg
}

func TestNonTempDirResource(t *testing.T) {
	f, err := os.Open("testdata/existing.txt")
	if err != nil {
		return
	}
	_ = f
}

func TestRangeSliceClose(t *testing.T) {
	dir := t.TempDir()
	var files []*os.File
	for i := range 2 {
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%d.txt", i)))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	t.Cleanup(func() {
		for _, f := range files {
			_ = f.Close()
		}
	})
}

func TestInlineDirectClose(t *testing.T) {
	defer mustOpenStore(filepath.Join(t.TempDir(), "direct.db")).Close()
}

func TestFluentBuilderMethod(t *testing.T) {
	srv := NewServer(nil)
	defer srv.Close()
	srv.WithDir(t.TempDir())
}

func BenchmarkTempDirCleaned(b *testing.B) {
	f, err := os.Create(filepath.Join(b.TempDir(), "bench.txt"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		_ = f.Close()
	})
}

// QC-001: recursive container type must terminate without panic or diagnostics.
type Tree map[string]Tree

func TestRecursiveContainer(t *testing.T) {
	tree := Tree{}
	_ = tree
}

// QC-002: inline opener passed to verified deferred close helper.
func closeStore(s *Store) { _ = s.Close() }

func TestInlineOpenerDeferredCloseHelper(t *testing.T) {
	defer closeStore(mustOpenStore(filepath.Join(t.TempDir(), "inline_ok.db")))
}

// QC-005: helper assigns new file to holder.f and returns holder.f.
func helperReturnsHolderField(t *testing.T) *os.File {
	t.Helper()
	var holder struct{ f *os.File }
	var err error
	holder.f, err = os.Create(filepath.Join(t.TempDir(), "holder.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return holder.f
}

// QC-010: assign to files[0] and defer files[0].Close.
func TestIndexedSlotClosed(t *testing.T) {
	files := make([]*os.File, 1)
	var err error
	files[0], err = os.Create(filepath.Join(t.TempDir(), "slot0.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer files[0].Close()
}

// QC-011: immediately invoked closure assigns outer file and parent defers closing it.
func TestIIFEAssignsOuterClosedByParent(t *testing.T) {
	var f *os.File
	func() {
		var err error
		f, err = os.Create(filepath.Join(t.TempDir(), "iife.txt"))
		if err != nil {
			t.Fatal(err)
		}
	}()
	defer f.Close()
}
