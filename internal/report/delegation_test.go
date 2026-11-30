package report_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/free8ear/houndbrief/internal/collection"
	"github.com/free8ear/houndbrief/internal/graph"
	"github.com/free8ear/houndbrief/internal/report"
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
		}, `["WEB02$", "svc_web", "WEB01$"]`},
		{"deleted", []collection.Object{
			computer("2001", `"IsDeleted": true, "Properties": {"samaccountname": "WEB01$", "unconstraineddelegation": true}`),
			user("1101", `"IsDeleted": true, "Properties": {"samaccountname": "svc_web", "unconstraineddelegation": true}`),
			computer("2002", `"IsDeleted": false, "Properties": {"samaccountname": "WEB02$", "unconstraineddelegation": true}`),
		}, `["WEB02$"]`},
		// Only users and computers are listed.
		{"other types", []collection.Object{
			account("groups", testDomain+"-1601", `"Properties": {"samaccountname": "admins", "unconstraineddelegation": true}`),
			account("domains", testDomain, `"Properties": {"name": "TEST.LOCAL", "unconstraineddelegation": true}`),
			computer("2001", `"Properties": {"samaccountname": "WEB01$", "unconstraineddelegation": true}`),
		}, `["WEB01$"]`},
		// A domain controller always has unconstrained delegation, so it is
		// not listed. A computer is a domain controller if its isdc property
		// is true.
		{"isdc", []collection.Object{
			computer("1001", `"Properties": {"samaccountname": "DC01$", "unconstraineddelegation": true, "isdc": true}`),
			computer("2001", `"Properties": {"samaccountname": "WEB01$", "unconstraineddelegation": true, "isdc": false}`),
			computer("2002", `"Properties": {"samaccountname": "WEB02$", "unconstraineddelegation": true, "isdc": null}`),
			// Member names are case-sensitive, so this is another member.
			computer("2003", `"Properties": {"samaccountname": "WEB03$", "unconstraineddelegation": true, "IsDC": true}`),
		}, `["WEB01$", "WEB02$", "WEB03$"]`},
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
		}, `["WEB01$", "WEB02$", "WEB03$", "WEB04$"]`},
		// Only a computer can be a domain controller.
		{"user with the signs of a domain controller", []collection.Object{
			user("1101", `"PrimaryGroupSID": "S-1-5-21-1-1-1-516", "Properties": {"samaccountname": "svc_web", "unconstraineddelegation": true, "isdc": true}`),
		}, `["svc_web"]`},
		// The name is the one that includes the domain: the name property,
		// or else samaccountname, or else the ObjectIdentifier.
		{"name", []collection.Object{
			computer("2001", `"Properties": {"name": "WEB01.TEST.LOCAL", "samaccountname": "WEB01$", "unconstraineddelegation": true}`),
			account("computers", "S-1-5-21-2-2-2-2001", `"Properties": {"name": "WEB01.CHILD.TEST.LOCAL", "samaccountname": "WEB01$", "unconstraineddelegation": true}`),
			computer("2002", `"Properties": {"samaccountname": "WEB02$", "unconstraineddelegation": true}`),
			computer("2003", `"Properties": {"unconstraineddelegation": true}`),
		}, `["WEB01.TEST.LOCAL", "WEB01.CHILD.TEST.LOCAL", "WEB02$", "S-1-5-21-1-1-1-2003"]`},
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
// Three things are different in bhq, and the test removes them before it
// compares: bhq writes the samaccountname, bhq lists computers before users,
// and bhq lists domain controllers.
func TestBuildUnconstrainedDelegationMatchesOracle(t *testing.T) {
	listed, controllers := 0, 0
	forEachGolden(t, func(t *testing.T, c collection.Collection, want map[string]any) {
		g := graph.New(c)
		gotNames, ok := delegation(t, c, "unconstrained").([]any)
		if !ok {
			t.Fatal("delegation.unconstrained is not an array")
		}
		// The names that bhq writes for the objects that houndbrief lists.
		got := []any{}
		for _, name := range gotNames {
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
