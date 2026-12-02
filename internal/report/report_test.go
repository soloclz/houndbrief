package report_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/soloclz/houndbrief/internal/collection"
	"github.com/soloclz/houndbrief/internal/report"
)

// section returns the member name of the JSON encoding of r, decoded into
// JSON values.
func section(t *testing.T, r report.Report, name string) any {
	t.Helper()
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("json.Marshal(Build(...)): %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Marshal(Build(...)) is not a JSON object: %v\n%s", err, raw)
	}
	value, ok := decoded[name]
	if !ok {
		t.Fatalf("json.Marshal(Build(...)) has no %q member:\n%s", name, raw)
	}
	return value
}

// decode returns the JSON values of s.
func decode(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestBuildCollection(t *testing.T) {
	users := collection.File{Type: "users", Path: "a/x_users.json"}
	groups := collection.File{Type: "groups", Path: "x_groups.json"}
	entries := func(n int) []jsontext.Value {
		return slices.Repeat([]jsontext.Value{jsontext.Value(`{}`)}, n)
	}
	c := collection.Collection{
		Files: []collection.ParsedFile{
			{File: users, Envelope: collection.Envelope{
				Meta: &collection.Meta{
					Type:             new(collection.Type("users")),
					Count:            new(uint64(2)),
					Version:          new(uint64(6)),
					Methods:          new(uint64(0)),
					CollectorVersion: new("RustHound-CE v2.5.20"),
				},
				Data: entries(2),
			}},
			// A meta object without members.
			{File: collection.File{Type: "users", Path: "b_users.json"},
				Envelope: collection.Envelope{Meta: &collection.Meta{}, Data: entries(0)}},
			// No meta object. The file has two entries, but one is a
			// placeholder.
			{File: groups, Envelope: collection.Envelope{Data: entries(2)}},
			{File: collection.File{Type: "gpos", Path: "x_gpos.json"}, Envelope: collection.Envelope{Data: entries(0)}},
		},
		Unhandled: []string{"a.json", "a/b.json", "z.json"},
		Objects: []collection.Object{
			{File: users, ObjectIdentifier: "S-1-5-21-1-1-1-1101", Raw: jsontext.Value(`{"ObjectIdentifier": "S-1-5-21-1-1-1-1101"}`)},
			{File: users, ObjectIdentifier: "S-1-5-21-1-1-1-1102", Raw: jsontext.Value(`{"ObjectIdentifier": "S-1-5-21-1-1-1-1102"}`)},
			{File: groups, ObjectIdentifier: "S-1-5-21-1-1-1-512", Raw: jsontext.Value(`{"ObjectIdentifier": "S-1-5-21-1-1-1-512"}`)},
		},
		Placeholders: []collection.Object{
			{File: groups, ObjectIdentifier: "S-1-5-21-1-1-1-512", Raw: jsontext.Value(`{"ObjectIdentifier": "S-1-5-21-1-1-1-512"}`)},
		},
	}
	tests := []struct {
		name string
		c    collection.Collection
		want string
	}{
		{"collection", c, `{
			"users": 2, "groups": 1, "computers": 0,
			"files": {"users": 2, "groups": 1, "gpos": 1},
			"metadata": {
				"a/x_users.json": {"type": "users", "count": 2, "version": 6, "methods": 0, "collectorversion": "RustHound-CE v2.5.20"},
				"b_users.json": {}
			},
			"unhandled": ["a.json", "a/b.json", "z.json"]
		}`},
		// Empty members are written as empty JSON objects and arrays, not null.
		{"empty", collection.Collection{}, `{
			"users": 0, "groups": 0, "computers": 0, "files": {}, "metadata": {}, "unhandled": []
		}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := section(t, report.Build(tt.c), "collection")
			for _, d := range diffJSON("collection", got, decode(t, tt.want)) {
				t.Error(d)
			}
		})
	}
}

// legacyCases is the number of golden report.json cases that Load rejects,
// because houndbrief does not support their RustHound-CE version.
const legacyCases = 28

// typeRefusedCases is the number of golden report.json cases that Load
// rejects for a member of the wrong JSON type, which bhq does not check. The
// collection tests name the cases.
const typeRefusedCases = 1

// forEachGolden runs check as a subtest for each golden report.json case that
// Load accepts, with the collection of the case and the decoded report.json.
// It checks that Load rejects legacyCases of the cases as duplicates and
// typeRefusedCases of the cases for a member of the wrong JSON type.
func forEachGolden(t *testing.T, check func(t *testing.T, c collection.Collection, want map[string]any)) {
	t.Helper()
	reports, err := filepath.Glob("../../testdata/*/want/report.json")
	if err != nil {
		t.Fatal(err)
	}
	legacy, typeRefused := 0, 0
	for _, reportPath := range reports {
		dir := filepath.Dir(filepath.Dir(reportPath))
		c, err := collection.Load(os.DirFS(filepath.Join(dir, "input")))
		var dup *collection.DuplicateError
		if errors.As(err, &dup) {
			legacy++
			continue
		}
		var semantic *json.SemanticError
		if errors.As(err, &semantic) {
			typeRefused++
			continue
		}
		t.Run(filepath.Base(dir), func(t *testing.T) {
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			raw, err := os.ReadFile(reportPath)
			if err != nil {
				t.Fatal(err)
			}
			var want map[string]any
			if err := json.Unmarshal(raw, &want); err != nil {
				t.Fatal(err)
			}
			check(t, c, want)
		})
	}
	if legacy != legacyCases {
		t.Errorf("Load rejects %d report.json cases as duplicates, want %d", legacy, legacyCases)
	}
	if typeRefused != typeRefusedCases {
		t.Errorf("Load rejects %d report.json cases for a member of the wrong JSON type, want %d", typeRefused, typeRefusedCases)
	}
}

// TestBuildMembers checks that the report has no analysis member. The
// warnings are a member of the report, and the scope of the analyses is in
// the documentation.
func TestBuildMembers(t *testing.T) {
	raw, err := json.Marshal(report.Build(collection.Collection{}))
	if err != nil {
		t.Fatal(err)
	}
	var members map[string]jsontext.Value
	if err := json.Unmarshal(raw, &members); err != nil {
		t.Fatal(err)
	}
	if _, ok := members["analysis"]; ok {
		t.Errorf("the report has an analysis member:\n%s", raw)
	}
	if got := string(members["warnings"]); !strings.HasPrefix(got, "[") {
		t.Errorf("warnings = %s, want a JSON array", got)
	}
}

// TestBuildCollectionMatchesOracle compares the collection member of each
// golden report.json with Build. local_collections is not compared, because
// houndbrief does not read local groups yet. JSON values are compared, and
// member names follow houndbrief.
func TestBuildCollectionMatchesOracle(t *testing.T) {
	forEachGolden(t, func(t *testing.T, c collection.Collection, want map[string]any) {
		wantCollection := want["collection"].(map[string]any)
		delete(wantCollection, "local_collections")
		// houndbrief names the unhandled_files member of bhq unhandled.
		wantCollection["unhandled"] = wantCollection["unhandled_files"]
		delete(wantCollection, "unhandled_files")

		got := section(t, report.Build(c), "collection")
		for _, d := range diffJSON("collection", got, wantCollection) {
			t.Error(d)
		}
	})
}

// diffJSON returns one line for each difference between the JSON values got
// and want, named by their path from where.
func diffJSON(where string, got, want any) []string {
	if reflect.DeepEqual(got, want) {
		return nil
	}
	switch want := want.(type) {
	case map[string]any:
		got, ok := got.(map[string]any)
		if !ok {
			break
		}
		var diffs []string
		for key, w := range want {
			g, ok := got[key]
			if !ok {
				diffs = append(diffs, fmt.Sprintf("%s.%s is missing, want %s", where, key, format(w)))
				continue
			}
			diffs = append(diffs, diffJSON(where+"."+key, g, w)...)
		}
		for key, g := range got {
			if _, ok := want[key]; !ok {
				diffs = append(diffs, fmt.Sprintf("%s.%s = %s, want no member", where, key, format(g)))
			}
		}
		slices.Sort(diffs)
		return diffs
	case []any:
		got, ok := got.([]any)
		if !ok || len(got) != len(want) {
			break
		}
		var diffs []string
		for i := range want {
			diffs = append(diffs, diffJSON(fmt.Sprintf("%s[%d]", where, i), got[i], want[i])...)
		}
		return diffs
	}
	return []string{fmt.Sprintf("%s = %s, want %s", where, format(got), format(want))}
}

// format returns v as JSON text.
func format(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%#v", v)
	}
	return string(b)
}
