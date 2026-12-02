package centralized

import (
	"context"
	"fmt"

	gostorage "github.com/tarantool/go-storage/v2"
	"github.com/tarantool/go-storage/v2/operation"
)

// PublishLockName is the cluster-scoped distributed lock for config publish.
const PublishLockName = "/locks/publish"

func (c *Client) publishLocked(ctx context.Context, yaml []byte) error {
	return c.withPublishLock(ctx, func(scoped gostorage.Storage) error {
		key := []byte(ConfigRelativeAll)
		if _, err := scoped.Tx(ctx).Then(operation.Put(key, yaml)).Commit(); err != nil {
			return fmt.Errorf("centralized put %s: %w", key, err)
		}
		return nil
	})
}
