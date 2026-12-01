package collection

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// recordLists are the entry members that hold an array of records. Each
// element must be an object, and its members recordKeys must be strings.
var recordLists = []string{
	"Aces", "Members", "LocalGroups", "UserRights", "Links", "ChildObjects",
	"AllowedToAct", "AllowedToDelegate", "EnabledCertTemplates", "HttpEnrollmentEndpoints",
}

var recordKeys = []string{"ObjectIdentifier", "GUID", "PrincipalSID", "RightName", "Privilege"}

// objectMembers are the entry members that must be objects.
var objectMembers = []string{"Properties", "ContainedBy", "GPOChanges", "CARegistryData", "GroupLink"}

// sessionMembers are the entry members that hold an object with a Results
// array of sessions.
var sessionMembers = []string{"Sessions", "PrivilegedSessions", "RegistrySessions"}

// gpoChangeLists are the members of GPOChanges that hold an array of objects.
var gpoChangeLists = []string{"LocalAdmins", "RemoteDesktopUsers", "DcomUsers", "PSRemoteUsers", "AffectedComputers"}

// propertyLists are the members of Properties that must be arrays.
var propertyLists = []string{
	"sidhistory", "effectiveekus", "ekus", "certthumbprints", "certchain",
	"unresolvedpublishedtemplates", "issuancepolicies",
}

// schemaCase is one entry member and the JSON pointer of the error that it
// gives, or "" if Load accepts it.
type schemaCase struct {
	member  string // `"Name": value`, added to an entry
	pointer string
}

