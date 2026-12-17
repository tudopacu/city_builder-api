package services

import (
	"API/api/dto/requests"
	"API/database"
	"API/models"
	"fmt"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// These tests require a disposable MySQL server, not SQLite: SQLite ignores
// FOR UPDATE. Set CITY_BUILDER_TEST_MYSQL_DSN to enable them. Each test creates
// and drops its own database; the account needs CREATE/DROP DATABASE privileges.
// Example: CITY_BUILDER_TEST_MYSQL_DSN='root@tcp(127.0.0.1:3306)/' go test ./api/services -run MySQL
func newMySQLConcurrencyDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("CITY_BUILDER_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set CITY_BUILDER_TEST_MYSQL_DSN to run MySQL concurrency tests")
	}
	config, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.DBName = ""
	config.ParseTime = true
	config.Timeout = 5 * time.Second
	config.ReadTimeout = 10 * time.Second
	config.WriteTimeout = 10 * time.Second
	open := func() *gorm.DB {
		db, err := gorm.Open(mysql.Open(config.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		if err != nil {
			t.Fatal(err)
		}
		sqlDB, err := db.DB()
		if err != nil {
			t.Fatal(err)
		}
		sqlDB.SetMaxOpenConns(16)
		t.Cleanup(func() { sqlDB.Close() })
		return db
	}
	admin := open()
	name := fmt.Sprintf("city_builder_test_%d", time.Now().UnixNano())
	if err := admin.Exec("CREATE DATABASE " + name).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := admin.Exec("DROP DATABASE " + name).Error; err != nil {
			t.Error(err)
		}
	})
	config.DBName = name
	db := open()
	previous := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = previous })

	createResearchTestSchema(t, db)
	// Minimal InnoDB tables use the same keys as the models, without unrelated
	// catalog fields. Keep separate connections available for competing requests.
	execServiceTestSQL(t, db,
		`CREATE TABLE players (id BIGINT UNSIGNED PRIMARY KEY, age_id INTEGER DEFAULT 1) ENGINE=InnoDB`,
		`CREATE TABLE maps (id BIGINT UNSIGNED PRIMARY KEY, width INT, length INT) ENGINE=InnoDB`,
		`CREATE TABLE building_categories (id BIGINT UNSIGNED PRIMARY KEY, name VARCHAR(50)) ENGINE=InnoDB`,
		`CREATE TABLE buildings (id BIGINT UNSIGNED PRIMARY KEY, age_id INTEGER DEFAULT 1, name VARCHAR(50), width INT, length INT,
			building_category_id BIGINT UNSIGNED) ENGINE=InnoDB`,
		`CREATE TABLE building_levels (build_time_seconds INTEGER DEFAULT 60, id BIGINT UNSIGNED PRIMARY KEY, building_id BIGINT UNSIGNED, level INT,
			capacity INT DEFAULT 0, population_capacity INT DEFAULT 0, population_cost INT DEFAULT 0) ENGINE=InnoDB`,
		`CREATE TABLE building_construction_costs (id BIGINT UNSIGNED PRIMARY KEY, building_id BIGINT UNSIGNED,
			item_id BIGINT UNSIGNED, quantity INT) ENGINE=InnoDB`,
		`CREATE TABLE tiles (id BIGINT UNSIGNED PRIMARY KEY, type VARCHAR(50)) ENGINE=InnoDB`,
		`CREATE TABLE terrains (id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY, map_id BIGINT UNSIGNED,
			tile_id BIGINT UNSIGNED, x INT, y INT) ENGINE=InnoDB`,
		`CREATE TABLE items (id BIGINT UNSIGNED PRIMARY KEY, age_id INTEGER DEFAULT 1, name VARCHAR(50), type VARCHAR(50)) ENGINE=InnoDB`,
		`CREATE TABLE building_productions (id BIGINT UNSIGNED PRIMARY KEY, building_id BIGINT UNSIGNED,
			item_id BIGINT UNSIGNED, production_time_seconds INT, quantity INT, created_at DATETIME(6), updated_at DATETIME(6)) ENGINE=InnoDB`,
		`CREATE TABLE player_buildings (upgrade_level_id INTEGER, upgrade_finishes_at BIGINT, upgrade_population_reserved INTEGER DEFAULT 0, id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY, player_id BIGINT UNSIGNED,
			building_id BIGINT UNSIGNED, map_id BIGINT UNSIGNED, building_level_id BIGINT UNSIGNED, x INT, y INT,
			created_at DATETIME(6), updated_at DATETIME(6), UNIQUE KEY idx_pb_player_coordinates (player_id, map_id, x, y)) ENGINE=InnoDB`,
		`CREATE TABLE player_building_productions (output_quantity INTEGER, id BIGINT AUTO_INCREMENT PRIMARY KEY, player_id BIGINT UNSIGNED,
			player_building_id BIGINT UNSIGNED, building_production_id BIGINT UNSIGNED, end_time DATETIME(6), status VARCHAR(20),
			created_at DATETIME(6), updated_at DATETIME(6)) ENGINE=InnoDB`,
		`CREATE TABLE player_inventories (upgrade_capacity_limit INTEGER, id BIGINT UNSIGNED PRIMARY KEY, player_id BIGINT UNSIGNED, map_id BIGINT UNSIGNED,
			player_building_id BIGINT UNSIGNED, capacity INT, created_at DATETIME(6), updated_at DATETIME(6)) ENGINE=InnoDB`,
		`CREATE TABLE player_inventory_items (id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY, player_inventory_id BIGINT UNSIGNED,
			item_id BIGINT UNSIGNED, quantity INT, created_at DATETIME(6), updated_at DATETIME(6),
			UNIQUE KEY idx_pii_player_inventory_item (player_inventory_id, item_id)) ENGINE=InnoDB`,
		`INSERT INTO players (id) VALUES (1), (2), (3), (4), (5), (6), (7), (8)`,
		`INSERT INTO maps (id, width, length) VALUES (1, 50, 50), (2, 50, 50)`,
		`INSERT INTO building_categories VALUES (1, 'Production')`,
		`INSERT INTO buildings (id,name,width,length,building_category_id) VALUES (30, 'Sawmill', 2, 2, 1)`,
		`INSERT INTO building_levels (id, building_id, level) VALUES (31, 30, 1)`,
		`INSERT INTO tiles VALUES (1, 'grass')`,
		`INSERT INTO terrains (map_id, tile_id, x, y) VALUES
			(1, 1, 2, 2), (1, 1, 2, 3), (1, 1, 2, 4), (1, 1, 3, 2), (1, 1, 3, 3),
			(1, 1, 3, 4), (1, 1, 4, 2), (1, 1, 4, 3), (1, 1, 4, 4)`,
		`INSERT INTO items (id,name,type) VALUES (7, 'Wood', 'resource'), (8, 'Stone', 'resource')`,
		`INSERT INTO building_productions (id, building_id, item_id, production_time_seconds, quantity)
			VALUES (30, 30, 7, 60, 5), (31, 30, 8, 60, 5)`,
	)
	return db
}

