package controllers

import (
	"API/api/services"
	"errors"
	"github.com/gin-gonic/gin"
	"net/http"
	"strconv"
)

func GetMaps(c *gin.Context) {
	maps, err := services.GetAllMaps(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no maps found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"maps": maps})
}

func GetContinentAccess(c *gin.Context) {
	playerID, ok := requirePlayerID(c)
	if !ok {
		return
	}
	c.Header("Cache-Control", "private, no-store")
	rules, err := services.GetContinentAccess(c.Request.Context(), playerID)
	if err != nil {
		_ = c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load continent unlocks"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"continents": rules})
}

func GetAtlasMarkers(c *gin.Context) {
	markers, err := services.GetAtlasMarkers(c.Request.Context())
	if err != nil {
		_ = c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load atlas markers"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"maps": markers})
}

func GetFirstMap(c *gin.Context) {
	first, err := services.GetFirstMap(c.Request.Context())
	if err != nil {
		_ = c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load map"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"map": first})
}

func GetMap(c *gin.Context) {
	mapId, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid map_id"})
		return
	}

	mapDto, err := services.GetMapByID(c.Request.Context(), uint(mapId))
	if errors.Is(err, services.ErrMapNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"map": mapDto})
}

func GetTiles(c *gin.Context) {
	tiles, err := services.GetTiles(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, tiles)
}
