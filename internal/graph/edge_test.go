package graph_test

import (
	"fmt"
	"iter"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/free8ear/houndbrief/internal/graph"
)

// Identifiers of the objects in TestEdges.
const (
	alice    = "S-1-5-21-1-1-1-1101"
	bob      = "S-1-5-21-1-1-1-1102"
	carol    = "S-1-5-21-1-1-1-1103"
	admins   = "S-1-5-21-1-1-1-512"
	users    = "S-1-5-21-1-1-1-513"
	ws01     = "S-1-5-21-1-1-1-1201"
	domain   = "S-1-5-21-1-1-1"
	gpo      = "GPO-1"
	outsider = "S-1-5-21-9-9-9-1000" // not in the collection
	ea       = "S-1-5-21-1-1-1-519"  // not in the collection
	ws       = "S-1-5-21-1-1-1-515"  // not in the collection
)

// edgesFixture is a collection with one or more objects of each kind of
// edge source.
var edgesFixture = map[string]string{
	"t_users.json": `[
		{"ObjectIdentifier": "` + alice + `", "PrimaryGroupSID": "` + users + `",
		 "Members": [{"ObjectIdentifier": "` + bob + `"}],
		 "Aces": [
			{"PrincipalSID": "` + bob + `", "RightName": "ForceChangePassword"},
			{"PrincipalSID": "` + bob + `", "RightName": "ReadProperty"},
			{"PrincipalSID": "", "RightName": "GenericAll"},
			{"PrincipalSID": null, "RightName": "GenericAll"},
			{"PrincipalSID": "` + carol + `", "RightName": ""},
			{"PrincipalSID": "` + carol + `"},
			{"PrincipalSID": "` + carol + `", "RightName": "genericall"}
		 ]},
		{"ObjectIdentifier": "` + bob + `", "PrimaryGroupSID": "", "IsDeleted": true,
		 "Aces": [{"PrincipalSID": "` + alice + `", "RightName": "GenericWrite"}]},
		{"ObjectIdentifier": "` + carol + `", "PrimaryGroupSID": null}
	]`,
	"t_groups.json": `[
		{"ObjectIdentifier": "` + admins + `", "PrimaryGroupSID": "` + users + `",
		 "Aces": [
			{"PrincipalSID": "` + ea + `", "RightName": "GenericAll"},
			{"PrincipalSID": "` + bob + `", "RightName": "WriteDacl"},
			{"PrincipalSID": "` + bob + `", "RightName": "WriteDacl"}
		 ],
		 "Members": [
			{"ObjectIdentifier": "` + alice + `", "ObjectType": "User"},
			{"ObjectIdentifier": ""},
			{"ObjectIdentifier": null},
			{"ObjectType": "User"},
			{"ObjectIdentifier": "` + alice + `", "ObjectType": "User"},
			{"ObjectIdentifier": "` + outsider + `"}
		 ]},
		{"ObjectIdentifier": "` + users + `",
		 "Aces": [{"PrincipalSID": "` + carol + `", "RightName": "AddMember"}],
		 "Members": [{"ObjectIdentifier": "` + bob + `"}]}
	]`,
	"t_computers.json": `[{"ObjectIdentifier": "` + ws01 + `", "PrimaryGroupSID": "` + ws + `",
		"Aces": [{"PrincipalSID": "` + ws01 + `", "RightName": "WriteAccountRestrictions"}]}]`,
	"t_domains.json": `[{"ObjectIdentifier": "` + domain + `", "Aces": [
		{"PrincipalSID": "` + bob + `", "RightName": "GetChanges"},
		{"PrincipalSID": "` + bob + `", "RightName": "GetChangesAll"},
		{"PrincipalSID": "` + bob + `", "RightName": "GetChangesInFilteredSet"},
		{"PrincipalSID": "` + bob + `", "RightName": "DCSync"},
		{"PrincipalSID": "` + alice + `", "RightName": "WriteOwner"}
	]}]`,
	"t_gpos.json": `[{"ObjectIdentifier": "` + gpo + `", "Aces": [{"PrincipalSID": "` + bob + `", "RightName": "Owns"}]}]`,
}

