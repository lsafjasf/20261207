package mocksource

import (
	"os"
	"path/filepath"
	"strconv"
)

func readState(stateFile string) ([]byte, error) {
	return os.ReadFile(stateFile)
}

func storeRunNo(stateFile string, runNo int64) {
	if stateFile == "" {
		return
	}
	tmp := filepath.Join(filepath.Dir(stateFile), ".mock-state.tmp")
	data := []byte(strconv.FormatInt(runNo, 10))
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, stateFile)
}
