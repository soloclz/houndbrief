package collection

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// testBuiltinNames maps each RID that RustHound writes placeholders for to the
// group name in the placeholder. The test keeps its own table so that a
// mistake in the implementation's table is caught.
var testBuiltinNames = map[int]string{
	544: "ADMINISTRATORS",
	548: "ACCOUNT OPERATORS",
	550: "PRINT OPERATORS",
	554: "PRE-WINDOWS 2000 COMPATIBLE ACCESS",
	557: "INCOMING FOREST TRUST BUILDERS",
	560: "WINDOWS AUTHORIZATION ACCESS GROUP",
	561: "TERMINAL SERVER LICENSE SERVERS",
}

// testRustHoundVersions are the supported RustHound-CE versions whose
// placeholders were read in the RustHound source. All of them write the
// extended fields.
var testRustHoundVersions = []string{"2.5.20", "2.5.30", "2.5.53"}

// testPatchRelease returns N for a RustHound-CE version "2.5.N".
func testPatchRelease(version string) (int, bool) {
	rest, ok := strings.CutPrefix(version, "2.5.")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	return n, err == nil
}

// testExtendedVersion reports whether placeholderPair adds the fields that
// RustHound-CE 2.5.20 and later write. Pairs of older versions are built only
// to check that isPlaceholderFor does not accept them.
func testExtendedVersion(version string) bool {
	n, ok := testPatchRelease(version)
	return ok && n >= 20
}

// testSupportedRustHound reports whether houndbrief drops placeholders from a
// file with this meta.collectorversion: RustHound-CE 2.5.20 and every later
// release. bhq also drops them for 2.5.12 and 2.5.13; houndbrief does not
// support those versions.
func testSupportedRustHound(collector string) bool {
	version, ok := strings.CutPrefix(collector, "RustHound-CE v")
	if !ok {
		return false
	}
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return false
	}
	var got [3]int
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || strings.HasPrefix(part, "+") {
			return false
		}
		got[i] = n
	}
	return slices.Compare(got[:], []int{2, 5, 20}) >= 0
}

// placeholderPair returns a populated builtin group as RustHound writes it,
// and the empty placeholder that RustHound writes next to it. Each call
// returns new maps, so a test can change them.
func placeholderPair(rid int, version string) (group, placeholder map[string]any) {
	name := testBuiltinNames[rid]
	id := fmt.Sprintf("EXAMPLE.TEST-S-1-5-32-%d", rid)
	domain := "example.test"
	if rid == 560 {
		domain = ""
	}
	placeholder = map[string]any{
		"ObjectIdentifier": id,
		"IsDeleted":        false,
		"IsACLProtected":   false,
		"ContainedBy":      nil,
		"Members":          []any{},
		"Aces":             []any{},
		"Properties": map[string]any{
			"name":              name + "@EXAMPLE.TEST",
			"domain":            domain,
			"domainsid":         "S-1-5-21-10-20-30",
			"distinguishedname": "",
			"samaccountname":    "",
			"description":       nil,
			"whencreated":       0,
			"admincount":        false,
			"isaclprotected":    false,
			"highvalue":         rid == 544 || rid == 548 || rid == 550,
		},
	}
	group = map[string]any{
		"ObjectIdentifier": id,
		"IsDeleted":        false,
		"IsACLProtected":   true,
		"ContainedBy":      nil,
		"Members":          []any{map[string]any{"ObjectIdentifier": "S-1-5-21-10-20-30-1101", "ObjectType": "User"}},
		"Aces": []any{map[string]any{
			"PrincipalSID": "S-1-5-21-10-20-30-1101", "PrincipalType": "User",
			"RightName": "WriteDacl", "IsInherited": false,
		}},
		"Properties": map[string]any{
			"name":              name + "@EXAMPLE.TEST",
			"domain":            "EXAMPLE.TEST",
			"domainsid":         "S-1-5-21-10-20-30",
			"distinguishedname": "CN=" + name + ",CN=BUILTIN,DC=EXAMPLE,DC=TEST",
			"samaccountname":    "Synthetic",
			"description":       "Synthetic actual directory object",
			"whencreated":       1234,
			"admincount":        true,
			"isaclprotected":    true,
			"highvalue":         rid == 544 || rid == 548 || rid == 550,
		},
	}
	if testExtendedVersion(version) {
		placeholder["HasSIDHistory"] = []any{}
		props := placeholder["Properties"].(map[string]any)
		props["objectguid"] = ""
		props["doesanyacegrantownerrights"] = false
		props["doesanyinheritedacegrantownerrights"] = false
		props["adminsdholderprotected"] = false
		props["groupscope"] = ""
		props["sidhistory"] = []any{}

		group["HasSIDHistory"] = []any{}
		props = group["Properties"].(map[string]any)
		props["objectguid"] = "SYNTHETIC-GUID"
		props["doesanyacegrantownerrights"] = false
		props["doesanyinheritedacegrantownerrights"] = false
		props["adminsdholderprotected"] = true
		props["groupscope"] = "DomainLocal"
		props["sidhistory"] = []any{}
	}
	return group, placeholder
}

