package ownership

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// MockStore 从本地 JSON 文件读取多人贡献、角色版本与校验记录。
type MockStore struct {
	dir string
}

func NewMockStore(dir string) *MockStore {
	return &MockStore{dir: dir}
}

func loadJSON[T any](path string) (T, error) {
	var zero T
	data, err := os.ReadFile(path)
	if err != nil {
		return zero, err
	}
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		return zero, err
	}
	return out, nil
}

func (m *MockStore) Contributions() ([]Contribution, error) {
	return loadJSON[[]Contribution](filepath.Join(m.dir, "contributions.json"))
}

func (m *MockStore) Roles() ([]RoleAssignment, error) {
	return loadJSON[[]RoleAssignment](filepath.Join(m.dir, "roles.json"))
}

func (m *MockStore) Verifications() ([]Verification, error) {
	return loadJSON[[]Verification](filepath.Join(m.dir, "verification.json"))
}
