package dto

// Upgrade deadlines and server time are Unix milliseconds.
type BuildingUpgrade struct {
	Level      uint  `json:"level"`
	FinishesAt int64 `json:"finishes_at"`
	ServerTime int64 `json:"server_time"`
}

type PlayerBuilding struct {
	Upgrade                   *BuildingUpgrade           `json:"upgrade,omitempty"`
	ID                        uint                       `json:"id"`
	Building                  *Building                  `json:"building"`
	BuildingLevel             uint                       `json:"level"`
	X                         int                        `json:"x"`
	Y                         int                        `json:"y"`
	BuildingCurrentProduction *BuildingCurrentProduction `json:"building_current_production"`
}
