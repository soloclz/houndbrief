package collection

import (
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"
)

// entryJSON returns entry encoded as JSON text.
func entryJSON(t *testing.T, entry map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestLoadRejectsDuplicates(t *testing.T) {
	group, placeholder := placeholderPair(548, "2.5.30")
	id := "EXAMPLE.TEST-S-1-5-32-548"
	user := map[string]any{"ObjectIdentifier": "S-1-5-21-10-20-30-1101", "Properties": map[string]any{"name": "ALICE@EXAMPLE.TEST"}}
	meta := func(change func(m map[string]any)) map[string]any {
		m := rustHoundMeta("groups", "2.5.30")
		change(m)
		return m
	}
	supported := rustHoundMeta("groups", "2.5.30")

	// The message of a DuplicateError depends on where the two entries are.
	const (
		sameFile  = "same file"  // the file was changed after collection
		crossFile = "cross file" // the files come from two collection runs
	)
	tests := []struct {
		name          string
		files         map[string]string
		id            string
		first, second map[string]any // the two entries, in the order of Objects
		firstPath     string
		secondPath    string
		kind          string
	}{
		// The placeholder is not dropped, so the group and the placeholder are
		// a duplicate.
		{
			name:  "meta.version is 5",
			files: map[string]string{"t_groups.json": groupsFile(t, meta(func(m map[string]any) { m["version"] = 5 }), group, placeholder)},
			id:    id, first: group, second: placeholder, firstPath: "t_groups.json", secondPath: "t_groups.json",
			kind: sameFile,
		},
		{
			name:  "no meta",
			files: map[string]string{"t_groups.json": groupsFile(t, nil, group, placeholder)},
			id:    id, first: group, second: placeholder, firstPath: "t_groups.json", secondPath: "t_groups.json",
			kind: sameFile,
		},
		{
			name:  "no meta.collectorversion",
			files: map[string]string{"t_groups.json": groupsFile(t, meta(func(m map[string]any) { delete(m, "collectorversion") }), group, placeholder)},
			id:    id, first: group, second: placeholder, firstPath: "t_groups.json", secondPath: "t_groups.json",
			kind: sameFile,
		},
		{
			name:  "a collector that is not RustHound-CE",
			files: map[string]string{"t_groups.json": groupsFile(t, meta(func(m map[string]any) { m["collectorversion"] = "SharpHound 2.5.7" }), group, placeholder)},
			id:    id, first: group, second: placeholder, firstPath: "t_groups.json", secondPath: "t_groups.json",
			kind: sameFile,
		},
		{
			name:  "RustHound-CE before 2.5.20",
			files: map[string]string{"t_groups.json": groupsFile(t, meta(func(m map[string]any) { m["collectorversion"] = "RustHound-CE v2.5.12" }), group, placeholder)},
			id:    id, first: group, second: placeholder, firstPath: "t_groups.json", secondPath: "t_groups.json",
			kind: sameFile,
		},
		{
			// Placeholders are only in groups files.
			name:  "RustHound-CE before 2.5.20 in a users file",
			files: map[string]string{"t_users.json": groupsFile(t, rustHoundMeta("users", "2.5.12"), user, user)},
			id:    "S-1-5-21-10-20-30-1101", first: user, second: user, firstPath: "t_users.json", secondPath: "t_users.json",
			kind: sameFile,
		},
		{
			// The second entry is a placeholder, but the third makes three.
			name:  "three entries with one ObjectIdentifier",
			files: map[string]string{"t_groups.json": groupsFile(t, supported, group, placeholder, placeholder)},
			id:    id, first: group, second: placeholder, firstPath: "t_groups.json", secondPath: "t_groups.json",
			kind: sameFile,
		},
		{
			name:  "two populated records",
			files: map[string]string{"t_groups.json": groupsFile(t, supported, group, group)},
			id:    id, first: group, second: group, firstPath: "t_groups.json", secondPath: "t_groups.json",
			kind: sameFile,
		},
		{
			// Find returns sub/t_groups.json first.
			name: "a group and its placeholder in two files",
			files: map[string]string{
				"t_groups.json":     groupsFile(t, supported, group),
				"sub/t_groups.json": groupsFile(t, rustHoundMeta("groups", "2.5.53"), placeholder),
			},
			id: id, first: placeholder, second: group, firstPath: "sub/t_groups.json", secondPath: "t_groups.json",
			kind: crossFile,
		},
		{
			// Find returns users files before computers files.
			name: "one ObjectIdentifier in two object types",
			files: map[string]string{
				"t_computers.json": `[{"ObjectIdentifier":"S-1-5-21-10-20-30-1101"}]`,
				"t_users.json":     `[{"ObjectIdentifier":"S-1-5-21-10-20-30-1101"}]`,
			},
			id:    "S-1-5-21-10-20-30-1101",
			first: map[string]any{"ObjectIdentifier": "S-1-5-21-10-20-30-1101"}, second: map[string]any{"ObjectIdentifier": "S-1-5-21-10-20-30-1101"},
			firstPath: "t_users.json", secondPath: "t_computers.json",
			kind: crossFile,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(mapFS(tt.files))
			var dup *DuplicateError
			if !errors.As(err, &dup) {
				t.Fatalf("Load = %d Objects, error %v; want a *DuplicateError", len(got.Objects), err)
			}
			if dup.First.ObjectIdentifier != tt.id || dup.Second.ObjectIdentifier != tt.id {
				t.Errorf("ObjectIdentifiers = %q and %q, want %q", dup.First.ObjectIdentifier, dup.Second.ObjectIdentifier, tt.id)
			}
			if dup.First.Path != tt.firstPath || dup.Second.Path != tt.secondPath {
				t.Errorf("paths = %q and %q, want %q and %q", dup.First.Path, dup.Second.Path, tt.firstPath, tt.secondPath)
			}
			if !sameJSON(t, string(dup.First.Raw), entryJSON(t, tt.first)) || !sameJSON(t, string(dup.Second.Raw), entryJSON(t, tt.second)) {
				t.Errorf("entries =\n%s\n%s\nwant\n%s\n%s", dup.First.Raw, dup.Second.Raw, entryJSON(t, tt.first), entryJSON(t, tt.second))
			}

			// The message names the identifier and both files, and says what
			// to do.
			msg := err.Error()
			want := []string{tt.id, tt.firstPath, tt.secondPath}
			var unwanted []string
			switch tt.kind {
			case sameFile:
				want = append(want, "collect again")
				unwanted = []string{"collection runs"}
			case crossFile:
				want = append(want, "different collection runs", "keep the files of one run")
			}
			for _, s := range want {
				if !strings.Contains(msg, s) {
					t.Errorf("error = %q, want it to contain %q", msg, s)
				}
			}
			for _, s := range unwanted {
				if strings.Contains(msg, s) {
					t.Errorf("error = %q, want it not to contain %q", msg, s)
				}
			}
		})
	}
}
