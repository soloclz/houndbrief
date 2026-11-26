package collection

import (
	"encoding/json/v2"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A builtinGroup holds the values that RustHound-CE writes into the
// placeholder of one builtin group.
type builtinGroup struct {
	name        string // name before "@DOMAIN"; English also on a localised domain
	highValue   bool   // value of the highvalue property
	emptyDomain bool   // the domain property is "" instead of the domain name
}

// builtinGroups maps the RID of each builtin group that RustHound-CE writes a
// placeholder for (add_default_groups in src/json/checker/common.rs) to the
// values of that placeholder.
var builtinGroups = map[int]builtinGroup{
	544: {name: "ADMINISTRATORS", highValue: true, emptyDomain: false},
	548: {name: "ACCOUNT OPERATORS", highValue: true, emptyDomain: false},
	550: {name: "PRINT OPERATORS", highValue: true, emptyDomain: false},
	554: {name: "PRE-WINDOWS 2000 COMPATIBLE ACCESS", highValue: false, emptyDomain: false},
	557: {name: "INCOMING FOREST TRUST BUILDERS", highValue: false, emptyDomain: false},
	560: {name: "WINDOWS AUTHORIZATION ACCESS GROUP", highValue: false, emptyDomain: true},
	561: {name: "TERMINAL SERVER LICENSE SERVERS", highValue: false, emptyDomain: false},
}

// placeholderValues holds the fields of a placeholder that depend on the
// group. buildPlaceholder adds the fields that are the same for every group.
type placeholderValues struct {
	name             string
	objectIdentifier string
	domain           string
	domainSID        string
	highValue        bool
}

var (
	// builtinIDPattern matches the ObjectIdentifier of a builtin group,
	// <DOMAIN>-S-1-5-32-<RID>, and captures DOMAIN and RID. DOMAIN is the
	// DNS domain name in upper case.
	builtinIDPattern = regexp.MustCompile(`^([A-Z0-9.-]+)-S-1-5-32-([1-9][0-9]*)$`)
	// domainSIDPattern matches a domain SID.
	domainSIDPattern = regexp.MustCompile(`^S-1-5-21-[0-9]+-[0-9]+-[0-9]+$`)
	// rustHoundVersionPattern matches meta.collectorversion of RustHound-CE
	// and captures the three parts of the version.
	rustHoundVersionPattern = regexp.MustCompile(`^RustHound-CE v([0-9]+)\.([0-9]+)\.([0-9]+)$`)
	// minRustHoundVersion is the first RustHound-CE version that houndbrief
	// supports.
	minRustHoundVersion = []int{2, 5, 20}
)

// isPlaceholderFor reports whether candidate is the placeholder that
// RustHound-CE writes for the builtin group in group, in a groups file whose
// meta.collectorversion is collectorVersion. RustHound-CE writes a placeholder
// for each group in builtinGroups even when it also collected that group, so
// one groups file can hold two entries with the same ObjectIdentifier.
//
// candidate must be equal to the placeholder that buildPlaceholder returns,
// with two exceptions: its domain is compared without case, and numbers are
// compared after they are decoded to float64, so 0.0 is equal to 0. A number
// too small for float64, such as 1e-400, is also equal to 0, but no collector
// writes such a value. isPlaceholderFor returns false for
// any input that it cannot check. The caller then keeps both entries.
func isPlaceholderFor(candidate, group Object, collectorVersion string) bool {
	if !supportedRustHound(collectorVersion) {
		return false
	}

	values, ok := placeholderValuesFor(group)
	if !ok {
		return false
	}

	placeholder := buildPlaceholder(values)

	var c map[string]any
	if err := json.Unmarshal(candidate.Raw, &c); err != nil {
		return false
	}

	p, ok := c["Properties"].(map[string]any)
	if !ok {
		return false
	}

	candidateDomain, ok := p["domain"].(string)
	if !ok {
		return false
	}

	p["domain"] = strings.ToUpper(candidateDomain)

	return reflect.DeepEqual(placeholder, c)
}

// placeholderValuesFor returns the values of the placeholder for group. It
// returns false unless group is a builtin group as RustHound-CE collects it:
// its ObjectIdentifier matches builtinIDPattern with a RID in builtinGroups,
// IsDeleted is false, domain is equal to DOMAIN without case, domainsid is a
// domain SID and samaccountname is not empty. The distinguishedname is not
// checked.
func placeholderValuesFor(group Object) (placeholderValues, bool) {
	var g struct {
		IsDeleted  *bool
		Properties struct {
			Domain         string `json:"domain"`
			DomainSID      string `json:"domainsid"`
			SAMAccountName string `json:"samaccountname"`
		}
	}
	if err := json.Unmarshal(group.Raw, &g); err != nil {
		return placeholderValues{}, false
	}
	if g.IsDeleted == nil || *g.IsDeleted {
		return placeholderValues{}, false
	}
	if !domainSIDPattern.MatchString(g.Properties.DomainSID) {
		return placeholderValues{}, false
	}
	if g.Properties.SAMAccountName == "" {
		return placeholderValues{}, false
	}

	matched := builtinIDPattern.FindStringSubmatch(group.ObjectIdentifier)
	if matched == nil {
		return placeholderValues{}, false
	}

	domain := matched[1]
	rid, err := strconv.Atoi(matched[2])
	if err != nil {
		return placeholderValues{}, false
	}

	if !strings.EqualFold(domain, g.Properties.Domain) {
		return placeholderValues{}, false
	}

	bg, ok := builtinGroups[rid]
	if !ok {
		return placeholderValues{}, false
	}

	d := domain
	if bg.emptyDomain {
		d = ""
	}

	return placeholderValues{
		name:             bg.name + "@" + domain,
		objectIdentifier: group.ObjectIdentifier,
		domain:           d,
		domainSID:        g.Properties.DomainSID,
		highValue:        bg.highValue,
	}, true
}

// dropPlaceholders separates the RustHound-CE placeholders in objects, the
// entries of file f, from the other entries. It looks only at a groups file
// with meta.version 6 whose meta.collectorversion is a RustHound-CE version
// that supportedRustHound accepts, and only at an
// ObjectIdentifier that exactly two entries of the file share. If one of the
// two is the placeholder for the other, as isPlaceholderFor decides, that one
// goes to placeholders. Every other entry goes to kept. Both keep the order
// of objects.
func dropPlaceholders(f File, env Envelope, objects []Object) (kept, placeholders []Object) {
	if f.Type != "groups" || env.Meta == nil || env.Meta.Version == nil || *env.Meta.Version != 6 || env.Meta.CollectorVersion == nil || !supportedRustHound(*env.Meta.CollectorVersion) {
		return objects, nil
	}
	byID := make(map[string][]int)
	for i, o := range objects {
		byID[o.ObjectIdentifier] = append(byID[o.ObjectIdentifier], i)
	}

	drop := map[int]bool{}
	collectorVersion := *env.Meta.CollectorVersion
	for _, indexes := range byID {
		if len(indexes) != 2 {
			continue
		}
		i := indexes[0]
		j := indexes[1]
		if isPlaceholderFor(objects[i], objects[j], collectorVersion) {
			drop[i] = true
		} else if isPlaceholderFor(objects[j], objects[i], collectorVersion) {
			drop[j] = true
		}
	}
	for i, o := range objects {
		if drop[i] {
			placeholders = append(placeholders, o)
		} else {
			kept = append(kept, o)
		}
	}
	return kept, placeholders
}

// buildPlaceholder returns the placeholder for values as json.Unmarshal
// decodes it into a map[string]any: numbers are float64 and arrays are []any.
// The fields are those of RustHound-CE 2.5.20 and later.
func buildPlaceholder(values placeholderValues) map[string]any {
	return map[string]any{
		"ObjectIdentifier": values.objectIdentifier,
		"IsDeleted":        false,
		"IsACLProtected":   false,
		"ContainedBy":      nil,
		"Members":          []any{},
		"Aces":             []any{},
		"HasSIDHistory":    []any{},
		"Properties": map[string]any{
			"name":                                values.name,
			"domain":                              values.domain,
			"domainsid":                           values.domainSID,
			"distinguishedname":                   "",
			"samaccountname":                      "",
			"description":                         nil,
			"whencreated":                         float64(0),
			"admincount":                          false,
			"isaclprotected":                      false,
			"highvalue":                           values.highValue,
			"objectguid":                          "",
			"doesanyacegrantownerrights":          false,
			"doesanyinheritedacegrantownerrights": false,
			"adminsdholderprotected":              false,
			"groupscope":                          "",
			"sidhistory":                          []any{},
		},
	}
}

// supportedRustHound reports whether collectorVersion is RustHound-CE
// minRustHoundVersion or a later version. Each part of the version is
// compared as a number.
func supportedRustHound(collectorVersion string) bool {
	matched := rustHoundVersionPattern.FindStringSubmatch(collectorVersion)
	if matched == nil {
		return false
	}
	current := make([]int, 3)
	for i, s := range matched[1:] {
		n, err := strconv.Atoi(s)
		if err != nil {
			return false
		}
		current[i] = n
	}

	return slices.Compare(current, minRustHoundVersion) >= 0
}
