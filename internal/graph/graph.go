// Package graph indexes the objects of a loaded collection by
// ObjectIdentifier, and records the edges between them, for the analyses of
// the report.
package graph

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"iter"

	"github.com/free8ear/houndbrief/internal/collection"
)

// MemberOf is the Relationship of an Edge from a member to its group.
const MemberOf = "MemberOf"

type node struct {
	Object        collection.Object
	Name          string
	QualifiedName string
	Deleted       bool
}

// An Edge is a relationship from one object to another that the collection
// records. From and To are ObjectIdentifiers, and either one can name an
// object that is not in the collection.
type Edge struct {
	From, To string

	// Relationship is the RightName of the ACE that gives the edge, or
	// MemberOf.
	Relationship string
}

// A Graph holds the objects of a collection and their edges. Its methods take
// an ObjectIdentifier, which can also name an object that is not in the
// collection, such as the principal of an ACE that the collector did not
// collect. Each method says what it returns for such an id.
type Graph struct {
	nodeMap map[string]node
	edges   []Edge

	// The edges of edges by From (out) or To (in), and by kind: control
	// edges or MemberOf edges. Each slice keeps the order of edges.
	outControlEdgeMap  map[string][]Edge
	outMemberOfEdgeMap map[string][]Edge
	inControlEdgeMap   map[string][]Edge
	inMemberOfEdgeMap  map[string][]Edge
}

// New returns the Graph of c.Objects. The RustHound-CE placeholders in
// c.Placeholders are not in it. New does not fail, because Load has checked
// the JSON types of the members that New reads.
func New(c collection.Collection) *Graph {
	g := Graph{
		nodeMap:            make(map[string]node),
		outControlEdgeMap:  make(map[string][]Edge),
		outMemberOfEdgeMap: make(map[string][]Edge),
		inControlEdgeMap:   make(map[string][]Edge),
		inMemberOfEdgeMap:  make(map[string][]Edge),
	}
	seen := make(map[Edge]bool)
	add := func(e Edge) {
		if !seen[e] {
			g.edges = append(g.edges, e)
			seen[e] = true

			if isControlRight(e.Relationship) {
				g.inControlEdgeMap[e.To] = append(g.inControlEdgeMap[e.To], e)
				g.outControlEdgeMap[e.From] = append(g.outControlEdgeMap[e.From], e)
			} else {
				g.inMemberOfEdgeMap[e.To] = append(g.inMemberOfEdgeMap[e.To], e)
				g.outMemberOfEdgeMap[e.From] = append(g.outMemberOfEdgeMap[e.From], e)
			}
		}
	}
	for _, o := range c.Objects {
		var decoded struct {
			IsDeleted       bool
			PrimaryGroupSID string
			Properties      struct {
				SAMAccountName string `json:"samaccountname"`
				Name           string `json:"name"`
			}

			Aces []struct {
				PrincipalSID string
				RightName    string
			}

			Members []struct {
				ObjectIdentifier string
			}
		}

		n := node{Object: o}

		if err := json.Unmarshal(o.Raw, &decoded); err != nil {
			panic(fmt.Errorf("%s: %w", o.Path, err))
		}

		n.Name = cmp.Or(decoded.Properties.SAMAccountName, decoded.Properties.Name, o.ObjectIdentifier)
		n.QualifiedName = cmp.Or(decoded.Properties.Name, n.Name)
		n.Deleted = decoded.IsDeleted
		g.nodeMap[o.ObjectIdentifier] = n

		for _, ace := range decoded.Aces {
			if ace.PrincipalSID == "" || !isControlRight(ace.RightName) {
				continue
			}
			add(Edge{From: ace.PrincipalSID, To: o.ObjectIdentifier, Relationship: ace.RightName})
		}

		switch o.Type {
		case "groups":
			for _, member := range decoded.Members {
				if member.ObjectIdentifier == "" {
					continue
				}
				add(Edge{From: member.ObjectIdentifier, To: o.ObjectIdentifier, Relationship: MemberOf})
			}
		case "users", "computers":
			if decoded.PrimaryGroupSID != "" {
				add(Edge{From: o.ObjectIdentifier, To: decoded.PrimaryGroupSID, Relationship: MemberOf})
			}
		}
	}
	return &g
}

