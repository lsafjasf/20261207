package store

// Role is the current permission carried by a request.
type Role string

const (
	RoleViewer   Role = "viewer"
	RoleEditor   Role = "editor"
	RoleReviewer Role = "reviewer"
	RoleOwner    Role = "owner"
)

// Action is an audited, permission-checked operation.
type Action string

const (
	ActionCreateBoard Action = "board.create"
	ActionExtract     Action = "board.extract"
	ActionMoveNode    Action = "node.move"
	ActionLabelNode   Action = "node.relabel"
	ActionCorrectEdge Action = "edge.correct"
	ActionConfirm     Action = "object.confirm"
	ActionReject      Action = "object.reject"
	ActionDeleteBoard Action = "board.delete"
)

var permissions = map[Role]map[Action]bool{
	RoleViewer: {},
	RoleEditor: {
		ActionCreateBoard: true,
		ActionExtract:     true,
		ActionMoveNode:    true,
		ActionLabelNode:   true,
		ActionCorrectEdge: true,
	},
	RoleReviewer: {
		ActionConfirm: true,
		ActionReject:  true,
		ActionExtract: true,
	},
	RoleOwner: {
		ActionCreateBoard: true,
		ActionExtract:     true,
		ActionMoveNode:    true,
		ActionLabelNode:   true,
		ActionCorrectEdge: true,
		ActionConfirm:     true,
		ActionReject:      true,
		ActionDeleteBoard: true,
	},
}

// Allowed reports whether role may perform action.
func Allowed(role Role, action Action) bool {
	return permissions[role][action]
}

// ValidRole parses a role header value.
func ValidRole(s string) (Role, bool) {
	switch Role(s) {
	case RoleViewer, RoleEditor, RoleReviewer, RoleOwner:
		return Role(s), true
	default:
		return "", false
	}
}
