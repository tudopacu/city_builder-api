package controllers

import (
	"API/api/services"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func researchIDParam(c *gin.Context, name string) (uint, bool) {
	id, err := strconv.ParseUint(c.Param(name), 10, 32)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid " + name})
		return 0, false
	}
	return uint(id), true
}

func researchError(c *gin.Context, err error) {
	var conflict services.ResearchConflict
	switch {
	case errors.As(err, &conflict):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Research, building or level not found."})
	default:
		log.Printf("research request failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Unable to load or update research."})
	}
}

func GetResearch(c *gin.Context) {
	player, ok := requirePlayerID(c)
	if !ok {
		return
	}
	tree, err := services.GetResearch(c.Request.Context(), player)
	if err != nil {
		researchError(c, err)
		return
	}
	c.JSON(http.StatusOK, tree)
}

func StartResearch(c *gin.Context) {
	player, ok := requirePlayerID(c)
	if !ok {
		return
	}
	id, ok := researchIDParam(c, "research_id")
	if !ok {
		return
	}
	if err := services.StartResearch(c.Request.Context(), player, id); err != nil {
		researchError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func UpgradeBuilding(c *gin.Context) {
	player, ok := requirePlayerID(c)
	if !ok {
		return
	}
	building, ok := researchIDParam(c, "player_building_id")
	if !ok {
		return
	}
	level, ok := researchIDParam(c, "level_id")
	if !ok {
		return
	}
	job, err := services.UpgradeBuilding(c.Request.Context(), player, building, level)
	if err != nil {
		researchError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, job)
}
