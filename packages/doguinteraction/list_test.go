package doguinteraction

import (
	"fmt"
	"testing"

	cloudoguerrors "github.com/cloudogu/ces-commons-lib/errors"

	"github.com/cloudogu/cesapp-lib/core"
	"github.com/cloudogu/k8s-dogu-lib/v3/api/v3beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const grafanaDescriptor = `{
	"DoguNamespace": "official",
	"Name": "grafana",
	"Version": "1.4.0",
	"DisplayName": "Grafana",
	"Description": "Dashboards",
	"Categories": ["Monitoring", "Administration Apps"],
	"Tags": ["monitoring"]
}`

func v2DoguCR(name string) v3beta1.Dogu {
	return v3beta1.Dogu{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec:       v3beta1.DoguSpec{Name: name, DoguNamespace: "official", DoguApiVersion: v3beta1.DoguApiVersionV2},
	}
}

func v3DoguCR(name, specVersion, installedVersion, appVersion, descriptor string) v3beta1.Dogu {
	return v3beta1.Dogu{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec:       v3beta1.DoguSpec{Name: name, DoguNamespace: "official", Version: specVersion, DoguApiVersion: v3beta1.DoguApiVersionV3},
		Status:     v3beta1.DoguStatus{InstalledVersion: installedVersion, AppVersion: appVersion, Descriptor: descriptor},
	}
}

func TestInteractor_List(t *testing.T) {
	t.Run("should list v2 dogus and V3 dogus in mixed operation", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&v3beta1.DoguList{Items: []v3beta1.Dogu{
			v2DoguCR("redmine"),
			v3DoguCR("grafana", "1.3.0", "1.4.0", "12.1.0", grafanaDescriptor),
		}}, nil)
		registryMock := newMockLocalDoguRegistry(t)
		registryMock.EXPECT().GetCurrent(testCtx, "redmine").Return(&core.Dogu{
			Name: "official/redmine", DisplayName: "Redmine", Version: "5.1.3-1", Description: "Project management", Tags: []string{"warp"}, Category: "Development Apps",
		}, nil)
		sut := &Interactor{doguClient: doguClientMock, localDoguRegistry: registryMock}

		// when
		dogus, err := sut.List(testCtx)

		// then
		require.NoError(t, err)
		assert.Equal(t, []Dogu{
			{Name: "redmine", DisplayName: "Redmine", Version: "5.1.3-1", Description: "Project management", Tags: []string{"warp"}, Category: "Development Apps", DoguApiVersion: DoguApiVersionV2, HasMetadata: true},
			{Name: "grafana", DisplayName: "Grafana", Version: "1.4.0", AppVersion: "12.1.0", Description: "Dashboards", Tags: []string{"monitoring", "warp"}, Category: "Monitoring", DoguApiVersion: DoguApiVersionV3, HasMetadata: true},
		}, dogus)
	})

	t.Run("should list only v2 dogus unchanged", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&v3beta1.DoguList{Items: []v3beta1.Dogu{
			v2DoguCR("redmine"),
			v2DoguCR("ldap"),
		}}, nil)
		registryMock := newMockLocalDoguRegistry(t)
		registryMock.EXPECT().GetCurrent(testCtx, "redmine").Return(&core.Dogu{
			Name: "official/redmine", DisplayName: "Redmine", Version: "5.1.3-1", Description: "Project management", Tags: []string{"warp"}, Category: "Development Apps",
		}, nil)
		registryMock.EXPECT().GetCurrent(testCtx, "ldap").Return(&core.Dogu{
			Name: "official/ldap", DisplayName: "OpenLDAP", Version: "2.6.7-3", Description: "Directory",
		}, nil)
		sut := &Interactor{doguClient: doguClientMock, localDoguRegistry: registryMock}

		// when
		dogus, err := sut.List(testCtx)

		// then
		require.NoError(t, err)
		assert.Equal(t, []Dogu{
			{Name: "redmine", DisplayName: "Redmine", Version: "5.1.3-1", Description: "Project management", Tags: []string{"warp"}, Category: "Development Apps", DoguApiVersion: DoguApiVersionV2, HasMetadata: true},
			{Name: "ldap", DisplayName: "OpenLDAP", Version: "2.6.7-3", Description: "Directory", DoguApiVersion: DoguApiVersionV2, HasMetadata: true},
		}, dogus)
	})

	t.Run("should skip a v2 dogu without entry in the local dogu registry", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&v3beta1.DoguList{Items: []v3beta1.Dogu{
			v2DoguCR("installing"),
			v2DoguCR("ldap"),
		}}, nil)
		registryMock := newMockLocalDoguRegistry(t)
		registryMock.EXPECT().GetCurrent(testCtx, "installing").Return(nil, fmt.Errorf("wrapped: %w", cloudoguerrors.NewNotFoundError(assert.AnError)))
		registryMock.EXPECT().GetCurrent(testCtx, "ldap").Return(&core.Dogu{Name: "official/ldap", DisplayName: "OpenLDAP", Version: "2.6.7-3"}, nil)
		sut := &Interactor{doguClient: doguClientMock, localDoguRegistry: registryMock}

		// when
		dogus, err := sut.List(testCtx)

		// then
		require.NoError(t, err)
		assert.Equal(t, []Dogu{
			{Name: "ldap", DisplayName: "OpenLDAP", Version: "2.6.7-3", DoguApiVersion: DoguApiVersionV2, HasMetadata: true},
		}, dogus)
	})

	t.Run("should return error if the local dogu registry fails for another reason", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&v3beta1.DoguList{Items: []v3beta1.Dogu{
			v2DoguCR("ldap"),
		}}, nil)
		registryMock := newMockLocalDoguRegistry(t)
		registryMock.EXPECT().GetCurrent(testCtx, "ldap").Return(nil, assert.AnError)
		sut := &Interactor{doguClient: doguClientMock, localDoguRegistry: registryMock}

		// when
		_, err := sut.List(testCtx)

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "ldap")
	})

	for _, tc := range []struct{ name, descriptor string }{
		{"without dogu descriptor", ""},
		{"with unparsable dogu descriptor", "{not json"},
	} {
		t.Run("should list a V3 dogu "+tc.name+" by its name with tag warp", func(t *testing.T) {
			// given
			doguClientMock := newMockDoguClient(t)
			doguClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&v3beta1.DoguList{Items: []v3beta1.Dogu{
				v3DoguCR("grafana", "1.3.0", "1.4.0", "12.1.0", tc.descriptor),
			}}, nil)
			sut := &Interactor{doguClient: doguClientMock}

			// when
			dogus, err := sut.List(testCtx)

			// then
			require.NoError(t, err)
			assert.Equal(t, []Dogu{
				{Name: "grafana", DisplayName: "grafana", Version: "1.4.0", AppVersion: "12.1.0", Tags: []string{"warp"}, DoguApiVersion: DoguApiVersionV3},
			}, dogus)
		})
	}

	t.Run("should list a V3 dogu without app version with an empty app version", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&v3beta1.DoguList{Items: []v3beta1.Dogu{
			v3DoguCR("grafana", "1.3.0", "1.4.0", "", grafanaDescriptor),
		}}, nil)
		sut := &Interactor{doguClient: doguClientMock}

		// when
		dogus, err := sut.List(testCtx)

		// then
		require.NoError(t, err)
		assert.Equal(t, []Dogu{
			{Name: "grafana", DisplayName: "Grafana", Version: "1.4.0", AppVersion: "", Description: "Dashboards", Tags: []string{"monitoring", "warp"}, Category: "Monitoring", DoguApiVersion: DoguApiVersionV3, HasMetadata: true},
		}, dogus)
	})

	t.Run("should not duplicate tag warp of a V3 dogu", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&v3beta1.DoguList{Items: []v3beta1.Dogu{
			v3DoguCR("grafana", "1.3.0", "1.4.0", "12.1.0", `{"Name": "grafana", "DisplayName": "Grafana", "Tags": ["warp", "monitoring"]}`),
		}}, nil)
		sut := &Interactor{doguClient: doguClientMock}

		// when
		dogus, err := sut.List(testCtx)

		// then
		require.NoError(t, err)
		require.Len(t, dogus, 1)
		assert.Equal(t, []string{"warp", "monitoring"}, dogus[0].Tags)
	})

	t.Run("should fall back to the spec version and an empty category for a V3 dogu", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&v3beta1.DoguList{Items: []v3beta1.Dogu{
			v3DoguCR("grafana", "1.3.0", "", "", `{"Name": "grafana", "DisplayName": "Grafana", "Categories": []}`),
		}}, nil)
		sut := &Interactor{doguClient: doguClientMock}

		// when
		dogus, err := sut.List(testCtx)

		// then
		require.NoError(t, err)
		assert.Equal(t, []Dogu{
			{Name: "grafana", DisplayName: "Grafana", Version: "1.3.0", Tags: []string{"warp"}, DoguApiVersion: DoguApiVersionV3, HasMetadata: true},
		}, dogus)
	})

	t.Run("should use the name as display name of a V3 dogu whose descriptor has no display name", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&v3beta1.DoguList{Items: []v3beta1.Dogu{
			v3DoguCR("nexus", "1.0.0", "1.0.0", "3.70.1", `{"Name": "nexus", "DisplayName": "", "Description": "Repository Manager", "Categories": ["Development Apps"]}`),
		}}, nil)
		sut := &Interactor{doguClient: doguClientMock}

		// when
		dogus, err := sut.List(testCtx)

		// then
		require.NoError(t, err)
		assert.Equal(t, []Dogu{
			{Name: "nexus", DisplayName: "nexus", Description: "Repository Manager", Version: "1.0.0", AppVersion: "3.70.1", Tags: []string{"warp"}, Category: "Development Apps", DoguApiVersion: DoguApiVersionV3, HasMetadata: true},
		}, dogus)
	})

	t.Run("should return error if the dogu CRs cannot be listed", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(nil, assert.AnError)
		sut := &Interactor{doguClient: doguClientMock}

		// when
		_, err := sut.List(testCtx)

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
	})
}
