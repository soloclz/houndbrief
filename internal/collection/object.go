package collection

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
)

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
// It rejects an entry that is not a JSON object or has no ObjectIdentifier
// that is a non-empty string. Errors name the entry as data[i] but not the file.
func buildObjects(f File, env Envelope) ([]Object, error) {
	objects := make([]Object, 0, len(env.Data))
	for i, entry := range env.Data {
		if entry.Kind() != jsontext.KindBeginObject {
			return nil, fmt.Errorf("data[%d] is not a JSON object", i)
		}

		var v struct{ ObjectIdentifier string }
		if err := json.Unmarshal(entry, &v); err != nil {
			return nil, fmt.Errorf("data[%d]: %w", i, err)
		}

		if v.ObjectIdentifier == "" {
			return nil, fmt.Errorf("data[%d] has no ObjectIdentifier", i)
		}

		objects = append(objects, Object{File: f, ObjectIdentifier: v.ObjectIdentifier, Raw: entry})
	}

	return objects, nil
}