func concurrentServiceCalls(count int, call func(int) int) []int {
	start := make(chan struct{})
	var ready, done sync.WaitGroup
	ready.Add(count)
	done.Add(count)
	statuses := make([]int, count)
	for i := range count {
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			statuses[i] = call(i)
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()
	return statuses
}

func requireOneSuccess(t *testing.T, statuses []int, success, rejection int) {
	t.Helper()
	count := 0
	for _, status := range statuses {
		switch status {
		case success:
			count++
		case rejection:
		default:
			t.Fatalf("unexpected status in %v", statuses)
		}
	}
	if count != 1 {
		t.Fatalf("statuses=%v, want one %d and remaining %d", statuses, success, rejection)
	}
}

func TestMySQLConcurrentProductionStartsShareOneSlot(t *testing.T) {
	for _, differentRecipes := range []bool{false, true} {
		t.Run(fmt.Sprintf("different_recipes=%t", differentRecipes), func(t *testing.T) {
			db := newMySQLConcurrencyDB(t)
			execServiceTestSQL(t, db, `INSERT INTO player_buildings (id, player_id, building_id, map_id, building_level_id, x, y)
				VALUES (100, 1, 30, 1, 31, 2, 2)`)
			statuses := concurrentServiceCalls(8, func(i int) int {
				recipe := uint(30)
				if differentRecipes {
					recipe += uint(i % 2)
				}
				status, _, _ := StartProduction(1, 100, recipe)
				return status
			})
			requireOneSuccess(t, statuses, http.StatusCreated, http.StatusConflict)
			var count int64
			if err := db.Model(&models.PlayerBuildingProduction{}).Count(&count).Error; err != nil {
				t.Fatal(err)
			}
			if count != 1 {
				t.Fatalf("persisted %d jobs, want one", count)
			}
		})
	}
}

// Overlap is checked per player, so concurrent placements by one player must still
// leave only one of any overlapping pair.
func TestMySQLConcurrentPlacementsByOnePlayerCannotOverlap(t *testing.T) {
	db := newMySQLConcurrencyDB(t)
	statuses := concurrentServiceCalls(8, func(i int) int {
		coordinate := 2
		if i%2 == 1 {
			coordinate = 3 // 2x2 footprints from (2,2) and (3,3) overlap at (3,3).
		}
		status, _ := AddPlayerBuilding(1, requests.AddBuildingRequest{
			BuildingID: 30, MapID: 1, X: coordinate, Y: coordinate,
		})
		return status
	})
	requireOneSuccess(t, statuses, http.StatusCreated, http.StatusBadRequest)
	if count := countPlayerBuildings(t, db); count != 1 {
		t.Fatalf("persisted %d overlapping buildings for one player, want one", count)
	}
}

// Different players may build on the same tiles, so none of these placements conflict.
func TestMySQLConcurrentPlayersCanShareAFootprint(t *testing.T) {
	db := newMySQLConcurrencyDB(t)
	statuses := concurrentServiceCalls(8, func(i int) int {
		status, _ := AddPlayerBuilding(uint(i+1), requests.AddBuildingRequest{
			BuildingID: 30, MapID: 1, X: 2, Y: 2,
		})
		return status
	})
	for i, status := range statuses {
		if status != http.StatusCreated {
			t.Fatalf("player %d status = %d, want %d; statuses=%v", i+1, status, http.StatusCreated, statuses)
		}
	}
	if count := countPlayerBuildings(t, db); count != 8 {
		t.Fatalf("persisted %d buildings, want one per player", count)
	}
}

func TestMySQLConcurrentCollectionsRespectInventoryQuantitiesAndCapacity(t *testing.T) {
	for _, capacity := range []int{20, 10} {
		t.Run(fmt.Sprintf("capacity=%d", capacity), func(t *testing.T) {
			db := newMySQLConcurrencyDB(t)
			execServiceTestSQL(t, db,
				`INSERT INTO player_buildings (id, player_id, building_id, map_id, building_level_id, x, y)
					VALUES (100, 1, 30, 1, 31, 2, 2), (101, 1, 30, 1, 31, 8, 8)`,
				fmt.Sprintf(`INSERT INTO player_inventories (id, player_id, map_id, player_building_id, capacity) VALUES (10, 1, 1, 100, %d)`, capacity),
				`INSERT INTO player_inventory_items (player_inventory_id, item_id, quantity) VALUES (10, 7, 3)`,
				`INSERT INTO player_building_productions (player_id, player_building_id, building_production_id, end_time, status)
					VALUES (1, 100, 30, '2020-01-01', 'DONE'), (1, 101, 30, '2020-01-01', 'DONE')`,
			)
			statuses := concurrentServiceCalls(2, func(i int) int {
				status, _ := CollectProduction(1, uint(100+i), 30)
				return status
			})
			wantQuantity, wantCollected := 13, int64(2)
			if capacity == 10 {
				requireOneSuccess(t, statuses, http.StatusOK, http.StatusBadRequest)
				wantQuantity, wantCollected = 8, 1
			} else if statuses[0] != http.StatusOK || statuses[1] != http.StatusOK {
				t.Fatalf("statuses=%v, want two successful collections", statuses)
			}
			var item models.PlayerInventoryItem
			if err := db.Where("player_inventory_id = ? AND item_id = ?", 10, 7).First(&item).Error; err != nil {
				t.Fatal(err)
			}
			if item.Quantity != wantQuantity {
				t.Fatalf("quantity=%d, want %d", item.Quantity, wantQuantity)
			}
			var collected int64
			if err := db.Model(&models.PlayerBuildingProduction{}).Where("status = ?", "COLLECTED").Count(&collected).Error; err != nil {
				t.Fatal(err)
			}
			if collected != wantCollected {
				t.Fatalf("collected jobs=%d, want %d", collected, wantCollected)
			}
		})
	}
}
