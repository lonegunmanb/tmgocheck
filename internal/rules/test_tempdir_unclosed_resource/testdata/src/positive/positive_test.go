package positive

import (
	"database/sql"
	"exthelper"
	"fmt"
	"io"
	"log"
	"os"
	"path"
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

func OpenCloser(p string) (io.Closer, error) { return &Store{}, nil }

type Server struct {
	store *Store
}

func NewServer(s *Store) *Server { return &Server{store: s} }

func (*Server) Close() error { return nil }

func mustOpenWithT(t *testing.T, p string) *Store {
	t.Helper()
	s, err := OpenStore(p)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSQLOpenUnclosed(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db")) // want "resource of type \\*database/sql\\.DB opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	_ = db
}

func TestOSCreateUnclosed(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "a.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	_ = f
}

func TestOSOpenFileViaPathJoinVarUnclosed(t *testing.T) {
	dir := t.TempDir()
	p := path.Join(dir, "b.txt")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o600) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	_ = f
}

func TestCustomStoreUnclosed(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "x.db")) // want "resource of type \\*Store opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	_ = s
}

func TestIOCloserViaSprintfUnclosed(t *testing.T) {
	dir := t.TempDir()
	c, err := OpenCloser(fmt.Sprintf("%s/c.db", dir)) // want "resource of type io\\.Closer opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	_ = c
}

func TestVoidCloserViaConcatUnclosed(t *testing.T) {
	dir := t.TempDir()
	vc := OpenVoidCloser(dir + "/d.db") // want "resource of type \\*VoidCloser opened under t\\.TempDir\\(\\) is not closed"
	_ = vc
}

func TestSubtestUnclosedOuterAndInnerTempDir(t *testing.T) {
	outerDir := t.TempDir()
	t.Run("outer", func(t *testing.T) {
		f, err := os.Create(filepath.Join(outerDir, "outer.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
		if err != nil {
			t.Fatal(err)
		}
		_ = f
	})
	t.Run("inner", func(t *testing.T) {
		s, err := OpenStore(filepath.Join(t.TempDir(), "inner.db")) // want "resource of type \\*Store opened under t\\.TempDir\\(\\) is not closed"
		if err != nil {
			t.Fatal(err)
		}
		_ = s
	})
}

func TestDiscardedReturnValue(t *testing.T) {
	if _, err := os.Create(filepath.Join(t.TempDir(), "discard.txt")); err != nil { // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
		t.Fatal(err)
	}
}

func TestStandaloneExprStmtOpener(t *testing.T) {
	mustOpenStore(filepath.Join(t.TempDir(), "standalone.db")) // want "resource of type \\*Store opened under t\\.TempDir\\(\\) is not closed"
}

func TestParentHandoffNotClosed(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "parent.db")) // want "resource of type \\*Store opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(s)
	_ = srv
}

func TestInlineParentHandoffNotClosed(t *testing.T) {
	srv := NewServer(mustOpenStore(filepath.Join(t.TempDir(), "inline.db"))) // want "resource of type \\*Store opened under t\\.TempDir\\(\\) is not closed"
	_ = srv
}

func TestHelperWithoutCleanupUnclosedAtCaller(t *testing.T) {
	s := mustOpenWithT(t, filepath.Join(t.TempDir(), "helper.db")) // want "resource of type \\*Store opened under t\\.TempDir\\(\\) is not closed"
	_ = s
}

func TestCleanupLogsWithoutClosing(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "log.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		t.Log(f.Name())
	})
}

func helperReadsAndReturnsBytesWithoutClosing(t *testing.T) []byte {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "read.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(f)
	return data
}

type StoreConfig struct {
	Path string
}

func OpenStoreWithConfig(cfg StoreConfig) (*Store, error) { return &Store{}, nil }

