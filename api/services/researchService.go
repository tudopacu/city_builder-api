package services

import (
	"API/api/dto"
	"API/database"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ResearchConflict string

func (e ResearchConflict) Error() string { return string(e) }

type playerResearch struct {
	PlayerID    uint
	ResearchID  uint
	StartedAt   int64
	FinishesAt  int64
	NextAgeID   *uint
	CompletedAt *int64
}

func (playerResearch) TableName() string { return "player_researches" }

// Acquire the account lock before taking a MySQL snapshot. Starts in different
// villages share one research slot and the same inventory spending lock.
func settleResearch(tx *gorm.DB, playerID uint) (uint, int64, error) {
	var player struct{ AgeID uint }
	err := tx.Table("players").Select("age_id").Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", playerID).Take(&player).Error
	if err != nil {
		return 0, 0, err
	}
	now := time.Now().Unix()
	due := tx.Model(&playerResearch{}).Where("player_id = ? AND completed_at IS NULL AND finishes_at <= ?", playerID, now)
	var finished []playerResearch
	if err := due.Find(&finished).Error; err != nil {
		return 0, 0, err
	}
	for _, job := range finished {
		if job.NextAgeID != nil {
			player.AgeID = *job.NextAgeID
			if err := tx.Table("players").Where("id = ?", playerID).Update("age_id", player.AgeID).Error; err != nil {
				return 0, 0, err
			}
		}
		if err := tx.Model(&playerResearch{}).Where("player_id = ? AND research_id = ?", playerID, job.ResearchID).
			Update("completed_at", job.FinishesAt).Error; err != nil {
			return 0, 0, err
		}
	}
	return player.AgeID, now, nil
}

func unlockedLevels(tx *gorm.DB, playerID uint, now int64) *gorm.DB {
	return tx.Table("building_levels AS l").Joins("JOIN buildings b ON b.id = l.building_id").
		Joins("LEFT JOIN researches r ON r.building_level_id = l.id").
		Joins("LEFT JOIN player_researches p ON p.research_id = r.id AND p.player_id = ?", playerID).
		Where("(p.finishes_at <= ? OR (r.id IS NULL AND l.level = 1 AND b.age_id = (SELECT id FROM ages ORDER BY sort_order, id LIMIT 1)))", now)
}

func unlockedItems(tx *gorm.DB, playerID uint, now int64) *gorm.DB {
	return tx.Table("items AS i").Joins("LEFT JOIN researches r ON r.item_id = i.id").
		Joins("LEFT JOIN player_researches p ON p.research_id = r.id AND p.player_id = ?", playerID).
		Where("(p.finishes_at <= ? OR (r.id IS NULL AND i.age_id = (SELECT id FROM ages ORDER BY sort_order, id LIMIT 1)))", now)
}

func requireUnlock(query *gorm.DB, message string) (int, error) {
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return 500, err
	}
	if count == 0 {
		return 409, ResearchConflict(message)
	}
	return 200, nil
}

