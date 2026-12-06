package service

import "fmt"

type Error struct {
	Kind    string
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("%s: %s", e.Kind, e.Message) }

func errValidation(format string, args ...any) error {
	return &Error{Kind: "validation", Message: fmt.Sprintf(format, args...)}
}

func errNotFound(format string, args ...any) error {
	return &Error{Kind: "not_found", Message: fmt.Sprintf(format, args...)}
}

func errConflict(format string, args ...any) error {
	return &Error{Kind: "conflict", Message: fmt.Sprintf(format, args...)}
}
