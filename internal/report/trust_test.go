package report_test

import (
	"testing"

	"github.com/soloclz/houndbrief/internal/collection"
	"github.com/soloclz/houndbrief/internal/report"
)

func TestBuildTrusts(t *testing.T) {
	tests := []struct {
		name    string
		objects []collection.Object
		want    string
	}{
		{"no objects", nil, `[]`},
		// Each trust of a domain is one row, in the order of Objects and
		// then of Trusts. TrustAttributes is not in the row.
		{"trusts", []collection.Object{
			account("domains", "S-1-5-21-2-2-2", `"Properties": {"name": "CHILD.TEST.LOCAL"}, "Trusts": [`+
				`{"TargetDomainSid": "S-1-5-21-1-1-1", "TargetDomainName": "TEST.LOCAL", "TrustDirection": "Bidirectional", `+
				`"TrustType": "ParentChild", "IsTransitive": true, "SidFilteringEnabled": false, "TrustAttributes": 32}]`),
			account("domains", testDomain, `"Properties": {"name": "TEST.LOCAL"}, "Trusts": [`+
				`{"TargetDomainSid": "S-1-5-21-3-3-3", "TargetDomainName": "PARTNER.LOCAL", "TrustDirection": "Outbound", `+
				`"TrustType": "External", "IsTransitive": false, "SidFilteringEnabled": true, "TrustAttributes": 4}, `+
				`{"TargetDomainSid": "S-1-5-21-2-2-2", "TargetDomainName": "CHILD.TEST.LOCAL", "TrustDirection": "Bidirectional", `+
				`"TrustType": "ParentChild", "IsTransitive": true, "SidFilteringEnabled": false, "TrustAttributes": 32}]`),
		}, `[
			{"domain": "CHILD.TEST.LOCAL", "target": "TEST.LOCAL", "target_sid": "S-1-5-21-1-1-1",
				"direction": "Bidirectional", "type": "ParentChild", "transitive": true, "sid_filtering": false},
			{"domain": "TEST.LOCAL", "target": "PARTNER.LOCAL", "target_sid": "S-1-5-21-3-3-3",
				"direction": "Outbound", "type": "External", "transitive": false, "sid_filtering": true},
			{"domain": "TEST.LOCAL", "target": "CHILD.TEST.LOCAL", "target_sid": "S-1-5-21-2-2-2",
				"direction": "Bidirectional", "type": "ParentChild", "transitive": true, "sid_filtering": false}
		]`},
		{"no trusts", []collection.Object{
			account("domains", testDomain, `"Properties": {"name": "TEST.LOCAL"}`),
			account("domains", "S-1-5-21-2-2-2", `"Properties": {"name": "A.LOCAL"}, "Trusts": []`),
			account("domains", "S-1-5-21-3-3-3", `"Properties": {"name": "B.LOCAL"}, "Trusts": null`),
			// Member names are case-sensitive, so this is another member.
			account("domains", "S-1-5-21-4-4-4", `"Properties": {"name": "C.LOCAL"}, "trusts": [{"TargetDomainName": "X.LOCAL"}]`),
			// Only the trusts of domains are listed.
			user("1101", `"Properties": {"samaccountname": "alice"}, "Trusts": [{"TargetDomainName": "X.LOCAL"}]`),
			computer("2001", `"Properties": {"samaccountname": "WS01$"}, "Trusts": [{"TargetDomainName": "X.LOCAL"}]`),
		}, `[]`},
		// A member that the trust does not have, or that is null, is the
		// empty string or false. RustHound-CE writes all the members.
		{"missing members", []collection.Object{
			account("domains", testDomain, `"Properties": {"name": "TEST.LOCAL"}, "Trusts": [`+
				`{}, {"TargetDomainName": "X.LOCAL", "TargetDomainSid": null, "TrustDirection": null, "TrustType": null, `+
				`"IsTransitive": null, "SidFilteringEnabled": null}]`),
		}, `[
			{"domain": "TEST.LOCAL", "target": "", "target_sid": "", "direction": "", "type": "", "transitive": false, "sid_filtering": false},
			{"domain": "TEST.LOCAL", "target": "X.LOCAL", "target_sid": "", "direction": "", "type": "", "transitive": false, "sid_filtering": false}
		]`},
		// domain is the name that graph.Graph.QualifiedName gives: the name
		// property, or else the ObjectIdentifier.
		{"domain name", []collection.Object{
			account("domains", testDomain, `"Trusts": [{"TargetDomainName": "X.LOCAL", "TrustDirection": "Inbound", "TrustType": "Forest"}]`),
		}, `[{"domain": "S-1-5-21-1-1-1", "target": "X.LOCAL", "target_sid": "", "direction": "Inbound", "type": "Forest",
			"transitive": false, "sid_filtering": false}]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := section(t, report.Build(collection.Collection{Objects: tt.objects}), "trusts")
			for _, d := range diffJSON("trusts", got, decode(t, tt.want)) {
				t.Error(d)
			}
		})
	}
}

// TestBuildTrustsMatchesOracle compares the trusts member of each golden
// report.json with Build, after it changes the golden rows to the format of
// houndbrief: bhq writes {source_id, source, source_file, trust}, where trust
// is the trust as the collector wrote it.
func TestBuildTrustsMatchesOracle(t *testing.T) {
	rows := 0
	forEachGolden(t, func(t *testing.T, c collection.Collection, want map[string]any) {
		wantRows := []any{}
		for _, row := range want["trusts"].([]any) {
			row := row.(map[string]any)
			trust := row["trust"].(map[string]any)
			wantRows = append(wantRows, map[string]any{
				"domain":        row["source"],
				"target":        trust["TargetDomainName"],
				"target_sid":    trust["TargetDomainSid"],
				"direction":     trust["TrustDirection"],
				"type":          trust["TrustType"],
				"transitive":    trust["IsTransitive"],
				"sid_filtering": trust["SidFilteringEnabled"],
			})
		}
		rows += len(wantRows)
		got := section(t, report.Build(c), "trusts")
		for _, d := range diffJSON("trusts", got, any(wantRows)) {
			t.Error(d)
		}
	})
	// The other golden case with trusts has a TrustDirection that is a
	// number, and Load rejects it.
	if rows != 1 {
		t.Errorf("golden reports have %d trusts rows, want 1", rows)
	}
}