// groupObject encodes entry as an Object from a groups file.
func groupObject(t *testing.T, entry map[string]any) Object {
	t.Helper()
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := entry["ObjectIdentifier"].(string)
	return Object{File: File{Type: "groups", Path: "t_groups.json"}, ObjectIdentifier: id, Raw: raw}
}

func props(entry map[string]any) map[string]any { return entry["Properties"].(map[string]any) }

func TestIsPlaceholder(t *testing.T) {
	for rid := range testBuiltinNames {
		for _, version := range testRustHoundVersions {
			t.Run(fmt.Sprintf("%d %s", rid, version), func(t *testing.T) {
				group, placeholder := placeholderPair(rid, version)
				a, p := groupObject(t, group), groupObject(t, placeholder)
				collector := "RustHound-CE v" + version
				if !isPlaceholderFor(p, a, collector) {
					t.Errorf("isPlaceholderFor(placeholder, group, %q) = false, want true", collector)
				}
				if isPlaceholderFor(a, p, collector) {
					t.Errorf("isPlaceholderFor(group, placeholder, %q) = true, want false", collector)
				}
			})
		}
	}
}

func TestIsPlaceholderAccepts(t *testing.T) {
	tests := []struct {
		name    string
		version string // RustHound version of the pair
		using   string // collector version passed to isPlaceholderFor; "" means the pair's
		change  func(group, placeholder map[string]any)
	}{
		{name: "group domain in lower case", version: "2.5.20", change: func(a, p map[string]any) { props(a)["domain"] = "example.test" }},
		{name: "placeholder domain in upper case", version: "2.5.20", change: func(a, p map[string]any) { props(p)["domain"] = "EXAMPLE.TEST" }},
		{
			// The distinguishedname of the group is not checked. RustHound
			// writes the LDAP DN, which for a builtin group is always under
			// CN=Builtin, so a DN elsewhere means the data was changed. The
			// placeholder holds nothing that the group lacks, so it is still
			// dropped and the report is produced.
			name: "group distinguishedname outside BUILTIN", version: "2.5.20",
			change: func(a, p map[string]any) {
				props(a)["distinguishedname"] = "CN=OTHER,OU=ELSEWHERE,DC=EXAMPLE,DC=TEST"
			},
		},
		{
			name: "group has no distinguishedname", version: "2.5.20",
			change: func(a, p map[string]any) { delete(props(a), "distinguishedname") },
		},
		{
			// The placeholder takes its domainsid from the group.
			name: "another domain SID", version: "2.5.20",
			change: func(a, p map[string]any) {
				props(a)["domainsid"] = "S-1-5-21-40-50-60"
				props(p)["domainsid"] = "S-1-5-21-40-50-60"
			},
		},
		{
			// Numbers are compared by value: 0.0 is the same number as 0.
			name: "placeholder whencreated written as 0.0", version: "2.5.20",
			change: func(a, p map[string]any) { props(p)["whencreated"] = jsontext.Value("0.0") },
		},
		{
			// Patch releases are compared as numbers: 100 is later than 20.
			name: "2.5.20 placeholder read as 2.5.100", version: "2.5.20", using: "RustHound-CE v2.5.100",
		},
		// Every release after 2.5.20 is supported. A later release that
		// changes the placeholder no longer matches it, so nothing is dropped.
		{name: "2.5.20 placeholder read as 2.6.20", version: "2.5.20", using: "RustHound-CE v2.6.20"},
		{
			// The minor release is later, so the patch release does not matter.
			name: "2.5.20 placeholder read as 2.6.0", version: "2.5.20", using: "RustHound-CE v2.6.0",
		},
		{
			// Major releases are compared as numbers: 10 is later than 2.
			name: "2.5.20 placeholder read as 10.0.0", version: "2.5.20", using: "RustHound-CE v10.0.0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			group, placeholder := placeholderPair(548, tt.version)
			if tt.change != nil {
				tt.change(group, placeholder)
			}
			collector := cmp.Or(tt.using, "RustHound-CE v"+tt.version)
			if !isPlaceholderFor(groupObject(t, placeholder), groupObject(t, group), collector) {
				t.Errorf("isPlaceholderFor(placeholder, group, %q) = false, want true", collector)
			}
		})
	}
}

