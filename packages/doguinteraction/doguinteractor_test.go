package doguinteraction

import (
	"context"
	"testing"

	doguv2 "github.com/cloudogu/k8s-dogu-lib/v3/api/v2"
	"github.com/cloudogu/k8s-dogu-lib/v3/api/v3beta1"
	v3beta1ac "github.com/cloudogu/k8s-dogu-lib/v3/applyconfiguration/api/v3beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var testCtx = context.TODO()

func TestInteractor_RestartDogu(t *testing.T) {
	t.Run("should create a dogu restart", func(t *testing.T) {
		// given
		expectedRestart := &doguv2.DoguRestart{ObjectMeta: metav1.ObjectMeta{GenerateName: "postgresql-"}, Spec: doguv2.DoguRestartSpec{DoguName: "postgresql"}}
		restartClientMock := newMockDoguRestartClient(t)
		restartClientMock.EXPECT().Create(testCtx, expectedRestart, metav1.CreateOptions{}).Return(expectedRestart, nil)
		sut := &Interactor{doguRestartClient: restartClientMock}

		// when
		err := sut.RestartDogu(testCtx, "postgresql")

		// then
		require.NoError(t, err)
	})

	t.Run("should return error on empty dogu name", func(t *testing.T) {
		// given
		sut := &Interactor{}

		// when
		err := sut.RestartDogu(testCtx, "")

		// then
		require.Error(t, err)
		assert.ErrorContains(t, err, "dogu name must not be empty")
	})

	t.Run("should return error if creating the dogu restart fails", func(t *testing.T) {
		// given
		restartClientMock := newMockDoguRestartClient(t)
		restartClientMock.EXPECT().Create(testCtx, mock.Anything, metav1.CreateOptions{}).Return(nil, assert.AnError)
		sut := &Interactor{doguRestartClient: restartClientMock}

		// when
		err := sut.RestartDogu(testCtx, "redmine")

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "failed to restart dogu redmine")
	})
}

func TestInteractor_StartDogu(t *testing.T) {
	t.Run("should apply only stopped=false with field manager k8s-ces-control and force", func(t *testing.T) {
		// given
		expectedConfig := v3beta1ac.Dogu("postgresql", "ecosystem").WithSpec(v3beta1ac.DoguSpec().WithStopped(false))
		expectedOpts := metav1.ApplyOptions{FieldManager: "k8s-ces-control-state", Force: true}
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().Apply(testCtx, expectedConfig, expectedOpts).Return(&v3beta1.Dogu{}, nil)
		sut := &Interactor{doguClient: doguClientMock, namespace: "ecosystem"}

		// when
		err := sut.StartDogu(testCtx, "postgresql")

		// then
		require.NoError(t, err)
	})

	t.Run("should return error on empty dogu name", func(t *testing.T) {
		// given
		sut := &Interactor{}

		// when
		err := sut.StartDogu(testCtx, "")

		// then
		require.Error(t, err)
		assert.ErrorContains(t, err, "dogu name must not be empty")
	})

	t.Run("should return error if applying fails", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().Apply(testCtx, mock.Anything, mock.Anything).Return(nil, assert.AnError)
		sut := &Interactor{doguClient: doguClientMock, namespace: "ecosystem"}

		// when
		err := sut.StartDogu(testCtx, "postgresql")

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "failed to start dogu postgresql")
	})
}

func TestInteractor_StopDogu(t *testing.T) {
	t.Run("should apply only stopped=true with field manager k8s-ces-control and force", func(t *testing.T) {
		// given
		expectedConfig := v3beta1ac.Dogu("postgresql", "ecosystem").WithSpec(v3beta1ac.DoguSpec().WithStopped(true))
		expectedOpts := metav1.ApplyOptions{FieldManager: "k8s-ces-control-state", Force: true}
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().Apply(testCtx, expectedConfig, expectedOpts).Return(&v3beta1.Dogu{}, nil)
		sut := &Interactor{doguClient: doguClientMock, namespace: "ecosystem"}

		// when
		err := sut.StopDogu(testCtx, "postgresql")

		// then
		require.NoError(t, err)
	})

	t.Run("should return error on empty dogu name", func(t *testing.T) {
		// given
		sut := &Interactor{}

		// when
		err := sut.StopDogu(testCtx, "")

		// then
		require.Error(t, err)
		assert.ErrorContains(t, err, "dogu name must not be empty")
	})

	t.Run("should return error if applying fails", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().Apply(testCtx, mock.Anything, mock.Anything).Return(nil, assert.AnError)
		sut := &Interactor{doguClient: doguClientMock, namespace: "ecosystem"}

		// when
		err := sut.StopDogu(testCtx, "postgresql")

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "failed to stop dogu postgresql")
	})
}
