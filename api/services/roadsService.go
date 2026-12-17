package services

import (
	"API/api/dto"
	"API/database"
	"API/models"
	"fmt"
	"log"
)

func GetRoadsByPlayerAndMap(playerID uint, mapID uint) ([]dto.Road, error) {
	var roads []models.Road

	if err := database.DB.
		Preload("StartIntersection").
		Preload("EndIntersection").
		Preload("RoadType").
		Joins("JOIN intersections AS start_intersection ON start_intersection.id = roads.start_intersection_id").
		// The end intersection is included in the response, so a road is only returned when
		// that end belongs to this player or to nobody. Another player's intersection
		// position must not reach this player.
		Joins("LEFT JOIN intersections AS end_intersection ON end_intersection.id = roads.end_intersection_id").
		Where("start_intersection.player_id = ? AND start_intersection.map_id = ?", playerID, mapID).
		Where("end_intersection.id IS NULL OR end_intersection.player_id IS NULL OR end_intersection.player_id = ?", playerID).
		Find(&roads).Error; err != nil {
		log.Default().Printf("failed to fetch roads for player_id %d on map_id %d: %s", playerID, mapID, err)
		return nil, fmt.Errorf("failed to fetch roads for player_id %d on map_id %d", playerID, mapID)
	}

	roadDTOs := make([]dto.Road, 0, len(roads))
	for _, road := range roads {
		roadDTOs = append(roadDTOs, road.ToDTO())
	}

	return roadDTOs, nil
}
