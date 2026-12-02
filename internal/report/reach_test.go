package report_test

import (
	"encoding/json/jsontext"
	"strings"
	"testing"

	"github.com/soloclz/houndbrief/internal/collection"
	"github.com/soloclz/houndbrief/internal/report"
)

// group returns a group object whose SID has the RID rid in testDomain, whose
// name is name, and whose members are the objects with the ids in members.
func group(rid, name string, members ...string) collection.Object {
	var b strings.Builder
	for i, m := range members {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(`{"ObjectIdentifier": "` + m + `"}`)
	}
	return account("groups", testDomain+"-"+rid, `"Properties": {"name": "`+name+`"}, "Members": [`+b.String()+`]`)
}

// controlled returns o with an Aces member that gives each right in pairs to
// the principal before it, as aces does. o must have no Aces member.
func controlled(o collection.Object, pairs ...string) collection.Object {
	raw := strings.TrimSuffix(string(o.Raw), "}")
	o.Raw = jsontext.Value(raw + ", " + aces(pairs...) + "}")
	return o
}

// named returns a user object whose SID has the RID rid in testDomain and
// whose name is name. more holds more members of the entry, or is empty.
func named(rid, name, more string) collection.Object {
	members := `"Properties": {"name": "` + name + `"}`
	if more != "" {
		members += ", " + more
	}
	return user(rid, members)
}

