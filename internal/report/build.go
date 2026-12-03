// Package report builds the report of a loaded collection. The JSON form of
// the report is the encoding of a Report by encoding/json/v2, which writes an
// empty slice or map as [] or {}.
package report

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/soloclz/houndbrief/internal/collection"
	"github.com/soloclz/houndbrief/internal/graph"
)

const workstationTrustAccount = 0x1000

// dcsyncRights are the rights on a domain that the dcsync section reads,
// in the order in which DCSyncGrant.Rights holds them. The first three are
// the replication rights. The rest list a principal alone: AllExtendedRights
// and GenericAll include the replication rights, and with WriteDacl,
// WriteOwner or Owns a principal can give itself the replication rights.
var dcsyncRights = []string{"DCSync", "GetChanges", "GetChangesAll", "AllExtendedRights", "GenericAll", "WriteDacl", "WriteOwner", "Owns"}

var highValueRIDSuffix = []string{
	"-500", "-512", "-518", "-519",
	"-520", "-526", "-527", "-544",
	"-548", "-549", "-550", "-551",
}

// Collection tells what files and objects a collection holds.
type Collection struct {
	// Users, Groups and Computers are the numbers of user, group and
	// computer objects. The RustHound-CE placeholders are not counted.
	Users     int `json:"users"`
	Groups    int `json:"groups"`
	Computers int `json:"computers"`

	// Files holds the number of files of each object type. A file with no
	// entries is counted. A type that has no files is not in Files.
	Files map[collection.Type]int `json:"files"`

	// Unhandled holds the paths of the .json files that match no object
	// type, in the order of collection.Collection.Unhandled.
	Unhandled []string `json:"unhandled"`

	// Metadata holds the meta object of each file that has one, by the path
	// of the file.
	Metadata map[string]collection.Meta `json:"metadata"`
}

// An ASREPRoastableUser is a user that does not need Kerberos
// pre-authentication. Any user can get an AS-REP for it, which is encrypted
// with a key from the password of the user, and try to crack the password
// offline.
type ASREPRoastableUser struct {
	// Name is the name that graph.Graph.QualifiedName gives, which includes
	// the domain if the entry has the name property.
	Name string `json:"name"`

	// Deleted is true if AD has deleted the user. The user can be attacked
	// again if someone restores it.
	Deleted bool `json:"deleted"`
}

// A KerberoastableUser is a user that has a service principal name (SPN). Any
// user can get a service ticket for the SPN, which is encrypted with a key
// from the password of the user, and try to crack the password offline.
type KerberoastableUser struct {
	// Name is the name that graph.Graph.QualifiedName gives, which includes
	// the domain if the entry has the name property.
	Name string `json:"name"`

	// SPNs holds the Properties.serviceprincipalnames of the user.
	SPNs []string `json:"spns"`

	// AdminCount is Properties.admincount, which is true if AdminSDHolder
	// protects the account, or protected it before.
	AdminCount bool `json:"admincount"`

	// Enabled is Properties.enabled, and PwdLastSet is Properties.pwdlastset,
	// the time of the last password change in Unix seconds as the collector
	// writes it. Each is nil if the entry does not have the member or has
	// null.
	Enabled    *bool  `json:"enabled"`
	PwdLastSet *int64 `json:"pwdlastset"`

	// Deleted is true if AD has deleted the user. The user can be attacked
	// again if someone restores it.
	Deleted bool `json:"deleted"`
}

