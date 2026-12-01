package collection

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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
		{
			// Duplicates are checked when every file is loaded, so a bad
			// file is reported even when an earlier file has a duplicate.
			name: "a parse error comes before a duplicate",
			files: map[string]string{
				"t_users.json":  `[{"ObjectIdentifier":"S-1"},{"ObjectIdentifier":"S-1"}]`,
				"t_groups.json": `{"data":[`,
			},
			path:   "t_groups.json",
			syntax: true,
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

// oracleNormalized matches the warning in which bhq reports the RustHound
// placeholders that it dropped, and captures their number and their sorted,
// comma-separated ObjectIdentifiers.
var oracleNormalized = regexp.MustCompile(`^RustHound builtin placeholders normalized \(([0-9]+)\): (.+?); kept populated records`)

// legacyNormalizedCases is the number of golden report.json cases in which
// bhq drops placeholders from RustHound-CE 2.5.12 or 2.5.13 files.
// houndbrief does not support those versions and keeps the placeholders.
const legacyNormalizedCases = 28

// typeRefusedReports are the golden report.json cases that Load rejects for a
// member of the wrong JSON type, which bhq does not check. Each maps to the
// path of the file and the JSON pointer of the member.
var typeRefusedReports = map[string]struct{ path, pointer string }{
	// The second trust has "TrustDirection": 99. RustHound-CE writes a
	// string.
	"trust_summary_preserves_source_direction_false_unknown_and_flags": {"t_domains.json", "/Trusts/1/TrustDirection"},
}

// An oracleReport holds the parts of a golden report.json that Load
// determines.
type oracleReport struct {
	Collection struct {
		Users     int                       `json:"users"`
		Groups    int                       `json:"groups"`
		Computers int                       `json:"computers"`
		Files     map[string]int            `json:"files"`
		Unhandled []string                  `json:"unhandled_files"`
		Metadata  map[string]jsontext.Value `json:"metadata"`
	} `json:"collection"`
	Analysis struct {
		Warnings []string `json:"warnings"`
	} `json:"analysis"`
}

// readOracleReport decodes the golden report.json at path.
func readOracleReport(t *testing.T, path string) oracleReport {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var report oracleReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return report
}

// dropped returns the number of placeholders that bhq dropped and their
// sorted ObjectIdentifiers, from its normalization warning.
func (r oracleReport) dropped() (int, []string) {
	for _, w := range r.Analysis.Warnings {
		if m := oracleNormalized.FindStringSubmatch(w); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n, strings.Split(m[2], ", ")
		}
	}
	return 0, nil
}

// TestLoadMatchesOracle checks Load against the collection section of every
// golden report.json: the files per type, the unhandled files, the
// metadata per file and the number of users, groups and computers. It also
// checks Placeholders against the normalization warning in
// analysis.warnings. The cases in which bhq drops placeholders of an
// unsupported RustHound-CE version must fail with a *DuplicateError.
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
			report := readOracleReport(t, reportPath)
			wantDropped, wantIDs := report.dropped()

			got, err := Load(os.DirFS(filepath.Join(caseDir, "input")))
			if refusal, ok := typeRefusedReports[filepath.Base(caseDir)]; ok {
				var semantic *json.SemanticError
				if !errors.As(err, &semantic) || !strings.HasPrefix(err.Error(), refusal.path+": ") ||
					string(semantic.JSONPointer) != refusal.pointer {
					t.Fatalf("Load error = %v, want a *json.SemanticError for %s in %s", err, refusal.pointer, refusal.path)
				}
				return
			}
			if wantDropped > 0 && oracleLegacyRustHound(t, report.Collection.Metadata) {
				// houndbrief does not support this RustHound-CE version. It
				// keeps the placeholders that bhq dropped, and then rejects
				// each one as a duplicate of its group.
				var dup *DuplicateError
				if !errors.As(err, &dup) || !slices.Contains(wantIDs, dup.First.ObjectIdentifier) || dup.First.Path != dup.Second.Path {
					t.Fatalf("Load error = %v, want a *DuplicateError for one of %q within one file", err, wantIDs)
				}
				return
			}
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

			var gotIDs []string
			for _, o := range got.Placeholders {
				gotIDs = append(gotIDs, o.ObjectIdentifier)
			}
			slices.Sort(gotIDs)
			if len(got.Placeholders) != wantDropped || !slices.Equal(slices.Compact(gotIDs), wantIDs) {
				t.Errorf("Placeholders = %d, %q; want %d, %q", len(got.Placeholders), gotIDs, wantDropped, wantIDs)
			}

			objects := map[Type]int{}
			for _, o := range got.Objects {
				objects[o.Type]++
			}
			if objects["users"] != report.Collection.Users || objects["groups"] != report.Collection.Groups ||
				objects["computers"] != report.Collection.Computers {
				t.Errorf("objects = %d users, %d groups and %d computers, want %d, %d and %d",
					objects["users"], objects["groups"], objects["computers"],
					report.Collection.Users, report.Collection.Groups, report.Collection.Computers)
			}
		})
	}
}

