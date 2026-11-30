package torr

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/anacrolix/torrent/metainfo"

	"server/log"
	sets "server/settings"
	"server/torr/offline"
)

type OfflineLibraryItem struct {
	Hash   string `json:"hash"`
	Title  string `json:"title"`
	Index  int    `json:"index"`
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	Whole  bool   `json:"whole"`
	Viewed bool   `json:"viewed"`
}

// OfflineLibraryHashes возвращает только данные, нужные сетке карточек.
func OfflineLibraryHashes() []string {
	hashes := make([]string, 0)
	for hash, db := range ListTorrentsDB() {
		whole := db.OfflineReady()
		var episodes []os.DirEntry
		var readErr error
		if !whole {
			episodes, readErr = os.ReadDir(episodeDir(hash))
			if os.IsNotExist(readErr) || (readErr == nil && len(episodes) == 0) {
				continue
			}
		}
		layout, err := db.offlineLayout()
		if err != nil {
			continue
		}
		if whole || readErr != nil {
			for _, file := range layout.files {
				if libraryFileExists(whole, hash, file) {
					hashes = append(hashes, hash.HexString())
					break
				}
			}
		} else {
			// У готовой серии есть номер файла или указатель на её каталог.
			for _, entry := range episodes {
				name, _ := strings.CutSuffix(entry.Name(), ".location")
				id, err := strconv.Atoi(name)
				if err != nil || strconv.Itoa(id) != name {
					continue
				}
				if file := layout.byID(id); file != nil && libraryFileExists(false, hash, *file) {
					hashes = append(hashes, hash.HexString())
					break
				}
			}
		}
	}
	return hashes
}

func libraryFileExists(whole bool, hash metainfo.Hash, file offlineFile) bool {
	if whole {
		stat, err := os.Stat(file.Disk)
		return err == nil && stat.Mode().IsRegular() && stat.Size() == file.Length
	}
	return storedEpisode(offlineFileKey{hash, file.Id}, file.Length)
}

func OfflineLibrary() []OfflineLibraryItem {
	items := make([]OfflineLibraryItem, 0)
	for hash, db := range ListTorrentsDB() {
		layout, err := db.offlineLayout()
		if err != nil {
			continue
		}
		title := db.Title
		if title == "" {
			title = layout.name
		}
		viewed := make(map[int]bool)
		for _, entry := range sets.ListViewed(hash.HexString()) {
			viewed[entry.FileIndex] = true
		}
		whole := db.OfflineReady()
		for _, file := range layout.files {
			if !libraryFileExists(whole, hash, file) {
				continue
			}
			items = append(items, OfflineLibraryItem{hash.HexString(), title, file.Id, file.Path, file.Length, whole, viewed[file.Id]})
		}
	}
	return items
}

// ChangeOfflineStorage переносит только готовые копии. Старый путь отключается
// для каждой копии лишь после того, как новый файл целиком записан.
func ChangeOfflineStorage(value string, move bool) error {
	if sets.ReadOnly {
		return errors.New("read-only DB mode")
	}
	base := offlinePathFromSetting(value)
	if err := checkOfflineDir(base); err != nil {
		return err
	}
	for hash := range ListTorrentsDB() {
		unlock := lockOfflineTransition(hash)
		err := updateOfflineLocation(hash, base, move)
		unlock()
		if err != nil {
			return fmt.Errorf("%s: %w", hash.HexString(), err)
		}
	}
	return nil
}

func updateOfflineLocation(hash metainfo.Hash, base string, move bool) error {
	db := GetTorrentDB(hash)
	if db == nil {
		return nil
	}
	if db.OfflineState() != "" && db.offlineDirRaw() == "" {
		db.setOfflineDir(db.offlineBase())
		AddTorrentDB(db)
		if live := bts.GetTorrent(hash); live != nil {
			live.setOfflineDir(db.offlineBase())
		}
	}
	if !move {
		return nil
	}
	layout, err := db.offlineLayout()
	if err != nil {
		return nil
	}
	if db.OfflineReady() && db.offlineBase() != base {
		previous := db.offlineBase()
		oldRoot, newRoot := offline.TorrentRoot(previous, hash), offline.TorrentRoot(base, hash)
		if filepath.Clean(newRoot) == filepath.Clean(oldRoot) {
			return nil
		}
		if err := checkOfflineSpace(base, layout.total); err != nil {
			return err
		}
		tmp, err := os.MkdirTemp(base, ".move-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		copyRoot := filepath.Join(tmp, "data")
		if err := os.CopyFS(copyRoot, os.DirFS(oldRoot)); err != nil {
			return err
		}
		info, err := offline.LoadInfo(db.TorrentSpec.InfoBytes)
		if err != nil {
			return err
		}
		for _, file := range offline.Files(tmp, hash, info) {
			path, err := filepath.Rel(offline.TorrentRoot(tmp, hash), file.Disk)
			if err != nil {
				return err
			}
			stat, err := os.Stat(filepath.Join(copyRoot, path))
			if file.Length > 0 && (err != nil || !stat.Mode().IsRegular() || stat.Size() != file.Length) {
				return fmt.Errorf("missing or incomplete file: %s", path)
			}
		}
		if _, err := os.Lstat(newRoot); !os.IsNotExist(err) {
			return fmt.Errorf("destination already exists: %s", newRoot)
		}
		if err := os.Rename(copyRoot, newRoot); err != nil {
			return err
		}
		db.setOfflineDir(base)
		AddTorrentDB(db)
		if persisted := GetTorrentDB(hash); persisted == nil || persisted.offlineDirRaw() != base {
			return errors.New("could not save the new offline path; original copy kept")
		}
		offlineLayouts.Delete(hash)
		if err := offline.RemoveData(previous, hash); err != nil {
			log.TLogln("offline move cleanup:", err)
		}
	}
	for _, file := range layout.files {
		key := offlineFileKey{hash, file.Id}
		if !storedEpisode(key, file.Length) {
			continue
		}
		dir := episodeDestination(base, hash)
		old, newPath := episodePath(key), filepath.Join(dir, strconv.Itoa(file.Id))
		if old == newPath {
			continue
		}
		if err := checkOfflineDir(dir); err != nil {
			return err
		}
		if err := checkOfflineSpace(dir, file.Length); err != nil {
			return err
		}
		if err := copyStoredEpisode(old, newPath); err != nil {
			return err
		}
		if err := setEpisodeLocation(key, dir); err != nil {
			_ = os.Remove(newPath)
			return err
		}
		if err := os.Remove(old); err != nil {
			log.TLogln("offline move cleanup:", err)
		}
	}
	return nil
}

func copyStoredEpisode(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(filepath.Dir(target), ".move-")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	_, copyErr := io.Copy(out, in)
	err = errors.Join(copyErr, out.Sync(), out.Close())
	if err != nil {
		return err
	}
	// Блокировка раздачи исключает параллельную публикацию по этому пути.
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		return fmt.Errorf("destination already exists: %s", target)
	}
	return os.Rename(out.Name(), target)
}
