package service

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"deckflow/internal/domain"
)

// Store 持有全部状态并负责原子持久化，所有读写都在互斥锁保护下进行。
type Store struct {
	mu          sync.Mutex
	state       *domain.State
	statePath   string
	deliveryDir string
	now         func() time.Time
}

// NewStore 在给定数据目录下创建存储，状态文件与投递目录都位于该目录。
func NewStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	deliveryDir := filepath.Join(dataDir, "deliveries")
	if err := os.MkdirAll(deliveryDir, 0o755); err != nil {
		return nil, fmt.Errorf("create delivery dir: %w", err)
	}
	statePath := filepath.Join(dataDir, "state.json")
	state := domain.NewState()
	if data, err := os.ReadFile(statePath); err == nil {
		if err := json.Unmarshal(data, state); err != nil {
			return nil, fmt.Errorf("load state: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read state: %w", err)
	}
	return &Store{
		state:       state,
		statePath:   statePath,
		deliveryDir: deliveryDir,
		now:         time.Now,
	}, nil
}

// Lock/Unlock 供 Service 在一个完整业务事务内持有锁。
func (s *Store) Lock()   { s.mu.Lock() }
func (s *Store) Unlock() { s.mu.Unlock() }

func (s *Store) S() *domain.State { return s.state }

func (s *Store) DeliveryDir() string { return s.deliveryDir }

// nextID 生成带前缀的单调 ID，并推进序列号。
func (s *Store) nextID(prefix string) string {
	s.state.Seq++
	return fmt.Sprintf("%s_%06d", prefix, s.state.Seq)
}

func (s *Store) timeNow() time.Time { return s.now().UTC() }

// appendAudit 追加一条审计记录。
func (s *Store) appendAudit(action, caller string, role domain.Role, target, detail string) {
	s.state.Audit = append(s.state.Audit, &domain.AuditEntry{
		ID:        s.nextID("aud"),
		Action:    action,
		Caller:    caller,
		Role:      role,
		Target:    target,
		Detail:    detail,
		CreatedAt: s.timeNow(),
	})
}

// persist 以“临时文件 + 重命名”方式原子写回状态。
func (s *Store) persist() error {
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	tmp := s.statePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write temp state: %w", err)
	}
	if err := os.Rename(tmp, s.statePath); err != nil {
		return fmt.Errorf("rename state: %w", err)
	}
	return nil
}

// writeDelivery 将投递信封原子写入 deliveries 目录，返回相对文件名。
func (s *Store) writeDelivery(filename string, envelope any) (string, error) {
	data, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal delivery: %w", err)
	}
	full := filepath.Join(s.deliveryDir, filename)
	tmp := full + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return "", fmt.Errorf("write delivery: %w", err)
	}
	if err := os.Rename(tmp, full); err != nil {
		return "", fmt.Errorf("rename delivery: %w", err)
	}
	return full, nil
}