// Object returns the object whose ObjectIdentifier is id, and reports
// whether the Graph has it.
func (g *Graph) Object(id string) (collection.Object, bool) {
	if node, ok := g.nodeMap[id]; ok {
		return node.Object, true
	}
	return collection.Object{}, false
}

// Type returns the object type of id, which is the type of the file that
// holds it, or "" if the Graph does not have id.
func (g *Graph) Type(id string) collection.Type {
	if node, ok := g.nodeMap[id]; ok {
		return node.Object.Type
	}
	return ""
}

// Name returns the short name of id: its Properties.samaccountname, or else
// its Properties.name, or else id. An empty string counts as missing. Name
// returns id if the Graph does not have id.
func (g *Graph) Name(id string) string {
	if node, ok := g.nodeMap[id]; ok {
		return node.Name
	}
	return id
}

// QualifiedName returns the name of id that includes its domain: its
// Properties.name, or else Name(id). It returns id if the Graph does not
// have id.
func (g *Graph) QualifiedName(id string) string {
	if node, ok := g.nodeMap[id]; ok {
		return node.QualifiedName
	}
	return id
}

// Deleted reports whether the IsDeleted member of id is true, which means
// that AD has deleted the object. It returns false if the Graph does not have
// id.
func (g *Graph) Deleted(id string) bool {
	if node, ok := g.nodeMap[id]; ok {
		return node.Deleted
	}
	return false
}

// Edges returns the edges of the Graph, each once. They come from the
// objects in the order of the Collection.Objects that New took, and from
// each object in this order:
//   - for each ACE in Aces whose RightName is a control right, an edge from
//     its PrincipalSID to the object;
//   - for a group, an edge from each member in Members to the group;
//   - for a user or a computer, an edge from the object to its
//     PrimaryGroupSID.
//
// An empty PrincipalSID, member ObjectIdentifier or PrimaryGroupSID gives no
// edge. If an edge occurs more than once, Edges keeps the first one.
func (g *Graph) Edges() iter.Seq[Edge] {
	return func(yield func(Edge) bool) {
		for _, e := range g.edges {
			if !yield(e) {
				return
			}
		}
	}
}

// Out returns the edges of Edges whose From is id: the control edges first,
// then the MemberOf edges, each in the order of Edges. A search that takes
// the edges in this order finds the same path as bhq when paths of the same
// length lead to a goal. Out returns no edges if id has none.
func (g *Graph) Out(id string) iter.Seq[Edge] {
	return controlFirst(g.outControlEdgeMap[id], g.outMemberOfEdgeMap[id])
}

// In returns the edges of Edges whose To is id, in the order that Out uses.
func (g *Graph) In(id string) iter.Seq[Edge] {
	return controlFirst(g.inControlEdgeMap[id], g.inMemberOfEdgeMap[id])
}

// controlFirst returns the edges of controlEdges and then those of
// memberOfEdges. It does not change the slices, so that callers can use the
// Seq at the same time.
func controlFirst(controlEdges, memberOfEdges []Edge) iter.Seq[Edge] {
	return func(yield func(Edge) bool) {
		for _, e := range controlEdges {
			if !yield(e) {
				return
			}
		}

		for _, e := range memberOfEdges {
			if !yield(e) {
				return
			}
		}
	}
}

// isControlRight reports whether the ACE right name gives control of the
// object. Names are case-sensitive. Replication rights such as GetChangesAll
// are not control rights: the report finds DCSync from the Aces of the
// domains.
func isControlRight(name string) bool {
	switch name {
	case "GenericAll",
		"GenericWrite",
		"WriteDacl",
		"WriteOwner",
		"Owns",
		"AllExtendedRights",
		"ForceChangePassword",
		"AddMember",
		"AddSelf",
		"AddKeyCredentialLink",
		"WriteAccountRestrictions",
		"WriteSPN",
		"ReadLAPSPassword",
		"ReadGMSAPassword",
		"AddAllowedToAct",
		"WriteAllowedToAct":
		return true
	}
	return false
}
