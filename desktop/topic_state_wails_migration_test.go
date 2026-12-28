package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"reasonix/internal/config"
	"reasonix/internal/topicstate"
)

func TestMigratedSQLiteOnlyTopicStateIsReadableUnderWailsRoot(t *testing.T) {
	isolateDesktopUserDirs(t)
	legacyPath := filepath.Join(config.MemoryUserDir(), "desktop", "topic-state-v1.sqlite")
	store, err := topicstate.Open(context.Background(), legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(context.Background(), "topic-sqlite", func(record *topicstate.Record) {
		record.Title = "SQLite only"
		record.TitleSource = topicTitleSourceManual
		record.CreatedAtMS = 1234
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	newPath := config.DesktopTopicStatePath("")
	if err := os.MkdirAll(filepath.Dir(newPath), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := copyFile(legacyPath+suffix, newPath+suffix, 0o600); err != nil {
			t.Fatalf("copy %s: %v", suffix, err)
		}
	}
	desktopTopicState.close()

	snapshot, err := desktopTopicState.snapshot("")
	if err != nil {
		t.Fatal(err)
	}
	record := snapshot.Records["topic-sqlite"]
	if record.Title != "SQLite only" || record.TitleSource != topicTitleSourceManual || record.CreatedAtMS != 1234 {
		t.Fatalf("migrated topic record = %+v", record)
	}
	if got := loadTopicTitle("", "topic-sqlite"); got != "SQLite only" {
		t.Fatalf("migrated title = %q", got)
	}
	for _, path := range legacyTopicPaths("") {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("SQLite-only migration created legacy mirror %s: %v", filepath.Base(path), err)
		}
	}
}
