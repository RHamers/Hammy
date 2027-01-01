// Package handover lists the handover documents written for a working
// directory, so a new session can pick up where a previous one left off.
package handover

import (
	"os"
	"path/filepath"
	"sort"
)

// dirRel is the handovers folder, relative to the working directory.
var dirRel = filepath.Join(".claudenator", "handovers")

// List returns the markdown handover files under dir's
// .claudenator/handovers/ folder, as paths relative to dir, sorted by
// modification time with the most recent first. Non-markdown files are
// ignored. A missing handovers folder yields (nil, nil).
func List(dir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(dir, dirRel))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	type handover struct {
		path    string
		modTime int64
	}
	var files []handover
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".md" {
			continue
		}
		info, err := os.Stat(filepath.Join(dir, dirRel, e.Name()))
		if err != nil {
			return nil, err
		}
		files = append(files, handover{
			path:    filepath.Join(dirRel, e.Name()),
			modTime: info.ModTime().UnixNano(),
		})
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].modTime > files[j].modTime
	})
	var paths []string
	for _, f := range files {
		paths = append(paths, f.path)
	}
	return paths, nil
}

// Read returns the contents of the handover file at relPath, relative to
// dir. relPath has the same shape List returns.
func Read(dir, relPath string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, relPath))
	if err != nil {
		return "", err
	}
	return string(data), nil
}
