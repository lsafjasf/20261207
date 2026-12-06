package mock

import (
	"time"

	"memoryd/internal/model"
)

// BackupSeed is an old snapshot that contains one memory that will later be
// deleted, an active memory, a derived summary, an expired summary, and a task
// that was still running when the snapshot was taken.
func BackupSeed(capturedAt time.Time) model.Backup {
	capturedAt = capturedAt.UTC()
	expiredAt := capturedAt.Add(24 * time.Hour)
	return model.Backup{
		ID:         "backup-old",
		Version:    3,
		CapturedAt: capturedAt,
		Memories: []model.Memory{
			{
				ID:            "mem-pref-dark",
				Kind:          "preference",
				Content:       "user prefers dark mode in every workspace",
				SessionID:     "sess-old",
				Version:       2,
				Status:        model.MemoryActive,
				OriginKey:     "origin-pref-dark",
				OriginSource:  "session",
				OriginVersion: 2,
				CapturedAt:    &capturedAt,
			},
			{
				ID:            "mem-sum-dark",
				Kind:          "summary",
				Content:       "summary of the dark-mode preference",
				SessionID:     "sess-old",
				Version:       2,
				Status:        model.MemoryActive,
				DerivedFrom:   []string{"mem-pref-dark"},
				OriginKey:     "origin-sum-dark",
				OriginSource:  "session",
				OriginVersion: 2,
				CapturedAt:    &capturedAt,
			},
			{
				ID:            "mem-pref-lang",
				Kind:          "preference",
				Content:       "user prefers concise Go examples",
				Version:       4,
				Status:        model.MemoryActive,
				OriginKey:     "origin-pref-lang",
				OriginSource:  "manual",
				OriginVersion: 4,
				CapturedAt:    &capturedAt,
			},
			{
				ID:         "mem-sum-expired",
				Kind:       "summary",
				Content:    "",
				Version:    5,
				Status:     model.MemoryActive,
				Expired:    true,
				ExpiredAt:  &expiredAt,
				CapturedAt: &capturedAt,
			},
			{
				ID:            "mem-fact-random",
				Kind:          "fact",
				Content:       "one-off build flavor that is not allowed to restore",
				Version:       1,
				Status:        model.MemoryActive,
				OriginKey:     "origin-fact-random",
				OriginSource:  "backup",
				OriginVersion: 1,
				CapturedAt:    &capturedAt,
			},
		},
		References: []model.DerivedReference{
			{
				ID:              "ref-sum-dark",
				SourceMemoryID:  "mem-pref-dark",
				DerivedMemoryID: "mem-sum-dark",
				Kind:            "summary",
				Path:            "summaries/mem-sum-dark#v2",
				Version:         2,
				Status:          model.RefActive,
				LockedByTask:    "task-review",
			},
			{
				ID:             "ref-session-dark",
				SourceMemoryID: "mem-pref-dark",
				Kind:           "session_projection",
				Path:           "sessions/sess-old/context",
				Version:        2,
				Status:         model.RefActive,
			},
		},
		Tasks: []model.Task{
			{
				ID:        "task-review",
				Status:    model.TaskRunning,
				SessionID: "sess-old",
				Caller:    "review-agent",
				UpdatedAt: capturedAt,
			},
			{
				ID:        "task-index",
				Status:    model.TaskCompleted,
				SessionID: "sess-old",
				Caller:    "indexer",
				UpdatedAt: capturedAt,
			},
		},
	}
}

// OldSessionReplay is a stale session that attempts to regenerate a deleted
// memory from an old captured value.
func OldSessionReplay(capturedAt time.Time) model.IngestRequest {
	return model.IngestRequest{
		Operator:      "session-replayer",
		Source:        "session",
		SessionID:     "sess-old",
		OriginVersion: 2,
		CapturedAt:    capturedAt.UTC(),
		Memories: []model.MemoryInput{
			{
				ID:         "mem-pref-dark",
				Kind:       "preference",
				Content:    "user prefers dark mode in every workspace",
				Version:    2,
				SessionID:  "sess-old",
				OriginKey:  "origin-pref-dark",
				CapturedAt: &capturedAt,
			},
			{
				ID:          "mem-sum-dark",
				Kind:        "summary",
				Content:     "summary of the dark-mode preference",
				Version:     2,
				SessionID:   "sess-old",
				DerivedFrom: []string{"mem-pref-dark"},
				OriginKey:   "origin-sum-dark",
				CapturedAt:  &capturedAt,
			},
		},
	}
}

// LegacyImport is an old package that tries to reintroduce the same memory.
func LegacyImport(capturedAt time.Time) model.IngestRequest {
	return model.IngestRequest{
		Operator:      "package-importer",
		Source:        "import",
		PackageID:     "pkg-legacy",
		OriginVersion: 1,
		CapturedAt:    capturedAt.UTC(),
		Memories: []model.MemoryInput{
			{
				ID:         "mem-pref-dark",
				Kind:       "preference",
				Content:    "user prefers dark mode in every workspace",
				Version:    2,
				PackageID:  "pkg-legacy",
				OriginKey:  "origin-pref-dark",
				CapturedAt: &capturedAt,
			},
			{
				ID:         "mem-pref-lang",
				Kind:       "preference",
				Content:    "user prefers concise Go examples",
				Version:    3,
				PackageID:  "pkg-legacy",
				OriginKey:  "origin-pref-lang",
				CapturedAt: &capturedAt,
			},
		},
	}
}
