package collection

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
)

// A Meta is the "meta" object of a collection file, in which the collector
// describes the file. Each field is nil when the file omits the key or
// sets it to null, so a field that is present with a zero value stays
// distinct from one that is absent. Marshalling a Meta writes only the
// fields that are present.
type Meta struct {
	// Type is the object type the collector says the file holds.
	Type *Type `json:"type,omitzero"`

	// Count is the number of entries the collector says Data holds.
	Count *uint64 `json:"count,omitzero"`

	// Version is the version of the collection file format.
	Version *uint64 `json:"version,omitzero"`

	// Methods is a bitmask of the collection methods the collector used.
	Methods *uint64 `json:"methods,omitzero"`

	// CollectorVersion names the collector and its version,
	// such as "RustHound-CE v2.5.12".
	CollectorVersion *string `json:"collectorversion,omitzero"`
}

// An Envelope is the decoded content of one collection file.
type Envelope struct {
	// Meta is nil when the file has no meta object.
	Meta *Meta `json:"meta,omitzero"`

	// Data holds one undecoded JSON value per object, in file order.
	// It is never nil in an Envelope that Parse returns.
	Data []jsontext.Value `json:"data"`
}

// bom is the UTF-8 byte order mark.
var bom = []byte("\xef\xbb\xbf")

// Parse reads the collection file f from fsys and decodes it.
// The file holds either an object with a "data" array and an optional
// "meta" object, or a bare array, which is the data with no meta.
// A leading UTF-8 byte order mark is skipped.
//
// Parse rejects a file that is not valid JSON, has a duplicate key,
// has no data array, or has a meta field of the wrong JSON type, such as
// a count that is negative or not a whole number. It also rejects a file
// whose meta.type differs from f.Type or whose meta.count differs from
// the number of entries in Data.
//
// An error from reading the file is returned as is. Every other error
// begins with f.Path; a JSON syntax error wraps a *jsontext.SyntacticError
// and a field of the wrong type wraps a *json.SemanticError.
func Parse(fsys fs.FS, f File) (Envelope, error) {
	data, err := fs.ReadFile(fsys, f.Path)
	if err != nil {
		return Envelope{}, err
	}

	data = bytes.TrimPrefix(data, bom)
	env, err := parse(data, f.Type)
	if err != nil {
		return Envelope{}, fmt.Errorf("%s: %w", f.Path, err)
	}

	return env, nil
}

func parse(data []byte, t Type) (Envelope, error) {
	kind := jsontext.Value(data).Kind()
	switch kind {
	case jsontext.KindBeginArray:
		var env Envelope
		err := json.Unmarshal(data, &env.Data)
		if err != nil {
			return Envelope{}, err
		}

		return env, nil
	case jsontext.KindBeginObject:
		var env Envelope
		err := json.Unmarshal(data, &env)
		if err != nil {
			return Envelope{}, err
		}

		if env.Data == nil {
			return Envelope{}, errors.New("missing data")
		}

		if env.Meta != nil {
			if env.Meta.Type != nil && *env.Meta.Type != t {
				return Envelope{}, fmt.Errorf("meta.type is %q, but file type is %q", *env.Meta.Type, t)
			}

			if env.Meta.Count != nil && *env.Meta.Count != uint64(len(env.Data)) {
				return Envelope{}, fmt.Errorf("meta.count is %d, but data has %d entries", *env.Meta.Count, len(env.Data))
			}
		}
		return env, nil
	default:
		if err := json.Unmarshal(data, &jsontext.Value{}); err != nil {
			return Envelope{}, err
		}
		return Envelope{}, fmt.Errorf("top-level value is %v, want an object or an array", kind)
	}
}
