package report

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// WriteText writes r to w as text: a summary line of the collection, and
// then each section that has rows, or "no findings" if no section has rows.
// It returns the first error of w.
func (r Report) WriteText(w io.Writer) error {
	userText := "user"
	groupText := "group"
	computerText := "computer"
	users := r.Collection.Users
	groups := r.Collection.Groups
	computers := r.Collection.Computers

	if users != 1 {
		userText += "s"
	}

	if groups != 1 {
		groupText += "s"
	}

	if computers != 1 {
		computerText += "s"
	}

	var versions []string
	for _, meta := range r.Collection.Metadata {
		if meta.CollectorVersion == nil || *meta.CollectorVersion == "" {
			continue
		}
		versions = append(versions, *meta.CollectorVersion)
	}
	slices.Sort(versions)
	versions = slices.Compact(versions)
	versionText := escape(strings.Join(versions, ", "))

	bw := bufio.NewWriter(w)
	if len(versions) > 0 {
		fmt.Fprintf(bw, "%d %s, %d %s, %d %s (%s)", users, userText, groups, groupText, computers, computerText, versionText)
	} else {
		fmt.Fprintf(bw, "%d %s, %d %s, %d %s", users, userText, groups, groupText, computers, computerText)
	}

	fmt.Fprintln(bw)

	total := 0
	total += writeSection(bw, "Warnings", r.Warnings)
	total += writeDCSync(bw, r)
	total += writeReachers(bw, r)
	total += writeKerberoastable(bw, r)
	total += writeASREPRoastable(bw, r)
	total += writeDelegation(bw, r)
	total += writePropertyClues(bw, r)
	total += writeTrusts(bw, r)

	if total == 0 {
		fmt.Fprint(bw, "\nno findings\n")
	}
	return bw.Flush()
}

func writeDCSync(w io.Writer, r Report) int {
	var dcsync []string
	for _, d := range r.DCSync {
		rights := strings.Join(d.Rights, ", ")
		text := fmt.Sprintf("%s on %s: %s", markDeleted(d.Principal, d.Deleted), d.Domain, rights)
		dcsync = append(dcsync, text)
	}
	return writeSection(w, "DCSync", dcsync)
}

func writeReachers(w io.Writer, r Report) int {
	var paths []string
	var members []string
	for _, reacher := range r.Reachers {
		text := markDeleted(reacher.Name, reacher.Deleted)

		for _, step := range reacher.Path {
			text += fmt.Sprintf(" -[%s]->", strings.Join(step.Relationships, ", "))
			text += " " + markDeleted(step.To, step.Deleted)
		}
		if reacher.Member {
			members = append(members, text)
		} else {
			paths = append(paths, text)
		}
	}

	return writeSection(w, "Paths to privileged objects", paths) +
		writeSection(w, "Members of privileged objects", members)
}

func writeKerberoastable(w io.Writer, r Report) int {
	var kerb []string
	for _, k := range r.Kerberoastable {
		text := markDeleted(k.Name, k.Deleted)
		if len(k.SPNs) > 0 {
			text += ": " + strings.Join(k.SPNs, ", ")
		}
		var notes []string
		if k.Enabled != nil && !*k.Enabled {
			notes = append(notes, "disabled")
		}
		if k.AdminCount {
			notes = append(notes, "admincount")
		}
		if k.PwdLastSet != nil && *k.PwdLastSet > 0 {
			t := time.Unix(*k.PwdLastSet, 0).UTC().Format(time.DateOnly)
			notes = append(notes, fmt.Sprintf("password set %s", t))
		}

		if len(notes) > 0 {
			text += " (" + strings.Join(notes, ", ") + ")"
		}

		kerb = append(kerb, text)
	}
	return writeSection(w, "Kerberoastable", kerb)
}

func writeASREPRoastable(w io.Writer, r Report) int {
	var asrep []string
	for _, user := range r.ASREPRoastable {
		text := markDeleted(user.Name, user.Deleted)
		asrep = append(asrep, text)
	}
	return writeSection(w, "AS-REP roastable", asrep)
}

