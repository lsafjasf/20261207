package pipeline

import (
	"encoding/json"
	"os"
	"path/filepath"

	"voicetask/internal/domain"
)

// emit 把定稿记录投递为 JSON 文件：任务落 tasks/，被阻断事项落 failures/，
// 每条记录都携带去重后的音频区间、转写版本与修改记录。
func (p *Pipeline) emit(record *domain.OutboxRecord) error {
	if err := p.ensureOutDir(); err != nil {
		return err
	}

	subDir := filepath.Join(p.outDir, "tasks")
	if record.Blocked != nil {
		subDir = filepath.Join(p.outDir, "failures")
	}
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		return err
	}

	payload, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')

	finalPath := filepath.Join(subDir, record.RecordID+".json")
	tmpPath := finalPath + ".tmp"
	if err := os.WriteFile(tmpPath, payload, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpPath, finalPath)
}

// ListEmitted 返回已投递 JSON 的绝对路径（tasks 与 failures）。
func (p *Pipeline) ListEmitted() ([]string, error) {
	var paths []string
	for _, sub := range []string{"tasks", "failures"} {
		entries, err := os.ReadDir(filepath.Join(p.outDir, sub))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if filepath.Ext(e.Name()) == ".json" {
				paths = append(paths, filepath.Join(p.outDir, sub, e.Name()))
			}
		}
	}
	return paths, nil
}