func TestIsPlaceholderRejects(t *testing.T) {
	user := map[string]any{"ObjectIdentifier": "S-1-5-21-10-20-30-1101", "ObjectType": "User"}
	tests := []struct {
		name    string
		rid     int
		version string // RustHound version of the pair
		using   string // collector version passed to isPlaceholderFor; "" means the pair's
		change  func(group, placeholder map[string]any)
	}{
		// The group record must be a real builtin group of the domain.
		{name: "RID without placeholders", change: func(a, p map[string]any) {
			a["ObjectIdentifier"] = "EXAMPLE.TEST-S-1-5-32-545"
			p["ObjectIdentifier"] = "EXAMPLE.TEST-S-1-5-32-545"
		}},
		{
			// The placeholder an implementation would build from a missing
			// table entry: no group name and not high value.
			name: "RID without placeholders and a placeholder without a name",
			change: func(a, p map[string]any) {
				a["ObjectIdentifier"] = "EXAMPLE.TEST-S-1-5-32-545"
				p["ObjectIdentifier"] = "EXAMPLE.TEST-S-1-5-32-545"
				props(p)["name"] = "@EXAMPLE.TEST"
				props(p)["highvalue"] = false
			},
		},
		{name: "domain prefix in lower case", change: func(a, p map[string]any) {
			a["ObjectIdentifier"] = "example.test-S-1-5-32-548"
			p["ObjectIdentifier"] = "example.test-S-1-5-32-548"
		}},
		{
			// A SID string has no leading zeros, so this is not the
			// ACCOUNT OPERATORS SID that RustHound writes.
			name: "RID with a leading zero",
			change: func(a, p map[string]any) {
				a["ObjectIdentifier"] = "EXAMPLE.TEST-S-1-5-32-0548"
				p["ObjectIdentifier"] = "EXAMPLE.TEST-S-1-5-32-0548"
			},
		},
		{name: "plain SID without domain prefix", change: func(a, p map[string]any) {
			a["ObjectIdentifier"] = "S-1-5-32-548"
			p["ObjectIdentifier"] = "S-1-5-32-548"
		}},
		{
			// Builtin groups have the SID S-1-5-32-<RID>. A domain SID that
			// ends in the same RID is a different object.
			name: "domain SID with a builtin RID",
			change: func(a, p map[string]any) {
				a["ObjectIdentifier"] = "EXAMPLE.TEST-S-1-5-21-10-20-30-548"
				p["ObjectIdentifier"] = "EXAMPLE.TEST-S-1-5-21-10-20-30-548"
			},
		},
		{name: "group is deleted", change: func(a, p map[string]any) { a["IsDeleted"] = true }},
		{name: "group has no IsDeleted", change: func(a, p map[string]any) { delete(a, "IsDeleted") }},
		{name: "group IsDeleted is 0", change: func(a, p map[string]any) { a["IsDeleted"] = 0 }},
		{name: "group domainsid is not a domain SID", change: func(a, p map[string]any) {
			props(a)["domainsid"] = "S-1-5-21-10-20"
			props(p)["domainsid"] = "S-1-5-21-10-20"
		}},
		{name: "group domain differs", change: func(a, p map[string]any) { props(a)["domain"] = "OTHER.TEST" }},
		{name: "group samaccountname is empty", change: func(a, p map[string]any) { props(a)["samaccountname"] = "" }},
		{name: "group has no Properties", change: func(a, p map[string]any) { delete(a, "Properties") }},

		// The placeholder must be exactly the empty default.
		{name: "placeholder has a member", change: func(a, p map[string]any) { p["Members"] = []any{user} }},
		{name: "placeholder has an ACE", change: func(a, p map[string]any) { p["Aces"] = a["Aces"] }},
		{name: "placeholder has an extra property", change: func(a, p map[string]any) { props(p)["extra"] = "must not vanish" }},
		{name: "placeholder has an extra top-level field", change: func(a, p map[string]any) { p["Extra"] = []any{} }},
		{name: "placeholder lacks Aces", change: func(a, p map[string]any) { delete(p, "Aces") }},
		{name: "placeholder Members is null", change: func(a, p map[string]any) { p["Members"] = nil }},
		{name: "placeholder has a description", change: func(a, p map[string]any) { props(p)["description"] = "independent information" }},
		{name: "placeholder has a timestamp", change: func(a, p map[string]any) { props(p)["whencreated"] = 42 }},
		{name: "placeholder whencreated is a string", change: func(a, p map[string]any) { props(p)["whencreated"] = "0" }},
		{name: "placeholder is deleted", change: func(a, p map[string]any) { p["IsDeleted"] = true }},
		{name: "placeholder is ACL protected", change: func(a, p map[string]any) { p["IsACLProtected"] = true }},
		{name: "placeholder is contained", change: func(a, p map[string]any) {
			p["ContainedBy"] = map[string]any{"ObjectIdentifier": "S-1-5-21-10-20-30", "ObjectType": "Domain"}
		}},
		{name: "placeholder domain differs", change: func(a, p map[string]any) { props(p)["domain"] = "OTHER.TEST" }},
		{name: "placeholder domain is empty", change: func(a, p map[string]any) { props(p)["domain"] = "" }},
		{name: "placeholder domainsid differs", change: func(a, p map[string]any) { props(p)["domainsid"] = "S-1-5-21-40-50-60" }},
		{name: "placeholder name differs", change: func(a, p map[string]any) { props(p)["name"] = "OTHER@EXAMPLE.TEST" }},
		{name: "placeholder name in lower case", change: func(a, p map[string]any) { props(p)["name"] = "account operators@example.test" }},
		{name: "placeholder highvalue differs", change: func(a, p map[string]any) { props(p)["highvalue"] = false }},
		{name: "placeholder admincount is 0", change: func(a, p map[string]any) { props(p)["admincount"] = 0 }},
		{name: "placeholder Properties is null", change: func(a, p map[string]any) { p["Properties"] = nil }},
		{name: "placeholder has another ObjectIdentifier", change: func(a, p map[string]any) {
			p["ObjectIdentifier"] = "EXAMPLE.TEST-S-1-5-32-550"
		}},

		// The WINDOWS AUTHORIZATION ACCESS GROUP placeholder has an empty domain.
		{name: "560 placeholder has a domain", rid: 560, change: func(a, p map[string]any) { props(p)["domain"] = "example.test" }},
		// An empty domain is "", not null and not a missing member.
		{name: "560 placeholder domain is null", rid: 560, change: func(a, p map[string]any) { props(p)["domain"] = nil }},
		{name: "560 placeholder has no domain", rid: 560, change: func(a, p map[string]any) { delete(props(p), "domain") }},
		{name: "554 placeholder marked high value", rid: 554, change: func(a, p map[string]any) { props(p)["highvalue"] = true }},

		// Only RustHound-CE 2.5.20 and later releases are supported. Older
		// versions are rejected even when the placeholder has their shape.
		{name: "2.5.12 placeholder read as 2.5.12", version: "2.5.12"},
		{name: "2.5.13 placeholder read as 2.5.13", version: "2.5.13"},
		{name: "2.5.20 placeholder read as 2.5.12", version: "2.5.20", using: "RustHound-CE v2.5.12"},
		{name: "2.5.20 placeholder read as 2.5.19", version: "2.5.20", using: "RustHound-CE v2.5.19"},
		{
			// The minor release is earlier, so the patch release does not matter.
			name: "2.5.20 placeholder read as 2.4.30", version: "2.5.20", using: "RustHound-CE v2.4.30",
		},
		{name: "2.5.20 placeholder read as SharpHound", version: "2.5.20", using: "SharpHound"},
		{name: "2.5.20 placeholder read as a pre-release", version: "2.5.20", using: "RustHound-CE v2.5.30-beta"},
		{name: "2.5.20 placeholder read with a prefix", version: "2.5.20", using: "MyFork RustHound-CE v2.5.30"},

		// Supported versions write the extended fields.
		{name: "2.5.12 placeholder read as 2.5.30", version: "2.5.12", using: "RustHound-CE v2.5.30"},
		{name: "2.5.12 placeholder read as 2.5.100", version: "2.5.12", using: "RustHound-CE v2.5.100"},
		{name: "2.5.20 placeholder has SID history", version: "2.5.20", change: func(a, p map[string]any) {
			p["HasSIDHistory"] = []any{"S-1-5-21-10-20-30-1101"}
		}},
		{name: "2.5.20 placeholder has a GUID", version: "2.5.20", change: func(a, p map[string]any) { props(p)["objectguid"] = "recorded-guid" }},
		{name: "2.5.30 placeholder grants owner rights", version: "2.5.30", change: func(a, p map[string]any) {
			props(p)["doesanyacegrantownerrights"] = true
		}},
		{name: "2.5.30 placeholder has a group scope", version: "2.5.30", change: func(a, p map[string]any) { props(p)["groupscope"] = "DomainLocal" }},
		{name: "2.5.20 placeholder is AdminSDHolder protected", version: "2.5.20", change: func(a, p map[string]any) {
			props(p)["adminsdholderprotected"] = true
		}},
		{name: "2.5.30 placeholder lacks sidhistory", version: "2.5.30", change: func(a, p map[string]any) { delete(props(p), "sidhistory") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rid, version := cmp.Or(tt.rid, 548), cmp.Or(tt.version, "2.5.20")
			group, placeholder := placeholderPair(rid, version)
			if tt.change != nil {
				tt.change(group, placeholder)
			}
			collector := cmp.Or(tt.using, "RustHound-CE v"+version)
			if isPlaceholderFor(groupObject(t, placeholder), groupObject(t, group), collector) {
				t.Errorf("isPlaceholderFor(placeholder, group, %q) = true, want false", collector)
			}
		})
	}
}

