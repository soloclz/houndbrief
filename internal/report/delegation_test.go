package report_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/soloclz/houndbrief/internal/collection"
	"github.com/soloclz/houndbrief/internal/graph"
	"github.com/soloclz/houndbrief/internal/report"
)

// computer returns a computer object whose SID has the RID rid in testDomain
// and whose entry has the members in members.
func computer(rid, members string) collection.Object {
	return account("computers", testDomain+"-"+rid, members)
}

// delegation returns the member name of the delegation member of the report
// of c, decoded into JSON values.
func delegation(t *testing.T, c collection.Collection, name string) any {
	t.Helper()
	members, ok := section(t, report.Build(c), "delegation").(map[string]any)
	if !ok {
		t.Fatal("delegation is not a JSON object")
	}
	value, ok := members[name]
	if !ok {
		t.Fatalf("delegation has no %q member", name)
	}
	return value
}

// liveRows returns the rows of the delegation member name whose deleted
// member is false, without that member. bhq does not list deleted objects.
// liveRows stops the test if a row does not have a bool deleted member.
func liveRows(t *testing.T, c collection.Collection, name string) []any {
	t.Helper()
	rows, ok := delegation(t, c, name).([]any)
	if !ok {
		t.Fatalf("delegation.%s is not an array", name)
	}
	live := []any{}
	for i, row := range rows {
		row, _ := row.(map[string]any)
		deleted, ok := row["deleted"].(bool)
		if !ok {
			t.Fatalf("delegation.%s[%d] = %s, want a JSON object with a bool deleted member", name, i, format(row))
		}
		if !deleted {
			delete(row, "deleted")
			live = append(live, row)
		}
	}
	return live
}

