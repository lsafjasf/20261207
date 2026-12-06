package hints

import (
	"errors"
	"sync"
)

// MockDescriptionService 是本地 mock 的说明更新服务。
// FailHintID 命中时返回故障，用于演练“更新失败保留旧提示”。
type MockDescriptionService struct {
	mu         sync.Mutex
	FailHintID string
	Updates    map[string]string
}

// NewMockDescriptionService 创建默认对 cta 按钮注入故障的服务。
func NewMockDescriptionService(failHintID string) *MockDescriptionService {
	return &MockDescriptionService{
		FailHintID: failHintID,
		Updates:    make(map[string]string),
	}
}

// Update 实现 DescriptionService。
func (m *MockDescriptionService) Update(hintID, newDescription string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailHintID != "" && hintID == m.FailHintID {
		return errors.New("mock description service: upstream update unavailable (fault injection)")
	}
	m.Updates[hintID] = newDescription
	return nil
}
