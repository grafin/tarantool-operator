package centralized

import "errors"

// ErrPublishLocked is returned when another writer holds the publish lock.
var ErrPublishLocked = errors.New("centralized delivery: publish lock held by another writer")
