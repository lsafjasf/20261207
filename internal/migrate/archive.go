package migrate

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Archiver 负责把处理回执、批次执行记录、回滚点与显式回退记录按批次归档为 JSON。
type Archiver struct {
	Dir string
}

// NewArchiver 创建归档器并确保目录存在。
func NewArchiver(dir string) (*Archiver, error) {
	if dir == "" {
		dir = "archive"
	}
	if err := os.MkdirAll(filepath.Join(dir, "batches"), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "rollbacks"), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "runs"), 0o755); err != nil {
		return nil, err
	}
	return &Archiver{Dir: dir}, nil
}

// WritePlan 归档最新计划。
func (a *Archiver) WritePlan(p *Plan) error {
	return WriteJSONAtomic(filepath.Join(a.Dir, "plan.json"), p)
}

// WriteBatch 按批次归档执行记录与回滚点。
func (a *Archiver) WriteBatch(rec *BatchRecord, rb *RollbackArchive) (execPath, rbPath string, err error) {
	execPath = filepath.Join(a.Dir, "batches", fmt.Sprintf("batch-%02d.execution.json", rec.BatchIndex))
	rbPath = filepath.Join(a.Dir, "batches", fmt.Sprintf("batch-%02d.rollback.json", rec.BatchIndex))
	if err := WriteJSONAtomic(execPath, rec); err != nil {
		return "", "", err
	}
	if err := WriteJSONAtomic(rbPath, rb); err != nil {
		return "", "", err
	}
	return execPath, rbPath, nil
}

// WriteReceipt 写入最新回执，并在 runs/<runId>/ 下保留一份历史归档。
func (a *Archiver) WriteReceipt(r *Receipt) error {
	if err := WriteJSONAtomic(filepath.Join(a.Dir, "receipt.json"), r); err != nil {
		return err
	}
	runDir := filepath.Join(a.Dir, "runs", safeName(r.RunID))
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		return err
	}
	return WriteJSONAtomic(filepath.Join(runDir, "receipt.json"), r)
}

// WriteRollback 归档一次显式回退记录，返回相对/绝对路径。
func (a *Archiver) WriteRollback(r *RollbackRecord) (string, error) {
	name := fmt.Sprintf("%s-%s-%s.json", r.ID, safeName(r.Request.Repo), safeName(r.ToVersion))
	path := filepath.Join(a.Dir, "rollbacks", name)
	if err := WriteJSONAtomic(path, r); err != nil {
		return "", err
	}
	r.ArchivePath = path
	// 回写带归档路径的记录（路径字段需要落盘）。
	if err := WriteJSONAtomic(path, r); err != nil {
		return "", err
	}
	return path, nil
}

// ListBatchFiles 列出已归档的批次执行记录文件（按序号排序）。
func (a *Archiver) ListBatchFiles() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(a.Dir, "batches"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".json" && strings.Contains(e.Name(), "execution") {
			out = append(out, filepath.Join(a.Dir, "batches", e.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}

// LoadLatestReceipt 读取 archive/receipt.json；不存在返回 nil。
func (a *Archiver) LoadLatestReceipt() (*Receipt, error) {
	path := filepath.Join(a.Dir, "receipt.json")
	var r Receipt
	if err := ReadJSON(path, &r); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return &r, nil
}

// NewID 生成带前缀的确定性随机 ID。
func NewID(prefix string) string {
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	return prefix + "-" + hex.EncodeToString(buf)
}

// Now 是默认时钟，便于测试注入。
func Now() time.Time { return time.Now().UTC() }

func safeName(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			out = append(out, r)
		default:
			out = append(out, '-')
		}
	}
	return string(out)
}
