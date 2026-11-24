package collection

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// parseOne stores content at path in a MapFS and parses it as a file of type t.
func parseOne(t *testing.T, path string, typ Type, content string) (Envelope, error) {
	t.Helper()
	fsys := fstest.MapFS{path: &fstest.MapFile{Data: []byte(content)}}
	return Parse(fsys, File{Type: typ, Path: path})
}

// metaJSON returns m marshalled to JSON, or "" when m is nil.
func metaJSON(t *testing.T, m *Meta) string {
	t.Helper()
	if m == nil {
		return ""
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("json.Marshal(Meta) error: %v", err)
	}
	return string(b)
}

// sameJSON reports whether the JSON objects a and b have the same members,
// in any order. Numbers are compared by their text: decoded as float64,
// two different integers above 2^53 would compare equal, and a changed bit
// in meta.methods would go unnoticed.
func sameJSON(t *testing.T, a, b string) bool {
	t.Helper()
	var ma, mb map[string]jsontext.Value
	if err := json.Unmarshal([]byte(a), &ma); err != nil {
		t.Fatalf("decode %q: %v", a, err)
	}
	if err := json.Unmarshal([]byte(b), &mb); err != nil {
		t.Fatalf("decode %q: %v", b, err)
	}
	return maps.EqualFunc(ma, mb, func(va, vb jsontext.Value) bool {
		if va.Kind() == jsontext.KindNumber || vb.Kind() == jsontext.KindNumber {
			return string(va) == string(vb)
		}
		var xa, xb any
		if err := json.Unmarshal(va, &xa); err != nil {
			t.Fatalf("decode %s: %v", va, err)
		}
		if err := json.Unmarshal(vb, &xb); err != nil {
			t.Fatalf("decode %s: %v", vb, err)
		}
		return reflect.DeepEqual(xa, xb)
	})
}

// mentions reports whether msg names field, either as "meta.count" or as
// the JSON Pointer "/meta/count" that json/v2 errors use.
func mentions(msg, field string) bool {
	return strings.Contains(msg, field) ||
		strings.Contains(msg, "/"+strings.ReplaceAll(field, ".", "/"))
}

