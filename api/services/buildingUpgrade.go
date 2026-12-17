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
	"gorm.io/gorm/clause"
)

func UpgradeBuilding(ctx context.Context, playerID, buildingID, levelID uint) (*dto.BuildingUpgrade, error) {
	var job dto.BuildingUpgrade
	err := database.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPlayerForPopulation(tx, playerID); err != nil {
			return err
		}
		var owned models.PlayerBuilding
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("player_id = ?", playerID).
			Preload("BuildingLevel").First(&owned, buildingID).Error; err != nil {
			return err
		}
		if owned.UpgradeLevelID != nil {
			return ResearchConflict("This building is already upgrading.")
		}
		var active int64
		if err := tx.Model(&models.PlayerBuildingProduction{}).Where("player_building_id = ? AND player_id = ? AND status IN ?", buildingID, playerID, []string{"PENDING", "DONE"}).Count(&active).Error; err != nil {
			return err
		}
		if active > 0 {
			return ResearchConflict("Collect this building's production before upgrading.")
		}
		var next models.BuildingLevel
		if err := tx.Where("building_id = ? AND level = ?", owned.BuildingID, owned.BuildingLevel.Level+1).First(&next, levelID).Error; err != nil {
			return err
		}
		if _, err := requireUnlock(unlockedLevels(tx, playerID, time.Now().Unix()).Where("l.id = ?", next.ID), "Research this level before upgrading."); err != nil {
			return err
		}
		needed := max(0, next.PopulationCost-owned.BuildingLevel.PopulationCost+owned.BuildingLevel.PopulationCapacity-next.PopulationCapacity)
		if status, err := ensurePopulationAvailable(tx, playerID, owned.MapID, needed); err != nil {
			if status == 400 {
				return ResearchConflict(err.Error())
			}
			return err
		}
		var materials []struct {
			ItemID   uint
			Quantity int
		}
		if err := tx.Table("building_level_costs").Where("building_level_id = ?", next.ID).Order("item_id").Find(&materials).Error; err != nil {
			return err
		}
		if len(materials) == 0 || next.BuildTimeSeconds == 0 {
			return ResearchConflict("This upgrade needs a material cost and duration.")
		}
		ids := make([]uint, 0, len(materials))
		required := make(map[uint]int, len(materials))
		for _, cost := range materials {
			if cost.Quantity <= 0 {
				return ResearchConflict("Invalid upgrade material quantity.")
			}
			ids = append(ids, cost.ItemID)
			required[cost.ItemID] = cost.Quantity
		}
		if status, err := consumeInventoryCosts(tx, playerID, ids, required, "upgrade"); err != nil {
			if status == 400 {
				return ResearchConflict(err.Error())
			}
			return err
		}
		if next.Capacity < owned.BuildingLevel.Capacity {
			var stores []models.PlayerInventory
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("player_building_id = ?", owned.ID).
				Preload("InventoryItems", func(q *gorm.DB) *gorm.DB { return q.Clauses(clause.Locking{Strength: "UPDATE"}) }).Find(&stores).Error; err != nil {
				return err
			}
			for _, store := range stores {
				if totalInventoryQuantity(store.InventoryItems) > next.Capacity {
					return ResearchConflict("The next level has too little space for the stored items.")
				}
			}
			if err := tx.Table("player_inventories").Where("player_building_id = ?", owned.ID).Update("upgrade_capacity_limit", next.Capacity).Error; err != nil {
				return err
			}
		}
		now := time.Now()
		job = dto.BuildingUpgrade{Level: next.Level, FinishesAt: now.Add(time.Duration(next.BuildTimeSeconds) * time.Second).UnixMilli(), ServerTime: now.UnixMilli()}
		return tx.Table("player_buildings").Where("id = ?", buildingID).Updates(map[string]any{
			"upgrade_level_id": next.ID, "upgrade_finishes_at": job.FinishesAt, "upgrade_population_reserved": needed,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return &job, nil
}

// The caller holds the building row lock. Applying the level, resizing its
// inventories and clearing the deadline commit together, even across restarts.
func finishBuildingUpgrade(tx *gorm.DB, owned *models.PlayerBuilding) error {
	var level models.BuildingLevel
	if err := tx.First(&level, *owned.UpgradeLevelID).Error; err != nil {
		return err
	}
	if err := tx.Table("player_inventories").Where("player_building_id = ?", owned.ID).Updates(map[string]any{"capacity": level.Capacity, "upgrade_capacity_limit": nil}).Error; err != nil {
		return err
	}
	if err := tx.Table("player_buildings").Where("id = ?", owned.ID).Updates(map[string]any{
		"building_level_id": level.ID, "upgrade_level_id": nil, "upgrade_finishes_at": nil, "upgrade_population_reserved": 0,
	}).Error; err != nil {
		return err
	}
	owned.BuildingLevelID = level.ID
	owned.UpgradeLevelID = nil
	owned.UpgradeFinishesAt = nil
	return nil
}

func FinishDueBuildingUpgrades(ctx context.Context) error {
	db := database.DB.WithContext(ctx)
	var due []models.PlayerBuilding
	if err := db.Select("id,player_id").Where("upgrade_finishes_at <= ?", time.Now().UnixMilli()).Order("upgrade_finishes_at,id").Find(&due).Error; err != nil {
		return fmt.Errorf("list due building upgrades: %w", err)
	}
	for _, candidate := range due {
		err := db.Transaction(func(tx *gorm.DB) error {
			if err := lockPlayerForPopulation(tx, candidate.PlayerID); err != nil {
				return err
			}
			var owned models.PlayerBuilding
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("upgrade_finishes_at <= ?", time.Now().UnixMilli()).First(&owned, candidate.ID).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			return finishBuildingUpgrade(tx, &owned)
		})
		if err != nil {
			log.Printf("finish upgrade for building %d: %v", candidate.ID, err)
		}
	}
	return nil
}
