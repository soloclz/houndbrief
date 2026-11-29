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

// testDomain is the domain SID of the test objects.
const testDomain = "S-1-5-21-1-1-1"

// user returns a user object whose SID has the RID rid in testDomain and whose
// entry has the members in members.
func user(rid, members string) collection.Object {
	return account("users", testDomain+"-"+rid, members)
}

func TestBuildASREPRoastable(t *testing.T) {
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
			account("computers", testDomain+"-1000", `"Properties": {"samaccountname": "WS01$", "dontreqpreauth": true}`),
			account("groups", testDomain+"-512", `"Properties": {"samaccountname": "Domain Admins", "dontreqpreauth": true}`),
			account("domains", testDomain, `"Properties": {"name": "TEST.LOCAL", "dontreqpreauth": true}`),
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

func TestBuildKerberoastable(t *testing.T) {
	tests := []struct {
		name    string
		objects []collection.Object
		want    string
	}{
		{"no users", nil, `[]`},
		// Only a true hasspn counts, and the order is the order of Objects.
		{"hasspn", []collection.Object{
			user("1101", `"Properties": {"samaccountname": "svc_sql", "hasspn": true, `+
				`"serviceprincipalnames": ["MSSQLSvc/db.test.local:1433"], "admincount": true, "enabled": true, "pwdlastset": 1700000000}`),
			user("1102", `"Properties": {"samaccountname": "alice", "hasspn": false, "serviceprincipalnames": ["HTTP/web.test.local"]}`),
			user("1103", `"Properties": {"samaccountname": "bob", "serviceprincipalnames": ["HTTP/web.test.local"]}`),
			user("1104", `"Properties": {"samaccountname": "carol", "hasspn": null}`),
			user("1105", `"Properties": null`),
			// Member names are case-sensitive, so this is another member.
			user("1106", `"Properties": {"samaccountname": "dave", "HasSPN": true}`),
			user("1100", `"Properties": {"samaccountname": "svc_web", "hasspn": true, `+
				`"serviceprincipalnames": ["HTTP/web.test.local", "HTTP/web"], "admincount": false, "enabled": false, "pwdlastset": 0}`),
		}, `[
			{"name": "svc_sql", "spns": ["MSSQLSvc/db.test.local:1433"], "admincount": true, "enabled": true, "pwdlastset": 1700000000},
			{"name": "svc_web", "spns": ["HTTP/web.test.local", "HTTP/web"], "admincount": false, "enabled": false, "pwdlastset": 0}
		]`},
		// A member that is absent or null gives no SPNs, admincount false,
		// and enabled and pwdlastset null: the collection does not tell them.
		{"absent members", []collection.Object{
			user("1101", `"Properties": {"samaccountname": "svc_a", "hasspn": true}`),
			user("1102", `"Properties": {"samaccountname": "svc_b", "hasspn": true, `+
				`"serviceprincipalnames": null, "admincount": null, "enabled": null, "pwdlastset": null}`),
		}, `[
			{"name": "svc_a", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null},
			{"name": "svc_b", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null}
		]`},
		// krbtgt has an SPN, but AD sets its password, so it is not a
		// finding. The samaccountname is compared without letter case.
		{"krbtgt", []collection.Object{
			user("502", `"Properties": {"name": "KRBTGT@TEST.LOCAL", "samaccountname": "krbtgt", "hasspn": true, `+
				`"serviceprincipalnames": ["kadmin/changepw"]}`),
			account("users", "S-1-5-21-2-2-2-502", `"Properties": {"name": "KRBTGT@CHILD.TEST.LOCAL", "samaccountname": "KRBTGT", "hasspn": true}`),
			user("1101", `"Properties": {"samaccountname": "svc_sql", "hasspn": true}`),
		}, `[{"name": "svc_sql", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null}]`},
		{"deleted user", []collection.Object{
			user("1101", `"IsDeleted": true, "Properties": {"samaccountname": "svc_old", "hasspn": true}`),
			user("1102", `"IsDeleted": false, "Properties": {"samaccountname": "svc_sql", "hasspn": true}`),
		}, `[{"name": "svc_sql", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null}]`},
		// The name is the one that the graph package gives.
		{"name", []collection.Object{
			user("1101", `"Properties": {"name": "SVC_SQL@TEST.LOCAL", "hasspn": true}`),
			user("1102", `"Properties": {"hasspn": true}`),
		}, `[
			{"name": "SVC_SQL@TEST.LOCAL", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null},
			{"name": "S-1-5-21-1-1-1-1102", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null}
		]`},
		// Only users count.
		{"other types", []collection.Object{
			account("computers", testDomain+"-1000", `"Properties": {"samaccountname": "WS01$", "hasspn": true, "serviceprincipalnames": ["HOST/ws01"]}`),
			account("groups", testDomain+"-512", `"Properties": {"samaccountname": "Domain Admins", "hasspn": true}`),
		}, `[]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := section(t, report.Build(collection.Collection{Objects: tt.objects}), "kerberoastable")
			for _, d := range diffJSON("kerberoastable", got, decode(t, tt.want)) {
				t.Error(d)
			}
		})
	}
}

// TestBuildKerberoastableMatchesOracle compares the kerberoastable member of
// each golden report.json with Build.
func TestBuildKerberoastableMatchesOracle(t *testing.T) {
	forEachGolden(t, func(t *testing.T, c collection.Collection, want map[string]any) {
		got := section(t, report.Build(c), "kerberoastable")
		for _, d := range diffJSON("kerberoastable", got, want["kerberoastable"]) {
			t.Error(d)
		}
	})
}