func TestEdges(t *testing.T) {
	g := load(t, edgesFixture)
	// In the order of the objects (users, groups, computers, domains, gpos),
	// and in each object: Aces, then Members of a group, then the
	// PrimaryGroupSID of a user or a computer.
	want := []graph.Edge{
		{From: bob, To: alice, Relationship: "ForceChangePassword"},
		{From: alice, To: users, Relationship: graph.MemberOf},
		// A deleted object has edges too.
		{From: alice, To: bob, Relationship: "GenericWrite"},
		// The principal of an ACE can be outside the collection. The second
		// WriteDacl ACE of bob is the same edge.
		{From: ea, To: admins, Relationship: "GenericAll"},
		{From: bob, To: admins, Relationship: "WriteDacl"},
		// The second member entry of alice is the same edge. A member can be
		// outside the collection.
		{From: alice, To: admins, Relationship: graph.MemberOf},
		{From: outsider, To: admins, Relationship: graph.MemberOf},
		{From: carol, To: users, Relationship: "AddMember"},
		{From: bob, To: users, Relationship: graph.MemberOf},
		// An object can have an ACE for itself. The primary group can be
		// outside the collection.
		{From: ws01, To: ws01, Relationship: "WriteAccountRestrictions"},
		{From: ws01, To: ws, Relationship: graph.MemberOf},
		{From: alice, To: domain, Relationship: "WriteOwner"},
		{From: bob, To: gpo, Relationship: "Owns"},
	}
	edges := g.Edges()
	got := slices.Collect(edges)
	if !slices.Equal(got, want) {
		t.Errorf("Edges =\n%s\nwant\n%s", formatEdges(got), formatEdges(want))
	}
	if graph.MemberOf != "MemberOf" {
		t.Errorf("MemberOf = %q, want %q, as report.json writes it", graph.MemberOf, "MemberOf")
	}

	// A Seq can be used more than once.
	if again := slices.Collect(edges); !slices.Equal(again, got) {
		t.Errorf("Edges used again =\n%s\nwant the same as the first time", formatEdges(again))
	}

	// The loop body can stop the iteration. If Edges calls yield again after
	// yield returns false, the range statement panics.
	var first []graph.Edge
	for e := range g.Edges() {
		first = append(first, e)
		break
	}
	if len(first) != 1 || first[0] != want[0] {
		t.Errorf("first edge = %v, want %v", first, want[:1])
	}
}

func TestEdgesControlRights(t *testing.T) {
	rights := []string{
		"GenericAll", "GenericWrite", "WriteDacl", "WriteOwner", "Owns",
		"AllExtendedRights", "ForceChangePassword", "AddMember", "AddSelf",
		"AddKeyCredentialLink", "WriteAccountRestrictions", "WriteSPN",
		"ReadLAPSPassword", "ReadGMSAPassword", "AddAllowedToAct", "WriteAllowedToAct",
	}
	// Rights that are not control rights. The replication rights give
	// DCSync, which the report finds from the Aces of the domains.
	others := []string{
		"GetChanges", "GetChangesAll", "GetChangesInFilteredSet", "DCSync",
		"Enroll", "AutoEnroll", "ReadProperty", "MemberOf", "GENERICALL", "genericall",
	}
	var aces []string
	var want []graph.Edge
	for i, right := range slices.Concat(rights, others) {
		principal := fmt.Sprintf("S-1-5-21-1-1-1-%d", 2000+i)
		aces = append(aces, fmt.Sprintf(`{"PrincipalSID": "%s", "RightName": "%s"}`, principal, right))
		if i < len(rights) {
			want = append(want, graph.Edge{From: principal, To: alice, Relationship: right})
		}
	}
	g := load(t, map[string]string{
		"t_users.json": `[{"ObjectIdentifier": "` + alice + `", "Aces": [` + strings.Join(aces, ", ") + `]}]`,
	})
	if got := slices.Collect(g.Edges()); !slices.Equal(got, want) {
		t.Errorf("Edges =\n%s\nwant\n%s", formatEdges(got), formatEdges(want))
	}
}

