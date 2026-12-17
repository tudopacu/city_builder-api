package services

import (
	"context"
	"testing"

	"gorm.io/gorm"
)

func createResearchTestSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	execServiceTestSQL(t, db,
		`CREATE TABLE building_level_costs (building_level_id INTEGER, item_id INTEGER, quantity INTEGER, PRIMARY KEY(building_level_id,item_id))`,
		`CREATE TABLE building_level_outputs (building_level_id INTEGER, building_production_id INTEGER, quantity INTEGER, PRIMARY KEY(building_level_id,building_production_id))`,
		`CREATE TABLE ages (id INTEGER PRIMARY KEY, sort_order INTEGER, name VARCHAR(64))`,
		`INSERT INTO ages VALUES (1, 10, 'First')`,
		`CREATE TABLE researches (id INTEGER PRIMARY KEY, age_id INTEGER, name VARCHAR(128), parent_id INTEGER, branch_slot INTEGER, item_id INTEGER, building_level_id INTEGER, cost_item_id INTEGER, cost_quantity INTEGER, duration_seconds INTEGER)`,
		`CREATE TABLE research_additional_costs (research_id INTEGER, item_id INTEGER, quantity INTEGER NOT NULL, PRIMARY KEY(research_id,item_id))`,
		`CREATE TABLE player_researches (player_id INTEGER, research_id INTEGER, started_at BIGINT, finishes_at BIGINT, next_age_id INTEGER, completed_at BIGINT, PRIMARY KEY(player_id,research_id))`,
	)
}

func seedResearchTest(t *testing.T, db *gorm.DB) {
	execServiceTestSQL(t, db,
		"INSERT INTO ages VALUES (9,20,'Second')",
		"INSERT INTO researches (id,age_id,name,parent_id,branch_slot,item_id,building_level_id,cost_item_id,cost_quantity,duration_seconds) VALUES (10,1,'Gather',NULL,1,8,NULL,7,3,300),(11,1,'Build',10,1,NULL,31,7,4,300),(12,1,'Advance',NULL,NULL,NULL,NULL,7,2,300),(13,9,'Expand',NULL,1,NULL,32,7,2,300)",
		"INSERT INTO building_levels (id,building_id,level,capacity) VALUES (32,30,2,80)",
		"INSERT INTO player_inventories (id,player_id,map_id,capacity) VALUES (10,1,1,100),(11,2,1,100)",
		"INSERT INTO player_inventory_items (id,player_inventory_id,item_id,quantity) VALUES (1,10,7,10),(2,11,7,50)")
}