func TestParse(t *testing.T) {
	tests := []struct {
		name     string
		typ      Type     // file type; "" means "users"
		content  string   // file content
		wantMeta string   // expected Meta as JSON; "" means Meta is nil
		wantData []string // expected data entries, verbatim
	}{
		{
			name:     "object with data and meta",
			content:  `{"data":[{"ObjectIdentifier":"S-1"}],"meta":{"type":"users","count":1,"version":6,"methods":521,"collectorversion":"2.5.0"}}`,
			wantMeta: `{"type":"users","count":1,"version":6,"methods":521,"collectorversion":"2.5.0"}`,
			wantData: []string{`{"ObjectIdentifier":"S-1"}`},
		},
		{
			name:     "object without meta",
			content:  `{"data":[{"a":1},{"b":2}]}`,
			wantData: []string{`{"a":1}`, `{"b":2}`},
		},
		{
			name:     "bare array",
			content:  `[{"a":1},{"b":2}]`,
			wantData: []string{`{"a":1}`, `{"b":2}`},
		},
		{
			// Emptiness is a collection-level check (M1.3), not a file-level one.
			name:    "empty data",
			content: `{"data":[]}`,
		},
		{
			name:    "empty bare array",
			content: `[]`,
		},
		{
			name:     "empty meta is kept",
			content:  `{"data":[],"meta":{}}`,
			wantMeta: `{}`,
		},
		{
			name:     "only the meta fields present in the file are kept",
			content:  `{"data":[],"meta":{"version":5}}`,
			wantMeta: `{"version":5}`,
		},
		{
			name:     "zero numbers and empty strings are present, not absent",
			content:  `{"data":[],"meta":{"count":0,"methods":0,"collectorversion":""}}`,
			wantMeta: `{"count":0,"methods":0,"collectorversion":""}`,
		},
		{
			name:     "a null meta field counts as absent",
			content:  `{"data":[],"meta":{"count":null,"version":6}}`,
			wantMeta: `{"version":6}`,
		},
		{
			name:    "a null meta counts as absent",
			content: `{"data":[],"meta":null}`,
		},
		{
			name:     "unknown keys are ignored",
			content:  `{"data":[],"meta":{"type":"users","extra":1},"other":true}`,
			wantMeta: `{"type":"users"}`,
		},
		{
			name:     "meta.type matches the file type",
			typ:      "groups",
			content:  `{"data":[],"meta":{"type":"groups"}}`,
			wantMeta: `{"type":"groups"}`,
		},
		{
			name:     "meta.count matches the data length",
			content:  `{"data":[{"a":1},{"b":2}],"meta":{"count":2}}`,
			wantMeta: `{"count":2}`,
			wantData: []string{`{"a":1}`, `{"b":2}`},
		},
		{
			name:     "a leading UTF-8 byte order mark is skipped",
			content:  "\xef\xbb\xbf" + `{"data":[{"a":1}]}`,
			wantData: []string{`{"a":1}`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			typ := cmp.Or(tt.typ, "users")
			got, err := parseOne(t, "sub/t_users.json", typ, tt.content)
			if err != nil {
				t.Fatalf("Parse(%q) unexpected error: %v", tt.content, err)
			}
			if gotMeta := metaJSON(t, got.Meta); (gotMeta == "") != (tt.wantMeta == "") ||
				(gotMeta != "" && !sameJSON(t, gotMeta, tt.wantMeta)) {
				t.Errorf("Parse(%q).Meta as JSON = %q, want %q", tt.content, gotMeta, tt.wantMeta)
			}
			var gotData []string
			for _, v := range got.Data {
				gotData = append(gotData, string(v))
			}
			if !reflect.DeepEqual(gotData, tt.wantData) {
				t.Errorf("Parse(%q).Data = %q, want %q", tt.content, gotData, tt.wantData)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	const path = "sub/t_users.json"
	tests := []struct {
		name    string
		content string
		field   string // field the error must name; "" means no field is required
		syntax  bool   // the error must wrap a *jsontext.SyntacticError
	}{
		{name: "invalid JSON", content: `{not-json`, syntax: true},
		{name: "truncated JSON", content: `{"data":[`, syntax: true},
		{name: "text after the JSON value", content: `{"data":[]} x`, syntax: true},
		{name: "duplicate key", content: `{"data":[],"data":[]}`, syntax: true},
		// A collector that dies mid-run can leave an empty file behind.
		{name: "empty file", content: ``, syntax: true},
		{name: "not JSON at all", content: `x`, syntax: true},
		{name: "truncated literal", content: `nul`, syntax: true},
		{name: "top level is a number", content: `5`},
		{name: "top level is a string", content: `"users"`},
		{name: "top level is null", content: `null`},
		{name: "object without data", content: `{"meta":{}}`, field: "data"},
		{name: "data is null", content: `{"data":null}`, field: "data"},
		{name: "keys are case-sensitive", content: `{"Data":[]}`, field: "data"},
		{name: "data is not an array", content: `{"data":{}}`, field: "data"},
		{name: "meta is not an object", content: `{"data":[],"meta":[]}`, field: "meta"},
		{name: "meta.type differs from the file type", content: `{"data":[],"meta":{"type":"groups"}}`, field: "meta.type"},
		{name: "meta.type is not a string", content: `{"data":[],"meta":{"type":5}}`, field: "meta.type"},
		{name: "meta.count is a boolean", content: `{"data":[],"meta":{"count":true}}`, field: "meta.count"},
		{name: "meta.count is a string", content: `{"data":[],"meta":{"count":"0"}}`, field: "meta.count"},
		{name: "meta.count is negative", content: `{"data":[],"meta":{"count":-1}}`, field: "meta.count"},
		{name: "meta.count is not a whole number", content: `{"data":[],"meta":{"count":1.5}}`, field: "meta.count"},
		{name: "meta.count differs from the data length", content: `{"data":[{"a":1}],"meta":{"count":2}}`, field: "meta.count"},
		{name: "meta.version is a string", content: `{"data":[],"meta":{"version":"6"}}`, field: "meta.version"},
		{name: "meta.version is negative", content: `{"data":[],"meta":{"version":-1}}`, field: "meta.version"},
		{name: "meta.methods is negative", content: `{"data":[],"meta":{"methods":-1}}`, field: "meta.methods"},
		{name: "meta.methods is an array", content: `{"data":[],"meta":{"methods":[]}}`, field: "meta.methods"},
		{name: "meta.collectorversion is not a string", content: `{"data":[],"meta":{"collectorversion":[]}}`, field: "meta.collectorversion"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseOne(t, path, "users", tt.content)
			if err == nil {
				t.Fatalf("Parse(%q) = %+v, want an error", tt.content, got)
			}
			msg := err.Error()
			if !strings.Contains(msg, path) {
				t.Errorf("Parse(%q) error = %q, want it to contain the path %q", tt.content, msg, path)
			}
			if tt.field != "" && !mentions(msg, tt.field) {
				t.Errorf("Parse(%q) error = %q, want it to name %s", tt.content, msg, tt.field)
			}
			var syntaxErr *jsontext.SyntacticError
			if tt.syntax && !errors.As(err, &syntaxErr) {
				t.Errorf("Parse(%q) error = %q, want it to wrap a *jsontext.SyntacticError", tt.content, msg)
			}
		})
	}
}

func TestParseMissingFile(t *testing.T) {
	_, err := Parse(fstest.MapFS{}, File{Type: "users", Path: "t_users.json"})
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Parse of a missing file error = %v, want it to wrap fs.ErrNotExist", err)
	}
}

// TestParseMatchesOracle parses every file of every accepted golden case and
// checks the result against collection.metadata in report.json.
func TestParseMatchesOracle(t *testing.T) {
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
					Metadata map[string]jsontext.Value `json:"metadata"`
				} `json:"collection"`
			}
			if err := json.Unmarshal(raw, &report); err != nil {
				t.Fatalf("%s: %v", reportPath, err)
			}

			fsys := os.DirFS(filepath.Join(caseDir, "input"))
			listing, err := Find(fsys)
			if err != nil {
				t.Fatalf("Find unexpected error: %v", err)
			}
			gotMeta := map[string]string{}
			for _, f := range listing.Files {
				env, err := Parse(fsys, f)
				if err != nil {
					t.Errorf("Parse(%s) unexpected error: %v", f.Path, err)
					continue
				}
				if env.Meta != nil {
					gotMeta[f.Path] = metaJSON(t, env.Meta)
				}
			}
			for p, want := range report.Collection.Metadata {
				got, ok := gotMeta[p]
				if !ok {
					t.Errorf("%s: Meta is nil, want %s", p, want)
				} else if !sameJSON(t, got, string(want)) {
					t.Errorf("%s: Meta as JSON = %s, want %s", p, got, want)
				}
			}
			for p, got := range gotMeta {
				if _, ok := report.Collection.Metadata[p]; !ok {
					t.Errorf("%s: Meta as JSON = %s, want nil", p, got)
				}
			}
		})
	}
}