// TestEdgesMatchOracle compares the edges of each golden collection with
// the from_id, edge and to_id of the recorded_edges rows of report.json,
// which hold each edge once.
func TestEdgesMatchOracle(t *testing.T) {
	for _, tc := range loadOracleCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			got := slices.Collect(graph.New(tc.c).Edges())
			seen := map[graph.Edge]bool{}
			for _, e := range got {
				if seen[e] {
					t.Errorf("Edges has %v more than once", e)
				}
				seen[e] = true
			}

			want := map[graph.Edge]bool{}
			for _, row := range list(tc.report["recorded_edges"]) {
				row := row.(map[string]any)
				e := graph.Edge{
					From:         row["from_id"].(string),
					To:           row["to_id"].(string),
					Relationship: row["edge"].(string),
				}
				want[e] = true
				if !seen[e] {
					t.Errorf("Edges does not have %v", e)
				}
			}
			for _, e := range got {
				if !want[e] {
					t.Errorf("Edges has %v, which report.json does not have", e)
				}
			}
		})
	}
}

func TestOutIn(t *testing.T) {
	g := load(t, edgesFixture)
	// The Edges of edgesFixture, by name.
	var (
		bobFCPAlice      = graph.Edge{From: bob, To: alice, Relationship: "ForceChangePassword"}
		aliceMemberUsers = graph.Edge{From: alice, To: users, Relationship: graph.MemberOf}
		aliceGWBob       = graph.Edge{From: alice, To: bob, Relationship: "GenericWrite"}
		eaGAAdmins       = graph.Edge{From: ea, To: admins, Relationship: "GenericAll"}
		bobWDAdmins      = graph.Edge{From: bob, To: admins, Relationship: "WriteDacl"}
		aliceMemberAdm   = graph.Edge{From: alice, To: admins, Relationship: graph.MemberOf}
		outsiderMember   = graph.Edge{From: outsider, To: admins, Relationship: graph.MemberOf}
		carolAMUsers     = graph.Edge{From: carol, To: users, Relationship: "AddMember"}
		bobMemberUsers   = graph.Edge{From: bob, To: users, Relationship: graph.MemberOf}
		ws01WARws01      = graph.Edge{From: ws01, To: ws01, Relationship: "WriteAccountRestrictions"}
		ws01MemberWS     = graph.Edge{From: ws01, To: ws, Relationship: graph.MemberOf}
		aliceWODomain    = graph.Edge{From: alice, To: domain, Relationship: "WriteOwner"}
		bobOwnsGPO       = graph.Edge{From: bob, To: gpo, Relationship: "Owns"}
	)
	tests := []struct {
		name    string
		id      string
		out, in []graph.Edge
	}{
		// Edges records aliceMemberUsers before aliceGWBob.
		{"alice", alice,
			[]graph.Edge{aliceGWBob, aliceWODomain, aliceMemberUsers, aliceMemberAdm},
			[]graph.Edge{bobFCPAlice}},
		// A deleted object has edges too.
		{"bob", bob,
			[]graph.Edge{bobFCPAlice, bobWDAdmins, bobOwnsGPO, bobMemberUsers},
			[]graph.Edge{aliceGWBob}},
		{"carol", carol, []graph.Edge{carolAMUsers}, nil},
		{"admins", admins, nil,
			[]graph.Edge{eaGAAdmins, bobWDAdmins, aliceMemberAdm, outsiderMember}},
		// Edges records aliceMemberUsers, from the PrimaryGroupSID of alice,
		// before carolAMUsers.
		{"users", users, nil,
			[]graph.Edge{carolAMUsers, aliceMemberUsers, bobMemberUsers}},
		// An edge from an object to itself is in both Out and In.
		{"ws01", ws01, []graph.Edge{ws01WARws01, ws01MemberWS}, []graph.Edge{ws01WARws01}},
		{"domain", domain, nil, []graph.Edge{aliceWODomain}},
		{"gpo", gpo, nil, []graph.Edge{bobOwnsGPO}},
		// Ids that are not in the collection can have edges.
		{"outsider", outsider, []graph.Edge{outsiderMember}, nil},
		{"ea", ea, []graph.Edge{eaGAAdmins}, nil},
		{"ws", ws, nil, []graph.Edge{ws01MemberWS}},
		{"no edges", "S-1-5-21-9-9-9-2000", nil, nil},
		{"empty id", "", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkSeq(t, fmt.Sprintf("Out(%q)", tt.id), g.Out(tt.id), tt.out)
			checkSeq(t, fmt.Sprintf("In(%q)", tt.id), g.In(tt.id), tt.in)
		})
	}
}

