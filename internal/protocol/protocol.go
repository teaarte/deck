// Package protocol is deck's UI protocol: its messages, generated from schemas/catalog.json, and their encoder.
package protocol

import "encoding/json"

//go:generate bash -c "set -eo pipefail; go tool go-jsonschema --only-models -e -p protocol --tags json --capitalization ID ../../schemas/catalog.json | sed '/^\\/\\/ A button:/,/^type [A]ction manifest.Press$/d' | gofmt -r 'Action -> manifest.Press' > catalog.gen.go"

// Current is the version every message of the protocol carries.
const Current Version = "deck/1"

// Encode is a message, a whole screen or a patch, as the JSON an adapter reads, stamped with Current.
func Encode[M Screen | Patch](m M) ([]byte, error) {
	switch m := any(&m).(type) {
	case *Screen:
		m.Version = Current
	case *Patch:
		m.Version = Current
	}
	return json.Marshal(m)
}
