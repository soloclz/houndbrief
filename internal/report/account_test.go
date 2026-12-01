package report_test

import (
	"encoding/json/jsontext"
	"slices"
	"testing"

	"github.com/soloclz/houndbrief/internal/collection"
	"github.com/soloclz/houndbrief/internal/graph"
	"github.com/soloclz/houndbrief/internal/report"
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
		}, `[{"name": "bob", "deleted": false}, {"name": "amy", "deleted": false}]`},
		// A deleted user is listed, because its setting applies again if
		// someone restores it.
		{"deleted user", []collection.Object{
			user("1101", `"IsDeleted": true, "Properties": {"samaccountname": "bob", "dontreqpreauth": true}`),
			user("1102", `"IsDeleted": false, "Properties": {"samaccountname": "amy", "dontreqpreauth": true}`),
			user("1103", `"IsDeleted": null, "Properties": {"samaccountname": "cal", "dontreqpreauth": true}`),
			user("1104", `"IsDeleted": true, "Properties": {"samaccountname": "dan", "dontreqpreauth": false}`),
		}, `[{"name": "bob", "deleted": true}, {"name": "amy", "deleted": false}, {"name": "cal", "deleted": false}]`},
		// The name is the one that includes the domain, so that two users
		// with the same samaccountname in different domains have different
		// names: the name property, or else samaccountname, or else the
		// ObjectIdentifier. An empty string counts as missing.
		{"name", []collection.Object{
			user("1101", `"Properties": {"name": "FRANK@TEST.LOCAL", "samaccountname": "frank", "dontreqpreauth": true}`),
			account("users", "S-1-5-21-2-2-2-1101", `"Properties": {"name": "FRANK@CHILD.TEST.LOCAL", "samaccountname": "frank", "dontreqpreauth": true}`),
			user("1102", `"Properties": {"name": "", "samaccountname": "gina", "dontreqpreauth": true}`),
			user("1103", `"Properties": {"dontreqpreauth": true}`),
		}, `[{"name": "FRANK@TEST.LOCAL", "deleted": false}, {"name": "FRANK@CHILD.TEST.LOCAL", "deleted": false}, {"name": "gina", "deleted": false}, {"name": "S-1-5-21-1-1-1-1103", "deleted": false}]`},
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

// bhqName returns the name that bhq writes for the user that houndbrief
// names name in a report of c. houndbrief writes the name that includes the
// domain, and bhq writes the samaccountname. The names of bhq cannot be
// changed to the names of houndbrief instead: two users of a collection can
// have the same samaccountname. bhqName stops the test if name is not a
// string, or is not the name of exactly one user.
func bhqName(t *testing.T, c collection.Collection, name any) string {
	t.Helper()
	g := graph.New(c)
	var short []string
	for _, o := range c.Objects {
		if o.Type == "users" && g.QualifiedName(o.ObjectIdentifier) == name {
			short = append(short, g.Name(o.ObjectIdentifier))
		}
	}
	if len(short) != 1 {
		t.Fatalf("%s is the name of %d users, want 1", format(name), len(short))
	}
	return short[0]
}

// liveAccounts returns the rows of the report member name whose deleted
// member is false, without that member, and the number of the other rows.
// bhq does not list deleted users. liveAccounts stops the test if a row does
// not have a bool deleted member.
func liveAccounts(t *testing.T, c collection.Collection, name string) (live []map[string]any, deleted int) {
	t.Helper()
	rows, ok := section(t, report.Build(c), name).([]any)
	if !ok {
		t.Fatalf("%s is not an array", name)
	}
	for i, row := range rows {
		row, _ := row.(map[string]any)
		isDeleted, ok := row["deleted"].(bool)
		if !ok {
			t.Fatalf("%s[%d] = %s, want a JSON object with a bool deleted member", name, i, format(row))
		}
		if isDeleted {
			deleted++
			continue
		}
		delete(row, "deleted")
		live = append(live, row)
	}
	return live, deleted
}

