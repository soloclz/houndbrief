package graph_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/soloclz/houndbrief/internal/collection"
	"github.com/soloclz/houndbrief/internal/graph"
)

// load returns the Graph of a collection whose files are given as path to
// content.
func load(t *testing.T, files map[string]string) *graph.Graph {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, content := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(content)}
	}
	c, err := collection.Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	return graph.New(c)
}

func TestGraph(t *testing.T) {
	g := load(t, map[string]string{
		"t_users.json": `[
			{"ObjectIdentifier": "S-1-5-21-1-1-1-1101", "Properties": {"samaccountname": "alice", "name": "ALICE@TEST.LOCAL"}},
			{"ObjectIdentifier": "S-1-5-21-1-1-1-1102", "Properties": {"samaccountname": "", "name": "BOB@TEST.LOCAL"}, "IsDeleted": true},
			{"ObjectIdentifier": "S-1-5-21-1-1-1-1103", "Properties": {"samaccountname": "carol"}, "IsDeleted": false},
			{"ObjectIdentifier": "S-1-5-21-1-1-1-1104", "Properties": {"name": "", "samaccountname": null}},
			{"ObjectIdentifier": "S-1-5-21-1-1-1-1105", "Properties": null, "IsDeleted": null}
		]`,
		"sub/t_groups.json": `{"meta": {"type": "groups", "count": 1, "version": 6}, "data": [
			{"ObjectIdentifier": "S-1-5-21-1-1-1-512", "Properties": {"samaccountname": "Domain Admins", "name": "DOMAIN ADMINS@TEST.LOCAL"}}
		]}`,
	})

	tests := []struct {
		id        string
		path      string
		typ       collection.Type
		name      string // samaccountname, then name, then the ObjectIdentifier
		qualified string // name, then the same as name
		deleted   bool
	}{
		{"S-1-5-21-1-1-1-1101", "t_users.json", "users", "alice", "ALICE@TEST.LOCAL", false},
		// An empty string counts as missing.
		{"S-1-5-21-1-1-1-1102", "t_users.json", "users", "BOB@TEST.LOCAL", "BOB@TEST.LOCAL", true},
		{"S-1-5-21-1-1-1-1103", "t_users.json", "users", "carol", "carol", false},
		{"S-1-5-21-1-1-1-1104", "t_users.json", "users", "S-1-5-21-1-1-1-1104", "S-1-5-21-1-1-1-1104", false},
		{"S-1-5-21-1-1-1-1105", "t_users.json", "users", "S-1-5-21-1-1-1-1105", "S-1-5-21-1-1-1-1105", false},
		{"S-1-5-21-1-1-1-512", "sub/t_groups.json", "groups", "Domain Admins", "DOMAIN ADMINS@TEST.LOCAL", false},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			object, ok := g.Object(tt.id)
			if !ok {
				t.Fatalf("Object(%q) not found", tt.id)
			}
			if object.ObjectIdentifier != tt.id || object.Path != tt.path || !strings.Contains(string(object.Raw), tt.id) {
				t.Errorf("Object(%q) = %s in %q, want the entry in %q", tt.id, object.Raw, object.Path, tt.path)
			}
			if got := g.Type(tt.id); got != tt.typ {
				t.Errorf("Type = %q, want %q", got, tt.typ)
			}
			if got := g.Name(tt.id); got != tt.name {
				t.Errorf("Name = %q, want %q", got, tt.name)
			}
			if got := g.QualifiedName(tt.id); got != tt.qualified {
				t.Errorf("QualifiedName = %q, want %q", got, tt.qualified)
			}
			if got := g.Deleted(tt.id); got != tt.deleted {
				t.Errorf("Deleted = %v, want %v", got, tt.deleted)
			}
		})
	}

	// An ACE or a membership can name a principal that is not in the
	// collection.
	t.Run("not in the collection", func(t *testing.T) {
		const id = "S-1-5-21-9-9-9-1000"
		if object, ok := g.Object(id); ok {
			t.Errorf("Object(%q) = %+v, want not found", id, object)
		}
		if got := g.Type(id); got != "" {
			t.Errorf("Type = %q, want %q", got, "")
		}
		if got := g.Name(id); got != id {
			t.Errorf("Name = %q, want %q", got, id)
		}
		if got := g.QualifiedName(id); got != id {
			t.Errorf("QualifiedName = %q, want %q", got, id)
		}
		if g.Deleted(id) {
			t.Error("Deleted = true, want false")
		}
	})
}