func TestBuildUnconstrainedDelegation(t *testing.T) {
	tests := []struct {
		name    string
		objects []collection.Object
		want    string
	}{
		{"no objects", nil, `[]`},
		// Only true counts. Users and computers are listed, in the order of
		// Objects.
		{"unconstraineddelegation", []collection.Object{
			computer("2002", `"Properties": {"samaccountname": "WEB02$", "unconstraineddelegation": true}`),
			computer("2003", `"Properties": {"samaccountname": "WS03$", "unconstraineddelegation": false}`),
			computer("2004", `"Properties": {"samaccountname": "WS04$"}`),
			computer("2005", `"Properties": {"samaccountname": "WS05$", "unconstraineddelegation": null}`),
			computer("2006", `"Properties": null`),
			// Member names are case-sensitive, so this is another member.
			computer("2007", `"Properties": {"samaccountname": "WS07$", "UnconstrainedDelegation": true}`),
			user("1101", `"Properties": {"samaccountname": "svc_web", "unconstraineddelegation": true}`),
			computer("2001", `"Properties": {"samaccountname": "WEB01$", "unconstraineddelegation": true}`),
		}, `[{"name": "WEB02$", "deleted": false}, {"name": "svc_web", "deleted": false}, {"name": "WEB01$", "deleted": false}]`},
		// A deleted account is listed, because its setting applies again if
		// someone restores it. A deleted domain controller is not listed.
		{"deleted", []collection.Object{
			computer("2001", `"IsDeleted": true, "Properties": {"samaccountname": "WEB01$", "unconstraineddelegation": true}`),
			user("1101", `"IsDeleted": true, "Properties": {"samaccountname": "svc_web", "unconstraineddelegation": true}`),
			computer("2002", `"IsDeleted": false, "Properties": {"samaccountname": "WEB02$", "unconstraineddelegation": true}`),
			computer("2003", `"IsDeleted": null, "Properties": {"samaccountname": "WEB03$", "unconstraineddelegation": true}`),
			computer("1001", `"IsDeleted": true, "Properties": {"samaccountname": "DC01$", "unconstraineddelegation": true, "isdc": true}`),
		}, `[{"name": "WEB01$", "deleted": true}, {"name": "svc_web", "deleted": true},
			{"name": "WEB02$", "deleted": false}, {"name": "WEB03$", "deleted": false}]`},
		// Only users and computers are listed.
		{"other types", []collection.Object{
			account("groups", testDomain+"-1601", `"Properties": {"samaccountname": "admins", "unconstraineddelegation": true}`),
			account("domains", testDomain, `"Properties": {"name": "TEST.LOCAL", "unconstraineddelegation": true}`),
			computer("2001", `"Properties": {"samaccountname": "WEB01$", "unconstraineddelegation": true}`),
		}, `[{"name": "WEB01$", "deleted": false}]`},
		// A domain controller always has unconstrained delegation, so it is
		// not listed. A computer is a domain controller if its isdc property
		// is true.
		{"isdc", []collection.Object{
			computer("1001", `"Properties": {"samaccountname": "DC01$", "unconstraineddelegation": true, "isdc": true}`),
			computer("2001", `"Properties": {"samaccountname": "WEB01$", "unconstraineddelegation": true, "isdc": false}`),
			computer("2002", `"Properties": {"samaccountname": "WEB02$", "unconstraineddelegation": true, "isdc": null}`),
			// Member names are case-sensitive, so this is another member.
			computer("2003", `"Properties": {"samaccountname": "WEB03$", "unconstraineddelegation": true, "IsDC": true}`),
		}, `[{"name": "WEB01$", "deleted": false}, {"name": "WEB02$", "deleted": false}, {"name": "WEB03$", "deleted": false}]`},
		// A computer is also a domain controller if its primary group is
		// Domain Controllers, whose RID is 516. The domain part of the SID
		// is not compared.
		{"primary group", []collection.Object{
			computer("1001", `"PrimaryGroupSID": "S-1-5-21-1-1-1-516", "Properties": {"samaccountname": "DC01$", "unconstraineddelegation": true}`),
			computer("1002", `"PrimaryGroupSID": "S-1-5-21-2-2-2-516", "Properties": {"samaccountname": "DC02$", "unconstraineddelegation": true}`),
			computer("1003", `"PrimaryGroupSID": "S-1-5-21-1-1-1-516", "Properties": {"samaccountname": "DC03$", "unconstraineddelegation": true, "isdc": false}`),
			computer("2001", `"PrimaryGroupSID": "S-1-5-21-1-1-1-515", "Properties": {"samaccountname": "WEB01$", "unconstraineddelegation": true}`),
			computer("2002", `"PrimaryGroupSID": "S-1-5-21-1-1-1-1516", "Properties": {"samaccountname": "WEB02$", "unconstraineddelegation": true}`),
			computer("2003", `"PrimaryGroupSID": null, "Properties": {"samaccountname": "WEB03$", "unconstraineddelegation": true}`),
			computer("2004", `"PrimaryGroupSID": "516", "Properties": {"samaccountname": "WEB04$", "unconstraineddelegation": true}`),
		}, `[{"name": "WEB01$", "deleted": false}, {"name": "WEB02$", "deleted": false}, {"name": "WEB03$", "deleted": false}, {"name": "WEB04$", "deleted": false}]`},
		// Only a computer can be a domain controller.
		{"user with the signs of a domain controller", []collection.Object{
			user("1101", `"PrimaryGroupSID": "S-1-5-21-1-1-1-516", "Properties": {"samaccountname": "svc_web", "unconstraineddelegation": true, "isdc": true}`),
		}, `[{"name": "svc_web", "deleted": false}]`},
		// The name is the one that includes the domain: the name property,
		// or else samaccountname, or else the ObjectIdentifier.
		{"name", []collection.Object{
			computer("2001", `"Properties": {"name": "WEB01.TEST.LOCAL", "samaccountname": "WEB01$", "unconstraineddelegation": true}`),
			account("computers", "S-1-5-21-2-2-2-2001", `"Properties": {"name": "WEB01.CHILD.TEST.LOCAL", "samaccountname": "WEB01$", "unconstraineddelegation": true}`),
			computer("2002", `"Properties": {"samaccountname": "WEB02$", "unconstraineddelegation": true}`),
			computer("2003", `"Properties": {"unconstraineddelegation": true}`),
		}, `[{"name": "WEB01.TEST.LOCAL", "deleted": false}, {"name": "WEB01.CHILD.TEST.LOCAL", "deleted": false}, {"name": "WEB02$", "deleted": false}, {"name": "S-1-5-21-1-1-1-2003", "deleted": false}]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := delegation(t, collection.Collection{Objects: tt.objects}, "unconstrained")
			for _, d := range diffJSON("delegation.unconstrained", got, decode(t, tt.want)) {
				t.Error(d)
			}
		})
	}
}

// TestBuildUnconstrainedDelegationMatchesOracle compares the
// delegation.unconstrained member of each golden report.json with Build.
// These things are different in bhq, and the test removes them before it
// compares: bhq writes the samaccountname, bhq lists computers before users,
// bhq lists domain controllers, and bhq does not list deleted accounts.
func TestBuildUnconstrainedDelegationMatchesOracle(t *testing.T) {
	listed, controllers := 0, 0
	forEachGolden(t, func(t *testing.T, c collection.Collection, want map[string]any) {
		g := graph.New(c)
		// The names that bhq writes for the objects that houndbrief lists.
		got := []any{}
		for _, row := range liveRows(t, c, "unconstrained") {
			name := row.(map[string]any)["name"]
			var short []string
			for _, o := range c.Objects {
				if (o.Type == "users" || o.Type == "computers") && g.QualifiedName(o.ObjectIdentifier) == name {
					short = append(short, g.Name(o.ObjectIdentifier))
				}
			}
			if len(short) != 1 {
				t.Fatalf("%s is the name of %d users and computers, want 1", format(name), len(short))
			}
			got = append(got, short[0])
		}

		var dcs []any
		for _, row := range want["domain_controllers"].([]any) {
			dcs = append(dcs, row.(map[string]any)["name"])
		}
		wantNames := []any{}
		for _, name := range want["delegation"].(map[string]any)["unconstrained"].([]any) {
			if slices.Contains(dcs, name) {
				controllers++
				continue
			}
			wantNames = append(wantNames, name)
		}
		listed += len(wantNames)

		byName := func(a, b any) int { return strings.Compare(a.(string), b.(string)) }
		slices.SortFunc(got, byName)
		slices.SortFunc(wantNames, byName)
		for _, d := range diffJSON("delegation.unconstrained", any(got), any(wantNames)) {
			t.Error(d)
		}
	})
	// The numbers show that the golden cases have data for the two rules.
	if listed != 7 || controllers != 2 {
		t.Errorf("golden cases list %d names and %d domain controllers, want 7 and 2", listed, controllers)
	}
}

func TestBuildConstrainedDelegation(t *testing.T) {
	backend := computer("2002", `"Properties": {"name": "BACKEND.TEST.LOCAL", "samaccountname": "BACKEND$"}`)
	tests := []struct {
		name    string
		objects []collection.Object
		want    string
	}{
		{"no objects", nil, `[]`},
		// An account is listed if it has an SPN in allowedtodelegate or a
		// target in AllowedToDelegate. Users and computers are listed, in
		// the order of Objects.
		{"spns and targets", []collection.Object{
			backend,
			computer("2001", `"Properties": {"samaccountname": "FRONTEND$", "allowedtodelegate": ["HTTP/backend.test.local", "CIFS/backend.test.local"]}, `+
				`"AllowedToDelegate": [{"ObjectIdentifier": "S-1-5-21-1-1-1-2002", "ObjectType": "Computer"}]`),
			user("1101", `"Properties": {"samaccountname": "alice", "allowedtodelegate": ["HTTP/backend.test.local"]}`),
			user("1102", `"Properties": {"samaccountname": "bob"}, "AllowedToDelegate": [{"ObjectIdentifier": "S-1-5-21-1-1-1-2002"}]`),
		}, `[
			{"name": "FRONTEND$", "spns": ["HTTP/backend.test.local", "CIFS/backend.test.local"], "targets": ["BACKEND.TEST.LOCAL"], "trustedtoauth": false, "deleted": false},
			{"name": "alice", "spns": ["HTTP/backend.test.local"], "targets": [], "trustedtoauth": false, "deleted": false},
			{"name": "bob", "spns": [], "targets": ["BACKEND.TEST.LOCAL"], "trustedtoauth": false, "deleted": false}
		]`},
		{"not listed", []collection.Object{
			user("1101", `"Properties": {"samaccountname": "a"}`),
			user("1102", `"Properties": {"samaccountname": "b", "allowedtodelegate": []}, "AllowedToDelegate": []`),
			user("1103", `"Properties": {"samaccountname": "c", "allowedtodelegate": null}, "AllowedToDelegate": null`),
			user("1104", `"Properties": null`),
			// A target with no ObjectIdentifier is not a target.
			user("1105", `"Properties": {"samaccountname": "e"}, "AllowedToDelegate": [{"ObjectType": "Computer"}, {"ObjectIdentifier": null}, {"ObjectIdentifier": ""}]`),
			// Member names are case-sensitive, so these are other members.
			user("1106", `"Properties": {"samaccountname": "f", "AllowedToDelegate": ["HTTP/x"]}, "allowedtodelegate": [{"ObjectIdentifier": "S-1-5-21-1-1-1-2002"}]`),
			// trustedtoauth does not list an account.
			user("1107", `"Properties": {"samaccountname": "g", "trustedtoauth": true, "deleted": false}`),
			// Only users and computers are listed.
			account("groups", testDomain+"-1601", `"Properties": {"samaccountname": "admins", "allowedtodelegate": ["HTTP/x"]}`),
		}, `[]`},
		// A deleted account is listed, because its setting applies again if
		// someone restores it.
		{"deleted", []collection.Object{
			user("1101", `"IsDeleted": true, "Properties": {"samaccountname": "alice", "allowedtodelegate": ["HTTP/x"]}`),
			computer("2001", `"IsDeleted": true, "Properties": {"samaccountname": "FRONTEND$"}, "AllowedToDelegate": [{"ObjectIdentifier": "S-1-5-21-1-1-1-2002"}]`),
			user("1102", `"IsDeleted": false, "Properties": {"samaccountname": "bob", "allowedtodelegate": ["HTTP/x"]}`),
		}, `[
			{"name": "alice", "spns": ["HTTP/x"], "targets": [], "trustedtoauth": false, "deleted": true},
			{"name": "FRONTEND$", "spns": [], "targets": ["S-1-5-21-1-1-1-2002"], "trustedtoauth": false, "deleted": true},
			{"name": "bob", "spns": ["HTTP/x"], "targets": [], "trustedtoauth": false, "deleted": false}
		]`},
		// A target is the name that graph.Graph.QualifiedName gives for its
		// ObjectIdentifier. For a target that the collection does not have,
		// that is the ObjectIdentifier: a collector that cannot find the
		// host of an SPN writes the host name there. Targets keep the order
		// of AllowedToDelegate. A target with no ObjectIdentifier is ignored.
		{"targets", []collection.Object{
			backend,
			computer("2003", `"IsDeleted": true, "Properties": {"name": "OLD.TEST.LOCAL"}`),
			user("1101", `"Properties": {"samaccountname": "alice"}, "AllowedToDelegate": [`+
				`{"ObjectIdentifier": "OUTSIDE.OTHER.LOCAL", "ObjectType": "Computer"}, {"ObjectType": "Computer"}, `+
				`{"ObjectIdentifier": "S-1-5-21-1-1-1-2002"}, {"ObjectIdentifier": "S-1-5-21-1-1-1-2003"}, {"ObjectIdentifier": "S-1-5-21-1-1-1-2002"}]`),
		}, `[{"name": "alice", "spns": [], "trustedtoauth": false,
			"targets": ["OUTSIDE.OTHER.LOCAL", "BACKEND.TEST.LOCAL", "OLD.TEST.LOCAL", "BACKEND.TEST.LOCAL"], "deleted": false}]`},
		// trustedtoauth is true if the account can get a ticket in the name
		// of a user that did not connect to it (protocol transition).
		{"trustedtoauth", []collection.Object{
			user("1101", `"Properties": {"samaccountname": "a", "allowedtodelegate": ["HTTP/x"], "trustedtoauth": true, "deleted": false}`),
			user("1102", `"Properties": {"samaccountname": "b", "allowedtodelegate": ["HTTP/x"], "trustedtoauth": false, "deleted": false}`),
			user("1103", `"Properties": {"samaccountname": "c", "allowedtodelegate": ["HTTP/x"], "trustedtoauth": null}`),
			user("1104", `"Properties": {"samaccountname": "d", "allowedtodelegate": ["HTTP/x"]}`),
		}, `[
			{"name": "a", "spns": ["HTTP/x"], "targets": [], "trustedtoauth": true, "deleted": false},
			{"name": "b", "spns": ["HTTP/x"], "targets": [], "trustedtoauth": false, "deleted": false},
			{"name": "c", "spns": ["HTTP/x"], "targets": [], "trustedtoauth": false, "deleted": false},
			{"name": "d", "spns": ["HTTP/x"], "targets": [], "trustedtoauth": false, "deleted": false}
		]`},
		// The name is the one that includes the domain. A domain controller
		// is listed.
		{"name", []collection.Object{
			user("1101", `"Properties": {"name": "ALICE@TEST.LOCAL", "samaccountname": "alice", "allowedtodelegate": ["HTTP/x"]}`),
			computer("1001", `"PrimaryGroupSID": "S-1-5-21-1-1-1-516", "Properties": {"name": "DC01.TEST.LOCAL", "isdc": true, "allowedtodelegate": ["HTTP/x"]}`),
			user("1102", `"Properties": {"allowedtodelegate": ["HTTP/x"]}`),
		}, `[
			{"name": "ALICE@TEST.LOCAL", "spns": ["HTTP/x"], "targets": [], "trustedtoauth": false, "deleted": false},
			{"name": "DC01.TEST.LOCAL", "spns": ["HTTP/x"], "targets": [], "trustedtoauth": false, "deleted": false},
			{"name": "S-1-5-21-1-1-1-1102", "spns": ["HTTP/x"], "targets": [], "trustedtoauth": false, "deleted": false}
		]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := delegation(t, collection.Collection{Objects: tt.objects}, "constrained")
			for _, d := range diffJSON("delegation.constrained", got, decode(t, tt.want)) {
				t.Error(d)
			}
		})
	}
}

