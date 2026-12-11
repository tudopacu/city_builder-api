package services

import (
	"API/api/dto"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"gorm.io/gorm"
)

func newMapServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	return newServiceTestDB(t,
		`CREATE TABLE maps (id INTEGER PRIMARY KEY, name TEXT, image_url TEXT, atlas_longitude REAL, atlas_latitude REAL, icon_url TEXT, width INTEGER, length INTEGER)`,
		`CREATE TABLE tiles (id INTEGER PRIMARY KEY, type TEXT, image_url TEXT)`,
		`CREATE TABLE terrains (id INTEGER PRIMARY KEY, map_id INTEGER, tile_id INTEGER,
			x INTEGER, y INTEGER, walkable BOOLEAN, set_x INTEGER, set_y INTEGER)`,
		`INSERT INTO maps (id, name, image_url, width, length) VALUES
			(3, 'Valley', '/valley.png', 10, 20), (9, 'Island', NULL, 30, 40)`,
		`INSERT INTO tiles (id, type, image_url) VALUES (7, 'grass', '/grass.png'), (8, 'water', NULL)`,
		`INSERT INTO terrains (id, map_id, tile_id, x, y, walkable, set_x, set_y) VALUES
			(1, 3, 7, 2, 4, 1, 5, 6), (2, 9, 8, 0, 1, 0, 2, 3)`,
	)
}

type mapServiceTestCase struct {
	name, cacheKey, errorMessage string
	load                         func() (any, error)
	want                         any
}

func mapServiceTestCases() []mapServiceTestCase {
	mapImage, tileImage := "/valley.png", "/grass.png"
	maps := []dto.Map{
		{ID: 3, Name: "Valley", ImageURL: &mapImage, Width: 10, Length: 20,
			Terrains: []dto.Terrain{{TileId: 7, X: 2, Y: 4, Type: "grass", Walkable: true, SetX: 5, SetY: 6}}},
		{ID: 9, Name: "Island", Width: 30, Length: 40,
			Terrains: []dto.Terrain{{TileId: 8, X: 0, Y: 1, Type: "water", Walkable: false, SetX: 2, SetY: 3}}},
	}
	return []mapServiceTestCase{
		{"all maps", "v2:maps:all:ordered", "failed to fetch maps", func() (any, error) { return GetAllMaps(context.Background()) }, maps},
		{"one map", "v2:map:9:ordered", "failed to fetch map, map_id 9", func() (any, error) { return GetMapByID(context.Background(), 9) }, &maps[1]},
		{"tiles", "v2:tiles:all", "failed to fetch tiles", func() (any, error) { return GetTiles(context.Background()) },
			[]dto.Tile{{ID: 7, Type: "grass", ImageURL: &tileImage}, {ID: 8, Type: "water"}}},
	}
}

func TestMapServicesLoadAndCacheDatabaseResults(t *testing.T) {
	for _, tc := range mapServiceTestCases() {
		t.Run(tc.name, func(t *testing.T) {
			cache := newServiceTestCache(t)
			db := newMapServiceTestDB(t)
			got, err := tc.load()
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("result = %+v, error = %v; want %+v", got, err, tc.want)
			}
			if !reflect.DeepEqual(cache.gets, []string{tc.cacheKey}) || !reflect.DeepEqual(cache.sets, []string{tc.cacheKey}) {
				t.Fatalf("cache gets = %v, sets = %v; want %q", cache.gets, cache.sets, tc.cacheKey)
			}
			if cache.ttls[tc.cacheKey] != 10*time.Minute {
				t.Fatalf("cache TTL = %s, want 10m", cache.ttls[tc.cacheKey])
			}
			// A second call must work without the tables, proving it reads the
			// cached DTO and does not query the database again.
			execServiceTestSQL(t, db, `DROP TABLE maps`, `DROP TABLE tiles`, `DROP TABLE terrains`)
			cached, err := tc.load()
			if err != nil || !reflect.DeepEqual(cached, tc.want) {
				t.Fatalf("cached result = %+v, error = %v; want %+v", cached, err, tc.want)
			}
			if len(cache.sets) != 1 {
				t.Fatalf("cache hit unexpectedly wrote cache: %v", cache.sets)
			}
		})
	}
}

func TestMapServicesFallBackOnCacheProblems(t *testing.T) {
	for _, tc := range mapServiceTestCases() {
		for _, failure := range []string{"corrupt entry", "read failure", "write failure"} {
			t.Run(tc.name+"/"+failure, func(t *testing.T) {
				cache := newServiceTestCache(t)
				newMapServiceTestDB(t)
				switch failure {
				case "corrupt entry":
					cache.Set(tc.cacheKey, `{broken`)
				case "read failure":
					cache.getErr = errors.New("cache read unavailable")
				case "write failure":
					cache.setErr = errors.New("cache write unavailable")
				}
				got, err := tc.load()
				if err != nil || !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("result = %+v, error = %v; want %+v", got, err, tc.want)
				}
				if !reflect.DeepEqual(cache.sets, []string{tc.cacheKey}) {
					t.Fatalf("cache writes = %v, want [%s]", cache.sets, tc.cacheKey)
				}
				if failure != "write failure" && !json.Valid([]byte(cache.values[tc.cacheKey])) {
					t.Fatalf("cache was not refreshed with JSON: %q", cache.values[tc.cacheKey])
				}
			})
		}
	}
}