// oracleParseError matches the error.txt lines that belong to a single file's
// envelope and captures the path, the field and the kind of reason:
//
//	input/<path>: meta.<field> must be ...      the value has the wrong JSON type or range
//	input/<path>: meta.<field> does not match ... the value disagrees with the file
//	input/<path>: invalid JSON ...
var oracleParseError = regexp.MustCompile(`^input/(.+?): (?:(meta\.[a-z]+) (must be|does not match)|invalid JSON)`)

// TestParseRejectsOracle checks that every golden case rejected for a bad
// envelope is rejected by Parse for the same file, the same field and the
// same kind of reason. A wrong JSON type or range is reported by json/v2 as a
// *json.SemanticError; a mismatch is detected after decoding, so its error
// wraps neither a SemanticError nor a SyntacticError.
func TestParseRejectsOracle(t *testing.T) {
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
		m := oracleParseError.FindStringSubmatch(string(raw))
		if m == nil {
			continue
		}
		ran++
		path, field, reason := m[1], m[2], m[3]
		caseDir := filepath.Dir(filepath.Dir(errorPath))
		t.Run(filepath.Base(caseDir), func(t *testing.T) {
			fsys := os.DirFS(filepath.Join(caseDir, "input"))
			listing, err := Find(fsys)
			if err != nil {
				t.Fatalf("Find unexpected error: %v", err)
			}
			i := slices.IndexFunc(listing.Files, func(f File) bool { return f.Path == path })
			if i < 0 {
				t.Fatalf("Find did not list %s", path)
			}
			_, err = Parse(fsys, listing.Files[i])
			if err == nil {
				t.Fatalf("Parse(%s) succeeded, want an error like %q", path, strings.TrimSpace(string(raw)))
			}
			msg := err.Error()
			if !strings.Contains(msg, path) {
				t.Errorf("Parse(%s) error = %q, want it to contain the path", path, msg)
			}
			var syntaxErr *jsontext.SyntacticError
			var semanticErr *json.SemanticError
			isSyntax, isSemantic := errors.As(err, &syntaxErr), errors.As(err, &semanticErr)
			if field == "" {
				if !isSyntax {
					t.Errorf("Parse(%s) error = %q, want it to wrap a *jsontext.SyntacticError", path, msg)
				}
				return
			}
			if !mentions(msg, field) {
				t.Errorf("Parse(%s) error = %q, want it to name %s", path, msg, field)
			}
			switch reason {
			case "must be":
				if !isSemantic {
					t.Errorf("Parse(%s) error = %q, want a type or range error that wraps a *json.SemanticError", path, msg)
				}
			case "does not match":
				if isSemantic || isSyntax {
					t.Errorf("Parse(%s) error = %q, want a mismatch error, not a JSON decoding error", path, msg)
				}
			}
		})
	}
	if ran == 0 {
		t.Fatal("no envelope error.txt case found under ../../testdata")
	}
}
