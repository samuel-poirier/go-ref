package queries

import (
	"context"
	"database/sql"
	"errors"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	"github.com/samuel-poirier/go-ref/consumer/internal/repository"
)

type FindProcessedItemByIDQuery struct {
	ID uuid.UUID `validate:"required"`
}

func (h handler) FindProcessedItemByID(ctx context.Context, q FindProcessedItemByIDQuery) (*repository.ProcessedItem, error) {
	v := validator.New()
	err := v.Struct(q)
	if err != nil {
		return nil, err
	}

	item, err := h.repo.FindProcessedItemById(ctx, q.ID)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return &item, nil
}
