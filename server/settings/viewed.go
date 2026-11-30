package settings

import (
	"encoding/json"
	"sync"

	"server/log"
)

type Viewed struct {
	Hash      string  `json:"hash"`
	FileIndex int     `json:"file_index"`
	TimeCode  float64 `json:"timecode"`
}

func readIndexes(buf []byte) map[int]float64 {
	m := map[int]float64{}
	if json.Unmarshal(buf, &m) == nil {
		return m
	}
	var old map[int]struct{}
	if json.Unmarshal(buf, &old) == nil {
		for k := range old {
			m[k] = 0
		}
	}
	return m
}

var viewedMu sync.Mutex

func SetViewed(vv *Viewed) {
	setViewed(vv, false)
}

// MarkViewed добавляет отметку, сохраняя позицию, которую уже записал плеер.
func MarkViewed(hash string, index int) {
	setViewed(&Viewed{Hash: hash, FileIndex: index}, true)
}

func setViewed(vv *Viewed, onlyNew bool) {
	dbMigrationLock.RLock()
	defer dbMigrationLock.RUnlock()
	viewedMu.Lock()
	defer viewedMu.Unlock()
	if tdb == nil || ReadOnly {
		return
	}

	val := vv.TimeCode
	if BTsets == nil || !BTsets.TrackTimecode {
		val = 0
	}
	m := readIndexes(tdb.Get("Viewed", vv.Hash))
	if previous, exists := m[vv.FileIndex]; exists && (onlyNew || previous == val) {
		return
	}
	m[vv.FileIndex] = val
	buf, err := json.Marshal(m)
	if err == nil {
		tdb.Set("Viewed", vv.Hash, buf)
	} else {
		log.TLogln("Error set viewed:", err)
	}
}

func RemViewed(vv *Viewed) {
	dbMigrationLock.RLock()
	defer dbMigrationLock.RUnlock()
	viewedMu.Lock()
	defer viewedMu.Unlock()
	if tdb == nil || ReadOnly {
		return
	}
	if vv.FileIndex == -1 {
		tdb.Rem("Viewed", vv.Hash)
		return
	}
	m := readIndexes(tdb.Get("Viewed", vv.Hash))
	delete(m, vv.FileIndex)
	buf, err := json.Marshal(m)
	if err == nil {
		tdb.Set("Viewed", vv.Hash, buf)
	}
}

func ListViewed(hash string) []*Viewed {
	if hash != "" {
		buf := tdb.Get("Viewed", hash)
		if len(buf) == 0 {
			return []*Viewed{}
		}
		m := readIndexes(buf)
		var ret []*Viewed
		for i, tc := range m {
			ret = append(ret, &Viewed{Hash: hash, FileIndex: i, TimeCode: tc})
		}
		return ret
	} else {
		var ret []*Viewed
		keys := tdb.List("Viewed")
		for _, key := range keys {
			buf := tdb.Get("Viewed", key)
			if len(buf) == 0 {
				continue
			}
			m := readIndexes(buf)
			for i, tc := range m {
				ret = append(ret, &Viewed{Hash: key, FileIndex: i, TimeCode: tc})
			}
		}
		return ret
	}
}
