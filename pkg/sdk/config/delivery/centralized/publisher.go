package centralized

import (
	"context"
	"fmt"

	"tarantool-operator/pkg/sdk/config/delivery"
)

type Publisher struct {
	Client *Client
}

func NewPublisher(cfg Config) (*Publisher, error) {
	client, err := NewFromConfig(cfg)
	if err != nil {
		return nil, err
	}
	return &Publisher{Client: client}, nil
}

func (p *Publisher) Publish(ctx context.Context, doc delivery.Document) error {
	if p == nil || p.Client == nil {
		return fmt.Errorf("centralized publisher is nil")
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
	return p.Client.publishLocked(ctx, doc.YAML)
}
