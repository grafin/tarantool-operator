// Package delivery defines L7b transport contracts (Build ≠ Deliver ≠ Apply).
package delivery

import "context"

// Document is the L7a → L7b handoff: rendered YAML and publish fingerprint.
type Document struct {
	YAML        []byte
	Fingerprint string
}

// Publisher writes a config document to the selected backend.
type Publisher interface {
	Publish(ctx context.Context, doc Document) error
}

// Reader reads the published cluster config document (centralized backends only).
type Reader interface {
	ReadAll(ctx context.Context) ([]byte, error)
}

// Watcher notifies when centralized config keys change under the scoped prefix.
type Watcher interface {
	Watch(ctx context.Context, onChange func()) error
}
