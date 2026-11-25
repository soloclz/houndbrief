package collection

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// mapFS builds a MapFS from path → content.
func mapFS(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for p, content := range files {
		fsys[p] = &fstest.MapFile{Data: []byte(content)}
	}
	return fsys
}

func TestLoad(t *testing.T) {
	fsys := mapFS(map[string]string{
		"t_groups.json": `{"data":[{"ObjectIdentifier":"S-1-5-21-1-2-3-512"}],"meta":{"type":"groups","count":1}}`,
		"t_users.json":  `[{"ObjectIdentifier":"S-1-5-21-1-2-3-1001"},{"ObjectIdentifier":"S-1-5-21-1-2-3-1002"}]`,
		"t_gpos.json":   `{"data":[]}`,
		"notes.json":    `{}`,
	})
	got, err := Load(fsys)
	if err != nil {
		t.Fatalf("Load unexpected error: %v", err)
	}

	// Files keep the order Find returns: by type, then by path.
	var paths []string
	for _, f := range got.Files {
		paths = append(paths, f.Path)
	}
	if want := []string{"t_users.json", "t_groups.json", "t_gpos.json"}; !slices.Equal(paths, want) {
		t.Fatalf("Load paths = %q, want %q", paths, want)
	}
	if want := []string{"notes.json"}; !slices.Equal(got.Unhandled, want) {
		t.Errorf("Load Unhandled = %q, want %q", got.Unhandled, want)
	}

	// A ParsedFile carries both what Find found and what Parse decoded.
	users, groups, gpos := got.Files[0], got.Files[1], got.Files[2]
	if users.Type != "users" || len(users.Data) != 2 || users.Meta != nil {
		t.Errorf("users = {Type:%q, %d entries, Meta:%v}, want {Type:users, 2 entries, Meta:nil}", users.Type, len(users.Data), users.Meta)
	}
	if groups.Type != "groups" || len(groups.Data) != 1 || groups.Meta == nil || groups.Meta.Count == nil || *groups.Meta.Count != 1 {
		t.Errorf("groups = %+v, want type groups, 1 entry and meta.count 1", groups)
	}
	if gpos.Type != "gpos" || gpos.Data == nil || len(gpos.Data) != 0 {
		t.Errorf("gpos = %+v, want type gpos with empty, non-nil Data", gpos)
	}
	if want := `{"ObjectIdentifier":"S-1-5-21-1-2-3-1002"}`; string(users.Data[1]) != want {
		t.Errorf("users.Data[1] = %s, want %s", users.Data[1], want)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name   string
		files  map[string]string
		is     error  // sentinel the error must match with errors.Is; nil means none
		path   string // path the error must contain; "" means none
		syntax bool   // the error must wrap a *jsontext.SyntacticError
	}{
		{
			name:  "no files at all",
			files: nil,
			is:    ErrNoFiles,
		},
		{
			name:  "only unhandled JSON files",
			files: map[string]string{"notes.json": `{"data":[{"ObjectIdentifier":"S-1"}]}`},
			is:    ErrNoFiles,
		},
		{
			name:  "only files that are not JSON",
			files: map[string]string{"t_users.txt": `[]`},
			is:    ErrNoFiles,
		},
		{
			name:  "every recognised file is empty",
			files: map[string]string{"t_users.json": `{"data":[]}`, "t_groups.json": `[]`},
			is:    ErrNoObjects,
		},
		{
			name:  "empty recognised files and a non-empty unhandled one",
			files: map[string]string{"t_users.json": `{"data":[]}`, "notes.json": `[{"ObjectIdentifier":"S-1"}]`},
			is:    ErrNoObjects,
		},
		{
			name:   "a parse error is returned with its cause",
			files:  map[string]string{"t_users.json": `[{"ObjectIdentifier":"S-1"}]`, "sub/t_groups.json": `{"data":[`},
			path:   "sub/t_groups.json",
			syntax: true,
		},
		{
			// Find lists users before groups although "a" sorts before "z".
			name: "the first bad file in Find order is reported",
			files: map[string]string{
				"a_groups.json": `{"data":[`,
				"z_users.json":  `{"data":[],"meta":{"count":1}}`,
			},
			path: "z_users.json",
		},
		{
			// A bad file is an error even when another file has objects,
			// and even when every file is empty.
			name:  "a parse error comes before the no-objects check",
			files: map[string]string{"t_users.json": `{"data":[]}`, "t_groups.json": `5`},
			path:  "t_groups.json",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(mapFS(tt.files))
			if err == nil {
				t.Fatalf("Load = %+v, want an error", got)
			}
			if tt.is != nil && !errors.Is(err, tt.is) {
				t.Errorf("Load error = %q, want errors.Is(err, %v)", err, tt.is)
			}
			for _, sentinel := range []error{ErrNoFiles, ErrNoObjects} {
				if sentinel != tt.is && errors.Is(err, sentinel) {
					t.Errorf("Load error = %q, matches %v, want it not to", err, sentinel)
				}
			}
			if tt.path != "" && !strings.Contains(err.Error(), tt.path) {
				t.Errorf("Load error = %q, want it to contain %q", err, tt.path)
			}
			var syntaxErr *jsontext.SyntacticError
			if tt.syntax && !errors.As(err, &syntaxErr) {
				t.Errorf("Load error = %q, want it to wrap a *jsontext.SyntacticError", err)
			}
		})
	}
}

