// Package graph indexes the objects of a loaded collection by
// ObjectIdentifier, for the analyses of the report.
package graph

import (
	"cmp"
	"encoding/json/v2"
	"fmt"

	"github.com/free8ear/houndbrief/internal/collection"
)

type node struct {
	Object        collection.Object
	Name          string
	QualifiedName string
	Deleted       bool
}

// A Graph holds the objects of a collection. Its methods take an
// ObjectIdentifier, which can also name an object that is not in the
// collection, such as the principal of an ACE that the collector did not
// collect. Each method says what it returns for such an id.
type Graph struct {
	nodeMap map[string]node
}

// New returns the Graph of c.Objects. The RustHound-CE placeholders in
// c.Placeholders are not in it. New does not fail, because Load has checked
// the JSON types of the members that New reads.
func New(c collection.Collection) *Graph {
	g := Graph{nodeMap: make(map[string]node)}
	for _, o := range c.Objects {
		var p struct {
			IsDeleted  bool
			Properties struct {
				SAMAccountName string `json:"samaccountname"`
				Name           string `json:"name"`
			}
		}

		n := node{Object: o}

		if err := json.Unmarshal(o.Raw, &p); err != nil {
			panic(fmt.Errorf("%s: %w", o.Path, err))
		}

		n.Name = cmp.Or(p.Properties.SAMAccountName, p.Properties.Name, o.ObjectIdentifier)
		n.QualifiedName = cmp.Or(p.Properties.Name, n.Name)
		n.Deleted = p.IsDeleted
		g.nodeMap[o.ObjectIdentifier] = n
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