// TestOracleLegacyNormalization checks that TestLoadMatchesOracle finds
// every case in which bhq drops placeholders that houndbrief keeps, so that
// a mistake in oracleLegacyRustHound does not hide a wrong groups count. It
// is separate from TestLoadMatchesOracle so that one oracle case can be run
// alone.
func TestOracleLegacyNormalization(t *testing.T) {
	reports, err := filepath.Glob("../../testdata/*/want/report.json")
	if err != nil {
		t.Fatal(err)
	}
	legacy := 0
	for _, reportPath := range reports {
		report := readOracleReport(t, reportPath)
		if n, _ := report.dropped(); n > 0 && oracleLegacyRustHound(t, report.Collection.Metadata) {
			legacy++
		}
	}
	if legacy != legacyNormalizedCases {
		t.Errorf("%d report.json cases drop placeholders of unsupported RustHound-CE versions, want %d", legacy, legacyNormalizedCases)
	}
}

// oracleLegacyRustHound reports whether a file in the metadata section of a
// golden report.json was written by a RustHound-CE version that houndbrief
// does not support.
func oracleLegacyRustHound(t *testing.T, metadata map[string]jsontext.Value) bool {
	t.Helper()
	for path, raw := range metadata {
		var meta struct {
			CollectorVersion string `json:"collectorversion"`
		}
		if err := json.Unmarshal(raw, &meta); err != nil {
			t.Fatalf("metadata of %s: %v", path, err)
		}
		if strings.HasPrefix(meta.CollectorVersion, "RustHound-CE v") && !testSupportedRustHound(meta.CollectorVersion) {
			return true
		}
	}
	return false
}

// oracleDuplicate matches a bhq error.txt message for a duplicate
// ObjectIdentifier and captures the identifier and the paths of the two
// files, relative to the collection.
var oracleDuplicate = regexp.MustCompile(`^duplicate ObjectIdentifier (\S+) in input/(.+?) \([a-z]+\) and input/(.+?) \([a-z]+\); `)

// oracleSchema matches a bhq error.txt message for a container member of
// the wrong JSON type, and captures the path of the file and the member,
// such as AllowedToAct[0].ObjectIdentifier. Unlike its other messages, bhq
// writes the path relative to the collection, without "input/".
var oracleSchema = regexp.MustCompile(`^(.+?\.json): \S+: (\S+) must be [a-z]+ or null$`)

// oraclePointer converts a bhq member path, such as
// AllowedToAct[0].ObjectIdentifier, to a JSON pointer, such as
// /AllowedToAct/0/ObjectIdentifier.
func oraclePointer(member string) string {
	var b strings.Builder
	for part := range strings.SplitSeq(member, ".") {
		name, index, _ := strings.Cut(strings.TrimSuffix(part, "]"), "[")
		b.WriteString("/" + name)
		if index != "" {
			b.WriteString("/" + index)
		}
	}
	return b.String()
}