// clueProperties holds the members of the Properties of an entry that
// property_clues reads. The same type decodes an entry and gives the members
// of the JSON form of a PropertyClue.
type clueProperties struct {
	// The text properties are clues if they are not empty. The passwords
	// are attributes that some software fills with a readable password.
	Description     string `json:"description,omitzero"`
	Info            string `json:"info,omitzero"`
	HomeDirectory   string `json:"homedirectory,omitzero"`
	LogonScript     string `json:"logonscript,omitzero"`
	ProfilePath     string `json:"profilepath,omitzero"`
	UserPassword    string `json:"userpassword,omitzero"`
	UnixPassword    string `json:"unixpassword,omitzero"`
	UnicodePassword string `json:"unicodepassword,omitzero"`
	SFUPassword     string `json:"sfupassword,omitzero"`

	// PasswordNotReqd is true if the account can have an empty password.
	PasswordNotReqd bool `json:"passwordnotreqd,omitzero"`

	// Enabled is Properties.enabled, or nil if the entry does not have the
	// member or has null. It is not a clue: an object with no other
	// property here is not listed.
	Enabled *bool `json:"enabled,omitzero"`
}

// A PropertyClue holds the clues in the properties of one object: text that
// an administrator wrote, such as a password in a description, and settings
// that make the account weak. A property that is not a clue of the object is
// the zero value, and is not in the JSON form.
type PropertyClue struct {
	// ID is the ObjectIdentifier of the object, Name is the name that
	// graph.Graph.QualifiedName gives, and Type is its object type.
	ID   string          `json:"id"`
	Name string          `json:"name"`
	Type collection.Type `json:"type"`

	// The clues, and Properties.enabled, are members of the same JSON
	// object as ID.
	clueProperties
}

// An UnconstrainedDelegation is one user or computer that has unconstrained
// delegation.
type UnconstrainedDelegation struct {
	// Name is the name that graph.Graph.QualifiedName gives.
	Name string `json:"name"`

	// Deleted is true if AD has deleted the account. The setting applies
	// again if someone restores it.
	Deleted bool `json:"deleted"`
}

// A ConstrainedDelegation is the constrained delegation of one user or
// computer: the account can get access to some services in the name of any
// user.
type ConstrainedDelegation struct {
	// Name is the name that graph.Graph.QualifiedName gives.
	Name string `json:"name"`

	// SPNs holds the services, from Properties.allowedtodelegate.
	SPNs []string `json:"spns"`

	// Targets holds the names of the hosts of the services, from the
	// AllowedToDelegate member of the entry. A collector that cannot find
	// a host in AD writes the host name of the SPN, and the name here is
	// that host name.
	Targets []string `json:"targets"`

	// TrustedToAuth is true if the account can get a ticket in the name
	// of a user that did not connect to it (protocol transition).
	TrustedToAuth bool `json:"trustedtoauth"`

	// Deleted is true if AD has deleted the account. The setting applies
	// again if someone restores it.
	Deleted bool `json:"deleted"`
}

// An RBCD is the resource-based constrained delegation of one computer: the
// accounts that can get access to the computer in the name of any user.
type RBCD struct {
	// Target is the name that graph.Graph.QualifiedName gives for the
	// computer.
	Target string `json:"target"`

	// Principals holds the names of the accounts, from the AllowedToAct
	// member of the entry. The name of an account that the collection
	// does not have is its SID.
	Principals []string `json:"principals"`

	// Deleted is true if AD has deleted the computer. The setting applies
	// again if someone restores it.
	Deleted bool `json:"deleted"`
}

// A Trust is one trust that a domain of the collection has with another
// domain.
type Trust struct {
	// Domain is the name that graph.Graph.QualifiedName gives for the
	// domain that has the trust. Target and TargetSID are the name and the
	// SID of the other domain.
	Domain    string `json:"domain"`
	Target    string `json:"target"`
	TargetSID string `json:"target_sid"`

	// Direction and Type are the names that the collector writes, such as
	// Outbound and ParentChild.
	Direction string `json:"direction"`
	Type      string `json:"type"`

	// Transitive is true if the trust also applies to the domains that
	// the target domain trusts. SIDFiltering is true if the trust removes
	// the SIDs of other domains from a ticket, which stops an attack with
	// SID history.
	Transitive   bool `json:"transitive"`
	SIDFiltering bool `json:"sid_filtering"`
}

