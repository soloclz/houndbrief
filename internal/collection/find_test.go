package collection

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
)

func TestFind(t *testing.T) {
	tests := []struct {
		name          string
		paths         []string               // files to create; parent directories are implied
		modes         map[string]fs.FileMode // optional mode per path; default is a regular file
		wantFiles     []File
		wantUnhandled []string
	}{
		{
			name:      "empty collection",
			paths:     nil,
			wantFiles: nil,
		},
		{
			name:  "files are ordered by type, not by name",
			paths: []string{"t_groups.json", "t_users.json", "t_domains.json", "t_computers.json"},
			wantFiles: []File{
				{Type: "users", Path: "t_users.json"},
				{Type: "groups", Path: "t_groups.json"},
				{Type: "computers", Path: "t_computers.json"},
				{Type: "domains", Path: "t_domains.json"},
			},
		},
		{
			name: "all thirteen types in their fixed order",
			paths: []string{
				"t_issuancepolicies.json", "t_certtemplates.json", "t_ntauthstores.json",
				"t_aiacas.json", "t_rootcas.json", "t_enterprisecas.json", "t_containers.json",
				"t_ous.json", "t_gpos.json", "t_domains.json", "t_computers.json",
				"t_groups.json", "t_users.json",
			},
			wantFiles: []File{
				{Type: "users", Path: "t_users.json"},
				{Type: "groups", Path: "t_groups.json"},
				{Type: "computers", Path: "t_computers.json"},
				{Type: "domains", Path: "t_domains.json"},
				{Type: "gpos", Path: "t_gpos.json"},
				{Type: "ous", Path: "t_ous.json"},
				{Type: "containers", Path: "t_containers.json"},
				{Type: "enterprisecas", Path: "t_enterprisecas.json"},
				{Type: "rootcas", Path: "t_rootcas.json"},
				{Type: "aiacas", Path: "t_aiacas.json"},
				{Type: "ntauthstores", Path: "t_ntauthstores.json"},
				{Type: "certtemplates", Path: "t_certtemplates.json"},
				{Type: "issuancepolicies", Path: "t_issuancepolicies.json"},
			},
		},
		{
			name:      "bare type name",
			paths:     []string{"users.json"},
			wantFiles: []File{{Type: "users", Path: "users.json"}},
		},
		{
			name:  "continuation file after 40000 objects",
			paths: []string{"t_users_01.json", "t_users.json"},
			wantFiles: []File{
				{Type: "users", Path: "t_users.json"},
				{Type: "users", Path: "t_users_01.json"},
			},
		},
		{
			name:          "continuation needs a prefix and exactly two digits",
			paths:         []string{"users_01.json", "t_users_1.json", "t_users_001.json"},
			wantUnhandled: []string{"t_users_001.json", "t_users_1.json", "users_01.json"},
		},
		{
			// "_" marks where the type name starts; without it "ous" would
			// match any word that ends in "ous".
			name:          "type name must be the whole name or follow an underscore",
			paths:         []string{"superusers.json", "t_previous.json", "dangerous.json"},
			wantUnhandled: []string{"dangerous.json", "superusers.json", "t_previous.json"},
		},
		{
			name:      "nested directories keep the full slash path",
			paths:     []string{"outer/inner/t_users.json"},
			wantFiles: []File{{Type: "users", Path: "outer/inner/t_users.json"}},
		},
		{
			name:  "paths are sorted byte-wise within a type",
			paths: []string{"b_users.json", "a_users.json", "a/z_users.json"},
			wantFiles: []File{
				{Type: "users", Path: "a/z_users.json"},
				{Type: "users", Path: "a_users.json"},
				{Type: "users", Path: "b_users.json"},
			},
		},
		{
			// The walk visits directory "a" before "a-b.json", but '-' (0x2d)
			// sorts before '/' (0x2f), so walk order is not sorted order.
			name:          "unhandled paths are sorted byte-wise, not in walk order",
			paths:         []string{"a/x.json", "a-b.json"},
			wantUnhandled: []string{"a-b.json", "a/x.json"},
		},
		{
			name:          "unrecognised JSON files are reported as unhandled",
			paths:         []string{"t_users.json", "t_sessions.json", "notes.json", "sub/x.json"},
			wantFiles:     []File{{Type: "users", Path: "t_users.json"}},
			wantUnhandled: []string{"notes.json", "sub/x.json", "t_sessions.json"},
		},
		{
			name:      "files that are not .json are ignored",
			paths:     []string{"t_users.json", "readme.txt", "t_users.json.bak"},
			wantFiles: []File{{Type: "users", Path: "t_users.json"}},
		},
		{
			name: "hidden files and directories are ignored",
			paths: []string{
				"t_users.json",
				".t_groups.json",
				".git/t_groups.json",
				"__MACOSX/._t_users.json", // AppleDouble file macOS adds to ZIPs
				".cache/notes.json",
			},
			wantFiles: []File{{Type: "users", Path: "t_users.json"}},
		},
		{
			name:      "a directory named like a collection file is not a file",
			paths:     []string{"x_users.json/t_groups.json"},
			wantFiles: []File{{Type: "groups", Path: "x_users.json/t_groups.json"}},
		},
		{
			// Opening a named pipe blocks until a writer appears, and a symlink
			// can point at a directory or outside the collection.
			name:  "only regular files are collection files",
			paths: []string{"t_users.json", "t_groups.json", "notes.json", "t_domains.json"},
			modes: map[string]fs.FileMode{
				"t_users.json":  fs.ModeNamedPipe,
				"t_groups.json": fs.ModeSymlink,
				"notes.json":    fs.ModeSymlink,
			},
			wantFiles: []File{{Type: "domains", Path: "t_domains.json"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fsys := fstest.MapFS{}
			for _, p := range tt.paths {
				fsys[p] = &fstest.MapFile{Data: []byte("{}"), Mode: tt.modes[p]}
			}
			got, err := Find(fsys)
			if err != nil {
				t.Fatalf("Find(%q) unexpected error: %v", tt.paths, err)
			}
			// slices.Equal treats nil and empty slices as equal.
			if !slices.Equal(got.Files, tt.wantFiles) {
				t.Errorf("Find(%q).Files =\n  %+v\nwant\n  %+v", tt.paths, got.Files, tt.wantFiles)
			}
			if !slices.Equal(got.Unhandled, tt.wantUnhandled) {
				t.Errorf("Find(%q).Unhandled = %q, want %q", tt.paths, got.Unhandled, tt.wantUnhandled)
			}
		})
	}
}

// TestFindMatchesOracle checks Find against collection.files and
// collection.unhandled_files in every golden report.json.
func TestFindMatchesOracle(t *testing.T) {
	reports, err := filepath.Glob("../../testdata/*/want/report.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) == 0 {
		t.Fatal("no golden report.json found under ../../testdata")
	}
	for _, reportPath := range reports {
		caseDir := filepath.Dir(filepath.Dir(reportPath))
		t.Run(filepath.Base(caseDir), func(t *testing.T) {
			raw, err := os.ReadFile(reportPath)
			if err != nil {
				t.Fatal(err)
			}
			var report struct {
				Collection struct {
					Files     map[string]int `json:"files"`
					Unhandled []string       `json:"unhandled_files"`
				} `json:"collection"`
			}
			if err := json.Unmarshal(raw, &report); err != nil {
				t.Fatalf("%s: %v", reportPath, err)
			}

			got, err := Find(os.DirFS(filepath.Join(caseDir, "input")))
			if err != nil {
				t.Fatalf("Find unexpected error: %v", err)
			}
			counts := map[string]int{}
			for _, f := range got.Files {
				counts[string(f.Type)]++
			}
			if !maps.Equal(counts, report.Collection.Files) {
				t.Errorf("files per type = %v, want %v", counts, report.Collection.Files)
			}
			if !slices.Equal(got.Unhandled, report.Collection.Unhandled) {
				t.Errorf("Unhandled = %q, want %q", got.Unhandled, report.Collection.Unhandled)
			}
		})
	}
}
