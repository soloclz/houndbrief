package graph_test

import (
	"fmt"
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
		{"ObjectIdentifier": "` + users + `", "Members": [{"ObjectIdentifier": "` + bob + `"}]}
	]`,
	"t_computers.json": `[{"ObjectIdentifier": "` + ws01 + `", "PrimaryGroupSID": "` + ws + `"}]`,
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
		{From: bob, To: users, Relationship: graph.MemberOf},
		// The primary group can be outside the collection.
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

// formatEdges returns edges one per line.
func formatEdges(edges []graph.Edge) string {
	var b strings.Builder
	for _, e := range edges {
		fmt.Fprintf(&b, "\t%s -%s-> %s\n", e.From, e.Relationship, e.To)
	}
	return b.String()
}
