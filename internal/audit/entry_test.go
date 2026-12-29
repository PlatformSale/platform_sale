package audit_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/audit"
)

func TestChangesMarshalJSON(t *testing.T) {
	t.Parallel()

	t.Run("empty normalizes to object", func(t *testing.T) {
		t.Parallel()

		raw, err := json.Marshal(struct {
			Changes audit.Changes `json:"changes"`
		}{})
		require.NoError(t, err)
		assert.JSONEq(t, `{"changes":{}}`, string(raw))
	})

	t.Run("raw object is emitted directly", func(t *testing.T) {
		t.Parallel()

		raw, err := json.Marshal(struct {
			Changes audit.Changes `json:"changes"`
		}{Changes: audit.Changes(`{"name":[null,"Acme"]}`)})
		require.NoError(t, err)
		assert.JSONEq(t, `{"changes":{"name":[null,"Acme"]}}`, string(raw))
	})

	t.Run("invalid json is rejected", func(t *testing.T) {
		t.Parallel()

		_, err := json.Marshal(audit.Changes(`not-json`))
		require.Error(t, err)
	})

	t.Run("unmarshal", func(t *testing.T) {
		t.Parallel()

		var changes audit.Changes
		require.NoError(t, json.Unmarshal([]byte(`{"name":["A","B"]}`), &changes))
		assert.JSONEq(t, `{"name":["A","B"]}`, string(changes))
	})

	t.Run("normalize changes", func(t *testing.T) {
		t.Parallel()

		assert.JSONEq(t, `{}`, string(audit.NormalizeChanges(nil)))
		assert.JSONEq(t, `{}`, string(audit.NormalizeChanges([]byte{})))
		assert.JSONEq(t, `{"a":1}`, string(audit.NormalizeChanges([]byte(`{"a":1}`))))
	})
}

func TestEntryValidate(t *testing.T) {
	t.Parallel()

	valid := audit.Entry{
		CompanyID:      uuid.New(),
		Actor:          audit.UserActor(uuid.New()),
		RootEntityType: "customer",
		RootEntityID:   uuid.New(),
		EntityType:     "customer",
		EntityID:       uuid.New(),
		Action:         "customer.created",
		Changes:        audit.Changes(`{"name":[null,"Acme"]}`),
		CreatedAt:      time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC),
	}

	t.Run("valid", func(t *testing.T) {
		t.Parallel()

		entry := valid
		require.NoError(t, entry.Validate())
		entry.Changes = nil
		require.NoError(t, entry.Validate())
	})

	t.Run("invalid fields", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name   string
			mutate func(e *audit.Entry)
		}{
			{name: "missing company id", mutate: func(e *audit.Entry) { e.CompanyID = uuid.Nil }},
			{name: "missing root entity type", mutate: func(e *audit.Entry) { e.RootEntityType = "" }},
			{name: "missing root entity id", mutate: func(e *audit.Entry) { e.RootEntityID = uuid.Nil }},
			{name: "missing entity type", mutate: func(e *audit.Entry) { e.EntityType = "" }},
			{name: "missing entity id", mutate: func(e *audit.Entry) { e.EntityID = uuid.Nil }},
			{name: "missing action", mutate: func(e *audit.Entry) { e.Action = "" }},
			{name: "missing created at", mutate: func(e *audit.Entry) { e.CreatedAt = time.Time{} }},
			{name: "changes not object", mutate: func(e *audit.Entry) { e.Changes = audit.Changes(`["a"]`) }},
			{name: "changes null", mutate: func(e *audit.Entry) { e.Changes = audit.Changes(`null`) }},
			{name: "invalid changes json", mutate: func(e *audit.Entry) { e.Changes = audit.Changes(`not-json`) }},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				entry := valid
				tc.mutate(&entry)
				err := entry.Validate()
				require.Error(t, err)
				assert.ErrorIs(t, err, audit.ErrInvalidEntry)
			})
		}

		entry := valid
		entry.Actor = audit.Actor{Type: "robot", ID: "1"}
		err := entry.Validate()
		require.Error(t, err)
		assert.ErrorIs(t, err, audit.ErrInvalidActor)
	})
}

func TestFilterValidate(t *testing.T) {
	t.Parallel()

	valid := audit.EntityRef{Type: "customer", ID: uuid.New()}

	t.Run("empty filter is valid", func(t *testing.T) {
		t.Parallel()

		require.NoError(t, audit.Filter{}.Validate())
	})

	t.Run("root and entity pairs are valid", func(t *testing.T) {
		t.Parallel()

		require.NoError(t, audit.Filter{
			Root:   &valid,
			Entity: &audit.EntityRef{Type: "bank_account", ID: uuid.New()},
		}.Validate())
	})

	t.Run("invalid pairs", func(t *testing.T) {
		t.Parallel()

		cases := []audit.EntityRef{
			{Type: "", ID: uuid.New()},
			{Type: "customer", ID: uuid.Nil},
		}
		for _, ref := range cases {
			err := audit.Filter{Root: &ref}.Validate()
			require.Error(t, err)
			assert.ErrorIs(t, err, audit.ErrInvalidFilter)

			err = audit.Filter{Entity: &ref}.Validate()
			require.Error(t, err)
			assert.ErrorIs(t, err, audit.ErrInvalidFilter)
		}
	})
}
