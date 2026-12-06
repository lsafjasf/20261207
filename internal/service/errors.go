package service

import "errors"

// APIError 携带 HTTP 状态码与稳定错误码，便于客户端按码处理。
type APIError struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }

func newError(status int, code, message string) *APIError {
	return &APIError{Status: status, Code: code, Message: message}
}

var (
	errNotFound     = errors.New("not found")
	errConflict     = errors.New("conflict")
	errUnauthorized = errors.New("unauthorized")
	errForbidden    = errors.New("forbidden")
	errStageClosed  = errors.New("stage closed")
	errValidation   = errors.New("validation")
)

func notFound(resource, id string) *APIError {
	return newError(404, "not_found", resource+" not found: "+id)
}

func badRequest(code, message string) *APIError {
	return newError(400, code, message)
}

// NewBadRequest 导出给传输层构造 400 错误使用。
func NewBadRequest(code, message string) *APIError {
	return badRequest(code, message)
}

func conflict(code, message string) *APIError {
	return newError(409, code, message)
}

func unauthorized() *APIError {
	return newError(401, "unauthorized", "missing or invalid X-Caller / X-Role headers")
}

func forbidden(action string) *APIError {
	return newError(403, "forbidden", "role not permitted to "+action)
}

func stageClosed(action string, current, required interface{}) *APIError {
	return newError(409, "stage_closed",
		action+" requires stage "+toString(required)+" or later, current stage "+toString(current))
}

func unprocessable(code, message string) *APIError {
	return newError(422, code, message)
}

func toString(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
