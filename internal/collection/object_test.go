package collection

import (
	"strings"
	"testing"
)

func TestLoadObjects(t *testing.T) {
	fsys := mapFS(map[string]string{
		"t_groups.json":    `{"data":[{"ObjectIdentifier":"G1","Properties":{"name":"g"}}],"meta":{"type":"groups","count":1}}`,
		"t_users.json":     `[{"ObjectIdentifier":"U1"},{"Properties":{},"ObjectIdentifier":"U2"}]`,
		"sub/t_users.json": `[{"ObjectIdentifier":"U3"}]`,
		"t_gpos.json":      `{"data":[]}`,
		// Unhandled files are not read, so their entries are not checked.
		"notes.json": `[5]`,
	})
	got, err := Load(fsys)
	if err != nil {
		t.Fatalf("Load unexpected error: %v", err)
	}

	// Objects follow Find order (by type, then by path), then entry order.
	want := []struct {
		typ  Type
		path string
		id   string
		raw  string
	}{
		{"users", "sub/t_users.json", "U3", `{"ObjectIdentifier":"U3"}`},
		{"users", "t_users.json", "U1", `{"ObjectIdentifier":"U1"}`},
		{"users", "t_users.json", "U2", `{"Properties":{},"ObjectIdentifier":"U2"}`},
		{"groups", "t_groups.json", "G1", `{"ObjectIdentifier":"G1","Properties":{"name":"g"}}`},
	}
	if len(got.Objects) != len(want) {
		t.Fatalf("Load Objects has %d entries, want %d: %+v", len(got.Objects), len(want), got.Objects)
	}
	for i, w := range want {
		o := got.Objects[i]
		if o.Type != w.typ || o.Path != w.path || o.ObjectIdentifier != w.id || string(o.Raw) != w.raw {
			t.Errorf("Objects[%d] = {Type:%q Path:%q ObjectIdentifier:%q Raw:%s}, want {Type:%q Path:%q ObjectIdentifier:%q Raw:%s}",
				i, o.Type, o.Path, o.ObjectIdentifier, o.Raw, w.typ, w.path, w.id, w.raw)
		}
	}
}

func TestLoadEntryErrors(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  []string // substrings the error must contain
	}{
		{"entry is a string", map[string]string{"t_users.json": `["S-1"]`}, []string{"t_users.json", "data[0]", "object"}},
		{"entry is a number", map[string]string{"t_users.json": `[5]`}, []string{"t_users.json", "data[0]", "object"}},
		{"entry is null", map[string]string{"t_users.json": `[null]`}, []string{"t_users.json", "data[0]", "object"}},
		{"entry is an array", map[string]string{"t_users.json": `[[{"ObjectIdentifier":"S-1"}]]`}, []string{"t_users.json", "data[0]", "object"}},
		{"no ObjectIdentifier", map[string]string{"t_users.json": `[{}]`}, []string{"t_users.json", "data[0]", "ObjectIdentifier"}},
		{"ObjectIdentifier is null", map[string]string{"t_users.json": `[{"ObjectIdentifier":null}]`}, []string{"t_users.json", "data[0]", "ObjectIdentifier"}},
		{"ObjectIdentifier is empty", map[string]string{"t_users.json": `[{"ObjectIdentifier":""}]`}, []string{"t_users.json", "data[0]", "ObjectIdentifier"}},
		{"ObjectIdentifier is a number", map[string]string{"t_users.json": `[{"ObjectIdentifier":1001}]`}, []string{"t_users.json", "data[0]", "ObjectIdentifier"}},
		{
			// Member names are case-sensitive.
			name:  "ObjectIdentifier in lower case",
			files: map[string]string{"t_users.json": `[{"objectidentifier":"S-1"}]`},
			want:  []string{"t_users.json", "data[0]", "ObjectIdentifier"},
		},
		{
			// Indices count from 0 and are the same in both file layouts.
			name:  "third entry of a file with meta",
			files: map[string]string{"sub/t_groups.json": `{"data":[{"ObjectIdentifier":"S-1"},{"ObjectIdentifier":"S-2"},{}]}`},
			want:  []string{"sub/t_groups.json", "data[2]", "ObjectIdentifier"},
		},
		{
			// Files are checked one at a time in Find order: users comes
			// before groups, so a bad entry in users is reported before a
			// syntax error in groups.
			name: "a bad entry before a bad file",
			files: map[string]string{
				"t_users.json":  `[{"ObjectIdentifier":"S-1"},7]`,
				"t_groups.json": `{"data":[`,
			},
			want: []string{"t_users.json", "data[1]", "object"},
		},
		{
			name: "a bad file before a bad entry",
			files: map[string]string{
				"t_users.json":  `{"data":[`,
				"t_groups.json": `[7]`,
			},
			want: []string{"t_users.json"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(mapFS(tt.files))
			if err == nil {
				t.Fatalf("Load = %+v, want an error", got)
			}
			for _, s := range tt.want {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("Load error = %q, want it to contain %q", err, s)
				}
			}
		})
	}
}
