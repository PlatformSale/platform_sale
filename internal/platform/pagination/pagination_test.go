package pagination_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/platform/pagination"
)

func TestValidate(t *testing.T) {
	t.Parallel()

	require.NoError(t, pagination.Validate(1, 0))
	require.NoError(t, pagination.Validate(math.MaxInt32, math.MaxInt32))

	invalid := []struct {
		limit  int
		offset int
	}{
		{limit: 0, offset: 0},
		{limit: -1, offset: 0},
		{limit: 1, offset: -1},
		{limit: math.MaxInt32 + 1, offset: 0},
		{limit: 1, offset: math.MaxInt32 + 1},
	}

	for _, tc := range invalid {
		err := pagination.Validate(tc.limit, tc.offset)
		require.ErrorIs(t, err, pagination.ErrInvalid, "limit %d offset %d", tc.limit, tc.offset)
	}
}