// A Delegation holds the delegation settings of the accounts of a
// collection.
type Delegation struct {
	// Unconstrained holds the users and computers that have unconstrained
	// delegation: an account that gets the TGT of each user that connects
	// to it. Domain controllers are not included. A domain controller
	// always has unconstrained delegation.
	Unconstrained []UnconstrainedDelegation `json:"unconstrained"`

	// Constrained holds the users and computers that have an SPN or a
	// target for constrained delegation.
	Constrained []ConstrainedDelegation `json:"constrained"`

	// RBCD holds the computers that have a principal for resource-based
	// constrained delegation.
	RBCD []RBCD `json:"rbcd"`
}

type dcsyncHolder struct {
	ID     string
	Rights []string
}

// A DCSyncGrant is one principal that can DCSync one domain, or can give
// itself the rights to do so: the Aces of the domain give it the right
// DCSync, the two rights GetChanges and GetChangesAll, or one of
// AllExtendedRights, GenericAll, WriteDacl, WriteOwner and Owns. A principal
// that can DCSync can get the password hash of each account of the domain.
type DCSyncGrant struct {
	// Domain and Principal are the names that graph.Graph.QualifiedName
	// gives. The name of a principal that the collection does not have is
	// its SID.
	Domain    string `json:"domain"`
	Principal string `json:"principal"`

	// Rights holds the rights of dcsyncRights that the principal has on
	// the domain, each one time and in the order of dcsyncRights.
	Rights []string `json:"rights"`

	// Deleted is true if AD has deleted the principal. The rights apply
	// again if someone restores it.
	Deleted bool `json:"deleted"`
}

// A Step is one step of a path, from the object before it to the object To.
type Step struct {
	// Relationships holds each relationship that the collection records
	// from the object before the step to the object To: the control rights
	// in the order of the Aces of To, and then MemberOf. One of them is
	// sufficient for the step.
	Relationships []string `json:"relationships"`

	// To is the qualified name of the object that the step goes to.
	To string `json:"to"`

	// Deleted is true if the object To is deleted. The step applies only
	// after someone restores the object.
	Deleted bool `json:"deleted"`
}

// A Reacher is one path of a principal that is not a target and that reaches
// a target through the edges of the graph. A principal has one Reacher for
// each object that it has an edge to and that is a target or reaches one. A
// target is a user or a group with a
// well-known privileged RID, a principal of the dcsync member that the
// collection has, a group with the name DNSADMINS, or the computer account
// of a domain controller.
type Reacher struct {
	// Name is the qualified name of the principal, or its SID if the
	// collection does not have the principal.
	Name    string `json:"name"`
	Deleted bool   `json:"deleted"`

	// Member is true if each step of Path has MemberOf: the principal has
	// the privileges of the target already. Member is for Path only.
	Member bool `json:"member"`

	// Path is a path from the principal to a target. After its first
	// step, it is the shortest path of the object of that step; a path
	// without deleted objects is used before a shorter path with one. Path
	// does not come back to the principal, and it does not go through an
	// object that the collection does not have.
	Path []Step `json:"path"`
}

