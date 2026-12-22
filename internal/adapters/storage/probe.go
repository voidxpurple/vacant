package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"vacant/internal/app"
)

const probeName = "storage"

var _ app.Probe = (*Probe)(nil)

type Probe struct {
	db *sql.DB
}

func NewProbe(db *sql.DB) *Probe {
	return &Probe{db: db}
}

func (p *Probe) Name() string { return probeName }

func (p *Probe) Check(ctx context.Context) error {
	if p.db == nil {
		return errors.New("storage probe: database is nil")
	}
	if err := p.db.PingContext(ctx); err != nil {
		return fmt.Errorf("storage probe: %w", err)
	}
	return nil
}
