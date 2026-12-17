package controllers

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func newMapControllerTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	return newControllerTestDB(t,
		`CREATE TABLE maps (id INTEGER PRIMARY KEY, name TEXT, image_url TEXT, atlas_longitude REAL, atlas_latitude REAL, icon_url TEXT, width INTEGER, length INTEGER)`,
		`CREATE TABLE tiles (id INTEGER PRIMARY KEY, type TEXT, image_url TEXT)`,
		`CREATE TABLE terrains (id INTEGER PRIMARY KEY, map_id INTEGER, tile_id INTEGER,
			x INTEGER, y INTEGER, walkable BOOLEAN, set_x INTEGER, set_y INTEGER)`,
	)
}

func TestAtlasMarkersListOnlyPlacedMaps(t *testing.T) {
	db := newMapControllerTestDB(t)
	read := func(want string) {
		t.Helper()
		response := performControllerRequest(http.MethodGet, "/maps/atlas", "/maps/atlas", "", GetAtlasMarkers)
		assertControllerJSON(t, response, http.StatusOK, want)
	}
	read(`{"maps":[]}`)
	execControllerSQL(t, db, `INSERT INTO maps (id, name, atlas_longitude, atlas_latitude, icon_url)
        VALUES (1,'Unplaced',NULL,NULL,NULL), (2,'Nile',33.72,16.93,'/nile.png'), (3,'Equator',0,0,NULL)`)
	read(`{"maps":[{"id":2,"name":"Nile","atlas_longitude":33.72,"atlas_latitude":16.93,"icon_url":"/nile.png"},
        {"id":3,"name":"Equator","atlas_longitude":0,"atlas_latitude":0}]}`)
}

func TestContinentAccessUsesPlayerAndAgeOrder(t *testing.T) {
	db := newControllerTestDB(t,
		"CREATE TABLE players (id INTEGER PRIMARY KEY, age_id INTEGER)",
		"CREATE TABLE ages (id INTEGER PRIMARY KEY, sort_order INTEGER, name TEXT)",
		`CREATE TABLE player_researches (player_id INTEGER, research_id INTEGER, started_at BIGINT, finishes_at BIGINT, next_age_id INTEGER, completed_at BIGINT, PRIMARY KEY(player_id,research_id))`,
		"CREATE TABLE continent_unlocks (continent TEXT PRIMARY KEY, required_age_id INTEGER)",
		"INSERT INTO ages VALUES (9,10,'First'),(4,20,'Second'),(3,30,'Third')",
		"INSERT INTO players VALUES (1,9),(2,4)",
		"INSERT INTO continent_unlocks VALUES ('asia',4)")
	const route = "/maps/continents"
	check := func(id uint, want string) {
		t.Helper()
		response := performPlayerRequest(t, id, http.MethodGet, route, route, "", GetContinentAccess)
		assertControllerJSON(t, response, http.StatusOK, want)
	}
	check(1, `{"continents":[{"continent":"asia","required_age":"Second","unlocked":false}]}`)
	check(2, `{"continents":[{"continent":"asia","required_age":"Second","unlocked":true}]}`)
	execControllerSQL(t, db, "UPDATE players SET age_id=3 WHERE id=1")
	check(1, `{"continents":[{"continent":"asia","required_age":"Second","unlocked":true}]}`)
	execControllerSQL(t, db, "UPDATE continent_unlocks SET required_age_id=3")
	check(2, `{"continents":[{"continent":"asia","required_age":"Third","unlocked":false}]}`)
}

func TestFirstMapReturnsNameAndLowestExistingID(t *testing.T) {
	db := newMapControllerTestDB(t)
	read := func(want string) {
		t.Helper()
		result := performControllerRequest(http.MethodGet, "/maps/first", "/maps/first", "", GetFirstMap)
		assertControllerJSON(t, result, http.StatusOK, want)
	}
	read(`{"map":null}`)
	execControllerSQL(t, db, `INSERT INTO maps (id, name) VALUES (19, 'Island'), (7, 'Nile village')`)
	read(`{"map":{"id":7,"name":"Nile village"}}`)
}

func TestGetMapsReturnsMapsWithTerrain(t *testing.T) {
	newControllerTestCache(t)
	db := newMapControllerTestDB(t)
	execControllerSQL(t, db,
		`INSERT INTO maps (id, name, image_url, width, length) VALUES
			(3, 'Valley', '/valley.png', 10, 20), (8, 'Island', NULL, 30, 40)`,
		`INSERT INTO tiles (id, type) VALUES (7, 'grass')`,
		`INSERT INTO terrains (id, map_id, tile_id, x, y, walkable, set_x, set_y)
			VALUES (1, 3, 7, 2, 4, 1, 5, 6)`,
	)
	response := performControllerRequest(http.MethodGet, "/maps", "/maps", "", GetMaps)
	assertControllerJSON(t, response, http.StatusOK, `{"maps":[
		{"id":3,"name":"Valley","image_url":"/valley.png","width":10,"length":20,
		"terrains":[{"tile_id":7,"x":2,"y":4,"type":"grass","walkable":true,"set_x":5,"set_y":6}]},
		{"id":8,"name":"Island","width":30,"length":40,"terrains":[]}
	]}`)
}