func loadTree(tx *gorm.DB, playerID, ageID uint, now int64) (dto.ResearchTree, error) {
	tree := dto.ResearchTree{AgeID: ageID, ServerTime: now, Nodes: []dto.ResearchNode{}, Stock: map[uint]int{}}
	if err := tx.Table("ages").Select("id, name").Order("sort_order, id").Find(&tree.Ages).Error; err != nil {
		return tree, err
	}
	var nodes []struct {
		dto.ResearchNode `gorm:"embedded"`
		ItemName         string
		BuildingName     string
		Level            int
	}
	err := tx.Table("researches r").
		Select(`r.id, r.name, r.age_id, r.parent_id, (r.branch_slot IS NULL) AS is_final,
     r.cost_item_id, c.name AS cost_name, r.cost_quantity, r.duration_seconds, p.finishes_at,
     i.name AS item_name, b.name AS building_name, l.level`).
		Joins("JOIN items c ON c.id = r.cost_item_id").
		Joins("LEFT JOIN items i ON i.id = r.item_id").
		Joins("LEFT JOIN building_levels l ON l.id = r.building_level_id").
		Joins("LEFT JOIN buildings b ON b.id = l.building_id").
		Joins("LEFT JOIN player_researches p ON p.research_id = r.id AND p.player_id = ?", playerID).
		Order("r.age_id, r.branch_slot, r.id").Scan(&nodes).Error
	if err != nil {
		return tree, err
	}
	var additional []struct {
		ResearchID       uint
		dto.ResearchCost `gorm:"embedded"`
	}
	if err := tx.Table("research_additional_costs c").Joins("JOIN items i ON i.id = c.item_id").
		Select("c.research_id, c.item_id, i.name AS item_name, c.quantity").
		Order("c.research_id, c.item_id").Scan(&additional).Error; err != nil {
		return tree, err
	}
	extras := make(map[uint][]dto.ResearchCost)
	for _, cost := range additional {
		extras[cost.ResearchID] = append(extras[cost.ResearchID], cost.ResearchCost)
	}
	complete := map[uint]bool{}
	remaining := map[uint]int{}
	for _, n := range nodes {
		if n.FinishesAt != nil && *n.FinishesAt <= now {
			complete[n.ID] = true
		} else if !n.IsFinal {
			remaining[n.AgeID]++
		}
	}
	reached := map[uint]bool{}
	for _, age := range tree.Ages {
		reached[age.ID] = true
		if age.ID == ageID {
			break
		}
	}
	nextAges := map[uint]dto.ResearchAge{}
	for i := 1; i < len(tree.Ages); i++ {
		nextAges[tree.Ages[i-1].ID] = tree.Ages[i]
	}
	for _, n := range nodes {
		switch {
		case n.IsFinal:
			n.Reward = nextAges[n.AgeID].Name
		case n.Level > 1:
			n.Reward = fmt.Sprintf("%s · Level %d", n.BuildingName, n.Level)
		case n.Level == 1:
			n.Reward = n.BuildingName
		default:
			n.Reward = n.ItemName
		}
		n.Status = "locked"
		switch {
		case complete[n.ID]:
			n.Status = "completed"
		case n.FinishesAt != nil:
			n.Status = "ongoing"
		case !reached[n.AgeID]:
		case n.IsFinal:
			if n.AgeID == ageID && remaining[ageID] == 0 && nextAges[ageID].ID != 0 {
				n.Status = "available"
			}
		case n.ParentID == nil || complete[*n.ParentID]:
			n.Status = "available"
		}
		first := dto.ResearchCost{ItemID: n.CostItemID, ItemName: n.CostName, Quantity: n.CostQuantity}
		n.Costs = append([]dto.ResearchCost{first}, extras[n.ID]...)
		tree.Nodes = append(tree.Nodes, n.ResearchNode)
	}
	if err := unlockedLevels(tx, playerID, now).Select("l.id, l.building_id, l.level, l.build_time_seconds AS duration_seconds").Order("l.id").Find(&tree.Levels).Error; err != nil {
		return tree, err
	}
	if err := loadLevelDetails(tx, tree.Levels); err != nil {
		return tree, err
	}
	if err := unlockedItems(tx, playerID, now).Order("i.id").Pluck("i.id", &tree.Items).Error; err != nil {
		return tree, err
	}
	var totals []struct {
		ItemID   uint
		Quantity int
	}
	err = tx.Table("player_inventory_items s").Joins("JOIN player_inventories inv ON inv.id = s.player_inventory_id").
		Where("inv.player_id = ?", playerID).Select("s.item_id, SUM(s.quantity) AS quantity").Group("s.item_id").Scan(&totals).Error
	for _, total := range totals {
		tree.Stock[total.ItemID] = total.Quantity
	}
	return tree, err
}

func GetResearch(ctx context.Context, playerID uint) (dto.ResearchTree, error) {
	var tree dto.ResearchTree
	err := database.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		age, now, err := settleResearch(tx, playerID)
		if err != nil {
			return err
		}
		tree, err = loadTree(tx, playerID, age, now)
		return err
	})
	return tree, err
}

func StartResearch(ctx context.Context, playerID, id uint) error {
	return database.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The CMS takes the same age rows exclusively while editing the graph.
		// Keep the validated prerequisites and reward stable until the job exists.
		var ageIDs []uint
		if err := tx.Table("ages").Clauses(clause.Locking{Strength: "SHARE"}).Order("id").Pluck("id", &ageIDs).Error; err != nil {
			return err
		}
		age, now, err := settleResearch(tx, playerID)
		if err != nil {
			return err
		}
		tree, err := loadTree(tx, playerID, age, now)
		if err != nil {
			return err
		}
		var target *dto.ResearchNode
		for i, n := range tree.Nodes {
			if n.Status == "ongoing" {
				return ResearchConflict("Another research is in progress.")
			}
			if n.ID == id {
				target = &tree.Nodes[i]
			}
		}
		if target == nil {
			return gorm.ErrRecordNotFound
		}
		if target.Status != "available" {
			return ResearchConflict("Research prerequisites have not been met or this research is already complete.")
		}
		if len(target.Costs) == 0 || target.DurationSeconds < 1 {
			return errors.New("invalid research cost or duration")
		}
		required := make(map[uint]int, len(target.Costs))
		itemIDs := make([]uint, 0, len(target.Costs))
		for _, cost := range target.Costs {
			if cost.Quantity < 1 || required[cost.ItemID] != 0 {
				return errors.New("invalid research material quantity or duplicate item")
			}
			if !slices.Contains(tree.Items, cost.ItemID) {
				return ResearchConflict(fmt.Sprintf("%s has not been unlocked.", cost.ItemName))
			}
			required[cost.ItemID] = cost.Quantity
			itemIDs = append(itemIDs, cost.ItemID)
		}
		status, err := consumeInventoryCosts(tx, playerID, itemIDs, required, "research")
		if status == 400 {
			return ResearchConflict(err.Error())
		}
		if err != nil {
			return err
		}
		job := playerResearch{PlayerID: playerID, ResearchID: id, StartedAt: now, FinishesAt: now + int64(target.DurationSeconds)}
		if target.IsFinal {
			for i := 1; i < len(tree.Ages); i++ {
				if tree.Ages[i-1].ID == age {
					job.NextAgeID = &tree.Ages[i].ID
					break
				}
			}
		}
		return tx.Create(&job).Error
	})
}