// A Report is the report of a collection.
type Report struct {
	Collection Collection `json:"collection"`

	// Warnings holds one sentence for each limit of the collection, such as
	// an object type that has no objects.
	Warnings []string `json:"warnings"`

	// ASREPRoastable holds the users whose dontreqpreauth property is true,
	// in the order of collection.Collection.Objects. Deleted users are
	// included.
	ASREPRoastable []ASREPRoastableUser `json:"asreproastable"`

	// Kerberoastable holds the users whose hasspn property is true, in the
	// order of collection.Collection.Objects. Deleted users are included. The
	// krbtgt account and the managed service accounts are not in it, because
	// AD sets their passwords to random values. A managed service account,
	// such as a gMSA, has a samaccountname that ends with $ and the bit
	// 0x1000 (WORKSTATION_TRUST_ACCOUNT) in its useraccountcontrol property.
	Kerberoastable []KerberoastableUser `json:"kerberoastable"`

	// PropertyClues holds the users and computers that have a clue in their
	// properties and a RID of 1000 or more. An account with a smaller RID
	// is one that AD makes, such as Administrator and Guest. Deleted
	// accounts are included. The order is by type, then by name, then by
	// id.
	PropertyClues []PropertyClue `json:"property_clues"`

	// Delegation holds the delegation settings that an attacker can use.
	Delegation Delegation `json:"delegation"`

	// Trusts holds the trusts of each domain, in the order of the
	// collection.
	Trusts []Trust `json:"trusts"`

	// DCSync holds the principals that can DCSync a domain, without the
	// principals that each AD domain gives the rights: Domain Admins,
	// Domain Controllers, Enterprise Admins, Administrators and Enterprise
	// Domain Controllers. A principal that gets the two rights only
	// through its groups is not included.
	DCSync []DCSyncGrant `json:"dcsync"`

	// Reachers holds the paths from principals to targets. A principal
	// can have more than one. The order is by the number of steps of Path,
	// and then by Name.
	Reachers []Reacher `json:"reachers"`
}

// Build returns the report of c.
func Build(c collection.Collection) Report {
	r := Report{}
	col, warnings := buildCollectionAndWarnings(c)

	g := graph.New(c)
	r.ASREPRoastable = buildASREPRoastable(c, g)
	r.Kerberoastable = buildKerberoastable(c, g)
	r.PropertyClues = buildPropertyClues(c, g)
	r.Delegation = buildDelegation(c, g)
	r.Trusts = buildTrusts(c, g)
	r.DCSync = buildDCSync(c, g)
	r.Reachers = buildReachers(c, g)
	r.Collection = col
	r.Warnings = warnings

	return r
}

func buildCollectionAndWarnings(c collection.Collection) (Collection, []string) {
	col := Collection{}
	col.Metadata = make(map[string]collection.Meta)
	col.Files = make(map[collection.Type]int)
	domains := 0
	for _, o := range c.Objects {
		switch o.Type {
		case "users":
			col.Users++
		case "groups":
			col.Groups++
		case "computers":
			col.Computers++
		case "domains":
			domains++
		}
	}

	unverifiedVersionSet := make(map[uint64]bool)
	for _, f := range c.Files {
		col.Files[f.Type]++

		if f.Meta != nil {
			col.Metadata[f.Path] = *f.Meta
			if f.Meta.Version != nil && (*f.Meta.Version < 4 || *f.Meta.Version > 6) {
				unverifiedVersionSet[*f.Meta.Version] = true
			}
		}
	}

	col.Unhandled = c.Unhandled

	var warnings []string

	if len(c.Unhandled) > 0 {
		w := fmt.Sprintf("JSON files not analyzed: %s", strings.Join(c.Unhandled, ", "))
		warnings = append(warnings, w)
	}

	if len(unverifiedVersionSet) > 0 {
		unverifiedVersions := slices.Sorted(maps.Keys(unverifiedVersionSet))

		versions := mapFunc(unverifiedVersions, func(v uint64) string {
			return strconv.FormatUint(v, 10)
		})

		w := fmt.Sprintf("unverified JSON schema versions: %s; loading known fields does not establish compatibility", strings.Join(versions, ", "))
		warnings = append(warnings, w)
	}

	if col.Users == 0 {
		warnings = append(warnings, "users collection is missing or empty; roast and user-path results are incomplete")
	}

	if col.Groups == 0 {
		warnings = append(warnings, "groups collection is missing or empty; membership paths are incomplete")
	}

	if domains == 0 {
		warnings = append(warnings, "domains collection is missing or empty; DCSync detection is unavailable")
	}

	if col.Computers == 0 {
		warnings = append(warnings, "computers collection is missing or empty; delegation, domain controller, session and user-rights results are incomplete")
	}

	return col, warnings
}

