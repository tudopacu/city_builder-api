package services

import (
	"API/api/dto"

	"gorm.io/gorm"
)

// A building with no per-level recipes keeps its building-wide production catalog.
// Once configured, each level has exactly the recipes and yields assigned to it.
type levelOutput struct {
	BuildingID, BuildingLevelID, BuildingProductionID uint
	Quantity                                          int
}

func loadLevelOutputs(tx *gorm.DB, buildingIDs []uint) ([]levelOutput, error) {
	var rows []levelOutput
	err := tx.Table("building_level_outputs o").Joins("JOIN building_productions p ON p.id=o.building_production_id").
		Select("p.building_id,o.building_level_id,o.building_production_id,o.quantity").
		Where("p.building_id IN ?", buildingIDs).Scan(&rows).Error
	return rows, err
}

func loadLevelDetails(tx *gorm.DB, levels []dto.UnlockedLevel) error {
	if len(levels) == 0 {
		return nil
	}
	var levelIDs, buildingIDs []uint
	for _, l := range levels {
		levelIDs = append(levelIDs, l.ID)
		buildingIDs = append(buildingIDs, l.BuildingID)
	}
	var prices []struct {
		BuildingLevelID  uint
		dto.ResearchCost `gorm:"embedded"`
	}
	if err := tx.Table("building_level_costs c").Joins("JOIN items i ON i.id=c.item_id").
		Select("c.building_level_id,c.item_id,i.name AS item_name,c.quantity").Where("c.building_level_id IN ?", levelIDs).
		Order("c.building_level_id,c.item_id").Scan(&prices).Error; err != nil {
		return err
	}
	costs := make(map[uint][]dto.ResearchCost)
	for _, p := range prices {
		costs[p.BuildingLevelID] = append(costs[p.BuildingLevelID], p.ResearchCost)
	}
	outputs, err := loadLevelOutputs(tx, buildingIDs)
	if err != nil {
		return err
	}
	configured := make(map[uint]bool)
	byLevel := make(map[uint]map[uint]int)
	for _, output := range outputs {
		configured[output.BuildingID] = true
		if byLevel[output.BuildingLevelID] == nil {
			byLevel[output.BuildingLevelID] = make(map[uint]int)
		}
		byLevel[output.BuildingLevelID][output.BuildingProductionID] = output.Quantity
	}
	for i, l := range levels {
		levels[i].Costs = costs[l.ID]
		levels[i].Outputs = byLevel[l.ID]
		if configured[l.BuildingID] && levels[i].Outputs == nil {
			levels[i].Outputs = map[uint]int{}
		}
	}
	return nil
}
