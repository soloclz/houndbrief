package report_test

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/soloclz/houndbrief/internal/collection"
	"github.com/soloclz/houndbrief/internal/report"
)

// aces returns an Aces member that gives each right in rights to the
// principal before it: aces("S-1-5-21-1-1-1-1101", "GetChanges").
func aces(pairs ...string) string {
	var b strings.Builder
	b.WriteString(`"Aces": [`)
	for i := 0; i < len(pairs); i += 2 {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(`{"PrincipalSID": "` + pairs[i] + `", "RightName": "` + pairs[i+1] + `", "IsInherited": false}`)
	}
	b.WriteString(`]`)
	return b.String()
}

func TestBuildDCSync(t *testing.T) {
	const (
		alice = testDomain + "-1101"
		bob   = testDomain + "-1102"
		carol = testDomain + "-1103"
	)
	users := []collection.Object{
		user("1101", `"Properties": {"name": "ALICE@TEST.LOCAL", "samaccountname": "alice"}`),
		user("1102", `"Properties": {"name": "BOB@TEST.LOCAL", "samaccountname": "bob"}`),
		user("1103", `"Properties": {"name": "CAROL@TEST.LOCAL", "samaccountname": "carol"}`),
	}
	domain := func(members string) collection.Object {
		return account("domains", testDomain, `"Properties": {"name": "TEST.LOCAL"}, `+members)
	}
	tests := []struct {
		name    string
		objects []collection.Object
		want    string
	}{
		{"no objects", nil, `[]`},
		// A principal can DCSync a domain if the Aces of the domain give it
		// the right DCSync, or the two rights GetChanges and GetChangesAll.
		// The order is the order in which the principals first appear in
		// Aces.
		{"rights", append([]collection.Object{
			domain(aces(bob, "GetChanges", alice, "DCSync", carol, "GetChangesAll", bob, "GetChangesAll")),
		}, users...), `[
			{"domain": "TEST.LOCAL", "principal": "BOB@TEST.LOCAL", "deleted": false},
			{"domain": "TEST.LOCAL", "principal": "ALICE@TEST.LOCAL", "deleted": false}
		]`},
		{"not listed", append([]collection.Object{
			domain(aces(
				// One of the two rights.
				alice, "GetChanges",
				bob, "GetChangesAll",
				// Other rights, and names that differ in case.
				carol, "GetChanges", carol, "GetChangesInFilteredSet", carol, "GenericAll", carol, "getchangesall", carol, "dcsync",
				// An ACE with no principal.
				"", "DCSync",
			)),
			account("domains", "S-1-5-21-2-2-2", `"Properties": {"name": "A.LOCAL"}`),
			account("domains", "S-1-5-21-3-3-3", `"Properties": {"name": "B.LOCAL"}, "Aces": []`),
			account("domains", "S-1-5-21-4-4-4", `"Properties": {"name": "C.LOCAL"}, "Aces": null`),
			account("domains", "S-1-5-21-5-5-5", `"Properties": {"name": "D.LOCAL"}, "Aces": [{"RightName": "DCSync"}, {"PrincipalSID": null, "RightName": "DCSync"}]`),
		}, users...), `[]`},
		// Only the Aces of a domain count.
		{"other types", append([]collection.Object{
			account("groups", testDomain+"-1601", `"Properties": {"name": "G@TEST.LOCAL"}, `+aces(alice, "DCSync")),
			computer("2001", `"Properties": {"name": "WS01.TEST.LOCAL"}, `+aces(alice, "GetChanges", alice, "GetChangesAll")),
		}, users...), `[]`},
		// The two rights must be on the same domain.
		{"two domains", append([]collection.Object{
			account("domains", "S-1-5-21-2-2-2", `"Properties": {"name": "CHILD.TEST.LOCAL"}, `+aces(alice, "GetChanges", bob, "DCSync")),
			domain(aces(alice, "GetChangesAll", bob, "GetChanges", bob, "GetChangesAll")),
		}, users...), `[
			{"domain": "CHILD.TEST.LOCAL", "principal": "BOB@TEST.LOCAL", "deleted": false},
			{"domain": "TEST.LOCAL", "principal": "BOB@TEST.LOCAL", "deleted": false}
		]`},
		// A principal is listed one time for a domain.
		{"repeated", append([]collection.Object{
			domain(aces(alice, "DCSync", alice, "GetChanges", alice, "GetChangesAll", alice, "DCSync", alice, "GetChanges")),
		}, users...), `[{"domain": "TEST.LOCAL", "principal": "ALICE@TEST.LOCAL", "deleted": false}]`},
		// Each AD domain gives the rights to these principals, so they are
		// not listed: Domain Admins (512), Domain Controllers (516),
		// Enterprise Admins (519), Administrators (544) and Enterprise Domain
		// Controllers (S-1-5-9).
		{"default principals", []collection.Object{
			domain(aces(
				testDomain+"-512", "DCSync",
				testDomain+"-516", "DCSync",
				testDomain+"-519", "DCSync",
				"TEST.LOCAL-S-1-5-32-544", "DCSync",
				"TEST.LOCAL-S-1-5-9", "DCSync",
				"S-1-5-9", "DCSync",
				"S-1-5-21-9-9-9-519", "DCSync",
				// These are not default principals.
				testDomain+"-1512", "DCSync",
				testDomain+"-5160", "DCSync",
				testDomain+"-513", "DCSync",
				"TEST.LOCAL-S-1-5-11", "DCSync",
			)),
			account("groups", testDomain+"-512", `"Properties": {"name": "DOMAIN ADMINS@TEST.LOCAL"}`),
			account("groups", testDomain+"-513", `"Properties": {"name": "DOMAIN USERS@TEST.LOCAL"}`),
			account("groups", testDomain+"-1512", `"Properties": {"name": "HELPDESK@TEST.LOCAL"}`),
		}, `[
			{"domain": "TEST.LOCAL", "principal": "HELPDESK@TEST.LOCAL", "deleted": false},
			{"domain": "TEST.LOCAL", "principal": "S-1-5-21-1-1-1-5160", "deleted": false},
			{"domain": "TEST.LOCAL", "principal": "DOMAIN USERS@TEST.LOCAL", "deleted": false},
			{"domain": "TEST.LOCAL", "principal": "TEST.LOCAL-S-1-5-11", "deleted": false}
		]`},
		// A deleted principal is listed, because the rights apply again if
		// someone restores it. A principal that the collection does not have
		// is listed with its SID as the name.
		{"deleted and unknown", []collection.Object{
			domain(aces(alice, "DCSync", "S-1-5-21-9-9-9-1001", "GetChanges", "S-1-5-21-9-9-9-1001", "GetChangesAll", bob, "DCSync")),
			user("1101", `"IsDeleted": true, "Properties": {"name": "ALICE@TEST.LOCAL"}`),
			user("1102", `"IsDeleted": false, "Properties": {"name": "BOB@TEST.LOCAL"}`),
		}, `[
			{"domain": "TEST.LOCAL", "principal": "ALICE@TEST.LOCAL", "deleted": true},
			{"domain": "TEST.LOCAL", "principal": "S-1-5-21-9-9-9-1001", "deleted": false},
			{"domain": "TEST.LOCAL", "principal": "BOB@TEST.LOCAL", "deleted": false}
		]`},
		// domain is the name that graph.Graph.QualifiedName gives: the name
		// property, or else the ObjectIdentifier.
		{"domain name", append([]collection.Object{
			account("domains", testDomain, aces(alice, "DCSync")),
		}, users...), `[{"domain": "S-1-5-21-1-1-1", "principal": "ALICE@TEST.LOCAL", "deleted": false}]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := section(t, report.Build(collection.Collection{Objects: tt.objects}), "dcsync")
			for _, d := range diffJSON("dcsync", got, decode(t, tt.want)) {
				t.Error(d)
			}
		})
	}
}

// defaultDCSync reports whether id is the SID of a principal that each AD
// domain gives the rights for DCSync.
func defaultDCSync(id string) bool {
	for _, suffix := range []string{"-512", "-516", "-519", "-544", "S-1-5-9"} {
		if strings.HasSuffix(id, suffix) {
			return true
		}
	}
	return false
}

// hasDCSync reports whether rights holds DCSync, or GetChanges and
// GetChangesAll.
func hasDCSync(rights []string) bool {
	return slices.Contains(rights, "DCSync") ||
		slices.Contains(rights, "GetChanges") && slices.Contains(rights, "GetChangesAll")
}

// TestBuildDCSyncMatchesOracle compares the dcsync member of Build with rows
// that it makes from three members of each golden report.json:
//   - dcsync_findings: the principals that hold the rights themselves. bhq
//     also lists each member of such a principal, and houndbrief does not.
//   - deleted_domain_grants: the deleted principals that hold the rights.
//   - replication_aces: the principals that the collection does not have.
//
// bhq lists the default principals, and the test removes them. The rows are
// compared as a set, because bhq sorts them.
func TestBuildDCSyncMatchesOracle(t *testing.T) {
	live, deleted, unknown := 0, 0, 0
	forEachGolden(t, func(t *testing.T, c collection.Collection, want map[string]any) {
		wantRows := []any{}
		add := func(domain, principal any, isDeleted bool) {
			wantRows = append(wantRows, map[string]any{"domain": domain, "principal": principal, "deleted": isDeleted})
		}
		for _, row := range want["dcsync_findings"].([]any) {
			row := row.(map[string]any)
			id := row["principal_id"].(string)
			var rights []string
			for _, grant := range row["grants"].([]any) {
				grant := grant.(map[string]any)
				if grant["granted_to_id"] == id {
					rights = append(rights, grant["right"].(string))
				}
			}
			if hasDCSync(rights) && !defaultDCSync(id) {
				add(row["domain"], row["principal"], false)
				live++
			}
		}
		for _, row := range want["deleted_domain_grants"].([]any) {
			row := row.(map[string]any)
			principal := row["deleted"].(map[string]any)
			if row["dcsync_combination"] == true && !defaultDCSync(principal["id"].(string)) {
				add(row["domain"].(map[string]any)["name"], principal["name"], true)
				deleted++
			}
		}
		type holder struct{ domain, id string }
		var holders []holder
		rights := map[holder][]string{}
		for _, row := range want["replication_aces"].([]any) {
			row := row.(map[string]any)
			principal := row["principal"].(map[string]any)
			if principal["resolved"] == true {
				continue
			}
			h := holder{row["domain"].(map[string]any)["name"].(string), principal["id"].(string)}
			if _, ok := rights[h]; !ok {
				holders = append(holders, h)
			}
			rights[h] = append(rights[h], row["right"].(string))
		}
		for _, h := range holders {
			if hasDCSync(rights[h]) && !defaultDCSync(h.id) {
				add(h.domain, h.id, false)
				unknown++
			}
		}

		got, ok := section(t, report.Build(c), "dcsync").([]any)
		if !ok {
			t.Fatal("dcsync is not an array")
		}
		key := func(row any) string {
			m, _ := row.(map[string]any)
			return format(m["domain"]) + format(m["principal"]) + format(m["deleted"])
		}
		byKey := func(a, b any) int { return cmp.Compare(key(a), key(b)) }
		slices.SortFunc(got, byKey)
		slices.SortFunc(wantRows, byKey)
		for _, d := range diffJSON("dcsync", any(got), any(wantRows)) {
			t.Error(d)
		}
	})
	// The numbers show that the golden cases have data for the three kinds
	// of rows.
	if live != 184 || deleted != 1 || unknown != 2 {
		t.Errorf("golden rows: %d live, %d deleted, %d unknown; want 184, 1 and 2", live, deleted, unknown)
	}
}
