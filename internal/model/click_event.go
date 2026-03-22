package model

import (
	"net/netip"
	"time"

	"github.com/google/uuid"
)

type ClickEvent struct {
	ID          int64
	LinkID      int64
	ClickedAt   time.Time
	IP          *netip.Addr
	UserAgent   *string
	Referer     *string
	CountryCode *string
	RequestID   *uuid.UUID
}

type RedirectResult struct {
	LinkID      int64
	ShortCode   string
	OriginalURL string
}
