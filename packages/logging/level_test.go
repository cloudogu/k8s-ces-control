package logging

import (
	"testing"

	pbLogging "github.com/cloudogu/ces-control-api/generated/logging"
	"github.com/cloudogu/k8s-ces-control/packages/doguinteraction"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateLogLevelFromProto(t *testing.T) {
	tests := []struct {
		input    pbLogging.LogLevel
		expected doguinteraction.LogLevel
	}{
		{pbLogging.LogLevel_DEBUG, doguinteraction.LevelDebug},
		{pbLogging.LogLevel_INFO, doguinteraction.LevelInfo},
		{pbLogging.LogLevel_WARN, doguinteraction.LevelWarn},
		{pbLogging.LogLevel_ERROR, doguinteraction.LevelErrorUnspecified},
	}
	for _, tt := range tests {
		t.Run("should map "+tt.input.String(), func(t *testing.T) {
			// when
			actual, err := CreateLogLevelFromProto(tt.input)

			// then
			require.NoError(t, err)
			assert.Equal(t, tt.expected, actual)
		})
	}

	t.Run("should return error for unknown log level", func(t *testing.T) {
		// when
		_, err := CreateLogLevelFromProto(100)

		// then
		require.Error(t, err)
		assert.ErrorContains(t, err, "unknown log level")
	})
}