func writeDelegation(w io.Writer, r Report) int {
	var unconstrained []string
	for _, u := range r.Delegation.Unconstrained {
		unconstrained = append(unconstrained, markDeleted(u.Name, u.Deleted))
	}

	var constrained []string
	for _, c := range r.Delegation.Constrained {
		text := markDeleted(c.Name, c.Deleted)
		spns := c.SPNs
		if len(c.SPNs) == 0 {
			spns = c.Targets
		}
		text += " -> " + strings.Join(spns, ", ")

		if c.TrustedToAuth {
			text += " (protocol transition)"
		}
		constrained = append(constrained, text)
	}

	var rbcd []string
	for _, rb := range r.Delegation.RBCD {
		text := markDeleted(rb.Target, rb.Deleted)
		if len(rb.Principals) > 0 {
			text += " <- " + strings.Join(rb.Principals, ", ")
		}
		rbcd = append(rbcd, text)
	}
	return writeSection(w, "Unconstrained delegation", unconstrained) +
		writeSection(w, "Constrained delegation", constrained) +
		writeSection(w, "Resource-based constrained delegation", rbcd)
}

func writePropertyClues(w io.Writer, r Report) int {
	var propertyClues []string
	for _, p := range r.PropertyClues {
		text := p.Name
		fields := []struct{ name, value string }{
			{"description", p.Description},
			{"info", p.Info},
			{"homedirectory", p.HomeDirectory},
			{"logonscript", p.LogonScript},
			{"profilepath", p.ProfilePath},
			{"userpassword", p.UserPassword},
			{"unixpassword", p.UnixPassword},
			{"unicodepassword", p.UnicodePassword},
			{"sfupassword", p.SFUPassword},
		}
		var parts []string
		if p.PasswordNotReqd {
			parts = append(parts, "passwordnotreqd")
		}
		for _, f := range fields {
			if f.value != "" {
				parts = append(parts, fmt.Sprintf(`%s="%s"`, f.name, f.value))
			}
		}

		if len(parts) > 0 {
			text += ": " + strings.Join(parts, ", ")
		}
		if p.Enabled != nil && !*p.Enabled {
			text += " (disabled)"
		}
		propertyClues = append(propertyClues, text)
	}
	return writeSection(w, "Property clues", propertyClues)
}

func writeTrusts(w io.Writer, r Report) int {
	var trusts []string
	for _, t := range r.Trusts {
		text := t.Domain + " -> " + t.Target

		var items []string
		if t.Direction != "" {
			items = append(items, t.Direction)
		}
		if t.Type != "" {
			items = append(items, t.Type)
		}
		if t.Transitive {
			items = append(items, "transitive")
		}
		if t.SIDFiltering {
			items = append(items, "SID filtering")
		}

		if len(items) > 0 {
			text += ": " + strings.Join(items, ", ")
		}
		trusts = append(trusts, text)
	}
	return writeSection(w, "Trusts", trusts)
}

// writeSection writes an empty line, the title with the number of rows, and
// each row after two spaces. It writes nothing when there are no rows. Each
// row is written with escape. It returns the number of rows.
func writeSection(w io.Writer, title string, rows []string) int {
	if len(rows) == 0 {
		return 0
	}

	fmt.Fprintln(w)
	fmt.Fprintf(w, "%s (%d)\n", title, len(rows))
	for _, row := range rows {
		fmt.Fprintf(w, "  %s\n", escape(row))
	}
	return len(rows)
}

// escape returns s with each character that is not printable as its Go
// escape, such as \n or \x1b. A string of the collection that goes through
// escape stays on one line and gives the terminal no control character. A
// backslash stays as it is, so the result does not tell an escape from the
// same characters in s.
func escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		} else {
			quoted := strconv.QuoteRune(r)
			b.WriteString(strings.Trim(quoted, "'"))
		}
	}
	return b.String()
}

// markDeleted returns name, with " (deleted)" after it if deleted is true.
func markDeleted(name string, deleted bool) string {
	if deleted {
		return name + " (deleted)"
	}
	return name
}
