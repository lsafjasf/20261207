package prefservice

import "errors"

// ErrUnknownTask is returned when a task ID is not registered.
var ErrUnknownTask = errors.New("unknown task")
