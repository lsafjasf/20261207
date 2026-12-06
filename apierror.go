package main

import "fmt"

type APIError struct {
	Status  int            `json:"-"`
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func (e *APIError) Error() string {
	if e == nil {
		return "unknown error"
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func NewAPIError(status int, code, message string, details ...map[string]any) *APIError {
	err := &APIError{Status: status, Code: code, Message: message}
	if len(details) > 0 {
		err.Details = details[0]
	}
	return err
}

func ErrorWithDetails(status int, code, message string, details map[string]any) *APIError {
	return NewAPIError(status, code, message, details)
}
