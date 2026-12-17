package services

import (
	"API/api/dto"
	"API/database"
	"API/models"
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"gorm.io/gorm"
)

const (
	tilesCacheKey   = "tiles:all"
	mapsAllCacheKey = "maps:all:ordered"
	mapCacheTTL     = 10 * time.Minute
)

var ErrMapNotFound = errors.New("map not found")

func GetFirstMap(ctx context.Context) (*dto.MapSummary, error) {
	var first dto.MapSummary
	err := database.DB.WithContext(ctx).Model(&models.Map{}).
		Select("id", "name").Order("id ASC").Take(&first).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load first map: %w", err)
	}
	return &first, nil
}

func GetContinentAccess(ctx context.Context, playerID uint) ([]dto.ContinentAccess, error) {
	if err := database.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, _, err := settleResearch(tx, playerID)
		return err
	}); err != nil {
		return nil, err
	}
	rules := make([]dto.ContinentAccess, 0)
	// Match the CMS age ordering, including its ID tie-breaker.
	err := database.DB.WithContext(ctx).Table("continent_unlocks AS rule").
		Select(`rule.continent, required.name AS required_age,
            (reached.sort_order > required.sort_order OR
            (reached.sort_order = required.sort_order AND reached.id >= required.id)) AS unlocked`).
		Joins("JOIN ages AS required ON required.id = rule.required_age_id").
		Joins("JOIN players AS player ON player.id = ?", playerID).
		Joins("JOIN ages AS reached ON reached.id = player.age_id").
		Order("rule.continent").Scan(&rules).Error
	if err != nil {
		return nil, fmt.Errorf("load continent unlocks for player %d: %w", playerID, err)
	}
	return rules, nil
}

func GetAtlasMarkers(ctx context.Context) ([]dto.AtlasMarker, error) {
	markers := make([]dto.AtlasMarker, 0)
	err := database.DB.WithContext(ctx).Model(&models.Map{}).
		Select("id", "name", "atlas_longitude", "atlas_latitude", "icon_url").
		Where("atlas_longitude BETWEEN -180 AND 180 AND atlas_latitude BETWEEN -90 AND 90").
		Order("id ASC").Find(&markers).Error
	if err != nil {
		return nil, fmt.Errorf("load atlas markers: %w", err)
	}
	return markers, nil
}

func mapsWithTerrain(ctx context.Context) *gorm.DB {
	return database.DB.WithContext(ctx).
		Preload("Terrains", func(query *gorm.DB) *gorm.DB { return query.Order("terrains.id ASC") }).
		Preload("Terrains.Tile")
}

func GetAllMaps(ctx context.Context) ([]dto.Map, error) {
	return cached(ctx, mapsAllCacheKey, mapCacheTTL, func(ctx context.Context) ([]dto.Map, error) {
		var maps []models.Map
		if err := mapsWithTerrain(ctx).Order("id ASC").Find(&maps).Error; err != nil {
			log.Default().Println("failed to fetch maps", err)
			return nil, fmt.Errorf("failed to fetch maps")
		}

		dtoMaps := make([]dto.Map, len(maps))
		for i, m := range maps {
			dtoMaps[i] = m.ToDTO()
		}
		return dtoMaps, nil
	})
}

func GetTiles(ctx context.Context) ([]dto.Tile, error) {
	return cached(ctx, tilesCacheKey, mapCacheTTL, func(ctx context.Context) ([]dto.Tile, error) {
		var tiles []models.Tile
		if err := database.DB.WithContext(ctx).Order("id ASC").Find(&tiles).Error; err != nil {
			log.Default().Println("failed to fetch tiles", err)
			return nil, fmt.Errorf("failed to fetch tiles")
		}

		dtoTiles := make([]dto.Tile, 0, len(tiles))
		for _, tile := range tiles {
			dtoTiles = append(dtoTiles, tile.ToDTO())
		}
		return dtoTiles, nil
	})
}

func GetMapByID(ctx context.Context, mapId uint) (*dto.Map, error) {
	cacheKey := fmt.Sprintf("map:%d:ordered", mapId)

	// A missing map is cached as nil, so repeated lookups of unknown IDs are
	// answered from the cache instead of reaching the database every time.
	mapDto, err := cached(ctx, cacheKey, mapCacheTTL, func(ctx context.Context) (*dto.Map, error) {
		var mapModel models.Map
		if err := mapsWithTerrain(ctx).First(&mapModel, mapId).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, nil
			}
			log.Default().Println(fmt.Sprintf("failed to fetch map, map_id %d", mapId), err)
			return nil, fmt.Errorf("failed to fetch map, map_id %d", mapId)
		}

		dtoMap := mapModel.ToDTO()
		return &dtoMap, nil
	})
	if err != nil {
		return nil, err
	}
	if mapDto == nil {
		return nil, ErrMapNotFound
	}
	return mapDto, nil
}
