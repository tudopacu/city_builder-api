package dto

type ResearchAge struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

type ResearchCost struct {
	ItemID   uint   `json:"item_id"`
	ItemName string `json:"item_name"`
	Quantity int    `json:"quantity"`
}

type ResearchNode struct {
	ID              uint           `json:"id"`
	Name            string         `json:"name"`
	AgeID           uint           `json:"age_id"`
	ParentID        *uint          `json:"parent_id"`
	IsFinal         bool           `json:"is_final"`
	Reward          string         `json:"reward"`
	Costs           []ResearchCost `json:"costs" gorm:"-"`
	CostItemID      uint           `json:"cost_item_id"`
	CostName        string         `json:"cost_name"`
	CostQuantity    int            `json:"cost_quantity"`
	DurationSeconds int            `json:"duration_seconds"`
	Status          string         `json:"status"`
	FinishesAt      *int64         `json:"finishes_at,omitempty"`
}

type UnlockedLevel struct {
	DurationSeconds uint           `json:"duration_seconds"`
	Costs           []ResearchCost `gorm:"-" json:"costs,omitempty"`
	Outputs         map[uint]int   `gorm:"-" json:"outputs"`
	ID              uint           `json:"id"`
	BuildingID      uint           `json:"building_id"`
	Level           uint           `json:"level"`
}

type ResearchTree struct {
	AgeID      uint            `json:"age_id"`
	ServerTime int64           `json:"server_time"`
	Ages       []ResearchAge   `json:"ages"`
	Nodes      []ResearchNode  `json:"nodes"`
	Levels     []UnlockedLevel `json:"levels"`
	Items      []uint          `json:"items"`
	Stock      map[uint]int    `json:"stock"`
}
