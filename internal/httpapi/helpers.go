package httpapi

import (
	"fmt"
	"net/http"

	"handoff-gateway/internal/domain"
)

func fmtErrorf(target error, format string, args ...any) error {
	return fmt.Errorf("%w: %s", target, fmt.Sprintf(format, args...))
}

func decodeOptionalActor(w http.ResponseWriter, r *http.Request) (domain.Actor, bool) {
	var body struct {
		Actor domain.Actor `json:"actor"`
	}
	if r.ContentLength != 0 {
		if !decodeJSON(w, r, &body) {
			return domain.Actor{}, false
		}
	}
	return actorFromRequest(r, body.Actor), true
}
