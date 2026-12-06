package server

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"visualhintwatch/internal/hints"
)

type roleContextKey struct{}

var errEmptyPath = errors.New("export path must not be empty")

// require 校验请求角色是否达到动作所需的最小权限，
// 并把解析后的角色注入 context 供 handler 使用。
func (s *Server) require(min hints.Role, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		role := parseRole(r.Header.Get("X-Role"))
		if roleRank(role) < roleRank(min) {
			writeError(w, http.StatusForbidden, hints.ErrForbidden)
			return
		}
		ctx := context.WithValue(r.Context(), roleContextKey{}, role)
		next(w, r.WithContext(ctx))
	}
}

func roleFromContext(r *http.Request) hints.Role {
	role, ok := r.Context().Value(roleContextKey{}).(hints.Role)
	if !ok {
		return hints.RoleViewer
	}
	return role
}

// parseRole 只接受白名单角色，未知值按最低权限 viewer 处理，
// 避免调用方伪造高权限角色名。
func parseRole(raw string) hints.Role {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "admin":
		return hints.RoleAdmin
	case "reviewer":
		return hints.RoleReviewer
	default:
		return hints.RoleViewer
	}
}

func roleRank(r hints.Role) int {
	switch r {
	case hints.RoleAdmin:
		return 3
	case hints.RoleReviewer:
		return 2
	default:
		return 1
	}
}
