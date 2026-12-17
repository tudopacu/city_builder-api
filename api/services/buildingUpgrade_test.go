package services

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"
)

func seedTimedUpgrade(t *testing.T, db *gorm.DB) {
	t.Helper()
	execServiceTestSQL(t, db,
		"UPDATE building_levels SET capacity=20,population_capacity=3 WHERE id=31",
		"INSERT INTO building_levels(id,building_id,level,build_time_seconds,capacity,population_capacity) VALUES(32,30,2,60,30,6)",
		"INSERT INTO building_level_costs VALUES(32,7,3),(32,8,2)",
		"INSERT INTO researches(id,age_id,branch_slot,name,building_level_id,cost_item_id,cost_quantity,duration_seconds) VALUES(10,1,1,'New tools',32,7,1,10)",
		"INSERT INTO player_researches(player_id,research_id,started_at,finishes_at,completed_at) VALUES(1,10,1,2,2)",
		"INSERT INTO player_buildings(id,player_id,map_id,building_id,building_level_id,x,y) VALUES(10,1,1,30,31,2,2)",
		"INSERT INTO player_inventories(id,player_id,map_id,player_building_id,capacity) VALUES(1,1,1,10,20)",
		"INSERT INTO player_inventory_items(id,player_inventory_id,item_id,quantity) VALUES(1,1,7,10),(2,1,8,1)",
		"INSERT INTO building_level_outputs VALUES(31,30,2),(32,30,5),(32,31,7)")
}

func TestTimedUpgradeAndLevelProduction(t *testing.T) {
	db := newMySQLConcurrencyDB(t)
	seedTimedUpgrade(t, db)
	ctx := context.Background()
	checkStock := func(item uint, want int) {
		t.Helper()
		var quantity int
		if err := db.Table("player_inventory_items").Select("quantity").Where("player_inventory_id=1 AND item_id=?", item).Scan(&quantity).Error; err != nil || quantity != want {
			t.Fatalf("stock %d = %d, want %d, err %v", item, quantity, want, err)
		}
	}
	if _, err := UpgradeBuilding(ctx, 1, 10, 32); err == nil {
		t.Fatal("upgraded without both materials")
	}
	checkStock(7, 10)
	execServiceTestSQL(t, db, "UPDATE player_inventory_items SET quantity=4 WHERE item_id=8")
	if status, _, _ := StartProduction(1, 10, 31); status != 409 {
		t.Fatalf("level-two recipe available early: %d", status)
	}
	status, batch, err := StartProduction(1, 10, 30)
	if status != 201 || err != nil || batch.BuildingCurrentProduction.Quantity != 2 {
		t.Fatalf("level-one production %d %v", status, err)
	}
	if _, err := UpgradeBuilding(ctx, 1, 10, 32); err == nil {
		t.Fatal("upgraded during production")
	}
	execServiceTestSQL(t, db, "UPDATE player_building_productions SET end_time='2000-01-01',status='DONE'")
	if _, err := UpgradeBuilding(ctx, 1, 10, 32); err == nil {
		t.Fatal("upgraded with uncollected output")
	}
	if _, err := CollectProduction(1, 10, 30); err != nil {
		t.Fatal(err)
	}
	job, err := UpgradeBuilding(ctx, 1, 10, 32)
	if err != nil || job.FinishesAt-job.ServerTime != 60000 {
		t.Fatalf("start: %+v %v", job, err)
	}
	if _, err := UpgradeBuilding(ctx, 1, 10, 32); err == nil {
		t.Fatal("started twice")
	}
	checkStock(7, 9)
	checkStock(8, 2)
	if status, _, _ := StartProduction(1, 10, 30); status != 409 {
		t.Fatalf("production during upgrade: %d", status)
	}
	checkLevel := func(want uint, pending bool) {
		t.Helper()
		buildings, err := GetPlayerBuildings(1, 1)
		if err != nil || len(buildings) != 1 || buildings[0].BuildingLevel != want || (buildings[0].Upgrade != nil) != pending {
			t.Fatalf("buildings: %+v %v", buildings, err)
		}
	}
	if err := FinishDueBuildingUpgrades(ctx); err != nil {
		t.Fatal(err)
	}
	checkLevel(1, true)
	pop, err := GetPlayerPopulation(1, 1)
	if err != nil || pop.Total != 3 {
		t.Fatalf("early housing: %+v %v", pop, err)
	}
	_, _, cap, err := GetPlayerInventories(1, 1)
	if err != nil || cap != 20 {
		t.Fatalf("early capacity: %d %v", cap, err)
	}
	execServiceTestSQL(t, db, "UPDATE player_buildings SET upgrade_finishes_at=1 WHERE id=10")
	for i := 0; i < 2; i++ {
		if err := FinishDueBuildingUpgrades(ctx); err != nil {
			t.Fatal(err)
		}
	}
	checkLevel(2, false)
	pop, err = GetPlayerPopulation(1, 1)
	if err != nil || pop.Total != 6 {
		t.Fatalf("housing: %+v %v", pop, err)
	}
	_, _, cap, err = GetPlayerInventories(1, 1)
	if err != nil || cap != 30 {
		t.Fatalf("capacity: %d %v", cap, err)
	}
	status, batch, err = StartProduction(1, 10, 31)
	if status != 201 || err != nil || batch.BuildingCurrentProduction.Quantity != 7 {
		t.Fatalf("level-two output: %d %v", status, err)
	}
	execServiceTestSQL(t, db, "UPDATE player_building_productions SET end_time='2000-01-01' WHERE status='PENDING'", "UPDATE building_level_outputs SET quantity=8 WHERE building_production_id=31")
	if _, err := CollectProduction(1, 10, 31); err != nil {
		t.Fatal(err)
	}
	checkStock(8, 9)
}

func TestMySQLUpgradeAndProductionCompeteForBuilding(t *testing.T) {
	db := newMySQLConcurrencyDB(t)
	seedTimedUpgrade(t, db)
	execServiceTestSQL(t, db, "UPDATE player_inventory_items SET quantity=2 WHERE item_id=8")
	results := concurrentServiceCalls(8, func(i int) int {
		if i%2 == 0 {
			code, _, _ := StartProduction(1, 10, 30)
			return code
		}
		_, err := UpgradeBuilding(context.Background(), 1, 10, 32)
		if err != nil {
			return 409
		}
		return 201
	})
	requireOneSuccess(t, results, 201, 409)
	var costLeft int
	if err := db.Table("player_inventory_items").Select("quantity").Where("item_id=7").Scan(&costLeft).Error; err != nil {
		t.Fatal(err)
	}
	var upgrading int64
	if err := db.Table("player_buildings").Where("upgrade_finishes_at>?", time.Now().UnixMilli()).Count(&upgrading).Error; err != nil {
		t.Fatal(err)
	}
	if costLeft != 10-3*int(upgrading) {
		t.Fatalf("charged incorrectly, stock %d, upgrades %d", costLeft, upgrading)
	}
}
