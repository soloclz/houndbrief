package collection

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
)

type properties struct {
	Name                         string           `json:"name"`
	SAMAccountName               string           `json:"samaccountname"`
	DontReqPreAuth               bool             `json:"dontreqpreauth"`
	SIDHistory                   []jsontext.Value `json:"sidhistory"`
	EffectiveEKUs                []jsontext.Value `json:"effectiveekus"`
	EKUs                         []jsontext.Value `json:"ekus"`
	CertThumbprints              []jsontext.Value `json:"certthumbprints"`
	CertChain                    []jsontext.Value `json:"certchain"`
	UnresolvedPublishedTemplates []jsontext.Value `json:"unresolvedpublishedtemplates"`
	IssuancePolicies             []jsontext.Value `json:"issuancepolicies"`
	HasSPN                       bool             `json:"hasspn"`
	ServicePrincipalNames        []string         `json:"serviceprincipalnames"`
	AdminCount                   bool             `json:"admincount"`
	Enabled                      bool             `json:"enabled"`
	PwdLastSet                   int64            `json:"pwdlastset"`
	UserAccountControl           uint32           `json:"useraccountcontrol"`
	Description                  string           `json:"description"`
	Info                         string           `json:"info"`
	HomeDirectory                string           `json:"homedirectory"`
	LogonScript                  string           `json:"logonscript"`
	ProfilePath                  string           `json:"profilepath"`
	UserPassword                 string           `json:"userpassword"`
	UnixPassword                 string           `json:"unixpassword"`
	UnicodePassword              string           `json:"unicodepassword"`
	SFUPassword                  string           `json:"sfupassword"`
	PasswordNotReqd              bool             `json:"passwordnotreqd"`
	TrustedToAuth                bool             `json:"trustedtoauth"`
	IsDC                         bool             `json:"isdc"`
	UnconstrainedDelegation      bool             `json:"unconstraineddelegation"`
	AllowedToDelegate            []string         `json:"allowedtodelegate"`
}

type session struct {
	UserSID     string
	ComputerSID string
}

type record struct {
	ObjectIdentifier string
	GUID             string
	PrincipalSID     string
	RightName        string
	Privilege        string
}

// A Trust is one element of the Trusts member of a domain entry, as the
// collector writes it: the trust that the domain has with the target domain.
// Load rejects a collection in which a member here has another JSON type. A
// member that the element does not have, or that is null, is the zero value.
type Trust struct {
	TargetDomainName    string
	TargetDomainSID     string `json:"TargetDomainSid"`
	TrustDirection      string
	TrustType           string
	IsTransitive        bool
	SIDFilteringEnabled bool `json:"SidFilteringEnabled"`
}

type recordWithResults struct {
	record
	Results []struct{}
}

type gpoChanges struct {
	LocalAdmins        []struct{}
	RemoteDesktopUsers []struct{}
	DcomUsers          []struct{}
	PSRemoteUsers      []struct{}
	AffectedComputers  []struct{}
}

type sessions struct {
	Results []session
}

// entrySchema is the shape that the analyses expect of the members of an
// entry that they read. buildObjects decodes each entry into it only to check
// the JSON types, and keeps only ObjectIdentifier. A JSON null decodes to the
// zero value, so each member may be null or absent. Members that entrySchema
// does not name are not checked, and member names are case-sensitive.
// struct{} accepts any object and []jsontext.Value any array.
//
// Not checked yet: null elements of an array, which decode to zero values.
// The LocalAdmins, RemoteDesktopUsers, DcomUsers and PSRemoteUsers members of
// a computer, which BloodHound 4 collectors write, are not read.
type entrySchema struct {
	IsDeleted               bool
	ObjectIdentifier        string
	Properties              properties
	ContainedBy             struct{}
	GroupLink               struct{}
	Aces                    []record
	Members                 []record
	Links                   []record
	ChildObjects            []record
	AllowedToAct            []record
	AllowedToDelegate       []record
	EnabledCertTemplates    []record
	HttpEnrollmentEndpoints []record
	Trusts                  []Trust
	LocalGroups             []recordWithResults
	UserRights              []recordWithResults
	Sessions                sessions
	PrivilegedSessions      sessions
	RegistrySessions        sessions
	GPOChanges              gpoChanges
	CARegistryData          struct {
		CASecurity struct{ Data []struct{} }
	}
	HasSIDHistory   []jsontext.Value
	PrimaryGroupSID string
}

// An Object is one entry of a collection file's data array.
// The embedded File is the file that holds the entry, so Path is the
// path of that file.
type Object struct {
	File

	// ObjectIdentifier is the entry's ObjectIdentifier. It is never empty.
	ObjectIdentifier string

	// Raw is the entry as it appears in the file.
	Raw jsontext.Value
}

// buildObjects returns one Object per entry of env.Data, in order.
// It rejects an entry that is not a JSON object, that has a member of the
// wrong JSON type for entrySchema, or that has no ObjectIdentifier that is a
// non-empty string. Errors name the entry as data[i] but not the file. For a
// member of the wrong type, the error wraps the *json.SemanticError, whose
// JSONPointer names the member.
func buildObjects(f File, env Envelope) ([]Object, error) {
	objects := make([]Object, 0, len(env.Data))
	for i, entry := range env.Data {
		if entry.Kind() != jsontext.KindBeginObject {
			return nil, fmt.Errorf("data[%d] is not a JSON object", i)
		}

		var e entrySchema
		if err := json.Unmarshal(entry, &e); err != nil {
			return nil, fmt.Errorf("data[%d]: %w", i, err)
		}

		if e.ObjectIdentifier == "" {
			return nil, fmt.Errorf("data[%d] has no ObjectIdentifier", i)
		}

		objects = append(objects, Object{File: f, ObjectIdentifier: e.ObjectIdentifier, Raw: entry})
	}

	return objects, nil
}