// typeRefusals are the error.txt cases that bhq rejects for a duplicate
// ObjectIdentifier, but that Load rejects first for a member of the wrong JSON
// type, which bhq does not check. Each maps to the path of the file and the
// JSON pointer of the member.
var typeRefusals = map[string]struct{ path, pointer string }{
	// The second entry of the pair has "admincount": 0. Collectors write a
	// bool.
	"refuse_ambiguous_or_nonempty_duplicates_bool_as_int": {"sample_groups.json", "/Properties/admincount"},
}

// TestLoadRejectsOracle checks that Load rejects every golden case whose
// error.txt reports a reason in scope: a bad envelope (invalid JSON or a bad
// meta field), a collection with no objects, a duplicate ObjectIdentifier or
// a container member of the wrong JSON type. A case in typeRefusals gives the
// type error instead of the duplicate.
func TestLoadRejectsOracle(t *testing.T) {
	errorFiles, err := filepath.Glob("../../testdata/*/want/error.txt")
	if err != nil {
		t.Fatal(err)
	}
	ran := 0
	refused := 0 // cases of typeRefusals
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
		case oracleDuplicate.MatchString(msg), oracleSchema.MatchString(msg):
			// want stays nil: the error is checked below.
		default:
			continue
		}
		ran++
		caseDir := filepath.Dir(filepath.Dir(errorPath))
		refusal, typeRefusal := typeRefusals[filepath.Base(caseDir)]
		if typeRefusal {
			refused++
		}
		t.Run(filepath.Base(caseDir), func(t *testing.T) {
			_, err := Load(os.DirFS(filepath.Join(caseDir, "input")))
			if err == nil {
				t.Fatalf("Load succeeded, want an error like %q", msg)
			}
			if typeRefusal {
				var semantic *json.SemanticError
				if !errors.As(err, &semantic) || !strings.HasPrefix(err.Error(), refusal.path+": ") ||
					string(semantic.JSONPointer) != refusal.pointer {
					t.Errorf("Load error = %q, want a *json.SemanticError for %s in %s", err, refusal.pointer, refusal.path)
				}
				return
			}
			if want != nil && !errors.Is(err, want) {
				t.Errorf("Load error = %q, want errors.Is(err, %v)", err, want)
			}
			if m := oracleParseError.FindStringSubmatch(msg); m != nil && !strings.Contains(err.Error(), m[1]) {
				t.Errorf("Load error = %q, want it to contain %q", err, m[1])
			}
			if m := oracleSchema.FindStringSubmatch(msg); m != nil {
				var semantic *json.SemanticError
				if !errors.As(err, &semantic) || !strings.HasPrefix(err.Error(), m[1]+": ") {
					t.Fatalf("Load error = %q, want one that begins with %q and wraps a *json.SemanticError", err, m[1]+": ")
				}
				if want := oraclePointer(m[2]); string(semantic.JSONPointer) != want {
					t.Errorf("JSONPointer = %q, want %q", semantic.JSONPointer, want)
				}
			}
			if m := oracleDuplicate.FindStringSubmatch(msg); m != nil {
				var dup *DuplicateError
				if !errors.As(err, &dup) {
					t.Fatalf("Load error = %q, want a *DuplicateError", err)
				}
				if dup.First.ObjectIdentifier != m[1] || dup.First.Path != m[2] || dup.Second.Path != m[3] {
					t.Errorf("DuplicateError = %s in %s and %s, want %s in %s and %s",
						dup.First.ObjectIdentifier, dup.First.Path, dup.Second.Path, m[1], m[2], m[3])
				}
			}
		})
	}
	if ran == 0 {
		t.Fatal("no in-scope error.txt case found under ../../testdata")
	}
	if refused != len(typeRefusals) {
		t.Errorf("found %d of the %d cases of typeRefusals", refused, len(typeRefusals))
	}
}
