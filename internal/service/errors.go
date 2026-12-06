package service

import (
	"fmt"

	"handoff-gateway/internal/domain"
)

func validationError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", domain.ErrInvalidArgument, fmt.Sprintf(format, args...))
}

func notFound(kind, id string) error {
	return fmt.Errorf("%w: %s %q", domain.ErrNotFound, kind, id)
}

func permissionError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", domain.ErrPermission, fmt.Sprintf(format, args...))
}

func conflictError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", domain.ErrConflict, fmt.Sprintf(format, args...))
}

func snapshotError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", domain.ErrSnapshot, fmt.Sprintf(format, args...))
}