// reportKinds maps the type of an object to the kind that report.json
// writes for it. An object that is not in the collection has the type "".
var reportKinds = map[collection.Type]string{
	"users": "user", "groups": "group", "computers": "computer", "domains": "domain",
	"gpos": "gpo", "ous": "ou", "containers": "container",
	"enterprisecas": "enterpriseca", "rootcas": "rootca", "aiacas": "aiaca",
	"ntauthstores": "ntauthstore", "certtemplates": "certtemplate", "issuancepolicies": "issuancepolicy",
	"": "?",
}

// reportKind returns the kind that report.json writes for an object of type
// typ.
func reportKind(typ collection.Type) string {
	if kind, ok := reportKinds[typ]; ok {
		return kind
	}
	return fmt.Sprintf("(no kind for type %q)", typ)
}

func TestGraphType(t *testing.T) {
	files := map[string]string{}
	for typ := range reportKinds {
		if typ != "" {
			files["t_"+string(typ)+".json"] = fmt.Sprintf(`[{"ObjectIdentifier": "ID-%s"}]`, typ)
		}
	}
	g := load(t, files)
	for typ := range reportKinds {
		if typ == "" {
			continue
		}
		if got := g.Type("ID-" + string(typ)); got != typ {
			t.Errorf("Type of an object in a %s file = %q, want %q", typ, got, typ)
		}
	}
}

// legacyCases is the number of golden report.json cases that Load rejects,
// because houndbrief does not support their RustHound-CE version. The
// collection package checks them.
const legacyCases = 28

// typeRefusedCases is the number of golden report.json cases that Load
// rejects for a member of the wrong JSON type, which bhq does not check. The
// collection tests name the cases.
const typeRefusedCases = 1

// An oracleCase is a golden collection that Load accepts, with its
// report.json decoded into JSON values.
type oracleCase struct {
	name   string
	c      collection.Collection
	report map[string]any
}

// loadOracleCases loads every golden case that has a report.json. It
// skips the legacyCases cases that Load rejects as duplicates and the
// typeRefusedCases cases that Load rejects for a member of the wrong JSON
// type, and checks their numbers.
func loadOracleCases(t *testing.T) []oracleCase {
	t.Helper()
	reports, err := filepath.Glob("../../testdata/*/want/report.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []oracleCase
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
		if err != nil {
			t.Fatalf("%s: Load unexpected error: %v", dir, err)
		}
		raw, err := os.ReadFile(reportPath)
		if err != nil {
			t.Fatal(err)
		}
		var report map[string]any
		if err := json.Unmarshal(raw, &report); err != nil {
			t.Fatalf("%s: %v", reportPath, err)
		}
		cases = append(cases, oracleCase{filepath.Base(dir), c, report})
	}
	if legacy != legacyCases {
		t.Errorf("Load rejects %d report.json cases as duplicates, want %d", legacy, legacyCases)
	}
	if typeRefused != typeRefusedCases {
		t.Errorf("Load rejects %d report.json cases for a member of the wrong JSON type, want %d", typeRefused, typeRefusedCases)
	}
	return cases
}