// schemaCases returns the cases of TestLoadSchema.
func schemaCases() []schemaCase {
	var cases []schemaCase
	accept := func(member string) { cases = append(cases, schemaCase{member, ""}) }
	reject := func(pointer, member string) { cases = append(cases, schemaCase{member, pointer}) }

	// Every container may be null.
	for _, names := range [][]string{objectMembers, recordLists, sessionMembers, {"HasSIDHistory"}} {
		for _, name := range names {
			accept(fmt.Sprintf(`"%s": null`, name))
		}
	}

	for _, name := range objectMembers {
		accept(fmt.Sprintf(`"%s": {"Other": [1, "x"]}`, name))
		reject("/"+name, fmt.Sprintf(`"%s": "x"`, name))
		reject("/"+name, fmt.Sprintf(`"%s": []`, name))
	}

	for i, name := range recordLists {
		key := recordKeys[i%len(recordKeys)]
		accept(fmt.Sprintf(`"%s": []`, name))
		accept(fmt.Sprintf(`"%s": [{"%s": "S-1-5-21-1-1-1-1101", "Other": 5}]`, name, key))
		accept(fmt.Sprintf(`"%s": [{"%s": null}]`, name, key))
		// Member names are case-sensitive, so this is another member.
		accept(fmt.Sprintf(`"%s": [{"%s": 5}]`, name, strings.ToLower(key)))
		reject("/"+name, fmt.Sprintf(`"%s": "x"`, name))
		reject("/"+name, fmt.Sprintf(`"%s": {}`, name))
		reject("/"+name+"/0", fmt.Sprintf(`"%s": ["x"]`, name))
		reject("/"+name+"/1", fmt.Sprintf(`"%s": [{}, 5]`, name))
		reject(fmt.Sprintf("/%s/0/%s", name, key), fmt.Sprintf(`"%s": [{"%s": 5}]`, name, key))
		reject(fmt.Sprintf("/%s/0/%s", name, key), fmt.Sprintf(`"%s": [{"%s": ["S-1"]}]`, name, key))
	}

	// The records of LocalGroups and UserRights hold a Results array of
	// objects.
	for _, name := range []string{"LocalGroups", "UserRights"} {
		accept(fmt.Sprintf(`"%s": [{"Name": "x", "Results": [{"ObjectIdentifier": "S-1", "ObjectType": "User"}]}]`, name))
		accept(fmt.Sprintf(`"%s": [{"Results": null}]`, name))
		reject("/"+name+"/0/Results", fmt.Sprintf(`"%s": [{"Results": "x"}]`, name))
		reject("/"+name+"/0/Results/0", fmt.Sprintf(`"%s": [{"Results": ["x"]}]`, name))
	}

	for i, name := range sessionMembers {
		key := []string{"UserSID", "ComputerSID"}[i%2]
		accept(fmt.Sprintf(`"%s": {"Collected": true, "Results": [{"UserSID": "S-1", "ComputerSID": null, "Other": 5}]}`, name))
		accept(fmt.Sprintf(`"%s": {"Results": null}`, name))
		reject("/"+name, fmt.Sprintf(`"%s": []`, name))
		reject("/"+name+"/Results", fmt.Sprintf(`"%s": {"Results": {}}`, name))
		reject("/"+name+"/Results/0", fmt.Sprintf(`"%s": {"Results": [5]}`, name))
		reject(fmt.Sprintf("/%s/Results/0/%s", name, key), fmt.Sprintf(`"%s": {"Results": [{"%s": 5}]}`, name, key))
	}

	for _, name := range gpoChangeLists {
		accept(fmt.Sprintf(`"GPOChanges": {"%s": [{"ObjectIdentifier": "S-1"}]}`, name))
		reject("/GPOChanges/"+name, fmt.Sprintf(`"GPOChanges": {"%s": "x"}`, name))
		reject("/GPOChanges/"+name+"/0", fmt.Sprintf(`"GPOChanges": {"%s": [5]}`, name))
	}

	accept(`"CARegistryData": {"CASecurity": {"Collected": true, "Data": [{"Aces": "not checked"}]}}`)
	accept(`"CARegistryData": {"CASecurity": null}`)
	reject("/CARegistryData/CASecurity", `"CARegistryData": {"CASecurity": []}`)
	reject("/CARegistryData/CASecurity/Data", `"CARegistryData": {"CASecurity": {"Data": "x"}}`)
	reject("/CARegistryData/CASecurity/Data/0", `"CARegistryData": {"CASecurity": {"Data": [5]}}`)

	// The elements of HasSIDHistory and of the arrays in Properties are not
	// checked.
	accept(`"HasSIDHistory": [1, "x", null, {}]`)
	reject("/HasSIDHistory", `"HasSIDHistory": "x"`)
	reject("/HasSIDHistory", `"HasSIDHistory": {}`)
	for _, name := range propertyLists {
		accept(fmt.Sprintf(`"Properties": {"%s": [1, "x"], "name": "X", "enabled": true}`, name))
		reject("/Properties/"+name, fmt.Sprintf(`"Properties": {"%s": "x"}`, name))
	}

	// The graph package reads these members.
	accept(`"Properties": {"name": "ALICE@TEST.LOCAL", "samaccountname": "alice"}`)
	accept(`"Properties": {"name": null, "samaccountname": null}`)
	accept(`"Properties": {"Name": 5, "SAMAccountName": 5}`)
	reject("/Properties/name", `"Properties": {"name": 5}`)
	reject("/Properties/samaccountname", `"Properties": {"samaccountname": ["alice"]}`)
	accept(`"IsDeleted": true`)
	accept(`"IsDeleted": false`)
	accept(`"IsDeleted": null`)
	accept(`"isdeleted": "true"`)
	reject("/IsDeleted", `"IsDeleted": "true"`)
	reject("/IsDeleted", `"IsDeleted": 1`)
	accept(`"PrimaryGroupSID": "S-1-5-21-1-1-1-513"`)
	accept(`"PrimaryGroupSID": null`)
	accept(`"primarygroupsid": 513`)
	reject("/PrimaryGroupSID", `"PrimaryGroupSID": 513`)
	reject("/PrimaryGroupSID", `"PrimaryGroupSID": ["S-1-5-21-1-1-1-513"]`)

	// The report package reads these members.
	accept(`"Properties": {"dontreqpreauth": true}`)
	accept(`"Properties": {"dontreqpreauth": false}`)
	accept(`"Properties": {"dontreqpreauth": null}`)
	accept(`"Properties": {"DontReqPreauth": 1}`)
	reject("/Properties/dontreqpreauth", `"Properties": {"dontreqpreauth": 1}`)
	reject("/Properties/dontreqpreauth", `"Properties": {"dontreqpreauth": "true"}`)
	accept(`"Properties": {"hasspn": true, "serviceprincipalnames": ["MSSQLSvc/db.test.local:1433"], ` +
		`"admincount": false, "enabled": true, "pwdlastset": 1700000000}`)
	accept(`"Properties": {"hasspn": null, "serviceprincipalnames": null, "admincount": null, "enabled": null, "pwdlastset": null}`)
	accept(`"Properties": {"serviceprincipalnames": [], "pwdlastset": -1}`)
	accept(`"Properties": {"HasSPN": 1, "ServicePrincipalNames": "x", "AdminCount": 1, "Enabled": 1, "PwdLastSet": "x"}`)
	for _, name := range []string{"hasspn", "admincount", "enabled"} {
		reject("/Properties/"+name, fmt.Sprintf(`"Properties": {"%s": 1}`, name))
		reject("/Properties/"+name, fmt.Sprintf(`"Properties": {"%s": "true"}`, name))
	}
	reject("/Properties/serviceprincipalnames", `"Properties": {"serviceprincipalnames": "MSSQLSvc/db"}`)
	reject("/Properties/serviceprincipalnames/1", `"Properties": {"serviceprincipalnames": ["MSSQLSvc/db", 5]}`)

	// Trusts holds an array of objects. RustHound-CE writes four strings
	// and two bools that houndbrief reads.
	accept(`"Trusts": null`)
	accept(`"Trusts": []`)
	accept(`"Trusts": [{"TargetDomainSid": "S-1-5-21-2-2-2", "TargetDomainName": "OTHER.LOCAL", "TrustDirection": "Inbound", ` +
		`"TrustType": "Forest", "IsTransitive": true, "SidFilteringEnabled": false, "TrustAttributes": 8}]`)
	accept(`"Trusts": [{}]`)
	// TrustAttributes is not read, so any value is accepted.
	accept(`"Trusts": [{"TrustAttributes": "x", "Other": [1]}]`)
	reject("/Trusts", `"Trusts": "x"`)
	reject("/Trusts", `"Trusts": {}`)
	reject("/Trusts/0", `"Trusts": ["x"]`)
	reject("/Trusts/1", `"Trusts": [{}, 5]`)
	for _, name := range []string{"TargetDomainSid", "TargetDomainName", "TrustDirection", "TrustType"} {
		accept(fmt.Sprintf(`"Trusts": [{"%s": null}]`, name))
		// Member names are case-sensitive, so this is another member.
		accept(fmt.Sprintf(`"Trusts": [{"%s": 5}]`, strings.ToLower(name)))
		reject("/Trusts/0/"+name, fmt.Sprintf(`"Trusts": [{"%s": 5}]`, name))
		reject("/Trusts/1/"+name, fmt.Sprintf(`"Trusts": [{}, {"%s": ["x"]}]`, name))
	}
	for _, name := range []string{"IsTransitive", "SidFilteringEnabled"} {
		accept(fmt.Sprintf(`"Trusts": [{"%s": null}]`, name))
		reject("/Trusts/0/"+name, fmt.Sprintf(`"Trusts": [{"%s": 1}]`, name))
		reject("/Trusts/0/"+name, fmt.Sprintf(`"Trusts": [{"%s": "true"}]`, name))
	}

	accept(`"Properties": {"allowedtodelegate": ["HTTP/backend.test.local"]}`)
	accept(`"Properties": {"allowedtodelegate": []}`)
	accept(`"Properties": {"allowedtodelegate": null}`)
	reject("/Properties/allowedtodelegate", `"Properties": {"allowedtodelegate": "HTTP/backend.test.local"}`)
	reject("/Properties/allowedtodelegate/1", `"Properties": {"allowedtodelegate": ["HTTP/backend.test.local", 5]}`)
	reject("/Properties/pwdlastset", `"Properties": {"pwdlastset": "1700000000"}`)
	reject("/Properties/pwdlastset", `"Properties": {"pwdlastset": 1.5}`)

	accept(`"Properties": {"useraccountcontrol": 4096}`)
	accept(`"Properties": {"useraccountcontrol": null}`)
	accept(`"Properties": {"UserAccountControl": "x"}`)
	reject("/Properties/useraccountcontrol", `"Properties": {"useraccountcontrol": "4096"}`)
	reject("/Properties/useraccountcontrol", `"Properties": {"useraccountcontrol": 4096.5}`)

	for _, name := range []string{
		"description", "info", "homedirectory", "logonscript", "profilepath",
		"userpassword", "unixpassword", "unicodepassword", "sfupassword",
	} {
		accept(fmt.Sprintf(`"Properties": {"%s": "x"}`, name))
		accept(fmt.Sprintf(`"Properties": {"%s": null}`, name))
		reject("/Properties/"+name, fmt.Sprintf(`"Properties": {"%s": 5}`, name))
		reject("/Properties/"+name, fmt.Sprintf(`"Properties": {"%s": ["x"]}`, name))
	}
	for _, name := range []string{"passwordnotreqd", "trustedtoauth", "isdc", "unconstraineddelegation"} {
		accept(fmt.Sprintf(`"Properties": {"%s": true}`, name))
		accept(fmt.Sprintf(`"Properties": {"%s": null}`, name))
		reject("/Properties/"+name, fmt.Sprintf(`"Properties": {"%s": 1}`, name))
		reject("/Properties/"+name, fmt.Sprintf(`"Properties": {"%s": "true"}`, name))
	}

	// The BloodHound 4 members for the local groups of a computer are not
	// read, so any value is accepted.
	for _, name := range gpoChangeLists[:4] {
		accept(fmt.Sprintf(`"%s": 5`, name))
	}
	return cases
}

