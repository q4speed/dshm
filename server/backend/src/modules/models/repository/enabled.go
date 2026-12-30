package repository

import (
	"context"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models/domain"
)

// Enabled runs in the caller's snapshot and never applies console pagination.
func (s Store) Enabled(ctx context.Context) ([]domain.Provider, error) {
	rows, e := s.DB.WithContext(ctx).Raw("SELECT " + columns + " FROM model_providers WHERE enabled ORDER BY id").Rows()
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var items []domain.Provider
	for rows.Next() {
		p, e := read(rows)
		if e != nil {
			return nil, e
		}
		items = append(items, p)
	}
	return items, rows.Err()
}
