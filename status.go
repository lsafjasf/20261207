package main

const (
	StatusProjectActive  = "active"
	StatusProjectDeleted = "deleted"

	StatusPending = StatusCandidatePending
	StatusActive  = StatusMemoryActive
	StatusInvalid = StatusCandidateInvalid

	StatusCandidatePending  = "pending"
	StatusCandidateMerged   = "merged"
	StatusCandidateRejected = "rejected"
	StatusCandidateInvalid  = "invalid"

	StatusMemoryActive     = "active"
	StatusMemorySuperseded = "superseded"
	StatusMemoryInvalid    = "invalid"
	StatusExpired          = "expired"

	StatusAuthorizationActive  = "active"
	StatusAuthorizationRevoked = "revoked"
	StatusAuthorizationExpired = "expired"

	StatusSessionActive = "active"
	StatusSessionClosed = "closed"

	SnapshotKindMerge         = "merge"
	SnapshotKindReject        = "reject"
	SnapshotKindReference     = "reference"
	SnapshotKindBorrow        = "borrow"
	SnapshotKindAuthorization = "authorization"

	ReasonProjectDeleted        = "project_deleted"
	ReasonOriginProjectDeleted  = "origin_project_deleted"
	ReasonBorrowGrantRevoked    = "borrow_authorization_revoked"
	ReasonSupersededByMerge     = "superseded_by_merge"
	ReasonCandidateExpired      = "candidate_expired"
	ReasonMissingAuthorization  = "cross_project_authorization_required"
	ReasonAuthorizationInactive = "cross_project_authorization_inactive"
)
