package audit

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/user"
)

const systemActorLabel = "System"

type UserGetter interface {
	ListByCompanyAndIDs(ctx context.Context, companyID uuid.UUID, ids []uuid.UUID) ([]user.User, error)
}

type APIKeyGetter interface {
	ListNamesByCompanyAndIDs(ctx context.Context, companyID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

type ActorLabelResolver interface {
	Resolve(ctx context.Context, companyID uuid.UUID, actors []Actor) (map[Actor]*string, error)
}

type LabelResolver struct {
	users   UserGetter
	apiKeys APIKeyGetter
}

func NewLabelResolver(users UserGetter, apiKeys APIKeyGetter) (*LabelResolver, error) {
	if users == nil {
		return nil, errors.New("user getter is required")
	}
	if apiKeys == nil {
		return nil, errors.New("api key getter is required")
	}

	return &LabelResolver{users: users, apiKeys: apiKeys}, nil
}

func (r *LabelResolver) Resolve(ctx context.Context, companyID uuid.UUID, actors []Actor) (map[Actor]*string, error) {
	labels := make(map[Actor]*string, len(actors))
	userIDs := make([]uuid.UUID, 0)
	seenUserIDs := make(map[uuid.UUID]struct{})
	apiKeyIDs := make([]uuid.UUID, 0)
	seenAPIKeyIDs := make(map[uuid.UUID]struct{})

	for _, actor := range actors {
		if _, ok := labels[actor]; ok {
			continue
		}

		switch actor.Type {
		case ActorTypeSystem:
			label := systemActorLabel
			labels[actor] = &label
		case ActorTypeUser:
			labels[actor] = nil
			id, err := uuid.Parse(actor.ID)
			if err != nil || id == uuid.Nil {
				continue
			}
			if _, ok := seenUserIDs[id]; !ok {
				seenUserIDs[id] = struct{}{}
				userIDs = append(userIDs, id)
			}
		case ActorTypeAPIKey:
			labels[actor] = nil
			id, err := uuid.Parse(actor.ID)
			if err != nil || id == uuid.Nil {
				continue
			}
			if _, ok := seenAPIKeyIDs[id]; !ok {
				seenAPIKeyIDs[id] = struct{}{}
				apiKeyIDs = append(apiKeyIDs, id)
			}
		default:
			labels[actor] = nil
		}
	}

	if len(userIDs) > 0 {
		found, err := r.users.ListByCompanyAndIDs(ctx, companyID, userIDs)
		if err != nil {
			return nil, fmt.Errorf("resolve user labels: %w", err)
		}

		emails := make(map[uuid.UUID]string, len(found))
		for _, u := range found {
			emails[u.ID] = u.Email
		}

		for actor := range labels {
			if actor.Type != ActorTypeUser {
				continue
			}

			id, err := uuid.Parse(actor.ID)
			if err != nil {
				continue
			}
			email, ok := emails[id]
			if !ok {
				continue
			}
			label := email
			labels[actor] = &label
		}
	}

	if len(apiKeyIDs) > 0 {
		names, err := r.apiKeys.ListNamesByCompanyAndIDs(ctx, companyID, apiKeyIDs)
		if err != nil {
			return nil, fmt.Errorf("resolve api key labels: %w", err)
		}

		for actor := range labels {
			if actor.Type != ActorTypeAPIKey {
				continue
			}

			id, err := uuid.Parse(actor.ID)
			if err != nil {
				continue
			}
			name, ok := names[id]
			if !ok {
				continue
			}
			label := name
			labels[actor] = &label
		}
	}

	return labels, nil
}
