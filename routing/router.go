package routing

import (
	"API/api/controllers"
	"API/authentication"
	"log"
	"os"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func InitRouter() {
	r := newRouter()
	addr := ":8081"
	log.Printf("listening on %s", addr)
	if err := r.Run(addr); err != nil {
		return
	}
}

func newRouter() *gin.Engine {
	s := &authentication.Server{}
	r := gin.Default()

	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{os.Getenv("GAME_URL"), os.Getenv("SITE_URL")},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	auth := r.Group("/").Use(s.AuthMiddleware())
	auth.GET("/maps", controllers.GetMaps)
	auth.GET("/maps/continents", controllers.GetContinentAccess)
	auth.GET("/maps/atlas", controllers.GetAtlasMarkers)
	auth.GET("/maps/first", controllers.GetFirstMap)

	game := r.Group("/game").Use(s.AuthMiddleware())

	// Player-scoped routes act on the player in the auth token, never on an ID
	// from the URL or body.
	game.GET("/research", controllers.GetResearch)
	game.POST("/research/:research_id", controllers.StartResearch)
	game.POST("/upgrade_building/:player_building_id/:level_id", controllers.UpgradeBuilding)
	game.GET("/get_player", controllers.GetPlayer)
	game.GET("/get_player_buildings/:map_id", controllers.GetPlayerBuildings)
	game.GET("/get_player_inventories/:map_id", controllers.GetPlayerInventories)
	game.GET("/get_player_population/:map_id", controllers.GetPlayerPopulation)
	game.POST("/add_building", controllers.AddPlayerBuilding)
	game.DELETE("/remove_player_building/:player_building_id", controllers.DeletePlayerBuilding)
	game.POST("/start_production/:player_building_id/:building_production_id", controllers.StartBuildingProduction)
	game.PUT("/collect_production/:player_building_id/:building_production_id", controllers.CollectBuildingProduction)

	game.GET("/map/:id", controllers.GetMap)
	game.GET("/tiles", controllers.GetTiles)
	game.GET("/buildings", controllers.GetBuildings)
	game.GET("/items", controllers.GetItems)
	game.GET("/roads/:map_id", controllers.GetRoads)
	game.GET("/current_timestamp", controllers.GetCurrentTimestamp)

	r.POST("/register", controllers.HandleRegister)
	r.POST("/login", controllers.HandleLogin)
	r.POST("/logout", controllers.HandleLogout)

	r.GET("/news", controllers.GetNews)

	return r
}
