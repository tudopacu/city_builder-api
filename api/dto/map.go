package dto

type MapSummary struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

type AtlasMarker struct {
	ID             uint    `json:"id"`
	Name           string  `json:"name"`
	AtlasLongitude float64 `json:"atlas_longitude"`
	AtlasLatitude  float64 `json:"atlas_latitude"`
	IconURL        *string `json:"icon_url,omitempty"`
}

type Map struct {
	ID       uint      `json:"id"`
	Name     string    `json:"name"`
	ImageURL *string   `json:"image_url,omitempty"`
	Width    int       `json:"width"`
	Length   int       `json:"length"`
	Terrains []Terrain `json:"terrains"`
}

// ContinentAccess describes a gated continent on the World Map. Africa is always open.
type ContinentAccess struct {
	Continent   string `json:"continent"`
	RequiredAge string `json:"required_age"`
	Unlocked    bool   `json:"unlocked"`
}
