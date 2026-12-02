package centralized

import (
	"context"
	"fmt"

	"github.com/tarantool/go-storage/v2/integrity"
	"github.com/tarantool/go-storage/v2/operation"
)

const (
	// ConfigWatchPrefix is the relative key prefix watched for external config changes.
	ConfigWatchPrefix = "config/"
	// ConfigRelativeAll is the scoped config document key under Prefixed(prefix).
	ConfigRelativeAll = "config/all"
)

type Reader struct {
	Client *Client
	codec  *integrity.Codec[[]byte]
}

func NewReader(cfg Config) (*Reader, error) {
	client, err := NewFromConfig(cfg)
	if err != nil {
		return nil, err
	}
	return &Reader{Client: client}, nil
}

// NewIntegrityReader returns a reader that validates hash/signature via integrity.Codec.
func NewIntegrityReader(cfg Config, opts IntegrityOptions) (*Reader, error) {
	client, err := NewFromConfig(cfg)
	if err != nil {
		return nil, err
	}
	codec, err := NewClusterConfigCodec(opts)
	if err != nil {
		return nil, err
	}
	return &Reader{Client: client, codec: codec}, nil
}

func (r *Reader) ReadAll(ctx context.Context) ([]byte, error) {
	if r == nil || r.Client == nil {
		return nil, fmt.Errorf("centralized reader is nil")
	}
	if r.codec != nil {
		return r.readIntegrityAll(ctx)
	}
	return r.Client.ReadConfigAll(ctx)
}

func (r *Reader) readIntegrityAll(ctx context.Context) ([]byte, error) {
	cleanup, err := r.Client.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if cleanup != nil {
		defer cleanup()
	}
	scoped, err := r.Client.scopedStorage()
	if err != nil {
		return nil, err
	}
	res, err := r.codec.Bind(scoped).Get(ctx, ConfigObjectName)
	if err != nil {
		return nil, fmt.Errorf("integrity get %s: %w", ConfigObjectName, err)
	}
	val, ok := res.Value.Get()
	if !ok {
		return nil, nil
	}
	return append([]byte(nil), val...), nil
}

// ReadConfigAll reads the published cluster config document from centralized storage.
func (c *Client) ReadConfigAll(ctx context.Context) ([]byte, error) {
	if c == nil {
		return nil, fmt.Errorf("centralized client is nil")
	}
	if c.mode == modeFile {
		return nil, fmt.Errorf("centralized ReadConfigAll: file mode has no centralized backend")
	}
	cleanup, err := c.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if cleanup != nil {
		defer cleanup()
	}
	scoped, err := c.scopedStorage()
	if err != nil {
		return nil, err
	}
	resp, err := scoped.Tx(ctx).Then(operation.Get([]byte(ConfigRelativeAll))).Commit()
	if err != nil {
		return nil, fmt.Errorf("centralized get %s: %w", ConfigRelativeAll, err)
	}
	if len(resp.Results) == 0 || len(resp.Results[0].Values) == 0 {
		return nil, nil
	}
	return append([]byte(nil), resp.Results[0].Values[0].Value...), nil
}