func buildASREPRoastable(c collection.Collection, g *graph.Graph) []ASREPRoastableUser {
	var result []ASREPRoastableUser
	for _, o := range c.Objects {
		if o.Type != "users" {
			continue
		}

		var obj struct {
			Properties struct {
				DontReqPreAuth bool `json:"dontreqpreauth"`
			}
		}

		if err := json.Unmarshal(o.Raw, &obj); err != nil {
			panic(fmt.Errorf("%s: %w", o.Path, err))
		}

		if !obj.Properties.DontReqPreAuth {
			continue
		}

		result = append(result, ASREPRoastableUser{
			Name:    g.QualifiedName(o.ObjectIdentifier),
			Deleted: g.Deleted(o.ObjectIdentifier),
		})
	}
	return result
}

func buildKerberoastable(c collection.Collection, g *graph.Graph) []KerberoastableUser {
	var result []KerberoastableUser
	for _, o := range c.Objects {
		if o.Type != "users" {
			continue
		}

		var obj struct {
			Properties struct {
				HasSPN                bool     `json:"hasspn"`
				SAMAccountName        string   `json:"samaccountname"`
				ServicePrincipalNames []string `json:"serviceprincipalnames"`
				AdminCount            bool     `json:"admincount"`
				Enabled               *bool    `json:"enabled"`
				PwdLastSet            *int64   `json:"pwdlastset"`
				UserAccountControl    uint32   `json:"useraccountcontrol"`
			}
		}

		if err := json.Unmarshal(o.Raw, &obj); err != nil {
			panic(fmt.Errorf("%s: %w", o.Path, err))
		}

		isMSA := strings.HasSuffix(obj.Properties.SAMAccountName, "$") && (obj.Properties.UserAccountControl&workstationTrustAccount != 0)

		if !obj.Properties.HasSPN || strings.EqualFold(obj.Properties.SAMAccountName, "KRBTGT") || isMSA {
			continue
		}

		kb := KerberoastableUser{
			Name:       g.QualifiedName(o.ObjectIdentifier),
			SPNs:       obj.Properties.ServicePrincipalNames,
			AdminCount: obj.Properties.AdminCount,
			Enabled:    obj.Properties.Enabled,
			PwdLastSet: obj.Properties.PwdLastSet,
			Deleted:    g.Deleted(o.ObjectIdentifier),
		}

		result = append(result, kb)
	}

	return result
}

func buildPropertyClues(c collection.Collection, g *graph.Graph) []PropertyClue {
	var result []PropertyClue
	for _, o := range c.Objects {
		r, ok := rid(o.ObjectIdentifier)
		if o.Type != "users" && o.Type != "computers" || (!ok || r < 1000) {
			continue
		}

		var obj struct {
			Properties clueProperties
		}

		if err := json.Unmarshal(o.Raw, &obj); err != nil {
			panic(fmt.Errorf("%s: %w", o.Path, err))
		}

		enabled := obj.Properties.Enabled
		obj.Properties.Enabled = nil

		if obj.Properties == (clueProperties{}) {
			continue
		}

		obj.Properties.Enabled = enabled
		result = append(result, PropertyClue{
			ID:             o.ObjectIdentifier,
			Type:           o.Type,
			Name:           g.QualifiedName(o.ObjectIdentifier),
			clueProperties: obj.Properties,
		})
	}

	slices.SortFunc(result, func(a, b PropertyClue) int {
		return cmp.Or(
			cmp.Compare(a.Type, b.Type),
			cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.ID, b.ID),
		)
	})
	return result
}