// TestGraphMatchesOracle compares the Graph of each golden collection with
// the names, kinds and states that report.json gives for object references:
//   - every {"id", "name", "kind", "resolved"} object gives the
//     QualifiedName and Type of id, and whether the Graph has it;
//   - each recorded_edges row gives the Name, Type and Deleted state of
//     from_id and to_id, and whether the Graph has them;
//   - each targets row gives the Name and Type of id.
//
// report.json writes a type as a kind, as reportKinds gives it.
//
// It also checks that the Graph holds the kept record of each RustHound-CE
// placeholder that Load dropped, and not the placeholder.
func TestGraphMatchesOracle(t *testing.T) {
	for _, tc := range loadOracleCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			g := graph.New(tc.c)
			check := oracleChecker{t: t, g: g}

			for _, p := range tc.c.Placeholders {
				i := slices.IndexFunc(tc.c.Objects, func(o collection.Object) bool {
					return o.ObjectIdentifier == p.ObjectIdentifier
				})
				got, ok := g.Object(p.ObjectIdentifier)
				if i < 0 || !ok || !bytes.Equal(got.Raw, tc.c.Objects[i].Raw) {
					t.Errorf("Object(%q) = %s, want the kept record, not the placeholder", p.ObjectIdentifier, got.Raw)
				}
			}

			check.refs("", tc.report)
			report := tc.report
			for i, row := range list(report["recorded_edges"]) {
				row := row.(map[string]any)
				for _, end := range []string{"from", "to"} {
					where := fmt.Sprintf("recorded_edges[%d].%s", i, end)
					id := row[end+"_id"].(string)
					check.equal(where, "Name", id, g.Name(id), row[end])
					check.equal(where, "Type", id, reportKind(g.Type(id)), row[end+"_kind"])
					check.equal(where, "Deleted", id, g.Deleted(id), row[end+"_deleted"])
					_, ok := g.Object(id)
					check.equal(where, "Object found", id, ok, row[end+"_resolved"])
				}
			}
			for i, row := range list(report["targets"]) {
				row := row.(map[string]any)
				where := fmt.Sprintf("targets[%d]", i)
				id := row["id"].(string)
				check.equal(where, "Name", id, g.Name(id), row["name"])
				check.equal(where, "Type", id, reportKind(g.Type(id)), row["kind"])
			}
		})
	}
}

// list returns v as a JSON array, or nil if v is not one.
func list(v any) []any {
	a, _ := v.([]any)
	return a
}

// maxOracleErrors is the number of mismatches that one oracle case reports
// before it stops.
const maxOracleErrors = 10

// An oracleChecker compares Graph results with values of a golden report.
type oracleChecker struct {
	t      *testing.T
	g      *graph.Graph
	errors int
}

// equal reports an error if got, the result of method for id, differs from
// want, the value at where in report.json.
func (c *oracleChecker) equal(where, method, id string, got, want any) {
	c.t.Helper()
	if got == want {
		return
	}
	c.t.Errorf("%s: %s(%q) = %#v, report.json has %#v", where, method, id, got, want)
	c.errors++
	if c.errors >= maxOracleErrors {
		c.t.Fatalf("stopping after %d mismatches", c.errors)
	}
}

// refs checks every object reference in v, a decoded part of report.json at
// the path where.
func (c *oracleChecker) refs(where string, v any) {
	c.t.Helper()
	switch v := v.(type) {
	case map[string]any:
		// A reference whose id is null stands for a member that the entry
		// does not have, such as a CA without HostingComputer. It is not a
		// Graph lookup.
		if id, ok := v["id"].(string); ok && isRef(v) {
			c.equal(where, "QualifiedName", id, c.g.QualifiedName(id), v["name"])
			c.equal(where, "Type", id, reportKind(c.g.Type(id)), v["kind"])
			_, ok := c.g.Object(id)
			c.equal(where, "Object found", id, ok, v["resolved"])
		}
		for key, value := range v {
			c.refs(where+"."+key, value)
		}
	case []any:
		for i, value := range v {
			c.refs(fmt.Sprintf("%s[%d]", where, i), value)
		}
	}
}

// isRef reports whether m is an object reference of report.json, which
// has exactly the members id, name, kind and resolved.
func isRef(m map[string]any) bool {
	if len(m) != 4 {
		return false
	}
	for _, key := range []string{"id", "name", "kind", "resolved"} {
		if _, ok := m[key]; !ok {
			return false
		}
	}
	return true
}
