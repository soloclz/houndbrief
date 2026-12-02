package report_test

import (
	"encoding/json/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/soloclz/houndbrief/internal/collection"
	"github.com/soloclz/houndbrief/internal/graph"
	"github.com/soloclz/houndbrief/internal/report"
)

func TestBuildPropertyClues(t *testing.T) {
	tests := []struct {
		name    string
		objects []collection.Object
		want    string
	}{
		{"no objects", nil, `[]`},
		// A text property is a clue if it is not empty, and a flag is a clue
		// if it is true.
		{"each property", []collection.Object{
			user("1101", `"Properties": {"name": "ALICE@TEST.LOCAL", "samaccountname": "alice", `+
				`"description": "temp pw Summer2026!", "info": "ask helpdesk", "homedirectory": "\\\\fs01\\home\\alice", `+
				`"logonscript": "login.bat", "profilepath": "\\\\fs01\\profiles\\alice", "userpassword": "a", `+
				`"unixpassword": "b", "unicodepassword": "c", "sfupassword": "d", "passwordnotreqd": true}`),
		}, `[{"id": "S-1-5-21-1-1-1-1101", "name": "ALICE@TEST.LOCAL", "type": "users", 
			"description": "temp pw Summer2026!", "info": "ask helpdesk", "homedirectory": "\\\\fs01\\home\\alice",
			"logonscript": "login.bat", "profilepath": "\\\\fs01\\profiles\\alice", "userpassword": "a",
			"unixpassword": "b", "unicodepassword": "c", "sfupassword": "d", "passwordnotreqd": true}]`},
		// An object with no clue is not listed.
		{"no clue", []collection.Object{
			user("1101", `"Properties": {"samaccountname": "alice"}`),
			user("1102", `"Properties": {"samaccountname": "bob", "description": "", "passwordnotreqd": false, "trustedtoauth": false}`),
			user("1103", `"Properties": {"samaccountname": "carol", "description": null, "passwordnotreqd": null}`),
			user("1104", `"Properties": null`),
			// Member names are case-sensitive, so these are other members.
			user("1105", `"Properties": {"samaccountname": "dave", "Description": "x", "PasswordNotReqd": true}`),
			// These properties are not clues. trustedtoauth is a member of
			// the rows of delegation.constrained.
			user("1106", `"Properties": {"samaccountname": "erin", "admincount": true, "haslaps": true, "displayname": "Erin", "trustedtoauth": true}`),
		}, `[]`},
		// A listed object has only its clues, with its id, name and type.
		{"only clues", []collection.Object{
			user("1101", `"Properties": {"samaccountname": "alice", "description": "x", "info": "", "passwordnotreqd": false, `+
				`"admincount": true, "haslaps": true, "trustedtoauth": true}`),
		}, `[{"id": "S-1-5-21-1-1-1-1101", "name": "alice", "type": "users", "description": "x"}]`},
		// A listed object also has the enabled property that its entry has, because the clues of an account that is not
		// enabled are worth less. enabled is not a clue: it does not list an
		// object.
		{"enabled", []collection.Object{
			user("1101", `"Properties": {"samaccountname": "a", "description": "x", "enabled": false}`),
			user("1102", `"Properties": {"samaccountname": "b", "description": "x", "enabled": true}`),
			user("1103", `"Properties": {"samaccountname": "c", "description": "x", "enabled": null}`),
			user("1104", `"Properties": {"samaccountname": "d", "description": "x"}`),
			user("1105", `"Properties": {"samaccountname": "e", "enabled": false}`),
			user("1106", `"Properties": {"samaccountname": "f", "enabled": true}`),
		}, `[
			{"id": "S-1-5-21-1-1-1-1101", "name": "a", "type": "users", "description": "x", "enabled": false},
			{"id": "S-1-5-21-1-1-1-1102", "name": "b", "type": "users", "description": "x", "enabled": true},
			{"id": "S-1-5-21-1-1-1-1103", "name": "c", "type": "users", "description": "x"},
			{"id": "S-1-5-21-1-1-1-1104", "name": "d", "type": "users", "description": "x"}
		]`},
		// Only users and computers are listed, because the clues are about
		// accounts. The descriptions of the other types are the default text
		// of AD in a real collection.
		{"only users and computers", []collection.Object{
			user("1101", `"Properties": {"samaccountname": "alice", "description": "u"}`),
			account("computers", testDomain+"-1300", `"Properties": {"name": "WS01.TEST.LOCAL", "description": "c"}`),
			account("groups", testDomain+"-1200", `"Properties": {"name": "IT@TEST.LOCAL", "description": "g"}`),
			account("ous", "OU-GUID", `"Properties": {"name": "SERVERS@TEST.LOCAL", "description": "o"}`),
			account("gpos", "GPO-GUID", `"Properties": {"name": "LOGON@TEST.LOCAL", "description": "p"}`),
			account("containers", "CONTAINER-GUID", `"Properties": {"name": "USERS@TEST.LOCAL", "description": "n"}`),
			account("domains", testDomain, `"Properties": {"name": "TEST.LOCAL", "description": "d"}`),
		}, `[
			{"id": "S-1-5-21-1-1-1-1300", "name": "WS01.TEST.LOCAL", "type": "computers", "description": "c"},
			{"id": "S-1-5-21-1-1-1-1101", "name": "alice", "type": "users", "description": "u"}
		]`},
		// The RID is the decimal number after the last "-" of the id. An
		// account with a RID less than 1000 is one that AD makes, such as
		// Administrator (500) and Guest (501), and is not listed. An id that
		// does not end with a number has no RID.
		{"RID of 1000 or more", []collection.Object{
			user("500", `"Properties": {"samaccountname": "Administrator", "description": "Built-in account"}`),
			user("501", `"Properties": {"samaccountname": "Guest", "passwordnotreqd": true}`),
			user("999", `"Properties": {"samaccountname": "low", "description": "x"}`),
			user("1000", `"Properties": {"samaccountname": "first", "description": "x"}`),
			account("users", "TEST.LOCAL-S-1-5-20", `"Properties": {"name": "NETWORK SERVICE@TEST.LOCAL", "description": "x"}`),
			account("users", "S-1-5-21-1-1-1-", `"Properties": {"samaccountname": "empty", "description": "x"}`),
			account("users", "S-1-5-21-1-1-1-1101x", `"Properties": {"samaccountname": "suffix", "description": "x"}`),
			account("users", "1102", `"Properties": {"samaccountname": "bare", "description": "x"}`),
			account("computers", testDomain+"-998", `"Properties": {"name": "OLD.TEST.LOCAL", "description": "x"}`),
		}, `[{"id": "S-1-5-21-1-1-1-1000", "name": "first", "type": "users", "description": "x"}]`},
		// Deleted accounts are listed. The order is by type, then by name,
		// then by id.
		{"order", []collection.Object{
			user("1102", `"Properties": {"name": "BOB@TEST.LOCAL", "samaccountname": "aaa", "description": "u2"}`),
			user("1101", `"Properties": {"name": "ALICE@TEST.LOCAL", "samaccountname": "zzz", "description": "u1"}`),
			account("users", "S-1-5-21-1-1-1-1100", `"Properties": {"name": "BOB@TEST.LOCAL", "description": "u0"}`),
			user("1103", `"IsDeleted": true, "Properties": {"name": "CAROL@TEST.LOCAL", "description": "u3"}`),
			account("computers", testDomain+"-1300", `"Properties": {"name": "WS01.TEST.LOCAL", "description": "c"}`),
		}, `[
			{"id": "S-1-5-21-1-1-1-1300", "name": "WS01.TEST.LOCAL", "type": "computers", "description": "c"},
			{"id": "S-1-5-21-1-1-1-1101", "name": "ALICE@TEST.LOCAL", "type": "users", "description": "u1"},
			{"id": "S-1-5-21-1-1-1-1100", "name": "BOB@TEST.LOCAL", "type": "users", "description": "u0"},
			{"id": "S-1-5-21-1-1-1-1102", "name": "BOB@TEST.LOCAL", "type": "users", "description": "u2"},
			{"id": "S-1-5-21-1-1-1-1103", "name": "CAROL@TEST.LOCAL", "type": "users", "description": "u3"}
		]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := section(t, report.Build(collection.Collection{Objects: tt.objects}), "property_clues")
			for _, d := range diffJSON("property_clues", got, decode(t, tt.want)) {
				t.Error(d)
			}
		})
	}
}

// clueTypes are the object types of the kinds that bhq writes in
// property_clues.
var clueTypes = map[string]string{
	"user": "users", "group": "groups", "computer": "computers", "domain": "domains",
	"gpo": "gpos", "ou": "ous", "container": "containers",
	"enterpriseca": "enterprisecas", "rootca": "rootcas", "aiaca": "aiacas",
	"ntauthstore": "ntauthstores", "certtemplate": "certtemplates", "issuancepolicy": "issuancepolicies",
}

// TestBuildPropertyCluesMatchesOracle compares the property_clues member of
// each golden report.json with Build, after it changes the golden rows to the
// format of houndbrief:
//   - A row has the member type, the object type, instead of kind, and has
//     no source_file.
//   - The clues are members of the row, and bhq writes them in the member
//     properties.
//   - admincount, haslaps and trustedtoauth are not clues.
//   - enabled is not a clue. A row has the value that the entry has, and
//     bhq writes it only when it is false.
//   - Only users and computers with a RID of 1000 or more are listed.
func TestBuildPropertyCluesMatchesOracle(t *testing.T) {
	rows, skipped := 0, 0
	forEachGolden(t, func(t *testing.T, c collection.Collection, want map[string]any) {
		golden, _ := want["property_clues"].([]any)
		wantRows := []any{}
		for i, row := range golden {
			row, _ := row.(map[string]any)
			properties, _ := row["properties"].(map[string]any)
			kind, _ := row["kind"].(string)
			typ, ok := clueTypes[kind]
			if properties == nil || !ok {
				t.Fatalf("golden property_clues[%d] = %s, want properties and a known kind", i, format(row))
			}
			delete(properties, "admincount")
			delete(properties, "haslaps")
			delete(properties, "trustedtoauth")
			delete(properties, "enabled")
			if len(properties) == 0 {
				continue
			}
			id, _ := row["id"].(string)
			if (typ != "users" && typ != "computers") || !ridAtLeast1000(id) {
				skipped++
				continue
			}
			var entry struct {
				Properties struct {
					Enabled *bool `json:"enabled"`
				}
			}
			o, ok := graph.New(c).Object(id)
			if !ok {
				t.Fatalf("golden property_clues[%d]: the collection has no object %s", i, format(row["id"]))
			}
			if err := json.Unmarshal(o.Raw, &entry); err != nil {
				t.Fatal(err)
			}
			if entry.Properties.Enabled != nil {
				properties["enabled"] = *entry.Properties.Enabled
			}
			properties["id"] = row["id"]
			properties["name"] = row["name"]
			properties["type"] = typ
			wantRows = append(wantRows, properties)
		}
		rows += len(wantRows)
		got := section(t, report.Build(c), "property_clues")
		for _, d := range diffJSON("property_clues", got, any(wantRows)) {
			t.Error(d)
		}
	})
	if rows == 0 || skipped == 0 {
		t.Fatalf("the golden reports have %d rows that houndbrief lists and %d that it does not, want both", rows, skipped)
	}
}

// ridAtLeast1000 reports whether id ends with "-" and a decimal number that
// is 1000 or more.
func ridAtLeast1000(id string) bool {
	i := strings.LastIndexByte(id, '-')
	if i < 0 {
		return false
	}
	rid, err := strconv.ParseUint(id[i+1:], 10, 32)
	return err == nil && rid >= 1000
}
