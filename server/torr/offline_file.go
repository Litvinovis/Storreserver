package torr

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anacrolix/torrent/metainfo"

	"server/log"
	sets "server/settings"
)

type OfflineFileStatus struct {
	State  string `json:"state"`
	Loaded int64  `json:"loaded"`
	Size   int64  `json:"size"`
	Error  string `json:"error,omitempty"`
}

type offlineFileKey struct {
	hash metainfo.Hash
	id   int
}

type offlineFileJob struct {
	status OfflineFileStatus
	loaded atomic.Int64
	cancel context.CancelFunc
	done   chan struct{}
}

var episodeDownloads = struct {
	sync.Mutex
	jobs map[offlineFileKey]*offlineFileJob
}{jobs: make(map[offlineFileKey]*offlineFileJob)}

func episodeRoot() string {
	return filepath.Join(sets.Path, "offline-files")
}

func episodeDir(hash metainfo.Hash) string {
	return filepath.Join(episodeRoot(), hash.HexString())
}

// CleanInterruptedOfflineFiles удаляет временные файлы предыдущего процесса.
func CleanInterruptedOfflineFiles() {
	if sets.ReadOnly {
		return
	}
	dirs, _ := os.ReadDir(episodeRoot())
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		hash, valid := hashFromHex(dir.Name())
		if !valid || hash.HexString() != dir.Name() {
			continue
		}
		path := filepath.Join(episodeRoot(), dir.Name())
		files, _ := os.ReadDir(path)
		for _, file := range files {
			if name, located := strings.CutSuffix(file.Name(), ".location"); located {
				if id, err := strconv.Atoi(name); err == nil && id > 0 {
					_ = os.Remove(episodePath(offlineFileKey{hash, id}) + ".part")
				}
				continue
			}
			name, partial := strings.CutSuffix(file.Name(), ".part")
			id, err := strconv.Atoi(name)
			if partial && err == nil && id > 0 && file.Type().IsRegular() {
				if err := os.Remove(filepath.Join(path, file.Name())); err != nil {
					log.TLogln("offline file: cannot clean interrupted download", err)
				}
			}
		}
	}
}

// Имя файла задаётся индексом. Имя из метаданных используется только для HTTP.
func episodeLocation(key offlineFileKey) string {
	return filepath.Join(episodeDir(key.hash), strconv.Itoa(key.id)+".location")
}

func episodePath(key offlineFileKey) string {
	if value, err := os.ReadFile(episodeLocation(key)); err == nil {
		if dir := string(value); filepath.IsAbs(dir) {
			return filepath.Join(dir, strconv.Itoa(key.id))
		}
	}
	return filepath.Join(episodeDir(key.hash), strconv.Itoa(key.id))
}

