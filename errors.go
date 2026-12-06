package memoryexport

import "fmt"

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"-"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func apiError(code, message string, status int) *APIError {
	return &APIError{Code: code, Message: message, Status: status}
}
