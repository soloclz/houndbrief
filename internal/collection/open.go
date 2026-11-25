package collection

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
)

// A Source is an opened collection that Load can read.
// Close releases the directory or ZIP file behind it.
type Source interface {
	fs.FS
	io.Closer
}

// rootSource reads a directory through an *os.Root:
// FS is the root's fs.FS and Closer is the root itself.
type rootSource struct {
	fs.FS
	io.Closer
}

// Open opens the collection at path. A directory is read in place, and a
// symlink in it cannot reach a file outside the directory. A regular file is
// read as a ZIP archive without extracting it. The caller must close the
// returned Source.
//
// If path does not exist, the error matches fs.ErrNotExist. If path is a
// regular file that zip.OpenReader rejects, the error wraps the error from
// zip.OpenReader, which matches zip.ErrFormat when the file is not a ZIP
// archive at all. Open also rejects a path that is neither a directory nor a
// regular file. Every error contains path.
func Open(path string) (Source, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	switch {
	case info.IsDir():
		root, err := os.OpenRoot(path)
		if err != nil {
			return nil, err
		}

		return rootSource{root.FS(), root}, nil
	case info.Mode().IsRegular():
		r, err := zip.OpenReader(path)
		if err != nil {
			if r != nil {
				r.Close()
			}
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return r, nil
	default:
		return nil, fmt.Errorf("%s: not a directory or a ZIP file", path)
	}
}
