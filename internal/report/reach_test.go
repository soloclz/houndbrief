package report_test

import (
	"encoding/json/jsontext"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/soloclz/houndbrief/internal/collection"
	"github.com/soloclz/houndbrief/internal/graph"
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

// testDomainObject returns the domain object of testDomain. members holds
// more members of the entry.
func testDomainObject(members string) collection.Object {
	return account("domains", testDomain, `"Properties": {"name": "TEST.LOCAL"}, `+members)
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
			"path": [{"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}]`},
		// The primary group of a user or a computer is a membership.
		{"primary group", []collection.Object{
			group("512", daName),
			named("1101", "ALICE@TEST.LOCAL", `"PrimaryGroupSID": "`+da+`"`),
		}, `[{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": true,
			"path": [{"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}]`},
		// A control right on a target is a step, and member is false.
		{"control", []collection.Object{
			controlled(group("512", daName), bob, "GenericAll"),
			named("1102", "BOB@TEST.LOCAL", ""),
		}, `[{"name": "BOB@TEST.LOCAL", "deleted": false, "member": false,
			"path": [{"relationships": ["GenericAll"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}]`},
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
				"path": [{"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "IT@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "BOB@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["ForceChangePassword"], "to": "ALICE@TEST.LOCAL", "deleted": false}, {"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "CAROL@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "IT@TEST.LOCAL", "deleted": false}, {"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "DAVE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["GenericWrite"], "to": "BOB@TEST.LOCAL", "deleted": false}, {"relationships": ["ForceChangePassword"], "to": "ALICE@TEST.LOCAL", "deleted": false},
					{"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}
		]`},
		// A principal has a row for each object that it has an edge to and
		// that is a target or has a row. Bob reaches the target in one
		// step, and in two steps through Alice. Rows are in the order of
		// the number of steps.
		{"row for each first step", []collection.Object{
			controlled(group("512", daName, alice), bob, "AddMember"),
			named("1101", "ALICE@TEST.LOCAL", aces(bob, "ForceChangePassword")),
			named("1102", "BOB@TEST.LOCAL", ""),
		}, `[
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "BOB@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["AddMember"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "BOB@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["ForceChangePassword"], "to": "ALICE@TEST.LOCAL", "deleted": false}, {"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}
		]`},
		// The rows of a principal can go to different targets. Carol
		// controls the target Server Operators, and she controls Dave, who
		// is a member of Domain Admins. After its first step, a path is the
		// shortest path of the object of that step, so Bob has one row: he
		// controls only Carol, and the shortest path of Carol goes to
		// Server Operators. The two rights of Carol on Dave are one step.
		{"rows to different targets", []collection.Object{
			controlled(group("549", "SERVER OPERATORS@TEST.LOCAL"), carol, "GenericAll"),
			group("512", daName, dave),
			named("1102", "BOB@TEST.LOCAL", ""),
			named("1103", "CAROL@TEST.LOCAL", aces(bob, "GenericWrite")),
			named("1104", "DAVE@TEST.LOCAL", aces(carol, "GenericAll", carol, "WriteDacl")),
		}, `[
			{"name": "CAROL@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["GenericAll"], "to": "SERVER OPERATORS@TEST.LOCAL", "deleted": false}]},
			{"name": "DAVE@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "BOB@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["GenericWrite"], "to": "CAROL@TEST.LOCAL", "deleted": false}, {"relationships": ["GenericAll"], "to": "SERVER OPERATORS@TEST.LOCAL", "deleted": false}]},
			{"name": "CAROL@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["GenericAll", "WriteDacl"], "to": "DAVE@TEST.LOCAL", "deleted": false}, {"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}
		]`},
		// A path does not come back to its principal. Alice controls Bob
		// and herself, and the shortest path of Bob goes through Alice, so
		// Alice has no row through Bob and no row through herself.
		{"path that comes back", []collection.Object{
			controlled(group("512", daName), alice, "AddMember"),
			named("1101", "ALICE@TEST.LOCAL", aces(alice, "GenericWrite", bob, "ForceChangePassword")),
			named("1102", "BOB@TEST.LOCAL", aces(alice, "GenericAll")),
		}, `[
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["AddMember"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "BOB@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["ForceChangePassword"], "to": "ALICE@TEST.LOCAL", "deleted": false}, {"relationships": ["AddMember"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}
		]`},
		// A step has each relationship from its object to the next one, in
		// the order of graph.Graph.Out: control rights in the order of the
		// Aces, and then MemberOf. A right that two ACEs give is there one
		// time. A right on an object that is not the next object of the path
		// is not there: Carol also controls Dave.
		{"relationships of a step", []collection.Object{
			controlled(group("512", daName), carol, "GenericAll"),
			named("1102", "BOB@TEST.LOCAL", ""),
			named("1103", "CAROL@TEST.LOCAL", aces(bob, "GenericWrite", bob, "WriteDacl", bob, "GenericWrite")),
			named("1104", "DAVE@TEST.LOCAL", aces(carol, "GenericAll", bob, "ForceChangePassword")),
		}, `[
			{"name": "CAROL@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["GenericAll"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "BOB@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["GenericWrite", "WriteDacl"], "to": "CAROL@TEST.LOCAL", "deleted": false},
					{"relationships": ["GenericAll"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}
		]`},
		// member is true if each step of the path has MemberOf. Alice is a
		// member of the target and also controls it. Bob is a member of IT,
		// but IT only controls the target.
		{"member with a control right", []collection.Object{
			controlled(group("512", daName, alice), alice, "GenericAll", it, "WriteDacl"),
			controlled(group("1601", "IT@TEST.LOCAL", bob), bob, "AddMember"),
			named("1101", "ALICE@TEST.LOCAL", ""),
			named("1102", "BOB@TEST.LOCAL", ""),
		}, `[
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationships": ["GenericAll", "MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "IT@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["WriteDacl"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "BOB@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["AddMember", "MemberOf"], "to": "IT@TEST.LOCAL", "deleted": false},
					{"relationships": ["WriteDacl"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}
		]`},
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
				"path": [{"relationships": ["ForceChangePassword"], "to": "ADMINISTRATOR@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1002", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "G512@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1003", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "G518@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1004", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "G519@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1005", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "G520@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1006", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "G526@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1007", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "G527@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1008", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "G544@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1009", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "G548@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1010", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "G549@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1011", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "G550@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1012", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "G551@TEST.LOCAL", "deleted": false}]}
		]`},
		// A target is not a reacher: Administrator is a member of Domain
		// Admins and has no row. A path ends at the first target.
		{"target is not a reacher", []collection.Object{
			group("512", daName, admin),
			named("500", "ADMINISTRATOR@TEST.LOCAL", aces(alice, "ForceChangePassword")),
			named("1101", "ALICE@TEST.LOCAL", ""),
		}, `[{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": false,
			"path": [{"relationships": ["ForceChangePassword"], "to": "ADMINISTRATOR@TEST.LOCAL", "deleted": false}]}]`},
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
				"path": [{"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["ReadLAPSPassword"], "to": "WS01.TEST.LOCAL", "deleted": false}, {"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "BOB@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["AddAllowedToAct"], "to": "WS01.TEST.LOCAL", "deleted": false}, {"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "CAROL@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["WriteAllowedToAct"], "to": "WS01.TEST.LOCAL", "deleted": false}, {"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "DAVE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["GenericAll"], "to": "WS01.TEST.LOCAL", "deleted": false}, {"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}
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
				"path": [{"relationships": ["GenericAll"], "to": "ENTERPRISE ADMINS@TEST.LOCAL", "deleted": true}]},
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["ForceChangePassword"], "to": "BOB@TEST.LOCAL", "deleted": true},
					{"relationships": ["GenericAll"], "to": "ENTERPRISE ADMINS@TEST.LOCAL", "deleted": true}]}
		]`},
		// A deleted object as the first step gives a row too. Alice reaches
		// the target in two steps through the deleted Bob and in three
		// steps through Carol and IT, and has the two rows. Dave has only
		// the path through Bob, and after Bob that path is the path of Bob.
		{"deleted first step", []collection.Object{
			group("512", daName, bob, it),
			group("1601", "IT@TEST.LOCAL", carol),
			named("1101", "ALICE@TEST.LOCAL", ""),
			named("1102", "BOB@TEST.LOCAL", `"IsDeleted": true, `+aces(alice, "GenericAll", dave, "GenericAll")),
			named("1103", "CAROL@TEST.LOCAL", aces(alice, "ForceChangePassword")),
			named("1104", "DAVE@TEST.LOCAL", ""),
		}, `[
			{"name": "BOB@TEST.LOCAL", "deleted": true, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "IT@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["GenericAll"], "to": "BOB@TEST.LOCAL", "deleted": true}, {"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "CAROL@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "IT@TEST.LOCAL", "deleted": false}, {"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "DAVE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["GenericAll"], "to": "BOB@TEST.LOCAL", "deleted": true}, {"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["ForceChangePassword"], "to": "CAROL@TEST.LOCAL", "deleted": false}, {"relationships": ["MemberOf"], "to": "IT@TEST.LOCAL", "deleted": false},
					{"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}
		]`},
		// After its first step, a path is the shortest path of the object of
		// that step, also when the principal has a path without deleted
		// objects and that object has none. Alice is a member of Domain
		// Admins, and she controls Bob, who reaches a target only through
		// the deleted group 519.
		{"first step to an object with only a deleted path", []collection.Object{
			group("512", daName, alice),
			account("groups", testDomain+"-519", `"Properties": {"name": "ENTERPRISE ADMINS@TEST.LOCAL"}, "IsDeleted": true, `+aces(bob, "GenericAll")),
			named("1101", "ALICE@TEST.LOCAL", ""),
			named("1102", "BOB@TEST.LOCAL", aces(alice, "ForceChangePassword")),
		}, `[
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "BOB@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["GenericAll"], "to": "ENTERPRISE ADMINS@TEST.LOCAL", "deleted": true}]},
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["ForceChangePassword"], "to": "BOB@TEST.LOCAL", "deleted": false},
					{"relationships": ["GenericAll"], "to": "ENTERPRISE ADMINS@TEST.LOCAL", "deleted": true}]}
		]`},
		// A principal that the collection does not have has a row, with its
		// SID as the name.
		{"unknown principal", []collection.Object{
			controlled(group("512", daName, "TEST.LOCAL-S-1-5-11"), "S-1-5-21-9-9-9-1001", "WriteDacl"),
		}, `[
			{"name": "S-1-5-21-9-9-9-1001", "deleted": false, "member": false,
				"path": [{"relationships": ["WriteDacl"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "TEST.LOCAL-S-1-5-11", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}
		]`},
		// A path does not go through an object that the collection does not
		// have. The primary group of Alice is such a group, and the group
		// controls the target. The group has a row, and Alice has none.
		{"unknown object in a path", []collection.Object{
			controlled(group("512", daName), "S-1-5-21-9-9-9-1601", "GenericAll"),
			named("1101", "ALICE@TEST.LOCAL", `"PrimaryGroupSID": "S-1-5-21-9-9-9-1601"`),
		}, `[{"name": "S-1-5-21-9-9-9-1601", "deleted": false, "member": false,
			"path": [{"relationships": ["GenericAll"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}]`},
		// A principal that has a row has no other row through an object
		// that the collection does not have. Alice is a member of Domain
		// Admins, and her primary group is the group that the collection
		// does not have.
		{"unknown object as a first step", []collection.Object{
			controlled(group("512", daName, alice), "S-1-5-21-9-9-9-1601", "GenericAll"),
			named("1101", "ALICE@TEST.LOCAL", `"PrimaryGroupSID": "S-1-5-21-9-9-9-1601"`),
		}, `[
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "S-1-5-21-9-9-9-1601", "deleted": false, "member": false,
				"path": [{"relationships": ["GenericAll"], "to": "DOMAIN ADMINS@TEST.LOCAL", "deleted": false}]}
		]`},
		// A principal of the dcsync member of the report is a target. Carol
		// holds DCSync, and the group SYNC holds the two replication rights.
		// Carol is also a member of SYNC, and a target has no row.
		{"dcsync principal", []collection.Object{
			testDomainObject(aces(carol, "DCSync", it, "GetChanges", it, "GetChangesAll")),
			group("1601", "SYNC@TEST.LOCAL", bob, carol),
			named("1101", "ALICE@TEST.LOCAL", ""),
			named("1102", "BOB@TEST.LOCAL", ""),
			named("1103", "CAROL@TEST.LOCAL", aces(alice, "ForceChangePassword")),
		}, `[
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["ForceChangePassword"], "to": "CAROL@TEST.LOCAL", "deleted": false}]},
			{"name": "BOB@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "SYNC@TEST.LOCAL", "deleted": false}]}
		]`},
		// A principal that is in dcsync for a right that controls the domain
		// is a target too. A deleted principal of dcsync is a target.
		{"dcsync principal with a control right", []collection.Object{
			testDomainObject(aces(carol, "WriteDacl", dave, "GenericAll")),
			named("1101", "ALICE@TEST.LOCAL", ""),
			named("1102", "BOB@TEST.LOCAL", ""),
			named("1103", "CAROL@TEST.LOCAL", aces(alice, "GenericWrite")),
			named("1104", "DAVE@TEST.LOCAL", `"IsDeleted": true, `+aces(bob, "GenericAll")),
		}, `[
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["GenericWrite"], "to": "CAROL@TEST.LOCAL", "deleted": false}]},
			{"name": "BOB@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["GenericAll"], "to": "DAVE@TEST.LOCAL", "deleted": true}]}
		]`},
		// These are not targets: a principal that dcsync does not list
		// because it holds the rights by default (the group 516), a
		// principal that holds only one of the two replication rights, a
		// principal of dcsync that the collection does not have, and an
		// object that has the name of a principal of dcsync but is not it.
		{"not a dcsync principal", []collection.Object{
			testDomainObject(aces(testDomain+"-516", "DCSync", carol, "GetChanges", "S-1-5-21-9-9-9-1601", "DCSync", it, "DCSync")),
			group("516", "DOMAIN CONTROLLERS@TEST.LOCAL", alice),
			group("1601", "SYNC@TEST.LOCAL"),
			controlled(account("ous", "OU-SYNC", `"Properties": {"name": "SYNC@TEST.LOCAL"}`), alice, "GenericAll"),
			named("1101", "ALICE@TEST.LOCAL", `"PrimaryGroupSID": "S-1-5-21-9-9-9-1601"`),
			named("1103", "CAROL@TEST.LOCAL", aces(alice, "GenericAll")),
		}, `[]`},
		// A group is a target if its name before "@" is DNSADMINS. The case
		// of the letters does not matter.
		{"dnsadmins", []collection.Object{
			group("1601", "DNSADMINS@TEST.LOCAL", alice),
			account("groups", "S-1-5-21-2-2-2-1601", `"Properties": {"name": "DnsAdmins@other.local"}, "Members": [{"ObjectIdentifier": "`+bob+`"}]`),
			group("1602", "DNSADMINS", carol),
			named("1101", "ALICE@TEST.LOCAL", ""),
			named("1102", "BOB@TEST.LOCAL", ""),
			named("1103", "CAROL@TEST.LOCAL", ""),
		}, `[
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "DNSADMINS@TEST.LOCAL", "deleted": false}]},
			{"name": "BOB@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "DnsAdmins@other.local", "deleted": false}]},
			{"name": "CAROL@TEST.LOCAL", "deleted": false, "member": true,
				"path": [{"relationships": ["MemberOf"], "to": "DNSADMINS", "deleted": false}]}
		]`},
		// These are not targets: a group whose name only starts with or
		// ends with DNSADMINS, and an object with the name that is not a
		// group.
		{"not dnsadmins", []collection.Object{
			group("1601", "DNSADMINS2@TEST.LOCAL", alice),
			group("1602", "OLD DNSADMINS@TEST.LOCAL", alice),
			group("1603", "X@DNSADMINS", alice),
			named("1105", "DNSADMINS@TEST.LOCAL", aces(alice, "GenericAll")),
			computer("2001", `"Properties": {"name": "DNSADMINS@TEST.LOCAL"}, `+aces(alice, "GenericAll")),
			named("1101", "ALICE@TEST.LOCAL", ""),
		}, `[]`},
		// The computer account of a domain controller is a target, by the
		// rule of delegation.unconstrained: DC01 has the primary group 516,
		// and DC02 has the isdc property. A deleted domain controller is a
		// target too. A target has no row, so DC01 has none for its primary
		// group, and the group 516 is not a target.
		{"domain controller", []collection.Object{
			group("516", "DOMAIN CONTROLLERS@TEST.LOCAL"),
			computer("2001", `"Properties": {"name": "DC01.TEST.LOCAL"}, "PrimaryGroupSID": "`+testDomain+`-516", `+
				aces(alice, "GenericAll", alice, "WriteAllowedToAct")),
			computer("2002", `"Properties": {"name": "DC02.TEST.LOCAL", "isdc": true}, "PrimaryGroupSID": "`+testDomain+`-515", `+
				aces(it, "ReadLAPSPassword")),
			computer("2003", `"Properties": {"name": "DC03.TEST.LOCAL", "isdc": true}, "IsDeleted": true, `+
				aces(carol, "GenericWrite")),
			group("1601", "IT@TEST.LOCAL", bob),
			named("1101", "ALICE@TEST.LOCAL", ""),
			named("1102", "BOB@TEST.LOCAL", ""),
			named("1103", "CAROL@TEST.LOCAL", ""),
		}, `[
			{"name": "ALICE@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["GenericAll", "WriteAllowedToAct"], "to": "DC01.TEST.LOCAL", "deleted": false}]},
			{"name": "CAROL@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["GenericWrite"], "to": "DC03.TEST.LOCAL", "deleted": true}]},
			{"name": "IT@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["ReadLAPSPassword"], "to": "DC02.TEST.LOCAL", "deleted": false}]},
			{"name": "BOB@TEST.LOCAL", "deleted": false, "member": false,
				"path": [{"relationships": ["MemberOf"], "to": "IT@TEST.LOCAL", "deleted": false}, {"relationships": ["ReadLAPSPassword"], "to": "DC02.TEST.LOCAL", "deleted": false}]}
		]`},
		// These are not targets: a computer that is not a domain
		// controller, and a user whose primary group is 516 or whose isdc
		// property is true.
		{"not a domain controller", []collection.Object{
			computer("2001", `"Properties": {"name": "WS01.TEST.LOCAL", "isdc": false}, "PrimaryGroupSID": "`+testDomain+`-515", `+
				aces(alice, "GenericAll")),
			computer("2002", `"Properties": {"name": "WS02.TEST.LOCAL"}, `+aces(alice, "GenericAll")),
			named("1102", "BOB@TEST.LOCAL", `"PrimaryGroupSID": "`+testDomain+`-516", `+aces(alice, "GenericAll")),
			user("1103", `"Properties": {"name": "CAROL@TEST.LOCAL", "isdc": true}, `+aces(alice, "GenericAll")),
			named("1101", "ALICE@TEST.LOCAL", ""),
		}, `[]`},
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

// reachersDiffer holds the golden cases in which bhq and houndbrief do not
// have the same reachers, and the cause.
var reachersDiffer = map[string]string{
	// Eve has ReadLAPSPassword on a computer that is a target.
	"laps_read_does_not_become_computer_identity": "bhq does not use ReadLAPSPassword, AddAllowedToAct and WriteAllowedToAct as steps",
	// The primary group of Bob holds the replication rights. Bob is a
	// member of Domain Admins.
	"primary_group_replication_grants_are_not_lost_or_duplicated": "a member of a group that can DCSync is a target of bhq",
}

// TestBuildReachersMatchesOracle compares the reachers member of each golden
// report.json with Build, except for the cases in reachersDiffer. bhq has no
// row for a deleted principal or for a principal that the collection does not
// have, and its paths do not go through deleted objects, so those rows of
// houndbrief are not compared. bhq has one relationship for a step, and it is
// compared with the first relationship of the step of houndbrief. bhq has
// one row for a principal: the test checks that houndbrief has each row of
// bhq, and that it has rows for the same principals. The order of the rows is
// not compared: bhq puts rows in the order of the short names.
func TestBuildReachersMatchesOracle(t *testing.T) {
	for name := range reachersDiffer {
		if _, err := os.Stat(filepath.Join("../../testdata", name, "want/report.json")); err != nil {
			t.Errorf("reachersDiffer has %s, which is not a golden report.json case: %v", name, err)
		}
	}
	forEachGolden(t, func(t *testing.T, c collection.Collection, want map[string]any) {
		if _, name, _ := strings.Cut(t.Name(), "/"); reachersDiffer[name] != "" {
			return
		}
		g := graph.New(c)
		// short holds the short names of the objects that have a qualified
		// name. bhq writes the short name of an object.
		short := map[string][]string{}
		for _, o := range c.Objects {
			qualified := g.QualifiedName(o.ObjectIdentifier)
			if name := g.Name(o.ObjectIdentifier); !slices.Contains(short[qualified], name) {
				short[qualified] = append(short[qualified], name)
			}
		}

		// A row of bhq has the id of the principal. Its path has the name
		// of each object, and the relationship from that object to the next.
		var wantRows []any
		for _, row := range want["reachers"].([]any) {
			row := row.(map[string]any)
			nodes := row["path"].([]any)
			steps := []any{}
			for i, node := range nodes[:len(nodes)-1] {
				steps = append(steps, map[string]any{
					"relationship": node.(map[string]any)["via"],
					"to":           nodes[i+1].(map[string]any)["name"],
				})
			}
			wantRows = append(wantRows, map[string]any{"name": g.QualifiedName(row["id"].(string)), "path": steps})
		}

		var gotRows []any
	rows:
		for _, row := range section(t, report.Build(c), "reachers").([]any) {
			row := row.(map[string]any)
			if _, ok := short[row["name"].(string)]; !ok || row["deleted"] == true {
				continue
			}
			steps := []any{}
			for _, step := range row["path"].([]any) {
				step := step.(map[string]any)
				if step["deleted"] == true {
					continue rows
				}
				names := short[step["to"].(string)]
				if len(names) != 1 {
					t.Fatalf("%s is the qualified name of objects with %d short names, want 1", format(step["to"]), len(names))
				}
				// bhq writes the relationship that it finds first.
				steps = append(steps, map[string]any{"relationship": step["relationships"].([]any)[0], "to": names[0]})
			}
			gotRows = append(gotRows, map[string]any{"name": row["name"], "path": steps})
		}

		key := func(row any) string {
			fields := []string{row.(map[string]any)["name"].(string)}
			for _, step := range row.(map[string]any)["path"].([]any) {
				step := step.(map[string]any)
				fields = append(fields, step["relationship"].(string), step["to"].(string))
			}
			return strings.Join(fields, "\x00")
		}
		// bhq has one row for a principal. houndbrief has that row, and a
		// row for each other first step of the principal.
		gotKeys, gotNames, wantNames := map[string]bool{}, map[string]bool{}, map[string]bool{}
		for _, row := range gotRows {
			gotKeys[key(row)] = true
			gotNames[row.(map[string]any)["name"].(string)] = true
		}
		for _, row := range wantRows {
			wantNames[row.(map[string]any)["name"].(string)] = true
			if !gotKeys[key(row)] {
				t.Errorf("reachers has no row %s\n got %s", format(row), format(gotRows))
			}
		}
		for name := range gotNames {
			if !wantNames[name] {
				t.Errorf("reachers has rows for %s, and bhq has none\n got %s\nwant %s", name, format(gotRows), format(wantRows))
			}
		}
	})
}
