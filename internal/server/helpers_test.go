package server

import (
	"errors"
	"os"
	"strconv"
)

func readFile(path string) ([]byte, error) { return os.ReadFile(path) }
func writeFile(path string, data []byte) error {
	return os.WriteFile(path, data, 0o644)
}

func errorsIs(err, target error) bool { return errors.Is(err, target) }

func itoa(n int) string { return strconv.Itoa(n) }