func TestResearchProgressionAndAccess(t *testing.T) {
	db := newBuildingTestDB(t)
	execServiceTestSQL(t, db,
		"CREATE TABLE items (id INTEGER PRIMARY KEY,name TEXT,age_id INTEGER)",
		"INSERT INTO items VALUES (7,'Reeds',1),(8,'Cord',1),(9,'Bronze',9)",
		"INSERT INTO players (id) VALUES (1),(2)")
	execServiceTestSQL(t, db, `CREATE TABLE building_productions(id INTEGER PRIMARY KEY, building_id INTEGER)`,
		`CREATE TABLE player_building_productions(id INTEGER PRIMARY KEY,player_building_id INTEGER,player_id INTEGER,status TEXT)`)
	seedResearchTest(t, db)
	ctx := context.Background()
	start := func(id uint, success bool) {
		t.Helper()
		if err := StartResearch(ctx, 1, id); (err == nil) != success {
			t.Fatalf("start %d: %v", id, err)
		}
	}
	finish := func() {
		execServiceTestSQL(t, db, "UPDATE player_researches SET finishes_at=1 WHERE player_id=1 AND completed_at IS NULL")
	}
	tree, err := GetResearch(ctx, 1)
	if err != nil || len(tree.Items) != 1 || tree.Items[0] != 7 || len(tree.Levels) != 0 {
		t.Fatalf("starter access %+v, %v", tree, err)
	}
	if code, _ := AddPlayerBuilding(1, buildingTestRequest()); code != 409 {
		t.Fatalf("placed locked building: %d", code)
	}
	start(12, false)
	start(11, false)
	start(13, false)
	start(10, true)
	start(10, false)
	tree, err = GetResearch(ctx, 1)
	if err != nil || tree.Stock[7] != 7 || len(tree.Items) != 1 {
		t.Fatalf("charged or granted early: %+v, %v", tree, err)
	}
	finish()
	start(12, false)
	execServiceTestSQL(t, db, "INSERT INTO research_additional_costs VALUES (11,8,2)")
	start(11, false) // Missing cord must leave reeds and the research slot untouched.
	tree, err = GetResearch(ctx, 1)
	if err != nil || tree.Stock[7] != 7 {
		t.Fatalf("partially charged: %+v, %v", tree.Stock, err)
	}
	for _, node := range tree.Nodes {
		if node.ID == 11 && (len(node.Costs) != 2 || node.Costs[1].ItemName != "Cord" || node.Costs[1].Quantity != 2) {
			t.Fatalf("research materials: %+v", node.Costs)
		}
	}
	execServiceTestSQL(t, db, "INSERT INTO player_inventory_items (id,player_inventory_id,item_id,quantity) VALUES (3,10,8,2)")
	start(11, true)
	tree, err = GetResearch(ctx, 1)
	if err != nil || tree.Stock[7] != 3 || tree.Stock[8] != 0 {
		t.Fatalf("multi-material charge: %+v, %v", tree.Stock, err)
	}
	finish()
	if code, _ := AddPlayerBuilding(1, buildingTestRequest()); code != 201 {
		t.Fatalf("unlocked placement: %d", code)
	}
	start(12, true)
	tree, err = GetResearch(ctx, 1)
	if err != nil || tree.AgeID != 1 {
		t.Fatalf("premature age advancement: %+v %v", tree, err)
	}
	finish()
	tree, err = GetResearch(ctx, 1)
	if err != nil || tree.AgeID != 9 || len(tree.Items) != 2 || len(tree.Levels) != 1 {
		t.Fatalf("age completion: %+v %v", tree, err)
	}
	start(12, false)
	start(13, false) // Only one reed remains.
	other, err := GetResearch(ctx, 2)
	if err != nil || other.AgeID != 1 || other.Stock[7] != 50 || len(other.Items) != 1 {
		t.Fatalf("other player affected: %+v, %v", other, err)
	}
	execServiceTestSQL(t, db, "UPDATE player_inventory_items SET quantity=2 WHERE id=1")
	start(13, true)
	if _, err := UpgradeBuilding(ctx, 1, 1, 32); err == nil {
		t.Fatal("upgraded before completion")
	}
	finish()
	execServiceTestSQL(t, db, "INSERT INTO building_level_costs VALUES(32,7,2)", "UPDATE player_inventory_items SET quantity=2 WHERE id=1")
	if _, err := UpgradeBuilding(ctx, 2, 1, 32); err == nil {
		t.Fatal("upgraded another player's building")
	}
	if _, err := UpgradeBuilding(ctx, 1, 1, 32); err != nil {
		t.Fatal(err)
	}
	if _, err := UpgradeBuilding(ctx, 1, 1, 32); err == nil {
		t.Fatal("upgraded twice")
	}
}

func TestMySQLResearchStartsChargeOnce(t *testing.T) {
	db := newMySQLConcurrencyDB(t)
	seedResearchTest(t, db)
	execServiceTestSQL(t, db,
		"INSERT INTO items (id,name,type,age_id) VALUES (15,'Twine','resource',1)",
		"INSERT INTO research_additional_costs VALUES (10,15,2)",
		"INSERT INTO player_inventory_items (id,player_inventory_id,item_id,quantity) VALUES (3,10,15,10)")
	statuses := concurrentServiceCalls(8, func(_ int) int {
		if err := StartResearch(context.Background(), 1, 10); err != nil {
			return 409
		}
		return 201
	})
	started := 0
	for _, s := range statuses {
		if s == 201 {
			started++
		}
	}
	tree, err := GetResearch(context.Background(), 1)
	if err != nil || started != 1 || tree.Stock[7] != 7 || tree.Stock[15] != 8 {
		t.Fatalf("starts %v, stock %v, err %v", statuses, tree.Stock, err)
	}
}

func TestProductionRequiresCompletedResourceResearch(t *testing.T) {
	db := newStartProductionTestDB(t)
	execServiceTestSQL(t, db,
		"INSERT INTO researches (id,item_id) VALUES (9,7)",
		"INSERT INTO player_researches (player_id,research_id,finishes_at) VALUES (2,9,1)")
	if status, _, _ := StartProduction(1, 10, 30); status != 409 {
		t.Fatalf("locked production returned %d", status)
	}
	execServiceTestSQL(t, db, "INSERT INTO player_researches (player_id,research_id,finishes_at) VALUES (1,9,1)")
	if status, _, err := StartProduction(1, 10, 30); status != 201 {
		t.Fatalf("unlocked production returned %d: %v", status, err)
	}
}