func setEpisodeLocation(key offlineFileKey, dir string) error {
	path := episodeLocation(key)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".location-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.WriteString(dir)
	syncErr := tmp.Sync()
	closeErr := tmp.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func episodeDestination(base string, hash metainfo.Hash) string {
	return filepath.Join(base, "episodes", hash.HexString())
}

func storedEpisode(key offlineFileKey, size int64) bool {
	st, err := os.Stat(episodePath(key))
	return err == nil && st.Mode().IsRegular() && st.Size() == size
}

func OfflineFiles(hashHex string) map[int]OfflineFileStatus {
	result := make(map[int]OfflineFileStatus)
	hash, valid := hashFromHex(hashHex)
	if !valid {
		return result
	}
	db := GetTorrentDB(hash)
	if db == nil {
		return result
	}
	layout, err := db.offlineLayout()
	if err != nil {
		return result
	}
	episodeDownloads.Lock()
	for _, file := range layout.files {
		key := offlineFileKey{hash, file.Id}
		if job := episodeDownloads.jobs[key]; job != nil {
			status := job.status
			status.Loaded = job.loaded.Load()
			result[file.Id] = status
		}
	}
	episodeDownloads.Unlock()
	// Вынесено за общий замок: проверка файла может ждать медленный диск.
	for _, file := range layout.files {
		if _, running := result[file.Id]; !running && storedEpisode(offlineFileKey{hash, file.Id}, file.Length) {
			result[file.Id] = OfflineFileStatus{State: "ready", Loaded: file.Length, Size: file.Length}
		}
	}
	return result
}

func DownloadOfflineFile(hashHex string, id int) error {
	if sets.ReadOnly {
		return errors.New("read-only DB mode")
	}
	hash, valid := hashFromHex(hashHex)
	if !valid || id < 1 {
		return errors.New("invalid torrent hash or file index")
	}
	unlock := lockOfflineTransition(hash)
	defer unlock()
	t := GetTorrent(hashHex)
	if t == nil {
		return errors.New("torrent not found")
	}
	if t.OfflineReady() {
		return nil
	}
	if db := GetTorrentDB(hash); db != nil && db.OfflineState() != "" {
		return errors.New("the torrent already has a whole-torrent offline copy or download")
	}

	// Метаданные нужны и после рестарта, поэтому сохраняем их до запуска задачи.
	if live := bts.GetTorrent(hash); live != nil {
		t = live
	} else {
		var err error
		t, err = AddTorrent(t.TorrentSpec, t.Title, t.Poster, t.Data, t.Category)
		if err != nil {
			return err
		}
	}
	if !t.GotInfo() {
		return errors.New("torrent metadata unavailable")
	}
	file, err := t.offlineLiveFile(id)
	if err != nil {
		return err
	}
	SaveTorrentToDB(t)
	key := offlineFileKey{hash, id}
	episodeDownloads.Lock()
	defer episodeDownloads.Unlock()
	if job := episodeDownloads.jobs[key]; job != nil && job.status.State == "downloading" {
		return nil
	}
	if storedEpisode(key, file.Length()) {
		return nil
	}
	dir := episodeDestination(offlineBaseDir(), hash)
	if err := checkOfflineDir(dir); err != nil {
		return err
	}
	dest := filepath.Join(dir, strconv.Itoa(key.id))
	if err := os.Remove(dest + ".part"); err != nil && !os.IsNotExist(err) {
		return err
	}
	// Резервируем ещё не записанные байты всех задач на том же диске.
	remaining := file.Length() + max(0, sets.BTsets.OfflineMinFreeSpace)
	for _, job := range episodeDownloads.jobs {
		if job.status.State == "downloading" {
			remaining += max(0, job.status.Size-job.loaded.Load())
		}
	}
	if err := checkOfflineSpace(dir, remaining); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	reader := t.NewReader(file)
	if reader == nil {
		cancel()
		return errors.New("torrent closed, retry the download")
	}
	if err := setEpisodeLocation(key, dir); err != nil {
		cancel()
		t.CloseReader(reader)
		return err
	}
	reader.SetContext(ctx)
	reader.SetReadahead(offlineStreamReadahead)
	job := &offlineFileJob{
		status: OfflineFileStatus{State: "downloading", Size: file.Length()},
		cancel: cancel, done: make(chan struct{}),
	}
	episodeDownloads.jobs[key] = job
	go func() {
		defer close(job.done)
		defer cancel()
		defer t.CloseReader(reader)
		err := writeEpisode(dest, job, reader)
		episodeDownloads.Lock()
		defer episodeDownloads.Unlock()
		if err != nil {
			job.status.State = "error"
			job.status.Error = err.Error()
			log.TLogln("offline file:", key.hash.HexString(), key.id, err)
			return
		}
		delete(episodeDownloads.jobs, key)
	}()
	return nil
}

func writeEpisode(dest string, job *offlineFileJob, reader io.Reader) error {
	tmp := dest + ".part"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	defer out.Close()
	// Публикуем копию только после чтения всех байтов и сброса данных на диск.
	buf := make([]byte, 128<<10)
	for job.loaded.Load() < job.status.Size {
		count := min(int64(len(buf)), job.status.Size-job.loaded.Load())
		n, err := io.ReadFull(reader, buf[:count])
		if err != nil {
			return err
		}
		if _, err := out.Write(buf[:n]); err != nil {
			return err
		}
		job.loaded.Add(int64(n))
	}
	if err := out.Sync(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

func RemoveOfflineFile(hashHex string, id int) error {
	if sets.ReadOnly {
		return errors.New("read-only DB mode")
	}
	hash, valid := hashFromHex(hashHex)
	if !valid || id < 1 {
		return errors.New("invalid torrent hash or file index")
	}
	unlock := lockOfflineTransition(hash)
	defer unlock()
	key := offlineFileKey{hash, id}
	cancelEpisode(key)
	for _, path := range []string{episodePath(key), episodePath(key) + ".part", episodeLocation(key)} {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func cancelEpisode(key offlineFileKey) {
	episodeDownloads.Lock()
	job := episodeDownloads.jobs[key]
	if job != nil {
		job.cancel()
	}
	episodeDownloads.Unlock()
	if job != nil {
		<-job.done
		episodeDownloads.Lock()
		delete(episodeDownloads.jobs, key)
		episodeDownloads.Unlock()
	}
}

func removeEpisodes(hash metainfo.Hash) {
	episodeDownloads.Lock()
	var keys []offlineFileKey
	for key := range episodeDownloads.jobs {
		if key.hash == hash {
			keys = append(keys, key)
		}
	}
	episodeDownloads.Unlock()
	for _, key := range keys {
		cancelEpisode(key)
	}
	entries, _ := os.ReadDir(episodeDir(hash))
	for _, entry := range entries {
		if name, ok := strings.CutSuffix(entry.Name(), ".location"); ok {
			if id, err := strconv.Atoi(name); err == nil && id > 0 {
				path := episodePath(offlineFileKey{hash, id})
				for _, file := range []string{path, path + ".part"} {
					if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
						log.TLogln("offline files:", err)
					}
				}
			}
		}
	}
	if err := os.RemoveAll(episodeDir(hash)); err != nil {
		log.TLogln("offline files: cannot remove", hash.HexString(), err)
	}
}

func (t *Torrent) openEpisode(id int) (*os.File, *offlineFile) {
	key := offlineFileKey{t.Hash(), id}
	path := episodePath(key)
	handle, err := os.Open(path)
	if os.IsNotExist(err) {
		if current := episodePath(key); current != path {
			handle, err = os.Open(current)
		}
	}
	if err != nil {
		return nil, nil
	}
	layout, err := t.offlineLayout()
	if err == nil {
		file := layout.byID(id)
		if st, statErr := handle.Stat(); file != nil && statErr == nil &&
			st.Mode().IsRegular() && st.Size() == file.Length {
			return handle, file
		}
	}
	handle.Close()
	return nil, nil
}

func (t *Torrent) serveEpisode(handle *os.File, file *offlineFile, req *http.Request, resp http.ResponseWriter) error {
	defer handle.Close()
	if sets.MaxSize > 0 && file.Length > int64(sets.MaxSize) {
		err := fmt.Errorf("file size exceeded max allowed %d bytes", sets.MaxSize)
		http.Error(resp, err.Error(), http.StatusForbidden)
		return err
	}
	t.prepareStreamResponse(resp, req, file.Id, file.Path)
	http.ServeContent(resp, req, file.Path, time.Unix(t.Timestamp, 0), handle)
	return nil
}

// HasStoredOfflineFile проверяет готовую копию без запуска BitTorrent-клиента.
func HasStoredOfflineFile(hash metainfo.Hash, id int) bool {
	db := GetTorrentDB(hash)
	if db == nil {
		return false
	}
	layout, err := db.offlineLayout()
	if err != nil {
		return false
	}
	if len(layout.files) == 1 && id <= 0 {
		id = 1
	}
	file := layout.byID(id)
	if file == nil {
		return false
	}
	if storedEpisode(offlineFileKey{hash, id}, file.Length) {
		return true
	}
	if !db.OfflineReady() {
		return false
	}
	stat, err := os.Stat(file.Disk)
	return err == nil && stat.Mode().IsRegular() && stat.Size() == file.Length
}

// ServeStoredEpisode позволяет воспроизвести серию без загрузки торрента в клиент.
func ServeStoredEpisode(hash metainfo.Hash, id int, req *http.Request, resp http.ResponseWriter) bool {
	if _, err := os.Stat(episodePath(offlineFileKey{hash, id})); err != nil {
		return false
	}
	db := GetTorrentDB(hash)
	if db == nil {
		return false
	}
	handle, file := db.openEpisode(id)
	if handle == nil {
		return false
	}
	_ = db.serveEpisode(handle, file, req, resp)
	return true
}
