// Package projectbind reads and writes the optional per-repository
// `.son.toml` file that binds a repository to a named organization.
// Binding is optional and never created
// automatically by `son org setup`.
package projectbind

import (
	"errors"
	"os"
	"path/filepath"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/ygrip/son/internal/errs"
)

// File is the contents of .son.toml.
type File struct {
	Org string `toml:"org"`
}

// Path returns the .son.toml path for repository root.
func Path(root string) string {
	return filepath.Join(root, ".son.toml")
}

// Load reads .son.toml from root. ok is false (with a nil error) if the file
// does not exist.
func Load(root string) (File, bool, error) {
	data, err := os.ReadFile(Path(root))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return File{}, false, nil
		}
		return File{}, false, errs.Wrap(errs.Config, "read .son.toml", "Check file permissions.", err)
	}
	var file File
	if err := toml.Unmarshal(data, &file); err != nil {
		return File{}, false, errs.Wrap(errs.Config, "parse .son.toml", "Fix the TOML syntax or remove the file.", err)
	}
	return file, true, nil
}

// Save atomically writes file to root/.son.toml.
func Save(root string, file File) error {
	path := Path(root)
	data, err := toml.Marshal(file)
	if err != nil {
		return errs.Wrap(errs.Config, "encode .son.toml", "", err)
	}
	tmp, err := os.CreateTemp(root, ".son-toml-*.tmp")
	if err != nil {
		return errs.Wrap(errs.Config, "create temp .son.toml", "", err)
	}
	tmpPath := tmp.Name()
	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return errs.Wrap(errs.Config, "write temp .son.toml", "", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return errs.Wrap(errs.Config, "flush temp .son.toml", "", err)
	}
	if err := tmp.Close(); err != nil {
		return errs.Wrap(errs.Config, "close temp .son.toml", "", err)
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return errs.Wrap(errs.Config, "set .son.toml permissions", "", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return errs.Wrap(errs.Config, "replace .son.toml", "", err)
	}
	success = true
	return nil
}

// Remove deletes root/.son.toml. It is not an error if the file is already
// absent.
func Remove(root string) error {
	if err := os.Remove(Path(root)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errs.Wrap(errs.Config, "remove .son.toml", "", err)
	}
	return nil
}
