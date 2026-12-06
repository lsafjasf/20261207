package main

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"taskmemory/internal/mock"
	"taskmemory/internal/persistence"
	"taskmemory/internal/server"
)

func runServe(dir, addr string) error {
	cfg := server.Config{
		CheckpointPath: dir + "/checkpoint.json",
		RecoveryPath:   dir + "/recovery.json",
		ArchivePath:    dir + "/archive.json",
		Policy:         memoryPolicy(),
		Now:            time.Now,
	}
	svc := server.New(cfg, mock.New(mock.DefaultScript()))
	if err := svc.Recover(); err != nil {
		if errors.Is(err, persistence.ErrChecksum) {
			return fmt.Errorf("refusing to start with corrupt checkpoint: %w", err)
		}
		return err
	}
	fmt.Printf("taskmemory %s listening on %s (data dir %s)\n",
		server.ServiceVersion, addr, dir)
	return http.ListenAndServe(addr, svc.Handler())
}