func buildDelegation(c collection.Collection, g *graph.Graph) Delegation {
	var delegate Delegation
	for _, o := range c.Objects {
		if o.Type != "users" && o.Type != "computers" {
			continue
		}

		var obj struct {
			Properties struct {
				UnconstrainedDelegation bool     `json:"unconstraineddelegation"`
				AllowedToDelegate       []string `json:"allowedtodelegate"`
				TrustedToAuth           bool     `json:"trustedtoauth"`
			}
			AllowedToDelegate []struct {
				ObjectIdentifier string
			}
			AllowedToAct []struct {
				ObjectIdentifier string
			}
		}

		if err := json.Unmarshal(o.Raw, &obj); err != nil {
			panic(fmt.Errorf("%s: %w", o.Path, err))
		}

		spns := obj.Properties.AllowedToDelegate

		var targets []string
		for _, atd := range obj.AllowedToDelegate {
			if atd.ObjectIdentifier == "" {
				continue
			}
			targets = append(targets, g.QualifiedName(atd.ObjectIdentifier))
		}

		if len(spns) > 0 || len(targets) > 0 {
			delegate.Constrained = append(delegate.Constrained, ConstrainedDelegation{
				Name:          g.QualifiedName(o.ObjectIdentifier),
				SPNs:          spns,
				Targets:       targets,
				TrustedToAuth: obj.Properties.TrustedToAuth,
				Deleted:       g.Deleted(o.ObjectIdentifier),
			})
		}

		if o.Type == "computers" {
			var principals []string
			for _, ata := range obj.AllowedToAct {
				if ata.ObjectIdentifier == "" {
					continue
				}
				principals = append(principals, g.QualifiedName(ata.ObjectIdentifier))
			}

			if len(principals) > 0 {
				delegate.RBCD = append(delegate.RBCD, RBCD{
					Target:     g.QualifiedName(o.ObjectIdentifier),
					Principals: principals,
					Deleted:    g.Deleted(o.ObjectIdentifier),
				})
			}
		}

		if !obj.Properties.UnconstrainedDelegation || isDC(o) {
			continue
		}

		ud := UnconstrainedDelegation{Name: g.QualifiedName(o.ObjectIdentifier), Deleted: g.Deleted(o.ObjectIdentifier)}
		delegate.Unconstrained = append(delegate.Unconstrained, ud)
	}

	return delegate
}

func buildTrusts(c collection.Collection, g *graph.Graph) []Trust {
	var trusts []Trust
	for _, o := range c.Objects {
		if o.Type != "domains" {
			continue
		}

		var obj struct {
			Trusts []collection.Trust
		}

		if err := json.Unmarshal(o.Raw, &obj); err != nil {
			panic(fmt.Errorf("%s: %w", o.Path, err))
		}

		trusts = append(trusts, mapFunc(obj.Trusts, func(t collection.Trust) Trust {
			return Trust{
				Domain:       g.QualifiedName(o.ObjectIdentifier),
				Target:       t.TargetDomainName,
				TargetSID:    t.TargetDomainSID,
				Direction:    t.TrustDirection,
				Type:         t.TrustType,
				Transitive:   t.IsTransitive,
				SIDFiltering: t.SIDFilteringEnabled,
			}
		})...)
	}

	return trusts
}

func buildDCSync(c collection.Collection, g *graph.Graph) []DCSyncGrant {
	var dcsync []DCSyncGrant
	for _, o := range c.Objects {
		ps := dcsyncPrincipals(g, o)
		grants := mapFunc(ps, func(p dcsyncHolder) DCSyncGrant {
			return DCSyncGrant{
				Domain:    g.QualifiedName(o.ObjectIdentifier),
				Principal: g.QualifiedName(p.ID),
				Rights:    p.Rights,
				Deleted:   g.Deleted(p.ID),
			}
		})
		dcsync = append(dcsync, grants...)
	}

	return dcsync
}

