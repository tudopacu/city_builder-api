package dto

type Item struct {
	ID          uint    `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	Type        string  `json:"type"`
	ImageURL     *string `json:"image_url,omitempty"`
	IsTradeable bool    `json:"is_tradeable"`
}
