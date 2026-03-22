package model

import "time"

// LinkLookup is the minimal shape needed on the redirect path.
type LinkLookup struct {
	ID          int64
	ShortCode   string
	OriginalURL string
	ExpiresAt   *time.Time
	IsActive    bool
}

type Link struct {
	ID            int64
	ShortCode     string
	OriginalURL   string
	NormalizedURL string
	URLHash       []byte
	CreatedAt     time.Time
	ExpiresAt     *time.Time
	IsActive      bool
	CustomAlias   bool
}

type CreateLinkInput struct {
	OriginalURL string     `json:"original_url"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	CustomAlias *string    `json:"custom_alias,omitempty"`
}

type CreateLinkResult struct {
	ShortCode   string     `json:"short_code"`
	ShortURL    string     `json:"short_url"`
	OriginalURL string     `json:"original_url"`
	CreatedAt   time.Time  `json:"created_at"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}
