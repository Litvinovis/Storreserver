package api

import (
	"crypto/sha1"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/gin-gonic/gin"

	sets "server/settings"
	"server/torr"
)

func verifyReadyEpisodePreload(t *testing.T) {
	data := []byte("episode2")
	info, err := bencode.Marshal(metainfo.Info{
		Name: "series", PieceLength: 16, Pieces: make([]byte, sha1.Size),
		Files: []metainfo.FileInfo{
			{Length: int64(len(data)), Path: []string{"01.mkv"}},
			{Length: int64(len(data)), Path: []string{"02.mkv"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	hash := metainfo.Hash(sha1.Sum(info))
	sets.AddTorrent(&sets.TorrentDB{TorrentSpec: &torrent.TorrentSpec{InfoHash: hash, InfoBytes: info}})

	// Копия предыдущего формата хранится рядом с базой. Клиент не запущен:
	// запрос должен завершиться до любого обращения к BitTorrent.
	dir := filepath.Join(sets.Path, "offline-files", hash.HexString())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "2"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if torr.HasStoredOfflineFile(hash, 1) {
		t.Fatal("unsaved episode reported as ready")
	}
	if hashes := torr.OfflineLibraryHashes(); len(hashes) != 1 || hashes[0] != hash.HexString() {
		t.Fatalf("offline library hashes = %v", hashes)
	}
	if db := torr.GetTorrentDB(hash); db == nil || db.Hash() != hash {
		t.Fatal("direct lookup did not find the saved torrent")
	}

	cfg := *sets.BTsets
	cfg.TrackTimecode = true
	sets.SetBTSets(&cfg)
	var calls sync.WaitGroup
	calls.Go(func() { sets.MarkViewed(hash.HexString(), 2) })
	calls.Go(func() { sets.SetViewed(&sets.Viewed{Hash: hash.HexString(), FileIndex: 2, TimeCode: 81}) })
	calls.Wait()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/stream/*fname", stream)
	w := httptest.NewRecorder()
	link := "/stream/02.mkv?link=" + hash.HexString() + "&index=2"
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, link+"&preload", nil))
	if w.Code != http.StatusOK || w.Body.Len() != 0 {
		t.Fatalf("preload: status=%d, body=%q", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, link+"&play", nil)
	req.Header.Set("Range", "bytes=2-5")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusPartialContent || w.Body.String() != string(data[2:6]) {
		t.Fatalf("play: status=%d, body=%q", w.Code, w.Body.String())
	}
	if viewed := sets.ListViewed(hash.HexString()); len(viewed) != 1 || viewed[0].TimeCode != 81 {
		t.Fatalf("range playback changed the saved time code: %v", viewed)
	}
}
