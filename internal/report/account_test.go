package report_test

import (
	"encoding/json/jsontext"
	"testing"

	"github.com/free8ear/houndbrief/internal/collection"
	"github.com/free8ear/houndbrief/internal/report"
)

// account returns an object of type typ whose ObjectIdentifier is id and
// whose entry has the members in members, such as `"IsDeleted": true`.
func account(typ collection.Type, id, members string) collection.Object {
	return collection.Object{
		File:             collection.File{Type: typ, Path: "x_" + string(typ) + ".json"},
		ObjectIdentifier: id,
		Raw:              jsontext.Value(`{"ObjectIdentifier": "` + id + `", ` + members + `}`),
	}
}

func TestBuildASREPRoastable(t *testing.T) {
	const domain = "S-1-5-21-1-1-1"
	user := func(rid, members string) collection.Object {
		return account("users", domain+"-"+rid, members)
	}
	tests := []struct {
		name    string
		objects []collection.Object
		want    string
	}{
		{"no users", nil, `[]`},
		// Only true counts, and the order is the order of Objects.
		{"dontreqpreauth", []collection.Object{
			user("1101", `"Properties": {"samaccountname": "bob", "dontreqpreauth": true}`),
			user("1102", `"Properties": {"samaccountname": "alice", "dontreqpreauth": false}`),
			user("1103", `"Properties": {"samaccountname": "carol"}`),
			user("1104", `"Properties": {"samaccountname": "dave", "dontreqpreauth": null}`),
			user("1105", `"Properties": null`),
			// Member names are case-sensitive, so this is another member.
			user("1106", `"Properties": {"samaccountname": "erin", "DontReqPreauth": true}`),
			user("1100", `"Properties": {"samaccountname": "amy", "dontreqpreauth": true}`),
		}, `["bob", "amy"]`},
		{"deleted user", []collection.Object{
			user("1101", `"IsDeleted": true, "Properties": {"samaccountname": "bob", "dontreqpreauth": true}`),
			user("1102", `"IsDeleted": false, "Properties": {"samaccountname": "amy", "dontreqpreauth": true}`),
		}, `["amy"]`},
		// The name is the one that the graph package gives: samaccountname,
		// or else name, or else the ObjectIdentifier. An empty string counts
		// as missing.
		{"name", []collection.Object{
			user("1101", `"Properties": {"name": "FRANK@TEST.LOCAL", "dontreqpreauth": true}`),
			user("1102", `"Properties": {"samaccountname": "", "name": "GINA@TEST.LOCAL", "dontreqpreauth": true}`),
			user("1103", `"Properties": {"dontreqpreauth": true}`),
		}, `["FRANK@TEST.LOCAL", "GINA@TEST.LOCAL", "S-1-5-21-1-1-1-1103"]`},
		// Only users count.
		{"other types", []collection.Object{
			account("computers", domain+"-1000", `"Properties": {"samaccountname": "WS01$", "dontreqpreauth": true}`),
			account("groups", domain+"-512", `"Properties": {"samaccountname": "Domain Admins", "dontreqpreauth": true}`),
			account("domains", domain, `"Properties": {"name": "TEST.LOCAL", "dontreqpreauth": true}`),
		}, `[]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := section(t, report.Build(collection.Collection{Objects: tt.objects}), "asreproastable")
			for _, d := range diffJSON("asreproastable", got, decode(t, tt.want)) {
				t.Error(d)
			}
		})
	}
}

// TestBuildASREPRoastableMatchesOracle compares the asreproastable member of
// each golden report.json with Build.
func TestBuildASREPRoastableMatchesOracle(t *testing.T) {
	forEachGolden(t, func(t *testing.T, c collection.Collection, want map[string]any) {
		got := section(t, report.Build(c), "asreproastable")
		for _, d := range diffJSON("asreproastable", got, want["asreproastable"]) {
			t.Error(d)
		}
	})
}
