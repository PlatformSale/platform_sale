package audit

import (
	"fmt"
	"strconv"

	"github.com/google/uuid"
)

type ActorType string

const (
	ActorTypeUser   ActorType = "user"
	ActorTypeAPIKey ActorType = "api_key"
	ActorTypeJob    ActorType = "job"
	ActorTypeSystem ActorType = "system"
)

type Actor struct {
	Type ActorType
	ID   string
}

func UserActor(id uuid.UUID) Actor {
	return Actor{Type: ActorTypeUser, ID: id.String()}
}

func APIKeyActor(id uuid.UUID) Actor {
	return Actor{Type: ActorTypeAPIKey, ID: id.String()}
}

func JobActor(id int64) Actor {
	return Actor{Type: ActorTypeJob, ID: strconv.FormatInt(id, 10)}
}

func SystemActor() Actor {
	return Actor{Type: ActorTypeSystem}
}

func (a Actor) Validate() error {
	switch a.Type {
	case ActorTypeUser, ActorTypeAPIKey:
		if a.ID == "" {
			return fmt.Errorf("%w: actor id is required for %s", ErrInvalidActor, a.Type)
		}
		parsed, err := uuid.Parse(a.ID)
		if err != nil || parsed == uuid.Nil {
			return fmt.Errorf("%w: actor id must be a valid uuid for %s", ErrInvalidActor, a.Type)
		}
	case ActorTypeJob:
		if a.ID == "" {
			return fmt.Errorf("%w: actor id is required for %s", ErrInvalidActor, a.Type)
		}
		if _, err := strconv.ParseInt(a.ID, 10, 64); err != nil {
			return fmt.Errorf("%w: actor id must be an integer for %s", ErrInvalidActor, a.Type)
		}
	case ActorTypeSystem:
		if a.ID != "" {
			return fmt.Errorf("%w: system actor must not have an id", ErrInvalidActor)
		}
	default:
		return fmt.Errorf("%w: unknown actor type %q", ErrInvalidActor, a.Type)
	}

	return nil
}
