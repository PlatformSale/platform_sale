package audit

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/platform/pagination"
)

type Repository interface {
	Create(ctx context.Context, e *Entry) (*Entry, error)
	List(ctx context.Context, companyID uuid.UUID, filter Filter, limit, offset int) ([]Entry, error)
	Count(ctx context.Context, companyID uuid.UUID, filter Filter) (int64, error)
}

type LabeledEntry struct {
	Entry
	ActorLabel *string
}

type ListResult struct {
	Entries []LabeledEntry
	Total   int64
}

type Service struct {
	repository Repository
	labels     ActorLabelResolver
}

func NewService(repository Repository, labels ActorLabelResolver) (*Service, error) {
	if repository == nil {
		return nil, errors.New("audit repository is required")
	}
	if labels == nil {
		return nil, errors.New("actor label resolver is required")
	}

	return &Service{
		repository: repository,
		labels:     labels,
	}, nil
}

func (s *Service) List(ctx context.Context, companyID uuid.UUID, filter Filter, limit, offset int) (ListResult, error) {
	if err := filter.Validate(); err != nil {
		return ListResult{}, err
	}
	if err := pagination.Validate(limit, offset); err != nil {
		return ListResult{}, fmt.Errorf("%w: %v", ErrInvalidPagination, err)
	}

	entries, err := s.repository.List(ctx, companyID, filter, limit, offset)
	if err != nil {
		return ListResult{}, err
	}

	total, err := s.repository.Count(ctx, companyID, filter)
	if err != nil {
		return ListResult{}, err
	}

	actors := make([]Actor, 0, len(entries))
	seen := make(map[Actor]struct{}, len(entries))
	for i := range entries {
		actor := entries[i].Actor
		if _, ok := seen[actor]; ok {
			continue
		}
		seen[actor] = struct{}{}
		actors = append(actors, actor)
	}

	labels, err := s.labels.Resolve(ctx, companyID, actors)
	if err != nil {
		return ListResult{}, err
	}

	result := make([]LabeledEntry, 0, len(entries))
	for i := range entries {
		entry := entries[i]
		result = append(result, LabeledEntry{
			Entry:      entry,
			ActorLabel: labels[entry.Actor],
		})
	}

	return ListResult{
		Entries: result,
		Total:   total,
	}, nil
}
