package centralized

import (
	"context"
	"fmt"
)

// WatchConfig streams changes under <prefix>/config/* until ctx is cancelled.
func (c *Client) WatchConfig(ctx context.Context, onChange func()) error {
	if c == nil {
		return fmt.Errorf("centralized client is nil")
	}
	if c.mode == modeFile {
		return fmt.Errorf("centralized WatchConfig: file mode has no centralized backend")
	}
	cleanup, err := c.Connect(ctx)
	if err != nil {
		return err
	}
	if cleanup != nil {
		defer cleanup()
	}
	scoped, err := c.scopedStorage()
	if err != nil {
		return err
	}
	ch := scoped.Watch(ctx, []byte(ConfigWatchPrefix))
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case _, ok := <-ch:
			if !ok {
				return nil
			}
			if onChange != nil {
				onChange()
			}
		}
	}
}
