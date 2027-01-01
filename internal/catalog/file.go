package catalog

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// FileName is the configuration file in the Dots RTX data folder.
const FileName = "apps.json"

// ReadFile reads the configuration file. If there is none yet, it writes the
// built-in list there first, so there is always a file to edit.
func ReadFile(path string) (*Catalog, []Problem, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if err = writeFile(path, raw); err != nil {
			return nil, nil, err
		}
		b = raw
	} else if err != nil {
		return nil, nil, err
	}
	return ParseLoose(b)
}

// Save writes the list to path. The file it replaces is kept next to it as
// apps.json.bak.
func (c *Catalog) Save(path string) error {
	b, err := c.Marshal()
	if err != nil {
		return err
	}
	if old, err := os.ReadFile(path); err == nil {
		if err := os.WriteFile(path+".bak", old, 0o644); err != nil {
			return err
		}
	}
	return writeFile(path, b)
}

// Restore puts the built-in list back and keeps the current file next to it,
// with keep added to its name.
func Restore(path, keep string) error {
	if _, err := os.Stat(path); err == nil {
		if err := os.Rename(path, path+keep); err != nil {
			return err
		}
	}
	return writeFile(path, raw)
}

func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Newer reports whether the built-in list is a later edition than c.
func Newer(c, builtIn *Catalog) bool {
	return c != nil && builtIn != nil && builtIn.Version > c.Version
}

// Merge takes the built-in list and adds what only c has: applications the
// user added, with their groups. Built-in applications the user changed or
// removed come back as they are built in.
func Merge(c, builtIn *Catalog) *Catalog {
	out := &Catalog{Version: builtIn.Version, Groups: slices.Clone(builtIn.Groups)}
	for _, it := range builtIn.Items {
		x := *it
		out.Items = append(out.Items, &x)
	}
	out.Index()
	for _, it := range c.Items {
		if out.Get(it.ID) != nil {
			continue
		}
		if !slices.Contains(out.Groups, it.Group) {
			out.Groups = append(out.Groups, it.Group)
		}
		x := *it
		out.Items = append(out.Items, &x)
	}
	out.Index()
	return out
}
