package collection

import (
	"archive/zip"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// zipDir writes the files under dir to a new ZIP file and returns its path.
func zipDir(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "collection.zip")
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(out)
	if err := w.AddFS(os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// openAndLoad opens path with Open, loads it and closes it.
func openAndLoad(t *testing.T, path string) (Collection, error) {
	t.Helper()
	src, err := Open(path)
	if err != nil {
		t.Fatalf("Open(%q) unexpected error: %v", path, err)
	}
	c, loadErr := Load(src)
	if err := src.Close(); err != nil {
		t.Errorf("Close unexpected error: %v", err)
	}
	return c, loadErr
}

// TestOpenMatchesDirFS checks that every testdata collection loads the same
// through Open as through os.DirFS, both as a directory and as a ZIP file.
// The nested_zip_collection case has its files under outer/inner/ inside
// the archive.
func TestOpenMatchesDirFS(t *testing.T) {
	inputs, err := filepath.Glob("../../testdata/*/input")
	if err != nil {
		t.Fatal(err)
	}
	if len(inputs) == 0 {
		t.Fatal("no input directory found under ../../testdata")
	}
	for _, dir := range inputs {
		t.Run(filepath.Base(filepath.Dir(dir)), func(t *testing.T) {
			want, wantErr := Load(os.DirFS(dir))
			sources := map[string]string{"directory": dir, "zip": zipDir(t, dir)}
			for kind, path := range sources {
				got, err := openAndLoad(t, path)
				switch {
				case wantErr != nil && err == nil:
					t.Errorf("%s: Load succeeded, want error %q", kind, wantErr)
				case wantErr == nil && err != nil:
					t.Errorf("%s: Load unexpected error: %v", kind, err)
				case err != nil && err.Error() != wantErr.Error():
					t.Errorf("%s: Load error = %q, want %q", kind, err, wantErr)
				case !reflect.DeepEqual(got, want):
					t.Errorf("%s: Load = %+v, want %+v", kind, got, want)
				}
			}
		})
	}
}

func TestOpenDirStaysInside(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := func(target, path string) {
		t.Helper()
		if err := os.Symlink(target, path); err != nil {
			t.Skipf("cannot create symlinks: %v", err)
		}
	}
	write(filepath.Join(outside, "secret.json"), `[{"ObjectIdentifier":"S-1"}]`)
	write(filepath.Join(dir, "t_users.json"), `[{"ObjectIdentifier":"S-2"}]`)
	link(filepath.Join(outside, "secret.json"), filepath.Join(dir, "out_groups.json"))
	link("t_users.json", filepath.Join(dir, "in_groups.json"))

	src, err := Open(dir)
	if err != nil {
		t.Fatalf("Open unexpected error: %v", err)
	}
	defer src.Close()

	// A symlink that points outside the directory cannot be read.
	if data, err := fs.ReadFile(src, "out_groups.json"); err == nil {
		t.Errorf("ReadFile(out_groups.json) = %q, want an error", data)
	}
	// A symlink that stays inside the directory can.
	if _, err := fs.ReadFile(src, "in_groups.json"); err != nil {
		t.Errorf("ReadFile(in_groups.json) unexpected error: %v", err)
	}
}

// TestOpenInsecureZIPDoesNotLeak checks that Open closes the ZIP file when it
// returns an error. With GODEBUG=zipinsecurepath=0, zip.OpenReader rejects a
// member name such as "../x" but still returns an open reader.
func TestOpenInsecureZIPDoesNotLeak(t *testing.T) {
	t.Setenv("GODEBUG", "zipinsecurepath=0")

	path := filepath.Join(t.TempDir(), "insecure.zip")
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(out)
	member, err := w.Create("../t_users.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := member.Write([]byte(`[]`)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}

	// openFiles returns the number of open files, or -1 if /dev/fd cannot
	// be read, as in a Linux chroot without procfs.
	openFiles := func() int {
		entries, err := os.ReadDir("/dev/fd")
		if err != nil {
			return -1
		}
		return len(entries)
	}
	before := openFiles()
	for range 10 {
		src, err := Open(path)
		if err == nil {
			src.Close()
			t.Fatalf("Open(%q) succeeded, want an error", path)
		}
		if !errors.Is(err, zip.ErrInsecurePath) || !strings.Contains(err.Error(), path) {
			t.Fatalf("Open error = %q, want it to contain %q and wrap zip.ErrInsecurePath", err, path)
		}
	}
	if before < 0 {
		t.Log("cannot read /dev/fd; skipping the open-file count")
		return
	}
	if after := openFiles(); after != before {
		t.Errorf("open files = %d after 10 failed Opens, want %d", after, before)
	}
}

func TestOpenErrors(t *testing.T) {
	dir := t.TempDir()
	notZip := filepath.Join(dir, "t_users.json")
	if err := os.WriteFile(notZip, []byte(`{"data":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(dir, "empty.zip")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	valid, err := os.ReadFile(zipDir(t, "../../testdata/already_at_goal_has_zero_hop_path/input"))
	if err != nil {
		t.Fatal(err)
	}
	truncated := filepath.Join(dir, "truncated.zip")
	if err := os.WriteFile(truncated, valid[:len(valid)/2], 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		path string
		is   error // sentinel the error must match with errors.Is; nil means none
	}{
		{name: "path does not exist", path: filepath.Join(dir, "missing"), is: fs.ErrNotExist},
		{name: "a file that is not a ZIP", path: notZip, is: zip.ErrFormat},
		{name: "an empty file", path: empty, is: zip.ErrFormat},
		{name: "a ZIP cut in half", path: truncated, is: zip.ErrFormat},
	}
	if runtime.GOOS != "windows" {
		// A device is neither a directory nor a ZIP file. The error must not
		// claim that it is a broken ZIP file.
		tests = append(tests, struct {
			name string
			path string
			is   error
		}{name: "a device", path: "/dev/null"})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, err := Open(tt.path)
			if err == nil {
				src.Close()
				t.Fatalf("Open(%q) succeeded, want an error", tt.path)
			}
			if !strings.Contains(err.Error(), tt.path) {
				t.Errorf("Open error = %q, want it to contain %q", err, tt.path)
			}
			if tt.is != nil && !errors.Is(err, tt.is) {
				t.Errorf("Open error = %q, want errors.Is(err, %v)", err, tt.is)
			}
			for _, other := range []error{fs.ErrNotExist, zip.ErrFormat} {
				if other != tt.is && errors.Is(err, other) {
					t.Errorf("Open error = %q, matches %v, want it not to", err, other)
				}
			}
		})
	}
}
