package report_test

import (
	"encoding/json/jsontext"
	"regexp"
	"slices"
	"testing"

	"github.com/free8ear/houndbrief/internal/collection"
	"github.com/free8ear/houndbrief/internal/report"
)

func TestBuildWarnings(t *testing.T) {
	object := func(typ collection.Type, id string) collection.Object {
		return collection.Object{
			File:             collection.File{Type: typ, Path: "x_" + string(typ) + ".json"},
			ObjectIdentifier: id,
			Raw:              jsontext.Value(`{"ObjectIdentifier": "` + id + `"}`),
		}
	}
	// withRaw returns o with the entry raw.
	withRaw := func(o collection.Object, raw string) collection.Object {
		o.Raw = jsontext.Value(raw)
		return o
	}
	users := object("users", "S-1-5-21-1-1-1-1101")
	groups := object("groups", "S-1-5-21-1-1-1-512")
	domains := object("domains", "S-1-5-21-1-1-1")
	computers := object("computers", "S-1-5-21-1-1-1-1000")
	placeholder := func(id string) collection.Object { return object("groups", id) }
	withMeta := func(path string, meta *collection.Meta) collection.ParsedFile {
		return collection.ParsedFile{File: collection.File{Type: "users", Path: path}, Envelope: collection.Envelope{Meta: meta}}
	}
	version := func(path string, v uint64) collection.ParsedFile {
		return withMeta(path, &collection.Meta{Version: new(v)})
	}
	complete := []collection.Object{users, groups, domains, computers}

	tests := []struct {
		name string
		c    collection.Collection
		want string
	}{
		// A file without meta or without meta.version has no unverified version.
		{"no warnings", collection.Collection{
			Files: []collection.ParsedFile{
				version("a_users.json", 6),
				withMeta("b_users.json", &collection.Meta{}),
				{File: collection.File{Type: "groups", Path: "c_groups.json"}},
			},
			Objects: complete,
		}, `[]`},
		{"empty collection", collection.Collection{}, `[
			"users collection is missing or empty; roast and user-path results are incomplete",
			"groups collection is missing or empty; membership paths are incomplete",
			"domains collection is missing or empty; DCSync detection is unavailable",
			"computers collection is missing or empty; delegation, domain controller, session and user-rights results are incomplete"
		]`},
		// The placeholders are not in Objects, so the groups are missing.
		{"only placeholder groups", collection.Collection{
			Objects:      []collection.Object{users, domains, computers},
			Placeholders: []collection.Object{placeholder("EXAMPLE.TEST-S-1-5-32-544")},
		}, `[
			"RustHound builtin placeholders normalized (1): EXAMPLE.TEST-S-1-5-32-544; kept populated records and ignored matching empty defaults; original files and metadata counts unchanged",
			"groups collection is missing or empty; membership paths are incomplete"
		]`},
		// Only a domain whose Trusts has an element has trusts.
		{"no trusts", collection.Collection{
			Objects: []collection.Object{
				withRaw(users, `{"ObjectIdentifier": "S-1-5-21-1-1-1-1101", "Trusts": [{}]}`),
				groups,
				computers,
				withRaw(domains, `{"ObjectIdentifier": "S-1-5-21-1-1-1", "Trusts": []}`),
				withRaw(object("domains", "S-1-5-21-2-2-2"), `{"ObjectIdentifier": "S-1-5-21-2-2-2", "Trusts": null}`),
				object("domains", "S-1-5-21-3-3-3"),
			},
		}, `[
			"3 domains loaded, but trust traversal is not modeled"
		]`},
		// Load does not check the other members of a trust, so a number that
		// no Go number type holds is valid here.
		{"trusts", collection.Collection{
			Objects: []collection.Object{
				users,
				groups,
				computers,
				withRaw(domains, `{"ObjectIdentifier": "S-1-5-21-1-1-1", "Trusts": [{"TargetDomainSid": "S-1-5-21-2-2-2", "Other": 1e400}]}`),
				withRaw(object("domains", "S-1-5-21-2-2-2"), `{"ObjectIdentifier": "S-1-5-21-2-2-2", "Trusts": [{}]}`),
			},
		}, `[
			"2 domains loaded, but trust traversal is not modeled",
			"Trusts are present in domain objects but trust traversal is not analyzed"
		]`},
		{"each warning", collection.Collection{
			Files: []collection.ParsedFile{
				version("a_users.json", 99),
				version("b_users.json", 6),
				{File: collection.File{Type: "groups", Path: "c_groups.json"}},
				withMeta("d_users.json", &collection.Meta{}),
				version("e_users.json", 3),
				version("f_users.json", 99),
				version("g_users.json", 0),
				version("h_users.json", 4),
				version("i_users.json", 5),
			},
			Unhandled: []string{"a.json", "b/c.json"},
			Objects: []collection.Object{
				groups,
				domains,
				object("domains", "S-1-5-21-2-2-2"),
				withRaw(object("domains", "S-1-5-21-3-3-3"), `{"ObjectIdentifier": "S-1-5-21-3-3-3", "Trusts": [{}]}`),
			},
			Placeholders: []collection.Object{
				placeholder("EXAMPLE.TEST-S-1-5-32-555"),
				placeholder("EXAMPLE.TEST-S-1-5-32-544"),
			},
		}, `[
			"RustHound builtin placeholders normalized (2): EXAMPLE.TEST-S-1-5-32-544, EXAMPLE.TEST-S-1-5-32-555; kept populated records and ignored matching empty defaults; original files and metadata counts unchanged",
			"JSON files not analyzed: a.json, b/c.json",
			"unverified JSON schema versions: 0, 3, 99; loading known fields does not establish compatibility",
			"users collection is missing or empty; roast and user-path results are incomplete",
			"computers collection is missing or empty; delegation, domain controller, session and user-rights results are incomplete",
			"3 domains loaded, but trust traversal is not modeled",
			"Trusts are present in domain objects but trust traversal is not analyzed"
		]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			analysis, ok := section(t, report.Build(tt.c), "analysis").(map[string]any)
			if !ok {
				t.Fatalf("analysis is not a JSON object")
			}
			got, ok := analysis["warnings"]
			if !ok {
				t.Fatalf("analysis has no warnings member")
			}
			for _, d := range diffJSON("analysis.warnings", got, decode(t, tt.want)) {
				t.Error(d)
			}
		})
	}
}

// localAccess is the separate finding of bhq that houndbrief does not have,
// because it does not read the local groups of computers.
const localAccess = "local admin and remote access"

// skippedWarnings match the warnings of bhq that houndbrief does not write.
var skippedWarnings = []*regexp.Regexp{
	// houndbrief does not read local groups.
	regexp.MustCompile(`^local-group collection was attempted on `),
	regexp.MustCompile(` came back with no members `),
	regexp.MustCompile(` reported FailureReason with Collected=false: `),
	// houndbrief does not handle RustHound-CE versions before v2.5.20.
	regexp.MustCompile(`^RustHound-CE v2\.5\.12 writes meta\.methods=0 `),
	// M7.
	regexp.MustCompile(`^\d+ field paths have no dedicated query outlet; `),
}

// rewrittenWarnings change the text of a bhq warning to the text that
// houndbrief writes.
var rewrittenWarnings = []struct {
	pattern     *regexp.Regexp
	replacement string
}{
	// The versions are not a Python list.
	{regexp.MustCompile(`^(unverified JSON schema versions: )\[(.*)\];`), "${1}${2};"},
	// houndbrief does not assess local or remote access.
	{regexp.MustCompile(`^computers collection is missing or empty; local/remote access cannot be assessed$`),
		"computers collection is missing or empty; delegation, domain controller, session and user-rights results are incomplete"},
	// houndbrief has no command that takes a principal.
	{regexp.MustCompile(`^(\d+ domains loaded, but trust traversal is not modeled); use a SID or qualified name for ambiguous principals$`), "$1"},
}

// houndbriefWarnings returns the warnings of bhq as houndbrief writes them.
func houndbriefWarnings(bhq []any) []any {
	warnings := []any{}
	for _, w := range bhq {
		s := w.(string)
		if slices.ContainsFunc(skippedWarnings, func(re *regexp.Regexp) bool { return re.MatchString(s) }) {
			continue
		}
		for _, r := range rewrittenWarnings {
			s = r.pattern.ReplaceAllString(s, r.replacement)
		}
		warnings = append(warnings, s)
	}
	return warnings
}

// TestBuildAnalysisMatchesOracle compares the analysis member of each golden
// report.json with Build. The scope of houndbrief does not have localAccess,
// and the warnings are changed by houndbriefWarnings.
func TestBuildAnalysisMatchesOracle(t *testing.T) {
	forEachGolden(t, func(t *testing.T, c collection.Collection, want map[string]any) {
		wantAnalysis := want["analysis"].(map[string]any)
		scope := wantAnalysis["scope"].(map[string]any)
		findings := scope["separate_findings"].([]any)
		i := slices.Index(findings, any(localAccess))
		if i < 0 {
			t.Fatalf("analysis.scope.separate_findings of report.json has no %q", localAccess)
		}
		scope["separate_findings"] = slices.Delete(findings, i, i+1)
		wantAnalysis["warnings"] = houndbriefWarnings(wantAnalysis["warnings"].([]any))

		got := section(t, report.Build(c), "analysis")
		for _, d := range diffJSON("analysis", got, wantAnalysis) {
			t.Error(d)
		}
	})
}