func TestBuildReachers(t *testing.T) {
	const (
		admin = testDomain + "-500"
		da    = testDomain + "-512"
		alice = testDomain + "-1101"
		bob   = testDomain + "-1102"
		carol = testDomain + "-1103"
		dave  = testDomain + "-1104"
		it    = testDomain + "-1601"
		ws01  = testDomain + "-2001"
	)
	const daName = "DOMAIN ADMINS@TEST.LOCAL"
	tests := []struct {
		name    string
		objects []collection.Object
		want    string
	}{
		{"no objects", nil, `[]`},
		// A target with no edge to it gives no row.
		{"no edges", []collection.Object{group("512", daName), named("1101", "ALICE@TEST.LOCAL", "")}, `[]`},
		// A member of a target reaches it in one step. member is true,
		// because each step of the path is MemberOf.
		{"member", []collection.Object{
			group("512", daName, alice),
			named("1101", "ALICE@TEST.LOCAL", ""),
			named("1102", "BOB@TEST.LOCAL", ""),
		}, `[{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": true,
			"path": [{"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}]`},
		// The primary group of a user or a computer is a membership.
		{"primary group", []collection.Object{
			group("512", daName),
			named("1101", "ALICE@TEST.LOCAL", `"PrimaryGroupSID": "`+da+`"`),
		}, `[{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": true,
			"path": [{"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}]`},
		// A control right on a target is a step, and member is false.
		{"control", []collection.Object{
			controlled(group("512", daName), bob, "GenericAll"),
			named("1102", "BOB@TEST.LOCAL", ""),
		}, `[{"name": "BOB@TEST.LOCAL", "deleted": false, "member": false,
			"path": [{"relationship": "GenericAll", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}]`},
		// A path has a step for each edge, from the principal to the target.
		// member is false if one step is a control right. The rows are in
		// the order of the number of steps, and then of the name.
		{"more steps", []collection.Object{
			group("512", daName, it, alice),
			group("1601", "IT@TEST.LOCAL", carol),
			named("1101", "ALICE@TEST.LOCAL", aces(bob, "ForceChangePassword")),
			named("1102", "BOB@TEST.LOCAL", aces(dave, "GenericWrite")),
			named("1103", "CAROL@TEST.LOCAL", ""),
			named("1104", "DAVE@TEST.LOCAL", ""),
		}, `[
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "IT@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "BOB@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationship": "ForceChangePassword", "to": "ALICE@TEST.LOCAL", "deleted": false}, {"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "CAROL@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "IT@TEST.LOCAL", "deleted": false}, {"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "DAVE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationship": "GenericWrite", "to": "BOB@TEST.LOCAL", "deleted": false}, {"relationship": "ForceChangePassword", "to": "ALICE@TEST.LOCAL", "deleted": false},
					{"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}
		]`},
		// A principal has one row, with a shortest path. Bob reaches the
		// target in one step, and in two steps through Alice.
		{"shortest path", []collection.Object{
			controlled(group("512", daName, alice), bob, "AddMember"),
			named("1101", "ALICE@TEST.LOCAL", aces(bob, "ForceChangePassword")),
			named("1102", "BOB@TEST.LOCAL", ""),
		}, `[
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "BOB@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationship": "AddMember", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}
		]`},
		// When two paths have the same number of steps, the row has the one
		// that graph.Graph.In gives first: a control right comes before a
		// membership.
		{"control before membership", []collection.Object{
			controlled(group("512", daName, alice), alice, "GenericAll"),
			named("1101", "ALICE@TEST.LOCAL", ""),
		}, `[{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": false,
			"path": [{"relationship": "GenericAll", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}]`},
		// A target is a user or a group that has one of these RIDs: 500, 512,
		// 518, 519, 520, 526, 527, 544, 548, 549, 550, 551. Each object below
		// has a member or a control right from a different principal, and
		// only the principals of the targets have a row.
		{"targets", []collection.Object{
			named("500", "ADMINISTRATOR@TEST.LOCAL", aces("S-1-5-21-9-9-9-1001", "ForceChangePassword")),
			group("512", "G512@TEST.LOCAL", "S-1-5-21-9-9-9-1002"),
			group("518", "G518@TEST.LOCAL", "S-1-5-21-9-9-9-1003"),
			group("519", "G519@TEST.LOCAL", "S-1-5-21-9-9-9-1004"),
			group("520", "G520@TEST.LOCAL", "S-1-5-21-9-9-9-1005"),
			group("526", "G526@TEST.LOCAL", "S-1-5-21-9-9-9-1006"),
			group("527", "G527@TEST.LOCAL", "S-1-5-21-9-9-9-1007"),
			account("groups", "TEST.LOCAL-S-1-5-32-544", `"Properties": {"name": "G544@TEST.LOCAL"}, "Members": [{"ObjectIdentifier": "S-1-5-21-9-9-9-1008"}]`),
			account("groups", "TEST.LOCAL-S-1-5-32-548", `"Properties": {"name": "G548@TEST.LOCAL"}, "Members": [{"ObjectIdentifier": "S-1-5-21-9-9-9-1009"}]`),
			group("549", "G549@TEST.LOCAL", "S-1-5-21-9-9-9-1010"),
			group("550", "G550@TEST.LOCAL", "S-1-5-21-9-9-9-1011"),
			group("551", "G551@TEST.LOCAL", "S-1-5-21-9-9-9-1012"),
			// These are not targets.
			group("513", "G513@TEST.LOCAL", "S-1-5-21-9-9-9-1013"),
			group("516", "G516@TEST.LOCAL", "S-1-5-21-9-9-9-1014"),
			group("5120", "G5120@TEST.LOCAL", "S-1-5-21-9-9-9-1015"),
			group("1512", "G1512@TEST.LOCAL", "S-1-5-21-9-9-9-1016"),
			named("501", "GUEST@TEST.LOCAL", aces("S-1-5-21-9-9-9-1017", "GenericAll")),
			computer("5500", `"Properties": {"name": "WS.TEST.LOCAL"}, `+aces("S-1-5-21-9-9-9-1018", "GenericAll")),
			account("computers", "S-1-5-21-2-2-2-512", `"Properties": {"name": "C512.TEST.LOCAL"}, `+aces("S-1-5-21-9-9-9-1019", "GenericAll")),
			account("ous", "OU-512", `"Properties": {"name": "OU@TEST.LOCAL"}, `+aces("S-1-5-21-9-9-9-1020", "GenericAll")),
		}, `[
			{"name": "S-1-5-21-9-9-9-1001", "deleted": false, "member": false,
				"path": [{"relationship": "ForceChangePassword", "to": "ADMINISTRATOR@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1002", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "G512@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1003", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "G518@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1004", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "G519@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1005", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "G520@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1006", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "G526@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1007", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "G527@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1008", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "G544@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1009", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "G548@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1010", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "G549@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1011", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "G550@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1012", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "G551@TEST.LOCAL", "deleted": false}]}
		]`},
		// A target is not a reacher: Administrator is a member of Domain
		// Admins and has no row. A path ends at the first target.
		{"target is not a reacher", []collection.Object{
			group("512", daName, admin),
			named("500", "ADMINISTRATOR@TEST.LOCAL", aces(alice, "ForceChangePassword")),
			named("1101", "ALICE@TEST.LOCAL", ""),
		}, `[{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": false,
			"path": [{"relationship": "ForceChangePassword", "to": "ADMINISTRATOR@TEST.LOCAL", "deleted": false}]}]`},
		// Each edge of the graph is a step. ReadLAPSPassword, AddAllowedToAct
		// and WriteAllowedToAct give access to the host of a computer, and
		// its account can be taken from the host.
		{"rights on a computer", []collection.Object{
			group("512", daName, ws01),
			computer("2001", `"Properties": {"name": "WS01.TEST.LOCAL"}, `+
				aces(alice, "ReadLAPSPassword", bob, "AddAllowedToAct", carol, "WriteAllowedToAct", dave, "GenericAll")),
			named("1101", "ALICE@TEST.LOCAL", ""),
			named("1102", "BOB@TEST.LOCAL", ""),
			named("1103", "CAROL@TEST.LOCAL", ""),
			named("1104", "DAVE@TEST.LOCAL", ""),
		}, `[
			{"name": "WS01.TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationship": "ReadLAPSPassword", "to": "WS01.TEST.LOCAL", "deleted": false}, {"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "BOB@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationship": "AddAllowedToAct", "to": "WS01.TEST.LOCAL", "deleted": false}, {"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "CAROL@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationship": "WriteAllowedToAct", "to": "WS01.TEST.LOCAL", "deleted": false}, {"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "DAVE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationship": "GenericAll", "to": "WS01.TEST.LOCAL", "deleted": false}, {"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}
		]`},
		// A deleted object can be at each position of a path. The deleted
		// member of a row is for the principal, and the deleted member of a
		// step is for the object that the step goes to. Alice controls the
		// deleted Bob, and Bob controls the deleted group 519.
		{"deleted objects", []collection.Object{
			controlled(account("groups", testDomain+"-519", `"IsDeleted": true, "Properties": {"name": "ENTERPRISE ADMINS@TEST.LOCAL"}`), bob, "GenericAll"),
			named("1101", "ALICE@TEST.LOCAL", ""),
			named("1102", "BOB@TEST.LOCAL", `"IsDeleted": true, `+aces(alice, "ForceChangePassword")),
		}, `[
			{"name": "BOB@TEST.LOCAL", "deleted": true, "member": false,
				"path": [{"relationship": "GenericAll", "to": "ENTERPRISE ADMINS@TEST.LOCAL", "deleted": true}]},
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationship": "ForceChangePassword", "to": "BOB@TEST.LOCAL", "deleted": true},
					{"relationship": "GenericAll", "to": "ENTERPRISE ADMINS@TEST.LOCAL", "deleted": true}]}
		]`},
		// A path without deleted objects comes before a shorter path with
		// one. Alice reaches the target in two steps through the deleted Bob
		// and in three steps through Carol and IT. Dave has only the path
		// through Bob, and after Bob that path is the path of Bob.
		{"path without deleted objects first", []collection.Object{
			group("512", daName, bob, it),
			group("1601", "IT@TEST.LOCAL", carol),
			named("1101", "ALICE@TEST.LOCAL", ""),
			named("1102", "BOB@TEST.LOCAL", `"IsDeleted": true, `+aces(alice, "GenericAll", dave, "GenericAll")),
			named("1103", "CAROL@TEST.LOCAL", aces(alice, "ForceChangePassword")),
			named("1104", "DAVE@TEST.LOCAL", ""),
		}, `[
			{"name": "BOB@TEST.LOCAL", "deleted": true, "member": true,
				"path": [{"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "IT@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "CAROL@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "IT@TEST.LOCAL", "deleted": false}, {"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "DAVE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationship": "GenericAll", "to": "BOB@TEST.LOCAL", "deleted": true}, {"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationship": "ForceChangePassword", "to": "CAROL@TEST.LOCAL", "deleted": false}, {"relationship": "MemberOf", "to": "IT@TEST.LOCAL", "deleted": false},
					{"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}
		]`},
		// A principal that the collection does not have has a row, with its
		// SID as the name.
		{"unknown principal", []collection.Object{
			controlled(group("512", daName, "TEST.LOCAL-S-1-5-11"), "S-1-5-21-9-9-9-1001", "WriteDacl"),
		}, `[
			{"name": "S-1-5-21-9-9-9-1001", "deleted": false, "member": false,
				"path": [{"relationship": "WriteDacl", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "TEST.LOCAL-S-1-5-11", "deleted": false, "member": true,
				"path": [{"relationship": "MemberOf", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}
		]`},
		// A path does not go through an object that the collection does not
		// have. The primary group of Alice is such a group, and the group
		// controls the target. The group has a row, and Alice has none.
		{"unknown object in a path", []collection.Object{
			controlled(group("512", daName), "S-1-5-21-9-9-9-1601", "GenericAll"),
			named("1101", "ALICE@TEST.LOCAL", `"PrimaryGroupSID": "S-1-5-21-9-9-9-1601"`),
		}, `[{"name": "S-1-5-21-9-9-9-1601", "deleted": false, "member": false,
			"path": [{"relationship": "GenericAll", "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := section(t, report.Build(collection.Collection{Objects: tt.objects}), "reachers")
			for _, d := range diffJSON("reachers", got, decode(t, tt.want)) {
				t.Error(d)
			}
		})
	}
}