// checkSeq checks that seq, the result of call, gives want, and gives it
// again when it is used again. It also stops the loop after each element: if
// seq calls yield again after yield returns false, the range statement
// panics.
func checkSeq(t *testing.T, call string, seq iter.Seq[graph.Edge], want []graph.Edge) {
	t.Helper()
	for _, use := range []string{"", " used again"} {
		if got := slices.Collect(seq); !slices.Equal(got, want) {
			t.Errorf("%s%s =\n%s\nwant\n%s", call, use, formatEdges(got), formatEdges(want))
			return
		}
	}
	for n := 1; n <= len(want); n++ {
		var got []graph.Edge
		for e := range seq {
			got = append(got, e)
			if len(got) == n {
				break
			}
		}
		if !slices.Equal(got, want[:n]) {
			t.Errorf("%s stopped after %d edges =\n%s\nwant\n%s", call, n, formatEdges(got), formatEdges(want[:n]))
		}
	}
}

// TestOutInMatchOracle checks Out and In on each golden collection against
// Edges: for each id, Out(id) holds the edges from id and In(id) the edges to
// id, with the control edges first and then the MemberOf edges, each in the
// order of Edges.
func TestOutInMatchOracle(t *testing.T) {
	for _, tc := range loadOracleCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			g := graph.New(tc.c)
			edges := slices.Collect(g.Edges())
			ids := map[string]bool{}
			for _, o := range tc.c.Objects {
				ids[o.ObjectIdentifier] = true
			}
			for _, e := range edges {
				ids[e.From] = true
				ids[e.To] = true
			}
			for _, id := range slices.Sorted(maps.Keys(ids)) {
				want := controlFirst(edges, func(e graph.Edge) bool { return e.From == id })
				if got := slices.Collect(g.Out(id)); !slices.Equal(got, want) {
					t.Errorf("Out(%q) =\n%s\nwant\n%s", id, formatEdges(got), formatEdges(want))
				}
				want = controlFirst(edges, func(e graph.Edge) bool { return e.To == id })
				if got := slices.Collect(g.In(id)); !slices.Equal(got, want) {
					t.Errorf("In(%q) =\n%s\nwant\n%s", id, formatEdges(got), formatEdges(want))
				}
			}
		})
	}
}

// controlFirst returns the edges for which keep returns true, the control
// edges first and then the MemberOf edges, each in their order in edges.
func controlFirst(edges []graph.Edge, keep func(graph.Edge) bool) []graph.Edge {
	var control, member []graph.Edge
	for _, e := range edges {
		switch {
		case !keep(e):
		case e.Relationship == graph.MemberOf:
			member = append(member, e)
		default:
			control = append(control, e)
		}
	}
	return append(control, member...)
}

// formatEdges returns edges one per line.
func formatEdges(edges []graph.Edge) string {
	var b strings.Builder
	for _, e := range edges {
		fmt.Fprintf(&b, "\t%s -%s-> %s\n", e.From, e.Relationship, e.To)
	}
	return b.String()
}
