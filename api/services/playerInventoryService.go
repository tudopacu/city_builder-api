package services

import (
	"API/api/dto"
	"API/database"
	"API/models"
	"fmt"
	"log"
)

func GetPlayerInventories(playerID, mapID uint) ([]dto.PlayerInventory, int, int, error) {
	var inventories []models.PlayerInventory

	if err := database.DB.
		Preload("InventoryItems").
		Preload("InventoryItems.Item").
		Find(&inventories, "player_id = ? AND map_id = ?", playerID, mapID).
		Error; err != nil {

		log.Default().Printf("failed to fetch player inventories for player_id %d: %s", playerID, err)
		return []dto.PlayerInventory{}, 0, 0, fmt.Errorf("failed to fetch player inventories for player_id %d", playerID)
	}

	inventoryDTOs := make([]dto.PlayerInventory, 0, len(inventories))
	for _, inventory := range inventories {
		inventoryDTOs = append(inventoryDTOs, inventory.ToDTO())
	}

	totalQuantity, totalCapacity := CalculateTotalInventoryStats(inventoryDTOs)

	return inventoryDTOs, totalQuantity, totalCapacity, nil
}

func totalInventoryQuantity(items []models.PlayerInventoryItem) int {
	total := 0
	for _, item := range items {
		total += item.Quantity
	}
	return total
}

func CalculateTotalInventoryStats(inventories []dto.PlayerInventory) (totalQuantity int, totalCapacity int) {
	for _, inventory := range inventories {
		totalCapacity += inventory.Capacity
		for _, item := range inventory.Items {
			totalQuantity += item.Quantity
		}
	}
	return totalQuantity, totalCapacity
}
