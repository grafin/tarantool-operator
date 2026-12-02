package centralized

import (
	"context"
	"errors"
	"fmt"

	gostorage "github.com/tarantool/go-storage/v2"
	"github.com/tarantool/go-storage/v2/locker"
)

func (c *Client) withPublishLock(ctx context.Context, fn func(scoped gostorage.Storage) error) error {
	scoped, err := c.scopedStorage()
	if err != nil {
		return err
	}
	locks, err := locker.Prefixed(c.prefix, c.stor.LockerFactory())
	if err != nil {
		return fmt.Errorf("centralized publish lock: %w", err)
	}
	lock, err := locks.NewLocker(ctx, PublishLockName)
	if err != nil {
		return fmt.Errorf("centralized publish lock: %w", err)
	}
	if err := lock.TryLock(ctx); err != nil {
		if errors.Is(err, locker.ErrLocked) {
			return ErrPublishLocked
		}
		return fmt.Errorf("centralized publish lock: %w", err)
	}
	defer func() { _ = lock.Unlock(ctx) }()
	return fn(scoped)
}
