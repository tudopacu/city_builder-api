package dto

type BuildingCost struct {
	ItemID   uint   `json:"item_id"`
	ItemName string `json:"item_name"`
	Quantity int    `json:"quantity"`
}

type BuildingProductionItem struct {
	BuildingProductionID  uint   `json:"building_production_id"`
	ItemID                uint   `json:"item_id"`
	ItemName              string `json:"item_name"`
	Quantity              int    `json:"quantity"`
	ProductionTimeSeconds int    `json:"production_time_seconds"`
}

type BuildingLevelImage struct {
	Level    uint   `json:"level"`
	ImageURL string `json:"image_url"`
}

type BuildingWithDetails struct {
	LevelImages        []BuildingLevelImage     `json:"level_images,omitempty"`
	ID                 uint                     `json:"id"`
	Name               string                   `json:"name"`
	ImageURL           *string                  `json:"image_url,omitempty"`
	Description        string                   `json:"description"`
	Width              int                      `json:"width"`
	Length             int                      `json:"length"`
	BuildingCategory   string                   `json:"building_category"`
	PopulationCapacity int                      `json:"population_capacity"`
	PopulationCost     int                      `json:"population_cost"`
	Costs              []BuildingCost           `json:"costs"`
	Productions        []BuildingProductionItem `json:"productions"`
}
