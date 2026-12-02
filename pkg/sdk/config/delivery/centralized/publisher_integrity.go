package centralized

import (
	"context"
	"fmt"

	gostorage "github.com/tarantool/go-storage/v2"
	"github.com/tarantool/go-storage/v2/integrity"

	"tarantool-operator/pkg/sdk/config/delivery"
)

// PublisherWithIntegrity publishes config/all via integrity.Codec + integrity.Tx (EE).
type PublisherWithIntegrity struct {
	Client *Client
	codec  *integrity.Codec[[]byte]
}

// NewPublisherWithIntegrity returns an EE publisher with hash/signature protection.
func NewPublisherWithIntegrity(cfg Config, opts IntegrityOptions) (*PublisherWithIntegrity, error) {
	client, err := NewFromConfig(cfg)
	if err != nil {
		return nil, err
	}
	codec, err := NewClusterConfigCodec(opts)
	if err != nil {
		return nil, err
	}
	return &PublisherWithIntegrity{Client: client, codec: codec}, nil
}

func (p *PublisherWithIntegrity) Publish(ctx context.Context, doc delivery.Document) error {
	if p == nil || p.Client == nil || p.codec == nil {
		return fmt.Errorf("centralized integrity publisher is nil")
	}
	if err := validatePublishYAML(doc.YAML); err != nil {
		return err
	}
	cleanup, err := p.Client.Connect(ctx)
	if err != nil {
		return err
	}
	if cleanup != nil {
		defer cleanup()
	}
	yaml := append([]byte(nil), doc.YAML...)
	return p.publishLocked(ctx, yaml)
}

func (p *PublisherWithIntegrity) publishLocked(ctx context.Context, yaml []byte) error {
	return p.Client.withPublishLock(ctx, func(scoped gostorage.Storage) error {
		store := p.codec.Bind(scoped)
		if err := store.Put(ctx, ConfigObjectName, yaml); err != nil {
			return fmt.Errorf("integrity put %s: %w", ConfigObjectName, err)
		}
		return nil
	})
}
