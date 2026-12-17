package doguinteraction

import (
	"testing"

	"github.com/cloudogu/cesapp-lib/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInteractor_List(t *testing.T) {
	t.Run("should list the dogus of the local dogu registry", func(t *testing.T) {
		// given
		registryMock := newMockLocalDoguRegistry(t)
		registryMock.EXPECT().GetCurrentOfAll(testCtx).Return([]*core.Dogu{
			{Name: "official/redmine", DisplayName: "Redmine", Version: "5.1.3-1", Description: "Project management", Tags: []string{"warp"}, Category: "Development Apps"},
			{Name: "official/ldap", DisplayName: "OpenLDAP", Version: "2.6.7-3", Description: "Directory"},
		}, nil)
		sut := &Interactor{localDoguRegistry: registryMock}

		// when
		dogus, err := sut.List(testCtx)

		// then
		require.NoError(t, err)
		assert.Equal(t, []Dogu{
			{Name: "redmine", DisplayName: "Redmine", Version: "5.1.3-1", Description: "Project management", Tags: []string{"warp"}, Category: "Development Apps"},
			{Name: "ldap", DisplayName: "OpenLDAP", Version: "2.6.7-3", Description: "Directory"},
		}, dogus)
	})

	t.Run("should return error if the local dogu registry cannot be read", func(t *testing.T) {
		// given
		registryMock := newMockLocalDoguRegistry(t)
		registryMock.EXPECT().GetCurrentOfAll(testCtx).Return(nil, assert.AnError)
		sut := &Interactor{localDoguRegistry: registryMock}

		// when
		_, err := sut.List(testCtx)

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
	})
}