// TestIsPlaceholderMatchesOracle checks pairs of entries that share an
// ObjectIdentifier in a groups file with meta.version 6. bhq drops a
// placeholder only from such a pair, so in every golden report.json case one
// entry of each pair is a placeholder for the other. In a case that error.txt
// rejects as "conflicting records within one file", neither entry of the pair
// that error.txt names is a placeholder; other pairs in that case are not
// checked, because the rejection says nothing about them.
//
// houndbrief differs from bhq for RustHound-CE 2.5.12 and 2.5.13, which it
// does not support: in their report.json cases neither entry is a placeholder.
//
// It reads the files with Find and Parse rather than Load, because Load
// rejects the error.txt cases once it checks for duplicate identifiers.
// oracleConflict matches the start of a bhq error.txt message for a duplicate
// ObjectIdentifier and captures the identifier.
var oracleConflict = regexp.MustCompile(`^duplicate ObjectIdentifier (\S+) in `)

func TestIsPlaceholderMatchesOracle(t *testing.T) {
	cases, err := filepath.Glob("../../testdata/*")
	if err != nil {
		t.Fatal(err)
	}
	pairs := map[bool]int{} // pairs checked, by the wanted result
	unsupported := 0        // pairs in report.json cases of unsupported versions
	for _, caseDir := range cases {
		var accepted bool
		var conflict string // the ObjectIdentifier that error.txt names
		if _, err := os.Stat(filepath.Join(caseDir, "want", "report.json")); err == nil {
			accepted = true
		} else if msg, err := os.ReadFile(filepath.Join(caseDir, "want", "error.txt")); err == nil &&
			strings.Contains(string(msg), "conflicting records within one file") {
			m := oracleConflict.FindStringSubmatch(string(msg))
			if m == nil {
				t.Fatalf("%s: error.txt does not name the duplicate ObjectIdentifier: %s", caseDir, msg)
			}
			conflict = m[1]
		} else {
			continue
		}
		fsys := os.DirFS(filepath.Join(caseDir, "input"))
		listing, err := Find(fsys)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range listing.Files {
			if f.Type != "groups" {
				continue
			}
			env, err := Parse(fsys, f)
			if err != nil || env.Meta == nil || env.Meta.Version == nil || *env.Meta.Version != 6 ||
				env.Meta.CollectorVersion == nil {
				continue
			}
			collector := *env.Meta.CollectorVersion
			wantPlaceholder := accepted && testSupportedRustHound(collector)
			byID := map[string][]Object{}
			for _, raw := range env.Data {
				var head struct{ ObjectIdentifier string }
				if err := json.Unmarshal(raw, &head); err != nil {
					t.Fatalf("%s: %v", f.Path, err)
				}
				o := Object{File: f, ObjectIdentifier: head.ObjectIdentifier, Raw: raw}
				byID[o.ObjectIdentifier] = append(byID[o.ObjectIdentifier], o)
			}
			for id, objs := range byID {
				if len(objs) != 2 || !accepted && id != conflict {
					continue
				}
				pairs[wantPlaceholder]++
				if accepted && !wantPlaceholder {
					unsupported++
				}
				name := filepath.Base(caseDir) + ": " + id
				left, right := isPlaceholderFor(objs[0], objs[1], collector), isPlaceholderFor(objs[1], objs[0], collector)
				switch {
				case wantPlaceholder && left == right:
					t.Errorf("%s: isPlaceholderFor in both orders = %v, %v; want exactly one true", name, left, right)
				case !wantPlaceholder && (left || right):
					t.Errorf("%s: isPlaceholderFor in both orders = %v, %v; want false, false", name, left, right)
				}
			}
		}
	}
	if pairs[true] == 0 || pairs[false] == 0 || unsupported == 0 {
		t.Fatalf("pairs checked = %v with %d of unsupported versions, want some of each", pairs, unsupported)
	}
}