// TestLoadMatchesOracle checks Load against the collection section of every
// golden report.json: the files per type, the unhandled files, the
// metadata per file and the number of users and computers.
func TestLoadMatchesOracle(t *testing.T) {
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
					Users     int                       `json:"users"`
					Computers int                       `json:"computers"`
					Files     map[string]int            `json:"files"`
					Unhandled []string                  `json:"unhandled_files"`
					Metadata  map[string]jsontext.Value `json:"metadata"`
				} `json:"collection"`
			}
			if err := json.Unmarshal(raw, &report); err != nil {
				t.Fatalf("%s: %v", reportPath, err)
			}

			got, err := Load(os.DirFS(filepath.Join(caseDir, "input")))
			if err != nil {
				t.Fatalf("Load unexpected error: %v", err)
			}
			counts := map[string]int{}
			meta := map[string]string{}
			for _, f := range got.Files {
				counts[string(f.Type)]++
				if f.Meta != nil {
					meta[f.Path] = metaJSON(t, f.Meta)
				}
			}
			if !maps.Equal(counts, report.Collection.Files) {
				t.Errorf("files per type = %v, want %v", counts, report.Collection.Files)
			}
			if !slices.Equal(got.Unhandled, report.Collection.Unhandled) {
				t.Errorf("Unhandled = %q, want %q", got.Unhandled, report.Collection.Unhandled)
			}
			if !maps.EqualFunc(meta, report.Collection.Metadata, func(g string, w jsontext.Value) bool {
				return sameJSON(t, g, string(w))
			}) {
				t.Errorf("metadata = %v, want %s", meta, report.Collection.Metadata)
			}

			// Groups are compared once RustHound placeholders are dropped.
			objects := map[Type]int{}
			for _, o := range got.Objects {
				objects[o.Type]++
			}
			if objects["users"] != report.Collection.Users || objects["computers"] != report.Collection.Computers {
				t.Errorf("objects = %d users and %d computers, want %d and %d",
					objects["users"], objects["computers"], report.Collection.Users, report.Collection.Computers)
			}
		})
	}
}

// TestLoadRejectsOracle checks that Load rejects every golden case whose
// error.txt reports a reason in scope for M1.3: a bad envelope (invalid
// JSON or a bad meta field) or a collection with no objects. Rejections for
// bad entries and duplicate identifiers come in M2.
func TestLoadRejectsOracle(t *testing.T) {
	errorFiles, err := filepath.Glob("../../testdata/*/want/error.txt")
	if err != nil {
		t.Fatal(err)
	}
	ran := 0
	for _, errorPath := range errorFiles {
		raw, err := os.ReadFile(errorPath)
		if err != nil {
			t.Fatal(err)
		}
		msg := strings.TrimSpace(string(raw))
		var want error
		switch {
		case strings.HasPrefix(msg, "recognised BloodHound files contain no objects:"):
			want = ErrNoObjects
		case strings.HasPrefix(msg, "no recognised BloodHound JSON files under:"):
			want = ErrNoFiles
		case oracleParseError.MatchString(msg):
			// want stays nil: the cause is a Parse error, checked in TestParseRejectsOracle.
		default:
			continue
		}
		ran++
		caseDir := filepath.Dir(filepath.Dir(errorPath))
		t.Run(filepath.Base(caseDir), func(t *testing.T) {
			_, err := Load(os.DirFS(filepath.Join(caseDir, "input")))
			if err == nil {
				t.Fatalf("Load succeeded, want an error like %q", msg)
			}
			if want != nil && !errors.Is(err, want) {
				t.Errorf("Load error = %q, want errors.Is(err, %v)", err, want)
			}
			if m := oracleParseError.FindStringSubmatch(msg); m != nil && !strings.Contains(err.Error(), m[1]) {
				t.Errorf("Load error = %q, want it to contain %q", err, m[1])
			}
		})
	}
	if ran == 0 {
		t.Fatal("no in-scope error.txt case found under ../../testdata")
	}
}
