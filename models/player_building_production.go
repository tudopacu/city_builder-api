package models

import "time"

type PlayerBuildingProduction struct {
	ID                   int64      `gorm:"primaryKey"`
	PlayerID             uint       `gorm:"not null"`
	PlayerBuildingID     uint       `gorm:"not null"`
	BuildingProductionID uint       `gorm:"not null"`
	OutputQuantity       *int       `gorm:"default:null"`
	EndTime              time.Time  `gorm:"not null"`
	Status               string     `gorm:"type:ENUM('PENDING','DONE','COLLECTED');not null;default:'PENDING'"`
	CreatedAt            time.Time  `gorm:"autoCreateTime"`
	UpdatedAt            *time.Time `gorm:"autoUpdateTime"`

	BuildingProduction BuildingProduction `gorm:"foreignKey:BuildingProductionID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
}

// Jobs started before level-specific yields use the original recipe quantity.
func (p PlayerBuildingProduction) Quantity() int {
	if p.OutputQuantity != nil {
		return *p.OutputQuantity
	}
	return p.BuildingProduction.Quantity
}

func (PlayerBuildingProduction) TableName() string {
	return "player_building_productions"
}