func TestGetMapsReturnsEmptyArray(t *testing.T) {
	newControllerTestCache(t)
	newMapControllerTestDB(t)
	response := performControllerRequest(http.MethodGet, "/maps", "/maps", "", GetMaps)
	assertControllerJSON(t, response, http.StatusOK, `{"maps":[]}`)
}

func TestGetMapsReturnsServiceError(t *testing.T) {
	newControllerTestCache(t)
	newControllerTestDB(t)
	response := performControllerRequest(http.MethodGet, "/maps", "/maps", "", GetMaps)
	assertControllerError(t, response, http.StatusNotFound, "no maps found")
}

func TestGetMapReturnsRequestedMap(t *testing.T) {
	newControllerTestCache(t)
	db := newMapControllerTestDB(t)
	execControllerSQL(t, db,
		`INSERT INTO maps (id, name, width, length) VALUES (1, 'Other', 5, 5), (9, 'Island', 20, 30)`,
		`INSERT INTO tiles (id, type) VALUES (7, 'water'), (8, 'grass')`,
		`INSERT INTO terrains (id, map_id, tile_id, x, y, walkable, set_x, set_y) VALUES
			(1, 9, 7, 2, 3, 0, 4, 5), (2, 1, 8, 6, 7, 1, 0, 0)`,
	)
	response := performControllerRequest(http.MethodGet, "/game/map/:id", "/game/map/9", "", GetMap)
	assertControllerJSON(t, response, http.StatusOK, `{"map":{
		"id":9,"name":"Island","width":20,"length":30,
		"terrains":[{"tile_id":7,"x":2,"y":3,"type":"water","walkable":false,"set_x":4,"set_y":5}]
	}}`)
}

func TestGetMapRejectsInvalidID(t *testing.T) {
	for _, id := range []string{"abc", "-1", "1.5", "4294967296"} {
		t.Run(id, func(t *testing.T) {
			response := performControllerRequest(http.MethodGet, "/game/map/:id", "/game/map/"+id, "", GetMap)
			assertControllerError(t, response, http.StatusBadRequest, "invalid map_id")
		})
	}
}

func TestGetMapReturnsNotFoundForMissingMap(t *testing.T) {
	newControllerTestCache(t)
	newMapControllerTestDB(t)
	response := performControllerRequest(http.MethodGet, "/game/map/:id", "/game/map/99", "", GetMap)
	assertControllerError(t, response, http.StatusNotFound, "map not found")
}

func TestGetMapReturnsDatabaseFailure(t *testing.T) {
	newControllerTestCache(t)
	db := newMapControllerTestDB(t)
	execControllerSQL(t, db, `DROP TABLE maps`)
	response := performControllerRequest(http.MethodGet, "/game/map/:id", "/game/map/99", "", GetMap)
	assertControllerError(t, response, http.StatusInternalServerError, "failed to fetch map, map_id 99")
}

func TestGetTilesReturnsBareArray(t *testing.T) {
	newControllerTestCache(t)
	db := newMapControllerTestDB(t)
	execControllerSQL(t, db, `INSERT INTO tiles (id, type, image_url) VALUES
		(3, 'grass', '/grass.png'), (7, 'water', NULL)`)
	response := performControllerRequest(http.MethodGet, "/game/tiles", "/game/tiles", "", GetTiles)
	assertControllerJSON(t, response, http.StatusOK, `[
		{"id":3,"type":"grass","walkable":false,"image_url":"/grass.png"},
		{"id":7,"type":"water","walkable":false}
	]`)
}

func TestGetTilesReturnsServiceError(t *testing.T) {
	newControllerTestCache(t)
	newControllerTestDB(t)
	response := performControllerRequest(http.MethodGet, "/game/tiles", "/game/tiles", "", GetTiles)
	assertControllerError(t, response, http.StatusInternalServerError, "failed to fetch tiles")
}

func TestMapControllersReturnCachedResponses(t *testing.T) {
	for _, tc := range []struct {
		name, key, value, route, target, want string
		handler                               gin.HandlerFunc
	}{
		{"maps", "v4:maps:all:ordered", `[{"id":9,"name":"Island","width":20,"length":30,"terrains":[]}]`,
			"/maps", "/maps", `{"maps":[{"id":9,"name":"Island","width":20,"length":30,"terrains":[]}]}`, GetMaps},
		{"map", "v4:map:9:ordered", `{"id":9,"name":"Island","width":20,"length":30,"terrains":[]}`,
			"/game/map/:id", "/game/map/9", `{"map":{"id":9,"name":"Island","width":20,"length":30,"terrains":[]}}`, GetMap},
		{"tiles", "v4:tiles:all", `[{"id":7,"type":"grass","walkable":true}]`,
			"/game/tiles", "/game/tiles", `[{"id":7,"type":"grass","walkable":true}]`, GetTiles},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cache := newControllerTestCache(t)
			cache.Set(tc.key, tc.value)
			newControllerTestDB(t)
			response := performControllerRequest(http.MethodGet, tc.route, tc.target, "", tc.handler)
			assertControllerJSON(t, response, http.StatusOK, tc.want)
		})
	}
}
