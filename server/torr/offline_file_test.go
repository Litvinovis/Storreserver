package torr

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteEpisodePublishesCompleteFileOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "2")
	const payload = "episode two"

	short := &offlineFileJob{status: OfflineFileStatus{Size: int64(len(payload))}}
	if err := writeEpisode(path, short, strings.NewReader("episode")); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("short read: got %v, want unexpected EOF", err)
	}
	for _, name := range []string{path, path + ".part"} {
		if _, err := os.Stat(name); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unfinished file %s: got %v, want it absent", name, err)
		}
	}

	full := &offlineFileJob{status: OfflineFileStatus{Size: int64(len(payload))}}
	if err := writeEpisode(path, full, strings.NewReader(payload)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != payload {
		t.Fatalf("completed copy: got %q, error %v", data, err)
	}
}
