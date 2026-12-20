package source

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func jsonNumber(text string) json.Number { return json.Number(text) }

func written(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	require.NoError(t, err)
	return string(data)
}
