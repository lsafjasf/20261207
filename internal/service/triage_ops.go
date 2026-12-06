package service

import (
	"errors"
	"fmt"

	"mutriage/domain"
	"mutriage/internal/jsonstore"
	"mutriage/internal/triage"
)

// OpenTriage 为未杀死变异体建立可复核分诊记录。
func (s *Service) OpenTriage(mutantID string) (domain.TriageRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	mutant, err := s.mutation.Get(mutantID)
	if err != nil {
		return domain.TriageRecord{}, err
	}
	latest, ok, err := s.mutation.Latest(mutantID)
	if err != nil {
		return domain.TriageRecord{}, err
	}
	if !ok {
		return domain.TriageRecord{}, fmt.Errorf("%w: mutant %s has no run", ErrNotFound, mutantID)
	}
	return s.triage.Open(mutant, latest, s.now())
}

// IgnoreTriage 校验忽略理由与测试版本；通过后转到 ignored。
// 仅状态流转，归档需显式调用 ArchiveIgnore。
func (s *Service) IgnoreTriage(mutantID, reason, testVersion, actor string) (domain.TriageRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if actor == "" {
		actor = "anonymous"
	}
	return s.triage.Ignore(mutantID, reason, testVersion, actor, s.now())
}

// FixTriage 把分诊记录标记为已修复。
func (s *Service) FixTriage(mutantID, actor string) (domain.TriageRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if actor == "" {
		actor = "anonymous"
	}
	return s.triage.MarkFixed(mutantID, actor, s.now())
}

// AcceptTriage 把分诊记录标记为确认接受。
func (s *Service) AcceptTriage(mutantID, actor string) (domain.TriageRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if actor == "" {
		actor = "anonymous"
	}
	return s.triage.Accept(mutantID, actor, s.now())
}

// GetTriage 取回单条分诊记录。
func (s *Service) GetTriage(mutantID string) (domain.TriageRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.triage.Get(mutantID)
}

// ListTriage 返回全部分诊记录。
func (s *Service) ListTriage() []domain.TriageRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.triage.List()
}

// ArchiveIgnore 把已通过校验的忽略记录归档到 triage-archive.json。
//
// 归档前再次确认记录处于 ignored 且未归档；归档文件保留全部历史记录，
// 原子写入成功后才把内存记录标记为 archived，并刷新 state.json。
func (s *Service) ArchiveIgnore(mutantID string) (domain.TriageRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, err := s.triage.Get(mutantID)
	if err != nil {
		return domain.TriageRecord{}, err
	}
	if record.State != domain.TriageIgnored {
		return domain.TriageRecord{},
			fmt.Errorf("%w: only ignored records can be archived", triage.ErrInvalidTransition)
	}
	if record.Archived {
		return domain.TriageRecord{}, triage.ErrAlreadyArchived
	}
	if err := validateIgnore(record); err != nil {
		return domain.TriageRecord{}, err
	}

	if err := ensureDir(s.dir); err != nil {
		return domain.TriageRecord{}, err
	}

	var archive ArchiveFile
	found, err := jsonstore.Load(s.archivePath(), &archive)
	if err != nil {
		return domain.TriageRecord{}, err
	}
	if !found {
		archive = ArchiveFile{Records: []domain.TriageRecord{}}
	}
	if containsRecord(archive.Records, record.ID) {
		return domain.TriageRecord{}, triage.ErrAlreadyArchived
	}
	// 先在内存中标记并持久化整体状态，保证 state.json 与归档文件一致。
	updated, err := s.triage.MarkArchived(mutantID, s.now())
	if err != nil {
		return domain.TriageRecord{}, err
	}
	if err := s.saveLocked(); err != nil {
		return domain.TriageRecord{}, err
	}

	// 再把已带 archived 标记的记录原子追加进归档文件。
	archive.Records = append(archive.Records, updated)
	archive.UpdatedAt = s.now()
	if err := jsonstore.WriteAtomic(s.archivePath(), archive); err != nil {
		// 归档失败则回滚内存与 state.json，避免出现“已归档但文件缺失”。
		if _, rbErr := s.triage.RevertArchive(mutantID, s.now()); rbErr == nil {
			_ = s.saveLocked()
		}
		return domain.TriageRecord{}, err
	}
	return updated, nil
}

// LoadArchive 读取归档文件，主要用于复核与测试断言。
func (s *Service) LoadArchive() (ArchiveFile, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var archive ArchiveFile
	found, err := jsonstore.Load(s.archivePath(), &archive)
	return archive, found, err
}

func validateIgnore(record domain.TriageRecord) error {
	if record.IgnoreReason == "" {
		return errors.New("service: ignore reason must not be empty")
	}
	if record.TestVersion == "" {
		return errors.New("service: test version must not be empty")
	}
	if record.TestVersion != record.LatestRun.TestVersion {
		return triage.ErrVersionMismatch
	}
	return nil
}

func containsRecord(records []domain.TriageRecord, id string) bool {
	for _, r := range records {
		if r.ID == id {
			return true
		}
	}
	return false
}