// TestBuildConstrainedDelegationMatchesOracle compares the
// delegation.constrained member of each golden report.json with Build, after
// it changes the golden rows to the format of houndbrief:
//   - The member to has the name spns.
//   - A target is a name, and bhq writes {id, name, type, resolved}.
//   - A row has the member trustedtoauth, which bhq does not write here. No
//     golden row is of an account whose trustedtoauth is true.
//   - bhq does not list deleted accounts.
//
// bhq writes the samaccountname and lists computers before users, so the
// test changes the names of houndbrief and sorts the rows.
func TestBuildConstrainedDelegationMatchesOracle(t *testing.T) {
	rows := 0
	forEachGolden(t, func(t *testing.T, c collection.Collection, want map[string]any) {
		g := graph.New(c)
		got := liveRows(t, c, "constrained")
		for i, row := range got {
			row, ok := row.(map[string]any)
			if !ok {
				t.Fatalf("delegation.constrained[%d] is not a JSON object", i)
			}
			var short []string
			for _, o := range c.Objects {
				if (o.Type == "users" || o.Type == "computers") && g.QualifiedName(o.ObjectIdentifier) == row["name"] {
					short = append(short, g.Name(o.ObjectIdentifier))
				}
			}
			if len(short) != 1 {
				t.Fatalf("%s is the name of %d users and computers, want 1", format(row["name"]), len(short))
			}
			row["name"] = short[0]
		}

		wantRows := []any{}
		for _, row := range want["delegation"].(map[string]any)["constrained"].([]any) {
			row := row.(map[string]any)
			targets := []any{}
			for _, target := range row["targets"].([]any) {
				targets = append(targets, target.(map[string]any)["name"])
			}
			wantRows = append(wantRows, map[string]any{
				"name": row["name"], "spns": row["to"], "targets": targets, "trustedtoauth": false,
			})
		}
		rows += len(wantRows)

		byName := func(a, b any) int {
			return strings.Compare(a.(map[string]any)["name"].(string), b.(map[string]any)["name"].(string))
		}
		slices.SortFunc(got, byName)
		slices.SortFunc(wantRows, byName)
		for _, d := range diffJSON("delegation.constrained", any(got), any(wantRows)) {
			t.Error(d)
		}
	})
	if rows != 15 {
		t.Errorf("golden reports have %d delegation.constrained rows, want 15", rows)
	}
}

