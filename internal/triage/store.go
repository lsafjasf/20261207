// Package triage 管理未杀死变异体的可复核分诊记录。
//
// 只有 survived / timeout_only 的变异体才能建档；忽略动作必须同时给出
// 非空忽略理由与匹配的测试版本，校验通过后才允许归档到 JSON。
package triage

import (
	"errors"
	"fmt"
	"time"

	"mutriage/domain"
)

// 分诊相关错误。
var (
	ErrRecordNotFound      = errors.New("triage: record not found")
	ErrAlreadyExists       = errors.New("triage: record already exists")
	ErrKilledMutant        = errors.New("triage: killed mutant cannot be triaged")
	ErrNotRun              = errors.New("triage: mutant has no execution result yet")
	ErrReasonRequired      = errors.New("triage: ignore reason must not be empty")
	ErrTestVersionRequired = errors.New("triage: test version must not be empty")
	ErrVersionMismatch     = errors.New("triage: test version does not match latest run")
	ErrAlreadyArchived     = errors.New("triage: record already archived")
	ErrInvalidTransition   = errors.New("triage: invalid state transition")
)

// Store 保存分诊记录。
type Store struct {
	records map[string]*domain.TriageRecord
}

// New 创建空分诊存储。
func New() *Store {
	return &Store{records: make(map[string]*domain.TriageRecord)}
}

// Load 用持久化记录重建存储，调用前存储必须为空。
func (s *Store) Load(records []domain.TriageRecord) {
	for i := range records {
		record := records[i]
		copied := cloneRecord(&record)
		s.records[copied.Mutant.ID] = &copied
	}
}

// Open 为一个未杀死变异体建立 open 分诊记录。
func (s *Store) Open(mutant domain.Mutant, latest domain.MutationResult,
	at time.Time) (domain.TriageRecord, error) {
	if _, exists := s.records[mutant.ID]; exists {
		return domain.TriageRecord{}, fmt.Errorf("%w: %s", ErrAlreadyExists, mutant.ID)
	}
	switch latest.Verdict {
	case domain.MutantKilled:
		return domain.TriageRecord{}, fmt.Errorf("%w: %s", ErrKilledMutant, mutant.ID)
	case domain.MutantNotRun:
		return domain.TriageRecord{}, fmt.Errorf("%w: %s", ErrNotRun, mutant.ID)
	}
	record := &domain.TriageRecord{
		ID:         "tr-" + mutant.ID,
		Mutant:     mutant,
		LatestRun:  latest.Run,
		State:      domain.TriageOpen,
		Assertions: append([]domain.TestResult(nil), latest.Results...),
		CreatedAt:  at,
		UpdatedAt:  at,
		History: []domain.TriageEvent{{
			At:     at,
			From:   "",
			To:     domain.TriageOpen,
			Actor:  "system",
			Detail: fmt.Sprintf("verdict=%s", latest.Verdict),
		}},
	}
	s.records[mutant.ID] = record
	return cloneRecord(record), nil
}

// Ignore 校验忽略理由与测试版本后把记录转到 ignored。
// 校验任何一项不通过都不改状态，也不会归档。
func (s *Store) Ignore(mutantID, reason, testVersion, actor string,
	at time.Time) (domain.TriageRecord, error) {
	record, err := s.mustExist(mutantID)
	if err != nil {
		return domain.TriageRecord{}, err
	}
	if reason == "" {
		return domain.TriageRecord{}, ErrReasonRequired
	}
	if testVersion == "" {
		return domain.TriageRecord{}, ErrTestVersionRequired
	}
	if testVersion != record.LatestRun.TestVersion {
		return domain.TriageRecord{}, fmt.Errorf("%w: got %s, want %s",
			ErrVersionMismatch, testVersion, record.LatestRun.TestVersion)
	}
	if record.Archived {
		return domain.TriageRecord{}, fmt.Errorf("%w: %s", ErrAlreadyArchived, record.ID)
	}
	if err := transition(record, domain.TriageIgnored, actor,
		"ignored: "+reason, at); err != nil {
		return domain.TriageRecord{}, err
	}
	record.IgnoreReason = reason
	record.TestVersion = testVersion
	record.UpdatedAt = at
	return cloneRecord(record), nil
}