func TestVarDeclAndConfigStructUnclosed(t *testing.T) {
	var f, err = os.Create(filepath.Join(t.TempDir(), "vardecl.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	_ = f

	cfg := StoreConfig{Path: filepath.Join(t.TempDir(), "cfg.db")}
	s, err := OpenStoreWithConfig(cfg) // want "resource of type \\*Store opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	_ = s
}

func BenchmarkTempDirUnclosed(b *testing.B) {
	f, err := os.Create(filepath.Join(b.TempDir(), "bench.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		b.Fatal(err)
	}
	_ = f
}

// QC-002: unused Close method value, defer log.Print(f), t.Cleanup logging f, inline opener in defer log.Print.
func TestCleanupEvidenceInsufficient(t *testing.T) {
	f1, err := os.Create(filepath.Join(t.TempDir(), "unused_mv.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	_ = f1.Close

	f2, err := os.Create(filepath.Join(t.TempDir(), "log_defer.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	defer log.Print(f2)
	t.Cleanup(func() { log.Print(f2) })

	defer log.Print(mustOpenStore(filepath.Join(t.TempDir(), "inline_log.db"))) // want "resource of type \\*Store opened under t\\.TempDir\\(\\) is not closed"
}

// QC-003: helper registering only log cleanup, and imported helper that only checks open errors.
func helperWithUnrelatedCleanup(t *testing.T, p string) *Store {
	t.Helper()
	t.Cleanup(func() { t.Log("done") })
	return mustOpenStore(p)
}

func TestHelperCleanupTargetRequired(t *testing.T) {
	_ = helperWithUnrelatedCleanup(t, filepath.Join(t.TempDir(), "unrelated.db")) // want "resource of type \\*Store opened under t\\.TempDir\\(\\) is not closed"
	_ = exthelper.Open(t, filepath.Join(t.TempDir(), "external.txt"))             // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
}

// QC-004: second acquisition after defer before reassignment, and reassignment to by-value parameter.
func TestReassignAfterDeferFlagsSecondOnly(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "first.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	f, err = os.Create(filepath.Join(t.TempDir(), "second.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	_ = f
}

func helperReassignsByValueParam(t *testing.T, f *os.File) {
	t.Helper()
	var err error
	f, err = os.Create(filepath.Join(t.TempDir(), "param_rebind.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	_ = f
}

// QC-005: direct return of io.ReadAll(f) does not escape f.
func helperReturnsReadAllDirectly(t *testing.T) ([]byte, error) {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "readall.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	return io.ReadAll(f)
}

// QC-007: field-level TempDir provenance, parallel swap, and filepath.Abs tuple.
func TestPathProvenanceFieldSwapAndAbs(t *testing.T) {
	cfg := struct{ Temp, Fixture string }{t.TempDir(), "testdata/source"}
	_, _ = os.Open(cfg.Fixture)
	_, _ = os.Create(filepath.Join(cfg.Temp, "field.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"

	absPath, err := filepath.Abs(filepath.Join(t.TempDir(), "abs.txt"))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = os.Create(absPath) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"

	p, q := t.TempDir(), "testdata/source"
	p, q = q, p
	_, _ = os.Open(p)
	_, _ = os.Create(filepath.Join(q, "swap.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
}

// QC-009: method returning same type that opens a new handle.
func (s *Store) Open(p string) (*Store, error) {
	return OpenStore(p)
}

func TestSameTypeOpenerMethod(t *testing.T) {
	factory := &Store{}
	_, _ = factory.Open(filepath.Join(t.TempDir(), "same_type.db")) // want "resource of type \\*Store opened under t\\.TempDir\\(\\) is not closed"
}

// QC-010: two independently opened indexed slots, only one closed.
func TestIndexedSlotsPartialClose(t *testing.T) {
	files := make([]*os.File, 2)
	var err error
	files[0], err = os.Create(filepath.Join(t.TempDir(), "slot0.txt"))
	if err != nil {
		t.Fatal(err)
	}
	files[1], err = os.Create(filepath.Join(t.TempDir(), "slot1.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	defer files[0].Close()
}

// QC-011: stored but never-called cleanup closure does not close f.
func TestStoredUncalledClosure(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "uncalled.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	cleanup := func() { _ = f.Close() }
	_ = cleanup
}

// QC-012: package-level var initializer function literal in *_test.go.
var pkgSetup = func(t *testing.T) {
	_, _ = os.Create(filepath.Join(t.TempDir(), "out.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
}

func TestInvokePkgSetup(t *testing.T) {
	pkgSetup(t)
}