func TestBuildRBCD(t *testing.T) {
	dave := user("1004", `"Properties": {"name": "DAVE@TEST.LOCAL", "samaccountname": "dave"}`)
	tests := []struct {
		name    string
		objects []collection.Object
		want    string
	}{
		{"no objects", nil, `[]`},
		// A computer is listed if AllowedToAct has a principal, in the order
		// of Objects.
		{"principals", []collection.Object{
			dave,
			computer("2002", `"Properties": {"name": "WS02.TEST.LOCAL"}, "AllowedToAct": [{"ObjectIdentifier": "S-1-5-21-1-1-1-1004", "ObjectType": "User"}]`),
			computer("2001", `"Properties": {"name": "WS01.TEST.LOCAL"}, "AllowedToAct": [{"ObjectIdentifier": "S-1-5-21-1-1-1-1004"}]`),
		}, `[
			{"target": "WS02.TEST.LOCAL", "principals": ["DAVE@TEST.LOCAL"], "deleted": false},
			{"target": "WS01.TEST.LOCAL", "principals": ["DAVE@TEST.LOCAL"], "deleted": false}
		]`},
		{"not listed", []collection.Object{
			dave,
			computer("2001", `"Properties": {"name": "WS01.TEST.LOCAL"}`),
			computer("2002", `"Properties": {"name": "WS02.TEST.LOCAL"}, "AllowedToAct": []`),
			computer("2003", `"Properties": {"name": "WS03.TEST.LOCAL"}, "AllowedToAct": null`),
			// A principal with no ObjectIdentifier is not a principal.
			computer("2004", `"Properties": {"name": "WS04.TEST.LOCAL"}, "AllowedToAct": [{"ObjectType": "User"}, {"ObjectIdentifier": null}, {"ObjectIdentifier": ""}]`),
			// Member names are case-sensitive, so this is another member.
			computer("2005", `"Properties": {"name": "WS05.TEST.LOCAL"}, "allowedtoact": [{"ObjectIdentifier": "S-1-5-21-1-1-1-1004"}]`),
			// Only computers are listed.
			user("1101", `"Properties": {"samaccountname": "alice"}, "AllowedToAct": [{"ObjectIdentifier": "S-1-5-21-1-1-1-1004"}]`),
			account("groups", testDomain+"-1601", `"Properties": {"samaccountname": "admins"}, "AllowedToAct": [{"ObjectIdentifier": "S-1-5-21-1-1-1-1004"}]`),
		}, `[]`},
		// A deleted computer is listed, because its setting applies again
		// if someone restores it.
		{"deleted computer", []collection.Object{
			dave,
			computer("2001", `"IsDeleted": true, "Properties": {"name": "WS01.TEST.LOCAL"}, "AllowedToAct": [{"ObjectIdentifier": "S-1-5-21-1-1-1-1004"}]`),
			computer("2002", `"IsDeleted": false, "Properties": {"name": "WS02.TEST.LOCAL"}, "AllowedToAct": [{"ObjectIdentifier": "S-1-5-21-1-1-1-1004"}]`),
		}, `[
			{"target": "WS01.TEST.LOCAL", "principals": ["DAVE@TEST.LOCAL"], "deleted": true},
			{"target": "WS02.TEST.LOCAL", "principals": ["DAVE@TEST.LOCAL"], "deleted": false}
		]`},
		// A principal is the name that graph.Graph.QualifiedName gives for
		// its ObjectIdentifier. For a principal that the collection does not
		// have, that is the ObjectIdentifier. Principals keep the order of
		// AllowedToAct. A principal with no ObjectIdentifier is ignored. A
		// deleted principal is listed, and deleted is about the computer.
		{"names", []collection.Object{
			dave,
			user("1005", `"IsDeleted": true, "Properties": {"name": "OLD@TEST.LOCAL"}`),
			computer("2001", `"Properties": {"samaccountname": "WS01$"}, "AllowedToAct": [`+
				`{"ObjectIdentifier": "S-1-5-21-99-99-99-1001", "ObjectType": "Computer"}, {"ObjectType": "User"}, `+
				`{"ObjectIdentifier": "S-1-5-21-1-1-1-1004"}, {"ObjectIdentifier": "S-1-5-21-1-1-1-1005"}, {"ObjectIdentifier": "S-1-5-21-1-1-1-1004"}]`),
			computer("2002", `"AllowedToAct": [{"ObjectIdentifier": "S-1-5-21-1-1-1-1004"}]`),
			// A domain controller is listed.
			computer("1001", `"PrimaryGroupSID": "S-1-5-21-1-1-1-516", "Properties": {"name": "DC01.TEST.LOCAL", "isdc": true}, `+
				`"AllowedToAct": [{"ObjectIdentifier": "S-1-5-21-1-1-1-1004"}]`),
		}, `[
			{"target": "WS01$", "principals": ["S-1-5-21-99-99-99-1001", "DAVE@TEST.LOCAL", "OLD@TEST.LOCAL", "DAVE@TEST.LOCAL"], "deleted": false},
			{"target": "S-1-5-21-1-1-1-2002", "principals": ["DAVE@TEST.LOCAL"], "deleted": false},
			{"target": "DC01.TEST.LOCAL", "principals": ["DAVE@TEST.LOCAL"], "deleted": false}
		]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := delegation(t, collection.Collection{Objects: tt.objects}, "rbcd")
			for _, d := range diffJSON("delegation.rbcd", got, decode(t, tt.want)) {
				t.Error(d)
			}
		})
	}
}

// TestBuildRBCDMatchesOracle compares the delegation.rbcd member of each
// golden report.json with Build, after it changes the golden rows to the
// format of houndbrief: a row has no target_id and no source_file, and a
// principal is a name, where bhq writes {id, name, type, resolved}. bhq does
// not list deleted computers.
func TestBuildRBCDMatchesOracle(t *testing.T) {
	rows := 0
	forEachGolden(t, func(t *testing.T, c collection.Collection, want map[string]any) {
		wantRows := []any{}
		for _, row := range want["delegation"].(map[string]any)["rbcd"].([]any) {
			row := row.(map[string]any)
			principals := []any{}
			for _, principal := range row["principals"].([]any) {
				principals = append(principals, principal.(map[string]any)["name"])
			}
			wantRows = append(wantRows, map[string]any{"target": row["target"], "principals": principals})
		}
		rows += len(wantRows)
		got := liveRows(t, c, "rbcd")
		for _, d := range diffJSON("delegation.rbcd", any(got), any(wantRows)) {
			t.Error(d)
		}
	})
	if rows != 4 {
		t.Errorf("golden reports have %d delegation.rbcd rows, want 4", rows)
	}
}
