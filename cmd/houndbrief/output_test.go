package main

import (
	"archive/zip"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// setupZip makes a temporary directory the working directory, and returns
// it. It holds lab.zip, which has the files of fixture.
func setupZip(t *testing.T) string {
	t.Helper()
	src, err := filepath.Abs(fixture)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Chdir(dir)
	f, err := os.Create("lab.zip")
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	if err := w.AddFS(os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return dir
}

// symlinkZip makes link.zip, a symbolic link to lab.zip. It skips the test if
// the system cannot make symbolic links.
func symlinkZip(t *testing.T) {
	t.Helper()
	if err := os.Symlink("lab.zip", "link.zip"); err != nil {
		t.Skipf("cannot create symbolic links: %v", err)
	}
}

// hardLinkZip makes hard.zip, a hard link to lab.zip. It skips the test if
// the file system cannot make hard links.
func hardLinkZip(t *testing.T) {
	t.Helper()
	if err := os.Link("lab.zip", "hard.zip"); err != nil {
		t.Skipf("cannot create hard links: %v", err)
	}
}

// caseInsensitive skips the test if the file system distinguishes letter
// case, so that LAB.ZIP is not lab.zip.
func caseInsensitive(t *testing.T) {
	t.Helper()
	if _, err := os.Stat("LAB.ZIP"); err != nil {
		t.Skip("the file system distinguishes letter case")
	}
}

// snapshot returns the files and symbolic links under dir, by path relative
// to dir, with the contents of the files and the targets of the links.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := fs.WalkDir(os.DirFS(dir), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		full := filepath.Join(dir, path)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(full)
			files[path] = "symbolic link to " + target
			return err
		case d.IsDir():
			files[path] = "directory"
		default:
			b, err := os.ReadFile(full)
			files[path] = string(b)
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// checkUnchanged checks that the files under dir are as in want, a snapshot
// of dir.
func checkUnchanged(t *testing.T, dir string, want map[string]string) {
	t.Helper()
	got := snapshot(t, dir)
	for _, path := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[path]; !ok {
			t.Errorf("run created %s", path)
		} else if got[path] != want[path] {
			t.Errorf("run changed %s", path)
		}
	}
	for _, path := range slices.Sorted(maps.Keys(want)) {
		if _, ok := got[path]; !ok {
			t.Errorf("run removed %s", path)
		}
	}
}

// TestRunOutputIsCollection checks that run does not write the report to the
// collection ZIP, by any path to it.
func TestRunOutputIsCollection(t *testing.T) {
	tests := []struct {
		name   string
		setup  func(t *testing.T) // makes the files of the case other than lab.zip
		output string
		path   string
	}{
		{"same path", nil, "lab.zip", "lab.zip"},
		{"other spelling", nil, "./lab.zip", "lab.zip"},
		{"symbolic link to the zip", symlinkZip, "link.zip", "lab.zip"},
		{"hard link to the zip", hardLinkZip, "hard.zip", "lab.zip"},
		{"zip given by a symbolic link", symlinkZip, "lab.zip", "link.zip"},
		{"other letter case", caseInsensitive, "LAB.ZIP", "lab.zip"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := setupZip(t)
			if tt.setup != nil {
				tt.setup(t)
			}
			before := snapshot(t, dir)
			code, stdout, stderr := runCLI("--format", "json", "-o", tt.output, tt.path)
			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			want := "houndbrief: output file " + tt.output + " is the collection " + tt.path + "; write the report to another file\n"
			if stderr != want {
				t.Errorf("stderr = %q, want %q", stderr, want)
			}
			if stdout != "" {
				t.Errorf("stdout = %.100q, want nothing", stdout)
			}
			checkUnchanged(t, dir, before)
		})
	}
}

// TestRunOutputNextToCollection checks that run writes the report to a file
// next to the collection ZIP.
func TestRunOutputNextToCollection(t *testing.T) {
	tests := []struct {
		name   string
		output string
		exists bool // whether the output file exists before run
	}{
		{"new file", "report.json", false},
		{"name that starts with the zip name", "lab.zip.json", false},
		{"existing file", "old.json", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := setupZip(t)
			before := snapshot(t, dir)
			if tt.exists {
				if err := os.WriteFile(tt.output, []byte("old"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			code, stdout, stderr := runCLI("--format", "json", "-o", tt.output, "lab.zip")
			if code != 0 {
				t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %.100q, want nothing", stdout)
			}
			b, err := os.ReadFile(filepath.Join(dir, tt.output))
			if err != nil || !strings.HasPrefix(string(b), "{") {
				t.Errorf("run did not write the report to %s: %.20q, %v", tt.output, b, err)
			}
			if err := os.Remove(filepath.Join(dir, tt.output)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Fatal(err)
			}
			checkUnchanged(t, dir, before)
		})
	}
}