// rustHoundMeta returns the meta object of a RustHound-CE file of type typ,
// written by RustHound-CE version. groupsFile sets its count.
func rustHoundMeta(typ Type, version string) map[string]any {
	return map[string]any{
		"type":             string(typ),
		"version":          6,
		"methods":          0,
		"collectorversion": "RustHound-CE v" + version,
	}
}

// groupsFile returns the text of a collection file that holds entries.
// A nil meta writes a bare array. Otherwise the file has a copy of meta with
// its count set to the number of entries.
func groupsFile(t *testing.T, meta map[string]any, entries ...map[string]any) string {
	t.Helper()
	data := make([]any, len(entries))
	for i, e := range entries {
		data[i] = e
	}
	var v any = data
	if meta != nil {
		m := maps.Clone(meta)
		m["count"] = len(entries)
		v = map[string]any{"meta": m, "data": data}
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// objectKeys describes each object as "path: raw entry", so that two
// entries with the same ObjectIdentifier are told apart.
func objectKeys(objects []Object) []string {
	keys := make([]string, len(objects))
	for i, o := range objects {
		keys[i] = o.Path + ": " + string(o.Raw)
	}
	return keys
}

func TestLoadDropsPlaceholders(t *testing.T) {
	g548, p548 := placeholderPair(548, "2.5.30")
	g544, p544 := placeholderPair(544, "2.5.30")
	g550, p550 := placeholderPair(550, "2.5.53")
	admins := map[string]any{"ObjectIdentifier": "S-1-5-21-10-20-30-512", "Properties": map[string]any{"name": "DOMAIN ADMINS@EXAMPLE.TEST"}}
	fsys := mapFS(map[string]string{
		// The placeholder of 544 comes before its group.
		"t_groups.json":     groupsFile(t, rustHoundMeta("groups", "2.5.30"), g548, p548, p544, g544, admins),
		"sub/t_groups.json": groupsFile(t, rustHoundMeta("groups", "2.5.53"), p550, g550),
		"t_users.json":      `[{"ObjectIdentifier":"S-1-5-21-10-20-30-1101"}]`,
	})
	got, err := Load(fsys)
	if err != nil {
		t.Fatalf("Load unexpected error: %v", err)
	}

	// Find order: users, then groups by path. Files keep every entry, so
	// meta.count still matches the file.
	var paths []string
	for _, f := range got.Files {
		paths = append(paths, f.Path)
	}
	if want := []string{"t_users.json", "sub/t_groups.json", "t_groups.json"}; !slices.Equal(paths, want) {
		t.Fatalf("Load paths = %q, want %q", paths, want)
	}
	users, sub, top := got.Files[0], got.Files[1], got.Files[2]
	if len(sub.Data) != 2 || len(top.Data) != 5 {
		t.Fatalf("Data has %d and %d entries, want 2 and 5", len(sub.Data), len(top.Data))
	}

	entry := func(f ParsedFile, i int) string { return f.Path + ": " + string(f.Data[i]) }
	wantObjects := []string{entry(users, 0), entry(sub, 1), entry(top, 0), entry(top, 3), entry(top, 4)}
	if got := objectKeys(got.Objects); !slices.Equal(got, wantObjects) {
		t.Errorf("Objects =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(wantObjects, "\n"))
	}
	wantPlaceholders := []string{entry(sub, 0), entry(top, 1), entry(top, 2)}
	if got := objectKeys(got.Placeholders); !slices.Equal(got, wantPlaceholders) {
		t.Errorf("Placeholders =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(wantPlaceholders, "\n"))
	}
}

func TestLoadKeepsDuplicates(t *testing.T) {
	group, placeholder := placeholderPair(548, "2.5.30")
	meta := func(change func(m map[string]any)) map[string]any {
		m := rustHoundMeta("groups", "2.5.30")
		change(m)
		return m
	}
	supported := rustHoundMeta("groups", "2.5.30")
	tests := []struct {
		name  string
		files map[string]string
	}{
		{"meta.version is 5", map[string]string{
			"t_groups.json": groupsFile(t, meta(func(m map[string]any) { m["version"] = 5 }), group, placeholder),
		}},
		{"no meta.version", map[string]string{
			"t_groups.json": groupsFile(t, meta(func(m map[string]any) { delete(m, "version") }), group, placeholder),
		}},
		{"no meta", map[string]string{"t_groups.json": groupsFile(t, nil, group, placeholder)}},
		{"no meta.collectorversion", map[string]string{
			"t_groups.json": groupsFile(t, meta(func(m map[string]any) { delete(m, "collectorversion") }), group, placeholder),
		}},
		{"unsupported RustHound-CE version", map[string]string{
			"t_groups.json": groupsFile(t, meta(func(m map[string]any) { m["collectorversion"] = "RustHound-CE v2.5.12" }), group, placeholder),
		}},
		{"three entries with one ObjectIdentifier", map[string]string{
			"t_groups.json": groupsFile(t, supported, group, placeholder, placeholder),
		}},
		{"two populated records", map[string]string{"t_groups.json": groupsFile(t, supported, group, group)}},
		{
			// Duplicates across files come from two collections, not from
			// RustHound's placeholders.
			name: "pair split across two files",
			files: map[string]string{
				"t_groups.json":     groupsFile(t, supported, group),
				"sub/t_groups.json": groupsFile(t, supported, placeholder),
			},
		},
		{"pair in a file that is not a groups file", map[string]string{
			"t_users.json": groupsFile(t, rustHoundMeta("users", "2.5.30"), group, placeholder),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(mapFS(tt.files))
			if err != nil {
				t.Fatalf("Load unexpected error: %v", err)
			}
			entries := 0
			for _, f := range got.Files {
				entries += len(f.Data)
			}
			if len(got.Objects) != entries || len(got.Placeholders) != 0 {
				t.Errorf("Load = %d Objects and %d Placeholders, want %d and 0:\n%s",
					len(got.Objects), len(got.Placeholders), entries, strings.Join(objectKeys(got.Placeholders), "\n"))
			}
		})
	}
}
