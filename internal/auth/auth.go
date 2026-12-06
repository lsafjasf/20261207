package auth

import (
	"errors"
	"net/http"
)

type Role string

const (
	RoleViewer    Role = "viewer"
	RoleAnnotator Role = "annotator"
	RoleApprover  Role = "approver"
	RoleAdmin     Role = "admin"
)

// User 是当前请求携带的操作者身份。
type User struct {
	ID   string
	Name string
	Role Role
}

var users = map[string]User{
	"u-viewer":    {ID: "u-viewer", Name: "只读访客", Role: RoleViewer},
	"u-annotator": {ID: "u-annotator", Name: "标注员", Role: RoleAnnotator},
	"u-approver":  {ID: "u-approver", Name: "审批员", Role: RoleApprover},
	"u-admin":     {ID: "u-admin", Name: "管理员", Role: RoleAdmin},
}

var ErrUnknownUser = errors.New("unknown user")

func Resolve(userID string) (User, error) {
	if u, ok := users[userID]; ok {
		return u, nil
	}
	return User{}, ErrUnknownUser

}

// CanReadImage 控制原始图像/笔迹区域图的可见性。
func CanReadImage(u User) bool {
	return u.Role == RoleAnnotator || u.Role == RoleApprover || u.Role == RoleAdmin
}

// CanReadFailure 控制识别失败记录的可见性。
func CanReadFailure(u User) bool { return CanReadImage(u) }

// CanReadManual 控制人工词文件的可见性。
func CanReadManual(u User) bool { return CanReadImage(u) }

// CanAnnotate 允许提交人工词与批注，但不能确认。
func CanAnnotate(u User) bool {
	return u.Role == RoleAnnotator || u.Role == RoleApprover || u.Role == RoleAdmin
}

// CanConfirm 控制逐词确认与阶段推进。
func CanConfirm(u User) bool {
	return u.Role == RoleApprover || u.Role == RoleAdmin
}

// CanAdmin 允许查看审计日志与系统级操作。
func CanAdmin(u User) bool { return u.Role == RoleAdmin }

// FromRequest 从 X-User-Id 头解析身份，缺省返回 401 所需错误。
func FromRequest(r *http.Request) (User, error) {
	id := r.Header.Get("X-User-Id")
	if id == "" {
		return User{}, ErrUnknownUser
	}
	return Resolve(id)
}
