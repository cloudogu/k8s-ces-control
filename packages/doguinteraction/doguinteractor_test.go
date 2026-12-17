package doguinteraction

import (
	"context"
	"testing"

	doguv2 "github.com/cloudogu/k8s-dogu-lib/v3/api/v2"
	"github.com/cloudogu/k8s-dogu-lib/v3/api/v3beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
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
	t.Run("should set stopped to false", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().Get(testCtx, "postgresql", metav1.GetOptions{}).Return(&v3beta1.Dogu{Spec: v3beta1.DoguSpec{Name: "postgresql", Stopped: true}}, nil)
		expected := &v3beta1.Dogu{Spec: v3beta1.DoguSpec{Name: "postgresql", Stopped: false}}
		doguClientMock.EXPECT().Update(testCtx, expected, metav1.UpdateOptions{}).Return(expected, nil)
		sut := &Interactor{doguClient: doguClientMock}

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
}

func TestInteractor_StopDogu(t *testing.T) {
	t.Run("should set stopped to true", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().Get(testCtx, "postgresql", metav1.GetOptions{}).Return(&v3beta1.Dogu{Spec: v3beta1.DoguSpec{Name: "postgresql"}}, nil)
		expected := &v3beta1.Dogu{Spec: v3beta1.DoguSpec{Name: "postgresql", Stopped: true}}
		doguClientMock.EXPECT().Update(testCtx, expected, metav1.UpdateOptions{}).Return(expected, nil)
		sut := &Interactor{doguClient: doguClientMock}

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

	t.Run("should retry with the current dogu on conflict", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		conflict := k8serrors.NewConflict(schema.GroupResource{Resource: "dogus"}, "postgresql", assert.AnError)
		doguClientMock.EXPECT().Get(testCtx, "postgresql", metav1.GetOptions{}).Return(&v3beta1.Dogu{Spec: v3beta1.DoguSpec{Name: "postgresql"}}, nil).Once()
		doguClientMock.EXPECT().Update(testCtx, mock.Anything, metav1.UpdateOptions{}).Return(nil, conflict).Once()
		current := &v3beta1.Dogu{Spec: v3beta1.DoguSpec{Name: "postgresql", Version: "2.0.0"}}
		doguClientMock.EXPECT().Get(testCtx, "postgresql", metav1.GetOptions{}).Return(current, nil).Once()
		expected := &v3beta1.Dogu{Spec: v3beta1.DoguSpec{Name: "postgresql", Version: "2.0.0", Stopped: true}}
		doguClientMock.EXPECT().Update(testCtx, expected, metav1.UpdateOptions{}).Return(expected, nil).Once()
		sut := &Interactor{doguClient: doguClientMock}

		// when
		err := sut.StopDogu(testCtx, "postgresql")

		// then
		require.NoError(t, err)
	})

	t.Run("should return error if getting the dogu fails", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().Get(testCtx, "postgresql", metav1.GetOptions{}).Return(nil, assert.AnError)
		sut := &Interactor{doguClient: doguClientMock}

		// when
		err := sut.StopDogu(testCtx, "postgresql")

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "failed to stop dogu postgresql")
	})

	t.Run("should return error if updating the dogu fails", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().Get(testCtx, "postgresql", metav1.GetOptions{}).Return(&v3beta1.Dogu{}, nil)
		doguClientMock.EXPECT().Update(testCtx, mock.Anything, metav1.UpdateOptions{}).Return(nil, assert.AnError)
		sut := &Interactor{doguClient: doguClientMock}

		// when
		err := sut.StopDogu(testCtx, "postgresql")

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "failed to stop dogu postgresql")
	})
}
