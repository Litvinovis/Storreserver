package torr

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"server/log"
	mt "server/mimetype"
	sets "server/settings"

	"github.com/anacrolix/torrent/metainfo"
)

var nextEpisodeRequests sync.Map

func autoNextPath(hash metainfo.Hash) string {
	return filepath.Join(episodeDir(hash), ".auto-next")
}

func OfflineAutoNext(hashHex string) bool {
	hash, ok := hashFromHex(hashHex)
	if !ok {
		return false
	}
	_, err := os.Stat(autoNextPath(hash))
	return err == nil
}

func SetOfflineAutoNext(hashHex string, enabled bool) error {
	if sets.ReadOnly {
		return errors.New("read-only DB mode")
	}
	hash, ok := hashFromHex(hashHex)
	if !ok {
		return errors.New("invalid torrent hash")
	}
	unlock := lockOfflineTransition(hash)
	defer unlock()
	if GetTorrentDB(hash) == nil {
		return errors.New("save the torrent first")
	}
	if enabled {
		if err := os.MkdirAll(episodeDir(hash), 0o700); err != nil {
			return err
		}
		return os.WriteFile(autoNextPath(hash), nil, 0o600)
	}
	err := os.Remove(autoNextPath(hash))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (t *Torrent) queueNextEpisode(req *http.Request, currentID int, currentPath string) {
	if sets.ReadOnly || req.Method != http.MethodGet || t.OfflineState() != "" {
		return
	}
	mime, err := mt.MimeTypeByPath(currentPath)
	if err != nil || !mime.IsVideo() {
		return
	}
	hash := t.Hash()
	if !OfflineAutoNext(hash.HexString()) {
		return
	}
	layout, err := t.offlineLayout()
	if err != nil {
		return
	}
	for _, file := range layout.files {
		if file.Id <= currentID {
			continue
		}
		mime, err := mt.MimeTypeByPath(file.Path)
		if err != nil || !mime.IsVideo() {
			continue
		}
		key := offlineFileKey{hash, file.Id}
		episodeDownloads.Lock()
		job := episodeDownloads.jobs[key]
		downloading := job != nil && job.status.State == "downloading"
		episodeDownloads.Unlock()
		if downloading || storedEpisode(key, file.Length) {
			return
		}
		if _, busy := nextEpisodeRequests.LoadOrStore(key, struct{}{}); !busy {
			go func() {
				defer nextEpisodeRequests.Delete(key)
				if err := DownloadOfflineFile(hash.HexString(), key.id); err != nil {
					log.TLogln("offline next episode:", err)
				}
			}()
		}
		return
	}
}
