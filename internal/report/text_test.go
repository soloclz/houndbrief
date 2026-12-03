package report_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/soloclz/houndbrief/internal/collection"
	"github.com/soloclz/houndbrief/internal/report"
)

// lines returns the lines joined, each with a newline at its end.
func lines(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

func TestWriteText(t *testing.T) {
	clue := func(name string, set func(*report.PropertyClue)) report.PropertyClue {
		c := report.PropertyClue{Name: name}
		set(&c)
		return c
	}
	collector := func(version string) collection.Meta {
		return collection.Meta{CollectorVersion: new(version)}
	}
	tests := []struct {
		name string
		r    report.Report
		want string
	}{
		// The first line is the summary of the collection. A report
		// without rows has "no findings" after it.
		{"summary", report.Report{
			Collection: report.Collection{Users: 5, Groups: 2, Computers: 3},
		}, lines(
			"5 users, 2 groups, 3 computers",
			"",
			"no findings",
		)},
		{"zero objects", report.Report{}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"no findings",
		)},
		// A count of one has the singular noun.
		{"one object of each type", report.Report{
			Collection: report.Collection{Users: 1, Groups: 1, Computers: 1},
		}, lines(
			"1 user, 1 group, 1 computer",
			"",
			"no findings",
		)},
		// The summary has each collector version of the metadata one time.
		{"collector version", report.Report{
			Collection: report.Collection{Users: 5, Groups: 2, Computers: 1, Metadata: map[string]collection.Meta{
				"x_users.json":  collector("RustHound-CE v2.5.20"),
				"x_groups.json": collector("RustHound-CE v2.5.20"),
			}},
		}, lines(
			"5 users, 2 groups, 1 computer (RustHound-CE v2.5.20)",
			"",
			"no findings",
		)},
		// Different collector versions are in the order of the strings. A
		// file without a collector version in its metadata gives nothing.
		{"collector versions", report.Report{
			Collection: report.Collection{Metadata: map[string]collection.Meta{
				"a_users.json":     collector("SharpHound 2.6.0"),
				"b_groups.json":    collector("RustHound-CE v2.5.20"),
				"c_computers.json": {},
				"d_domains.json":   collector("SharpHound 2.6.0"),
			}},
		}, lines(
			"0 users, 0 groups, 0 computers (RustHound-CE v2.5.20, SharpHound 2.6.0)",
			"",
			"no findings",
		)},
		{"metadata without a collector version", report.Report{
			Collection: report.Collection{Metadata: map[string]collection.Meta{"x_users.json": {}}},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"no findings",
		)},
		// An empty collector version is not a collector version.
		{"empty collector version", report.Report{
			Collection: report.Collection{Metadata: map[string]collection.Meta{
				"x_users.json":  collector(""),
				"x_groups.json": collector("RustHound-CE v2.5.20"),
			}},
		}, lines(
			"0 users, 0 groups, 0 computers (RustHound-CE v2.5.20)",
			"",
			"no findings",
		)},
		{"only empty collector versions", report.Report{
			Collection: report.Collection{Metadata: map[string]collection.Meta{"x_users.json": collector("")}},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"no findings",
		)},
		// A section has a title with the number of its rows, and then
		// each row after two spaces. An empty line comes before a section.
		{"warnings", report.Report{
			Warnings: []string{"no users were collected", "no domains were collected"},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"Warnings (2)",
			"  no users were collected",
			"  no domains were collected",
		)},
		// A deleted account has "(deleted)" after its name.
		{"asreproastable", report.Report{
			ASREPRoastable: []report.ASREPRoastableUser{
				{Name: "BOB@TEST.LOCAL"},
				{Name: "CAROL@TEST.LOCAL", Deleted: true},
			},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"AS-REP roastable (2)",
			"  BOB@TEST.LOCAL",
			"  CAROL@TEST.LOCAL (deleted)",
		)},
		// A row of DCSync is the principal, the domain and the rights.
		{"dcsync", report.Report{
			DCSync: []report.DCSyncGrant{
				{Domain: "TEST.LOCAL", Principal: "svc_sync@TEST.LOCAL", Rights: []string{"GetChanges", "GetChangesAll", "WriteDacl"}},
				{Domain: "TEST.LOCAL", Principal: "old_admin@TEST.LOCAL", Rights: []string{"GenericAll"}, Deleted: true},
			},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"DCSync (2)",
			"  svc_sync@TEST.LOCAL on TEST.LOCAL: GetChanges, GetChangesAll, WriteDacl",
			"  old_admin@TEST.LOCAL (deleted) on TEST.LOCAL: GenericAll",
		)},
		// A row of the reachers is the principal and then each step of its
		// path: the relationships and the object that the step goes to.
		{"path", report.Report{
			Reachers: []report.Reacher{
				{Name: "carol@TEST.LOCAL", Path: []report.Step{
					{Relationships: []string{"GenericAll", "WriteDacl"}, To: "dave@TEST.LOCAL"},
					{Relationships: []string{"MemberOf"}, To: "DOMAIN ADMINS@TEST.LOCAL"},
				}},
			},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"Paths to privileged objects (1)",
			"  carol@TEST.LOCAL -[GenericAll, WriteDacl]-> dave@TEST.LOCAL -[MemberOf]-> DOMAIN ADMINS@TEST.LOCAL",
		)},
		// Each deleted object of a path has "(deleted)": the principal and
		// the object of each step.
		{"path with deleted objects", report.Report{
			Reachers: []report.Reacher{
				{Name: "erin@TEST.LOCAL", Deleted: true, Path: []report.Step{
					{Relationships: []string{"ForceChangePassword"}, To: "dave@TEST.LOCAL", Deleted: true},
					{Relationships: []string{"MemberOf"}, To: "DOMAIN ADMINS@TEST.LOCAL"},
				}},
				{Name: "gina@TEST.LOCAL", Path: []report.Step{
					{Relationships: []string{"GenericWrite"}, To: "OLD ADMINS@TEST.LOCAL", Deleted: true},
				}},
			},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"Paths to privileged objects (2)",
			"  erin@TEST.LOCAL (deleted) -[ForceChangePassword]-> dave@TEST.LOCAL (deleted) -[MemberOf]-> DOMAIN ADMINS@TEST.LOCAL",
			"  gina@TEST.LOCAL -[GenericWrite]-> OLD ADMINS@TEST.LOCAL (deleted)",
		)},
		// The reachers go to two sections: the rows with Member false, and
		// then the rows with Member true. Each section keeps the order of
		// Reachers and counts only its rows.
		{"paths and members", report.Report{
			Reachers: []report.Reacher{
				{Name: "frank@TEST.LOCAL", Member: true, Path: []report.Step{
					{Relationships: []string{"MemberOf"}, To: "BACKUP OPERATORS@TEST.LOCAL"},
				}},
				{Name: "carol@TEST.LOCAL", Path: []report.Step{
					{Relationships: []string{"GenericAll"}, To: "DOMAIN ADMINS@TEST.LOCAL"},
				}},
				{Name: "heidi@TEST.LOCAL", Member: true, Path: []report.Step{
					{Relationships: []string{"WriteDacl", "MemberOf"}, To: "DOMAIN ADMINS@TEST.LOCAL"},
				}},
			},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"Paths to privileged objects (1)",
			"  carol@TEST.LOCAL -[GenericAll]-> DOMAIN ADMINS@TEST.LOCAL",
			"",
			"Members of privileged objects (2)",
			"  frank@TEST.LOCAL -[MemberOf]-> BACKUP OPERATORS@TEST.LOCAL",
			"  heidi@TEST.LOCAL -[WriteDacl, MemberOf]-> DOMAIN ADMINS@TEST.LOCAL",
		)},
		{"only members", report.Report{
			Reachers: []report.Reacher{
				{Name: "frank@TEST.LOCAL", Member: true, Path: []report.Step{
					{Relationships: []string{"MemberOf"}, To: "BACKUP OPERATORS@TEST.LOCAL"},
				}},
			},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"Members of privileged objects (1)",
			"  frank@TEST.LOCAL -[MemberOf]-> BACKUP OPERATORS@TEST.LOCAL",
		)},
		// The sections are in this order.
		{"order of the sections", report.Report{
			Warnings: []string{"no groups were collected"},
			DCSync:   []report.DCSyncGrant{{Domain: "TEST.LOCAL", Principal: "alice@TEST.LOCAL", Rights: []string{"DCSync"}}},
			Reachers: []report.Reacher{
				{Name: "bob@TEST.LOCAL", Member: true, Path: []report.Step{{Relationships: []string{"MemberOf"}, To: "DOMAIN ADMINS@TEST.LOCAL"}}},
				{Name: "carol@TEST.LOCAL", Path: []report.Step{{Relationships: []string{"Owns"}, To: "DOMAIN ADMINS@TEST.LOCAL"}}},
			},
			ASREPRoastable: []report.ASREPRoastableUser{{Name: "dave@TEST.LOCAL"}},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"Warnings (1)",
			"  no groups were collected",
			"",
			"DCSync (1)",
			"  alice@TEST.LOCAL on TEST.LOCAL: DCSync",
			"",
			"Paths to privileged objects (1)",
			"  carol@TEST.LOCAL -[Owns]-> DOMAIN ADMINS@TEST.LOCAL",
			"",
			"Members of privileged objects (1)",
			"  bob@TEST.LOCAL -[MemberOf]-> DOMAIN ADMINS@TEST.LOCAL",
			"",
			"AS-REP roastable (1)",
			"  dave@TEST.LOCAL",
		)},
		// A character of the collection that is not printable is written
		// as its Go escape, so that a row stays on one line and the
		// terminal gets no control character. A backslash stays as it is.
		{"characters that are not printable", report.Report{
			Collection: report.Collection{Metadata: map[string]collection.Meta{
				"x_users.json": collector("Rust\nHound"),
			}},
			Warnings: []string{"unhandled file a\tb.json"},
			ASREPRoastable: []report.ASREPRoastableUser{
				{Name: "first\nsecond"},
				{Name: "red\x1b[31m"},
				{Name: "back\r\x00\x7f"},
				{Name: "right\u202eto left"},
				{Name: `TEST\bob`},
				{Name: "王小明 é"},
			},
			Reachers: []report.Reacher{
				{Name: "a\nb", Path: []report.Step{{Relationships: []string{"Owns"}, To: "c\nd"}}},
			},
		}, lines(
			`0 users, 0 groups, 0 computers (Rust\nHound)`,
			"",
			"Warnings (1)",
			`  unhandled file a\tb.json`,
			"",
			"Paths to privileged objects (1)",
			`  a\nb -[Owns]-> c\nd`,
			"",
			"AS-REP roastable (6)",
			`  first\nsecond`,
			`  red\x1b[31m`,
			`  back\r\x00\x7f`,
			`  right\u202eto left`,
			`  TEST\bob`,
			"  王小明 é",
		)},
		// A row of Kerberoastable is the account and its SPNs. The notes
		// in parentheses are, in this order: "disabled" if Enabled is
		// false, "admincount" if AdminCount is true, and the UTC date of
		// PwdLastSet if it is more than zero. A row without notes has no
		// parentheses.
		{"kerberoastable", report.Report{
			Kerberoastable: []report.KerberoastableUser{
				{Name: "svc_sql@TEST.LOCAL", SPNs: []string{"MSSQLSvc/db01.test.local:1433"}, Enabled: new(true), PwdLastSet: new(int64(1552521600))},
				{Name: "svc_web@TEST.LOCAL", SPNs: []string{"HTTP/web01", "HTTP/web01.test.local"}, Enabled: new(true)},
				{Name: "svc_old@TEST.LOCAL", SPNs: []string{"HTTP/old"}, Enabled: new(false), AdminCount: true, PwdLastSet: new(int64(1552607999)), Deleted: true},
				{Name: "svc_adm@TEST.LOCAL", SPNs: []string{"HTTP/adm"}, AdminCount: true, PwdLastSet: new(int64(0))},
				{Name: "svc_none@TEST.LOCAL", SPNs: []string{}},
			},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"Kerberoastable (5)",
			"  svc_sql@TEST.LOCAL: MSSQLSvc/db01.test.local:1433 (password set 2019-03-14)",
			"  svc_web@TEST.LOCAL: HTTP/web01, HTTP/web01.test.local",
			"  svc_old@TEST.LOCAL (deleted): HTTP/old (disabled, admincount, password set 2019-03-14)",
			"  svc_adm@TEST.LOCAL: HTTP/adm (admincount)",
			"  svc_none@TEST.LOCAL",
		)},
		{"unconstrained delegation", report.Report{
			Delegation: report.Delegation{Unconstrained: []report.UnconstrainedDelegation{
				{Name: "WEB01$@TEST.LOCAL"},
				{Name: "OLD01$@TEST.LOCAL", Deleted: true},
			}},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"Unconstrained delegation (2)",
			"  WEB01$@TEST.LOCAL",
			"  OLD01$@TEST.LOCAL (deleted)",
		)},
		// A row of constrained delegation is the account and the SPNs, or
		// the Targets if there are no SPNs. "protocol transition" is for
		// TrustedToAuth.
		{"constrained delegation", report.Report{
			Delegation: report.Delegation{Constrained: []report.ConstrainedDelegation{
				{Name: "svc_web@TEST.LOCAL", SPNs: []string{"HOST/db01.test.local", "cifs/fs01"}, Targets: []string{"DB01$@TEST.LOCAL", "FS01"}, TrustedToAuth: true},
				{Name: "svc_app@TEST.LOCAL", SPNs: []string{"HTTP/web01"}, Targets: []string{"WEB01$@TEST.LOCAL"}, Deleted: true},
				{Name: "svc_bare@TEST.LOCAL", SPNs: []string{}, Targets: []string{"DB01$@TEST.LOCAL", "FS01$@TEST.LOCAL"}},
			}},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"Constrained delegation (3)",
			"  svc_web@TEST.LOCAL -> HOST/db01.test.local, cifs/fs01 (protocol transition)",
			"  svc_app@TEST.LOCAL (deleted) -> HTTP/web01",
			"  svc_bare@TEST.LOCAL -> DB01$@TEST.LOCAL, FS01$@TEST.LOCAL",
		)},
		// A row of RBCD is the computer and the accounts that can get
		// access to it in the name of a user.
		{"rbcd", report.Report{
			Delegation: report.Delegation{RBCD: []report.RBCD{
				{Target: "WEB01$@TEST.LOCAL", Principals: []string{"svc_app@TEST.LOCAL", "bob@TEST.LOCAL"}},
				{Target: "OLD01$@TEST.LOCAL", Principals: []string{"S-1-5-21-1-2-3-1105"}, Deleted: true},
			}},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"Resource-based constrained delegation (2)",
			"  WEB01$@TEST.LOCAL <- svc_app@TEST.LOCAL, bob@TEST.LOCAL",
			"  OLD01$@TEST.LOCAL (deleted) <- S-1-5-21-1-2-3-1105",
		)},
		// A row of the property clues is the object and its clues:
		// passwordnotreqd, and then each text property that is not empty,
		// in the order of the members of PropertyClue. "disabled" is for
		// Enabled false.
		{"property clues", report.Report{
			PropertyClues: []report.PropertyClue{
				clue("bob@TEST.LOCAL", func(c *report.PropertyClue) {
					c.PasswordNotReqd = true
					c.Description = "temp pw Summer2024!"
					c.Enabled = new(true)
				}),
				clue("carol@TEST.LOCAL", func(c *report.PropertyClue) {
					c.PasswordNotReqd = true
					c.Enabled = new(false)
				}),
				clue("WEB01$@TEST.LOCAL", func(c *report.PropertyClue) {
					c.SFUPassword = "s"
					c.UnicodePassword = "u"
					c.UnixPassword = "x"
					c.UserPassword = "p"
					c.ProfilePath = `\\fs01\profiles\web`
					c.LogonScript = "logon.bat"
					c.HomeDirectory = `\\fs01\home`
					c.Info = "owner: bob"
					c.Description = `the "old" web server`
				}),
			},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"Property clues (3)",
			`  bob@TEST.LOCAL: passwordnotreqd, description="temp pw Summer2024!"`,
			"  carol@TEST.LOCAL: passwordnotreqd (disabled)",
			`  WEB01$@TEST.LOCAL: description="the "old" web server", info="owner: bob", homedirectory="\\fs01\home", logonscript="logon.bat", profilepath="\\fs01\profiles\web", userpassword="p", unixpassword="x", unicodepassword="u", sfupassword="s"`,
		)},
		// A row of the trusts is the two domains, the direction and the
		// type. "transitive" and "SID filtering" are for the members that
		// are true. An empty direction or type is not written.
		{"trusts", report.Report{
			Trusts: []report.Trust{
				{Domain: "TEST.LOCAL", Target: "PARTNER.COM", TargetSID: "S-1-5-21-9-9-9", Direction: "Bidirectional", Type: "ParentChild", Transitive: true, SIDFiltering: true},
				{Domain: "TEST.LOCAL", Target: "OLD.COM", Direction: "Outbound", Type: "External"},
				{Domain: "TEST.LOCAL", Target: "LAB.COM", Direction: "Inbound", Transitive: true},
				{Domain: "TEST.LOCAL", Target: "BARE.COM"},
			},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"Trusts (4)",
			"  TEST.LOCAL -> PARTNER.COM: Bidirectional, ParentChild, transitive, SID filtering",
			"  TEST.LOCAL -> OLD.COM: Outbound, External",
			"  TEST.LOCAL -> LAB.COM: Inbound, transitive",
			"  TEST.LOCAL -> BARE.COM",
		)},
		// All the sections, in their order.
		{"all sections", report.Report{
			Warnings: []string{"no groups were collected"},
			DCSync:   []report.DCSyncGrant{{Domain: "TEST.LOCAL", Principal: "alice@TEST.LOCAL", Rights: []string{"DCSync"}}},
			Reachers: []report.Reacher{
				{Name: "bob@TEST.LOCAL", Member: true, Path: []report.Step{{Relationships: []string{"MemberOf"}, To: "DOMAIN ADMINS@TEST.LOCAL"}}},
				{Name: "carol@TEST.LOCAL", Path: []report.Step{{Relationships: []string{"Owns"}, To: "DOMAIN ADMINS@TEST.LOCAL"}}},
			},
			Kerberoastable: []report.KerberoastableUser{{Name: "svc_sql@TEST.LOCAL", SPNs: []string{"MSSQLSvc/db01"}}},
			ASREPRoastable: []report.ASREPRoastableUser{{Name: "dave@TEST.LOCAL"}},
			Delegation: report.Delegation{
				Unconstrained: []report.UnconstrainedDelegation{{Name: "WEB01$@TEST.LOCAL"}},
				Constrained:   []report.ConstrainedDelegation{{Name: "svc_web@TEST.LOCAL", SPNs: []string{"cifs/fs01"}}},
				RBCD:          []report.RBCD{{Target: "DB01$@TEST.LOCAL", Principals: []string{"erin@TEST.LOCAL"}}},
			},
			PropertyClues: []report.PropertyClue{clue("frank@TEST.LOCAL", func(c *report.PropertyClue) { c.PasswordNotReqd = true })},
			Trusts:        []report.Trust{{Domain: "TEST.LOCAL", Target: "PARTNER.COM", Direction: "Outbound", Type: "External"}},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"Warnings (1)",
			"  no groups were collected",
			"",
			"DCSync (1)",
			"  alice@TEST.LOCAL on TEST.LOCAL: DCSync",
			"",
			"Paths to privileged objects (1)",
			"  carol@TEST.LOCAL -[Owns]-> DOMAIN ADMINS@TEST.LOCAL",
			"",
			"Members of privileged objects (1)",
			"  bob@TEST.LOCAL -[MemberOf]-> DOMAIN ADMINS@TEST.LOCAL",
			"",
			"Kerberoastable (1)",
			"  svc_sql@TEST.LOCAL: MSSQLSvc/db01",
			"",
			"AS-REP roastable (1)",
			"  dave@TEST.LOCAL",
			"",
			"Unconstrained delegation (1)",
			"  WEB01$@TEST.LOCAL",
			"",
			"Constrained delegation (1)",
			"  svc_web@TEST.LOCAL -> cifs/fs01",
			"",
			"Resource-based constrained delegation (1)",
			"  DB01$@TEST.LOCAL <- erin@TEST.LOCAL",
			"",
			"Property clues (1)",
			"  frank@TEST.LOCAL: passwordnotreqd",
			"",
			"Trusts (1)",
			"  TEST.LOCAL -> PARTNER.COM: Outbound, External",
		)},
		// Warnings come before the other sections. The empty slices are
		// what Build gives for a section without rows.
		{"sections", report.Report{
			Collection:     report.Collection{Users: 2, Unhandled: []string{}},
			Warnings:       []string{"no groups were collected"},
			ASREPRoastable: []report.ASREPRoastableUser{{Name: "BOB@TEST.LOCAL"}},
			Kerberoastable: []report.KerberoastableUser{},
		}, lines(
			"2 users, 0 groups, 0 computers",
			"",
			"Warnings (1)",
			"  no groups were collected",
			"",
			"AS-REP roastable (1)",
			"  BOB@TEST.LOCAL",
		)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b strings.Builder
			if err := tt.r.WriteText(&b); err != nil {
				t.Fatalf("WriteText: %v", err)
			}
			if got := b.String(); got != tt.want {
				t.Errorf("WriteText wrote:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

// failWriter is a Writer whose Write always fails with err.
type failWriter struct{ err error }

func (w failWriter) Write([]byte) (int, error) { return 0, w.err }

// TestWriteTextError checks that WriteText returns the error of the Writer.
func TestWriteTextError(t *testing.T) {
	errFull := errors.New("disk full")
	err := report.Report{}.WriteText(failWriter{errFull})
	if !errors.Is(err, errFull) {
		t.Errorf("WriteText error = %v, want %v", err, errFull)
	}
}
