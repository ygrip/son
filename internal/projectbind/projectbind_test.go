package projectbind

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFile(t *testing.T) {
	root := t.TempDir()
	_, ok, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if ok {
		t.Fatalf("Load ok = true for a missing file, want false")
	}
}

func TestSaveThenLoadRoundTrip(t *testing.T) {
	root := t.TempDir()
	if err := Save(root, File{Org: "work"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	file, ok, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !ok || file.Org != "work" {
		t.Fatalf("Load = %#v, ok=%v", file, ok)
	}
}

func TestSaveIsAtomic(t *testing.T) {
	root := t.TempDir()
	if err := Save(root, File{Org: "work"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != ".son.toml" {
		t.Fatalf("directory entries = %v, want exactly .son.toml", entries)
	}
}

func TestRemoveIdempotent(t *testing.T) {
	root := t.TempDir()
	if err := Remove(root); err != nil {
		t.Fatalf("Remove(missing) = %v, want nil", err)
	}
	if err := Save(root, File{Org: "work"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := Remove(root); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(Path(root)); !os.IsNotExist(err) {
		t.Fatalf("Stat after Remove = %v, want IsNotExist", err)
	}
}

func TestPath(t *testing.T) {
	if got := Path("/repo"); got != filepath.Join("/repo", ".son.toml") {
		t.Fatalf("Path = %q", got)
	}
}