func TestMapServicesReturnDatabaseErrorsWithoutCaching(t *testing.T) {
	for _, tc := range mapServiceTestCases() {
		t.Run(tc.name, func(t *testing.T) {
			cache := newServiceTestCache(t)
			newServiceTestDB(t)
			got, err := tc.load()
			if err == nil || err.Error() != tc.errorMessage || !reflect.ValueOf(got).IsNil() {
				t.Fatalf("result = %+v, error = %v; want nil and %q", got, err, tc.errorMessage)
			}
			if len(cache.sets) != 0 {
				t.Fatalf("failed query wrote cache: %v", cache.sets)
			}
		})
	}
}

func TestMapServicesHandleEmptyResults(t *testing.T) {
	cache := newServiceTestCache(t)
	db := newMapServiceTestDB(t)
	execServiceTestSQL(t, db, `DELETE FROM terrains`, `DELETE FROM maps`, `DELETE FROM tiles`)
	maps, err := GetAllMaps(context.Background())
	if err != nil || maps == nil || len(maps) != 0 {
		t.Fatalf("maps = %+v, error = %v; want empty slice", maps, err)
	}
	tiles, err := GetTiles(context.Background())
	if err != nil || len(tiles) != 0 {
		t.Fatalf("tiles = %+v, error = %v; want no tiles", tiles, err)
	}
	m, err := GetMapByID(context.Background(), 9)
	if m != nil || !errors.Is(err, ErrMapNotFound) {
		t.Fatalf("map = %+v, error = %v; want ErrMapNotFound", m, err)
	}
	if got := cache.values["v2:map:9:ordered"]; got != "null" {
		t.Fatalf("missing map cache entry = %q, want null", got)
	}
	// The cached miss answers repeat lookups without the database.
	execServiceTestSQL(t, db, `DROP TABLE maps`)
	m, err = GetMapByID(context.Background(), 9)
	if m != nil || !errors.Is(err, ErrMapNotFound) {
		t.Fatalf("map = %+v, error = %v; want cached ErrMapNotFound", m, err)
	}
}

func TestGetMapByIDKeepsCachedMapsSeparate(t *testing.T) {
	cache := newServiceTestCache(t)
	db := newMapServiceTestDB(t)
	first, err := GetMapByID(context.Background(), 3)
	if err != nil {
		t.Fatal(err)
	}
	second, err := GetMapByID(context.Background(), 9)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != 3 || second.ID != 9 || first.Name == second.Name {
		t.Fatalf("maps were mixed: first = %+v, second = %+v", first, second)
	}
	if !reflect.DeepEqual(cache.sets, []string{"v2:map:3:ordered", "v2:map:9:ordered"}) {
		t.Fatalf("cache writes = %v", cache.sets)
	}
	execServiceTestSQL(t, db, `DROP TABLE maps`)
	for _, want := range []*dto.Map{first, second} {
		got, err := GetMapByID(context.Background(), want.ID)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("cached map = %+v, error = %v; want %+v", got, err, want)
		}
	}
}

func TestMapsReturnOrderedTerrainWithCatalogFrames(t *testing.T) {
	newServiceTestCache(t)
	db := newMapServiceTestDB(t)
	execServiceTestSQL(t, db,
		"ALTER TABLE tiles ADD COLUMN sheet_url TEXT",
		"ALTER TABLE tiles ADD COLUMN set_x INTEGER",
		"ALTER TABLE tiles ADD COLUMN set_y INTEGER",
		"UPDATE tiles SET sheet_url = '/valley.png', set_x = 0, set_y = 17 WHERE id = 7",
		"INSERT INTO terrains (id,map_id,tile_id,x,y,set_x,set_y) VALUES (10,3,7,0,0,1,1),(4,3,8,1,0,2,3)",
		"PRAGMA reverse_unordered_selects = ON",
	)
	one, err := GetMapByID(context.Background(), 3)
	if err != nil {
		t.Fatal(err)
	}
	all, err := GetAllMaps(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// IDs 1, 4, 10: neither tile ID nor grid coordinates determine draw order.
	want := []dto.Terrain{
		{TileId: 7, X: 2, Y: 4, Type: "grass", Walkable: true, SetX: 0, SetY: 17},
		{TileId: 8, X: 1, Y: 0, Type: "water", SetX: 2, SetY: 3},
		{TileId: 7, X: 0, Y: 0, Type: "grass", SetX: 0, SetY: 17},
	}
	if !reflect.DeepEqual(one.Terrains, want) || !reflect.DeepEqual(all[0].Terrains, want) {
		t.Fatalf("single map terrains: %+v; all maps terrains: %+v; want %+v", one.Terrains, all[0].Terrains, want)
	}
}