// TestLoadSchema checks that Load rejects an entry whose container members
// have the wrong JSON type, as the analyzers expect them, and accepts the
// rest. The error wraps a *json.SemanticError that points at the member.
func TestLoadSchema(t *testing.T) {
	for _, tt := range schemaCases() {
		name := tt.member
		if tt.pointer != "" {
			name = "reject " + name
		}
		t.Run(name, func(t *testing.T) {
			entry := `{"ObjectIdentifier": "S-1-5-21-1-1-1-2001", ` + tt.member + `}`
			fsys := mapFS(map[string]string{
				"t_computers.json": `[{"ObjectIdentifier": "S-1-5-21-1-1-1-2000"}, ` + entry + `]`,
			})
			got, err := Load(fsys)
			if tt.pointer == "" {
				if err != nil {
					t.Fatalf("Load unexpected error: %v", err)
				}
				// The entry is kept as it appears in the file.
				if len(got.Objects) != 2 || !sameJSON(t, string(got.Objects[1].Raw), entry) {
					t.Errorf("Objects = %+v, want the entry %s", got.Objects, entry)
				}
				return
			}
			var semantic *json.SemanticError
			if !errors.As(err, &semantic) {
				t.Fatalf("Load error = %v, want a *json.SemanticError", err)
			}
			if string(semantic.JSONPointer) != tt.pointer {
				t.Errorf("JSONPointer = %q, want %q (error %q)", semantic.JSONPointer, tt.pointer, err)
			}
			for _, s := range []string{"t_computers.json", "data[1]"} {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("Load error = %q, want it to contain %q", err, s)
				}
			}
		})
	}
}