// TestBuildASREPRoastableMatchesOracle compares the asreproastable member of
// each golden report.json with Build. bhq writes a list of samaccountnames
// and does not list deleted users.
func TestBuildASREPRoastableMatchesOracle(t *testing.T) {
	deleted := 0
	forEachGolden(t, func(t *testing.T, c collection.Collection, want map[string]any) {
		live, n := liveAccounts(t, c, "asreproastable")
		deleted += n
		got := []any{}
		for _, row := range live {
			got = append(got, bhqName(t, c, row["name"]))
		}
		for _, d := range diffJSON("asreproastable", any(got), want["asreproastable"]) {
			t.Error(d)
		}
	})
	// The golden cases have deleted users with dontreqpreauth, which bhq
	// does not list.
	if deleted != wantDeletedASREP {
		t.Errorf("Build lists %d deleted users for the golden cases, want %d", deleted, wantDeletedASREP)
	}
}

// wantDeletedASREP is the number of deleted users with dontreqpreauth in the
// golden cases.
const wantDeletedASREP = 4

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
				`"serviceprincipalnames": ["MSSQLSvc/db.test.local:1433"], "admincount": true, "enabled": true, "pwdlastset": 1700000000, "deleted": false}`),
			user("1102", `"Properties": {"samaccountname": "alice", "hasspn": false, "serviceprincipalnames": ["HTTP/web.test.local"]}`),
			user("1103", `"Properties": {"samaccountname": "bob", "serviceprincipalnames": ["HTTP/web.test.local"]}`),
			user("1104", `"Properties": {"samaccountname": "carol", "hasspn": null}`),
			user("1105", `"Properties": null`),
			// Member names are case-sensitive, so this is another member.
			user("1106", `"Properties": {"samaccountname": "dave", "HasSPN": true}`),
			user("1100", `"Properties": {"samaccountname": "svc_web", "hasspn": true, `+
				`"serviceprincipalnames": ["HTTP/web.test.local", "HTTP/web"], "admincount": false, "enabled": false, "pwdlastset": 0, "deleted": false}`),
		}, `[
			{"name": "svc_sql", "spns": ["MSSQLSvc/db.test.local:1433"], "admincount": true, "enabled": true, "pwdlastset": 1700000000, "deleted": false},
			{"name": "svc_web", "spns": ["HTTP/web.test.local", "HTTP/web"], "admincount": false, "enabled": false, "pwdlastset": 0, "deleted": false}
		]`},
		// A member that is absent or null gives no SPNs, admincount false,
		// and enabled and pwdlastset null: the collection does not tell them.
		{"absent members", []collection.Object{
			user("1101", `"Properties": {"samaccountname": "svc_a", "hasspn": true}`),
			user("1102", `"Properties": {"samaccountname": "svc_b", "hasspn": true, `+
				`"serviceprincipalnames": null, "admincount": null, "enabled": null, "pwdlastset": null, "deleted": false}`),
		}, `[
			{"name": "svc_a", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null, "deleted": false},
			{"name": "svc_b", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null, "deleted": false}
		]`},
		// krbtgt has an SPN, but AD sets its password, so it is not a
		// finding. The samaccountname is compared without letter case.
		{"krbtgt", []collection.Object{
			user("502", `"Properties": {"name": "KRBTGT@TEST.LOCAL", "samaccountname": "krbtgt", "hasspn": true, `+
				`"serviceprincipalnames": ["kadmin/changepw"]}`),
			account("users", "S-1-5-21-2-2-2-502", `"Properties": {"name": "KRBTGT@CHILD.TEST.LOCAL", "samaccountname": "KRBTGT", "hasspn": true}`),
			user("1101", `"Properties": {"samaccountname": "svc_sql", "hasspn": true}`),
		}, `[{"name": "svc_sql", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null, "deleted": false}]`},
		// AD sets the password of a managed service account, such as a gMSA,
		// to a random value, so it is not a finding. Such an account has a
		// samaccountname that ends with $ and the bit 0x1000
		// (WORKSTATION_TRUST_ACCOUNT) in useraccountcontrol. An account
		// with only one of the two is a finding.
		{"managed service account", []collection.Object{
			user("4101", `"Properties": {"samaccountname": "adfs_gmsa$", "hasspn": true, "useraccountcontrol": 4096}`),
			user("4102", `"Properties": {"samaccountname": "sql_gmsa$", "hasspn": true, "useraccountcontrol": 69632}`),
			user("1101", `"Properties": {"samaccountname": "svc$", "hasspn": true, "useraccountcontrol": 512}`),
			user("1102", `"Properties": {"samaccountname": "old$", "hasspn": true}`),
			user("1103", `"Properties": {"samaccountname": "svc_sql", "hasspn": true, "useraccountcontrol": 4096}`),
			user("1104", `"Properties": {"samaccountname": "svc$web", "hasspn": true, "useraccountcontrol": 4096}`),
		}, `[
			{"name": "svc$", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null, "deleted": false},
			{"name": "old$", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null, "deleted": false},
			{"name": "svc_sql", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null, "deleted": false},
			{"name": "svc$web", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null, "deleted": false}
		]`},
		// A deleted user is listed, because its SPN applies again if someone
		// restores it. A deleted krbtgt or managed service account is not
		// listed.
		{"deleted user", []collection.Object{
			user("1101", `"IsDeleted": true, "Properties": {"samaccountname": "svc_old", "hasspn": true}`),
			user("1102", `"IsDeleted": false, "Properties": {"samaccountname": "svc_sql", "hasspn": true}`),
			user("1103", `"IsDeleted": null, "Properties": {"samaccountname": "svc_web", "hasspn": true}`),
			user("502", `"IsDeleted": true, "Properties": {"samaccountname": "krbtgt", "hasspn": true}`),
			user("4101", `"IsDeleted": true, "Properties": {"samaccountname": "adfs_gmsa$", "hasspn": true, "useraccountcontrol": 4096}`),
		}, `[
			{"name": "svc_old", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null, "deleted": true},
			{"name": "svc_sql", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null, "deleted": false},
			{"name": "svc_web", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null, "deleted": false}
		]`},
		// The name is the one that includes the domain, as in asreproastable.
		{"name", []collection.Object{
			user("1101", `"Properties": {"name": "SVC_SQL@TEST.LOCAL", "samaccountname": "svc_sql", "hasspn": true}`),
			account("users", "S-1-5-21-2-2-2-1101", `"Properties": {"name": "SVC_SQL@CHILD.TEST.LOCAL", "samaccountname": "svc_sql", "hasspn": true}`),
			user("1102", `"Properties": {"name": "", "samaccountname": "svc_web", "hasspn": true}`),
			user("1103", `"Properties": {"hasspn": true}`),
		}, `[
			{"name": "SVC_SQL@TEST.LOCAL", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null, "deleted": false},
			{"name": "SVC_SQL@CHILD.TEST.LOCAL", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null, "deleted": false},
			{"name": "svc_web", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null, "deleted": false},
			{"name": "S-1-5-21-1-1-1-1103", "spns": [], "admincount": false, "enabled": null, "pwdlastset": null, "deleted": false}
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
// each golden report.json with Build, with the names that bhq writes. bhq
// lists the managed service account adfs_gmsa$ of two cases, and houndbrief
// does not. bhq does not list deleted users.
func TestBuildKerberoastableMatchesOracle(t *testing.T) {
	managed := 0
	defer func() {
		if managed != 2 {
			t.Errorf("the golden reports list %d managed service accounts, want 2", managed)
		}
	}()
	forEachGolden(t, func(t *testing.T, c collection.Collection, want map[string]any) {
		wantRows, _ := want["kerberoastable"].([]any)
		wantRows = slices.DeleteFunc(wantRows, func(row any) bool {
			if row, _ := row.(map[string]any); row["name"] != "adfs_gmsa$" {
				return false
			}
			managed++
			return true
		})
		live, _ := liveAccounts(t, c, "kerberoastable")
		got := []any{}
		for _, row := range live {
			row["name"] = bhqName(t, c, row["name"])
			got = append(got, row)
		}
		for _, d := range diffJSON("kerberoastable", any(got), any(wantRows)) {
			t.Error(d)
		}
	})
}