func buildReachers(c collection.Collection, g *graph.Graph) []Reacher {
	reachers := []Reacher{}
	var targets []string
	isTarget := make(map[string]bool)
	add := func(sid string) {
		if !isTarget[sid] {
			targets = append(targets, sid)
			isTarget[sid] = true
		}
	}
	for _, o := range c.Objects {
		if isDC(o) {
			add(o.ObjectIdentifier)
		}

		ps := dcsyncPrincipals(g, o)
		for _, p := range ps {
			if _, ok := g.Object(p.ID); ok {
				add(p.ID)
			}
		}

		if o.Type == "groups" && isDNSAdmin(g, o.ObjectIdentifier) {
			add(o.ObjectIdentifier)
		}

		if (o.Type == "users" || o.Type == "groups") && isHighValueRID(o.ObjectIdentifier) {
			add(o.ObjectIdentifier)
		}
	}

	edgeMapWithoutDeleted, found1 := search(g, targets, isTarget, true)
	edgeMapWithDeleted, found2 := search(g, targets, isTarget, false)
	found := found1
	for _, sid := range found2 {
		if _, ok := edgeMapWithoutDeleted[sid]; !ok {
			found = append(found, sid)
		}
	}

	isReacher := make(map[string]bool)
	for _, id := range found {
		isReacher[id] = true
	}

	for _, principal := range found {
		seen := make(map[string]bool)
		for out := range g.Out(principal) {
			first := out.To

			if seen[first] {
				continue
			}
			seen[first] = true

			if !isTarget[first] && !isReacher[first] {
				continue
			}

			if first == principal {
				continue
			}

			if _, ok := g.Object(first); !ok {
				continue
			}

			edgeMap := edgeMapWithDeleted
			if _, ok := edgeMapWithoutDeleted[first]; ok {
				edgeMap = edgeMapWithoutDeleted
			}

			toIDs, rest := pathFrom(g, first, edgeMap)
			path := append([]Step{stepTo(g, principal, first)}, rest...)

			if slices.Contains(toIDs, principal) {
				continue
			}

			isMemberOf := true

			for _, step := range path {
				if !slices.Contains(step.Relationships, "MemberOf") {
					isMemberOf = false
				}
			}

			reachers = append(reachers, Reacher{
				Name:    g.QualifiedName(principal),
				Deleted: g.Deleted(principal),
				Member:  isMemberOf,
				Path:    path,
			})
		}
	}

	slices.SortStableFunc(reachers, func(r1, r2 Reacher) int {
		return cmp.Or(
			cmp.Compare(len(r1.Path), len(r2.Path)),
			cmp.Compare(r1.Name, r2.Name),
		)
	})
	return reachers
}

func search(g *graph.Graph, targets []string, isTarget map[string]bool, skipDeleted bool) (map[string]graph.Edge, []string) {
	edgeMap := make(map[string]graph.Edge)
	t := slices.Clone(targets)
	queue := slices.DeleteFunc(t, func(t string) bool {
		return skipDeleted && g.Deleted(t)
	})
	var found []string
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		for edge := range g.In(current) {
			if _, ok := edgeMap[edge.From]; ok || isTarget[edge.From] {
				continue
			}

			if _, ok := g.Object(edge.From); ok && !(skipDeleted && g.Deleted(edge.From)) {
				queue = append(queue, edge.From)
			}

			edgeMap[edge.From] = edge
			found = append(found, edge.From)
		}
	}

	return edgeMap, found
}

// pathFrom returns the path from start to a target that edgeMap records: the
// ObjectIdentifier of the object of each step, and the steps. edgeMap holds,
// for an object, the edge to the next object of its shortest path. The path
// is empty if edgeMap does not have start, such as when start is a target.
func pathFrom(g *graph.Graph, start string, edgeMap map[string]graph.Edge) ([]string, []Step) {
	var path []Step
	var toIDs []string
	current := start
	for {
		edge, ok := edgeMap[current]
		if !ok {
			break
		}

		path = append(path, stepTo(g, current, edge.To))
		toIDs = append(toIDs, edge.To)
		current = edge.To
	}
	return toIDs, path
}

