package api

import (
	"net/http"
	"reflect"
	"sync"

	"server/bonjour"
	"server/dlna"
	"server/rutor"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"

	sets "server/settings"
	"server/torr"
)

// Action: get, set, def
type setsReqJS struct {
	requestI
	Sets        *sets.BTSets `json:"sets,omitempty"`
	MoveOffline bool         `json:"move_offline,omitempty"`
}

var settingsChanges sync.Mutex

// settings godoc
//
//	@Summary		Get / Set server settings
//	@Description	Allow to get or set server settings.
//
//	@Tags			API
//
//	@Param			request	body	setsReqJS	true	"Settings request. Available params for action: get, set, def"
//
//	@Accept			json
//	@Produce		json
//	@Security		BasicAuth
//	@Success		200	{object}	sets.BTSets	"Settings JSON or nothing. Depends on what action has been asked."
//	@Router			/settings [post]
func settings(c *gin.Context) {
	var req setsReqJS
	err := c.ShouldBindJSON(&req)
	if err != nil {
		c.AbortWithError(http.StatusBadRequest, err)
		return
	}

	if req.Action == "get" {
		c.JSON(200, sets.BTsets)
		return
	} else if req.Action == "set" {
		if req.Sets == nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "sets is empty"})
			return
		}
		settingsChanges.Lock()
		defer settingsChanges.Unlock()
		if req.Sets.OfflineSavePath != sets.BTsets.OfflineSavePath || req.MoveOffline {
			if err := torr.ChangeOfflineStorage(req.Sets.OfflineSavePath, req.MoveOffline); err != nil {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
		}
		previous := *sets.BTsets
		previous.OfflineSavePath = req.Sets.OfflineSavePath
		previous.OfflineMaxSize = req.Sets.OfflineMaxSize
		previous.OfflineMinFreeSpace = req.Sets.OfflineMinFreeSpace
		previous.OfflineRotation = req.Sets.OfflineRotation
		if reflect.DeepEqual(previous, *req.Sets) {
			// Параметры хранения читаются при новых операциях. Текущие
			// скачивания и воспроизведение продолжают работать.
			sets.SetBTSets(req.Sets)
		} else {
			torr.SetSettings(req.Sets)
			restartServices()
		}
		c.Status(200)
		return
	} else if req.Action == "def" {
		settingsChanges.Lock()
		defer settingsChanges.Unlock()
		torr.SetDefSettings()
		restartServices()
		c.Status(200)
		return
	}
	c.AbortWithError(http.StatusBadRequest, errors.New("action is empty"))
}

// restartServices applies the settings now in effect to DLNA, Bonjour and the
// rutor search.
func restartServices() {
	dlna.Stop()
	if sets.BTsets.EnableDLNA {
		dlna.Start()
	}
	bonjour.Stop()
	if sets.BTsets.EnableBonjour {
		bonjour.Start()
	}
	rutor.Stop()
	rutor.Start()
}
