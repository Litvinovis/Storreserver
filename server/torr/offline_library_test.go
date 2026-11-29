package torr

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/anacrolix/torrent/metainfo"
	sets "server/settings"
)

func TestStoredEpisodePathsAreIndependent(t *testing.T) {
	previous := sets.Path
	sets.Path = t.TempDir()
	t.Cleanup(func() { sets.Path = previous })

	hash := metainfo.Hash{1}
	first, second := offlineFileKey{hash, 1}, offlineFileKey{hash, 2}
	legacy := filepath.Join(sets.Path, "offline-files", hash.HexString(), "1")
	if got := episodePath(first); got != legacy {
		t.Fatalf("old copy: got %q, want %q", got, legacy)
	}
	dir := filepath.Join(t.TempDir(), "episodes", hash.HexString())
	if err := setEpisodeLocation(second, dir); err != nil {
		t.Fatal(err)
	}
	if got := episodePath(second); got != filepath.Join(dir, "2") {
		t.Fatalf("new copy: got %q", got)
	}
	if got := episodePath(first); got != legacy {
		t.Fatalf("setting the second path changed the first: %q", got)
	}
}

func TestCopyStoredEpisodeDoesNotReplaceDestination(t *testing.T) {
	dir := t.TempDir()
	source, destination := filepath.Join(dir, "source"), filepath.Join(dir, "destination")
	for path, data := range map[string]string{source: "first", destination: "existing"} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyStoredEpisode(source, destination); err == nil {
		t.Fatal("expected a collision error")
	}
	for path, want := range map[string]string{source: "first", destination: "existing"} {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != want {
			t.Fatalf("%s: got %q, error %v", path, data, err)
		}
	}
}