// stepTo returns the step from the object from to the object to, with each
// relationship that the graph has from from to to.
func stepTo(g *graph.Graph, from, to string) Step {
	var relationships []string
	for out := range g.Out(from) {
		if out.To == to {
			relationships = append(relationships, out.Relationship)
		}
	}
	return Step{
		Relationships: relationships,
		To:            g.QualifiedName(to),
		Deleted:       g.Deleted(to),
	}
}

func isDefaultDCSyncHolder(id string) bool {
	return slices.ContainsFunc([]string{"-512", "-516", "-519", "-544", "S-1-5-9"}, func(s string) bool {
		return strings.HasSuffix(id, s)
	})
}

func mapFunc[T any, U any](slice []T, fn func(T) U) []U {
	result := make([]U, len(slice))
	for i, v := range slice {
		result[i] = fn(v)
	}
	return result
}

// rid returns the RID of sid, the decimal number after its last "-". The
// result is false if sid has no "-" or does not end with a number.
func rid(sid string) (int, bool) {
	parts := strings.Split(sid, "-")
	if len(parts) < 2 {
		return 0, false
	}
	last := parts[len(parts)-1]
	r, err := strconv.Atoi(last)
	if err != nil {
		return 0, false
	}
	return r, true
}

func isHighValueRID(sid string) bool {
	return slices.ContainsFunc(highValueRIDSuffix, func(s string) bool {
		return strings.HasSuffix(sid, s)
	})
}

func isDNSAdmin(g *graph.Graph, sid string) bool {
	name := g.QualifiedName(sid)
	before, _, _ := strings.Cut(name, "@")
	return strings.EqualFold(before, "DNSADMINS")
}

// isDC reports whether o is the computer account of a domain controller: a
// computer whose isdc property is true, or whose primary group has the RID
// 516 (Domain Controllers).
func isDC(o collection.Object) bool {
	if o.Type != "computers" {
		return false
	}

	var obj struct {
		PrimaryGroupSID string
		Properties      struct {
			IsDC bool `json:"isdc"`
		}
	}

	if err := json.Unmarshal(o.Raw, &obj); err != nil {
		panic(fmt.Errorf("%s: %w", o.Path, err))
	}

	return obj.Properties.IsDC || strings.HasSuffix(obj.PrimaryGroupSID, "-516")
}

func dcsyncPrincipals(g *graph.Graph, o collection.Object) []dcsyncHolder {
	var ps []dcsyncHolder
	if o.Type != "domains" {
		return ps
	}

	var obj struct {
		Aces []struct {
			PrincipalSID string
			RightName    string
		}
	}

	if err := json.Unmarshal(o.Raw, &obj); err != nil {
		panic(fmt.Errorf("%s: %w", o.Path, err))
	}

	var principals []string
	pToRights := make(map[string]map[string]bool)
	for _, ace := range obj.Aces {
		if ace.PrincipalSID == "" {
			continue
		}

		if pToRights[ace.PrincipalSID] == nil {
			principals = append(principals, ace.PrincipalSID)
			pToRights[ace.PrincipalSID] = make(map[string]bool)
		}

		pToRights[ace.PrincipalSID][ace.RightName] = true
	}

	for _, p := range principals {
		if isDefaultDCSyncHolder(p) {
			continue
		}

		var rights []string

		for _, right := range dcsyncRights {
			if pToRights[p][right] {
				rights = append(rights, right)
			}
		}

		canDCSync := slices.Contains(rights, "DCSync") || (slices.Contains(rights, "GetChanges") && slices.Contains(rights, "GetChangesAll"))
		canControlDomain := slices.ContainsFunc(dcsyncRights[3:], func(right string) bool {
			return pToRights[p][right]
		})

		if !canDCSync && !canControlDomain {
			continue
		}

		ps = append(ps, dcsyncHolder{
			ID:     p,
			Rights: rights,
		})
	}
	return ps
}