// MarkFixed 把记录转到 fixed，表示已补断言/修复。
func (s *Store) MarkFixed(mutantID, actor string, at time.Time) (domain.TriageRecord, error) {
	record, err := s.mustExist(mutantID)
	if err != nil {
		return domain.TriageRecord{}, err
	}
	if err := transition(record, domain.TriageFixed, actor, "fixed", at); err != nil {
		return domain.TriageRecord{}, err
	}
	record.UpdatedAt = at
	return cloneRecord(record), nil
}

// Accept 把记录转到 accepted，表示确认接受该存活变异。
func (s *Store) Accept(mutantID, actor string, at time.Time) (domain.TriageRecord, error) {
	record, err := s.mustExist(mutantID)
	if err != nil {
		return domain.TriageRecord{}, err
	}
	if err := transition(record, domain.TriageAccepted, actor, "accepted", at); err != nil {
		return domain.TriageRecord{}, err
	}
	record.UpdatedAt = at
	return cloneRecord(record), nil
}

// MarkArchived 把已忽略记录标记为已归档（JSON 落盘成功后调用）。
func (s *Store) MarkArchived(mutantID string, at time.Time) (domain.TriageRecord, error) {
	record, err := s.mustExist(mutantID)
	if err != nil {
		return domain.TriageRecord{}, err
	}
	if record.State != domain.TriageIgnored {
		return domain.TriageRecord{}, fmt.Errorf("%w: only ignored records can be archived, got %s",
			ErrInvalidTransition, record.State)
	}
	if record.Archived {
		return domain.TriageRecord{}, fmt.Errorf("%w: %s", ErrAlreadyArchived, record.ID)
	}
	record.Archived = true
	record.ArchivedAt = &at
	record.UpdatedAt = at
	record.History = append(record.History, domain.TriageEvent{
		At:     at,
		From:   record.State,
		To:     record.State,
		Actor:  "system",
		Detail: "archived to JSON",
	})
	return cloneRecord(record), nil
}

// RevertArchive 撤销归档标记，仅在归档文件写入失败时由 service 回滚使用。
func (s *Store) RevertArchive(mutantID string, at time.Time) (domain.TriageRecord, error) {
	record, err := s.mustExist(mutantID)
	if err != nil {
		return domain.TriageRecord{}, err
	}
	if !record.Archived {
		return domain.TriageRecord{}, fmt.Errorf("%w: record is not archived", ErrInvalidTransition)
	}
	record.Archived = false
	record.ArchivedAt = nil
	record.UpdatedAt = at
	record.History = append(record.History, domain.TriageEvent{
		At: at, From: record.State, To: record.State,
		Actor: "system", Detail: "archive rollback: json write failed",
	})
	return cloneRecord(record), nil
}

// Get 取回记录副本。
func (s *Store) Get(mutantID string) (domain.TriageRecord, error) {
	record, err := s.mustExist(mutantID)
	if err != nil {
		return domain.TriageRecord{}, err
	}
	return cloneRecord(record), nil
}

// List 返回全部记录，按 ID 排序。
func (s *Store) List() []domain.TriageRecord {
	out := make([]domain.TriageRecord, 0, len(s.records))
	for _, r := range s.records {
		out = append(out, cloneRecord(r))
	}
	sortByID(out)
	return out
}

func (s *Store) mustExist(mutantID string) (*domain.TriageRecord, error) {
	record, ok := s.records[mutantID]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrRecordNotFound, mutantID)
	}
	return record, nil
}

func transition(record *domain.TriageRecord, to domain.TriageState,
	actor, detail string, at time.Time) error {
	if record.State == to {
		return fmt.Errorf("%w: already %s", ErrInvalidTransition, to)
	}
	record.History = append(record.History, domain.TriageEvent{
		At: at, From: record.State, To: to, Actor: actor, Detail: detail,
	})
	record.State = to
	return nil
}
