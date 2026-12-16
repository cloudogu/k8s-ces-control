package doguinteraction

import (
	"context"
	"testing"

	v2 "github.com/cloudogu/k8s-dogu-lib/v2/api/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var testCtx = context.TODO()

func TestNewDefaultDoguInterActor(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		// given
		doguClientMock := NewMockDoguInterface(t)
		doguRestartClientMock := NewMockDoguRestartInterface(t)

		// when
		actor := NewDefaultDoguInterActor(doguClientMock, doguRestartClientMock)

		// then
		require.NotNil(t, actor)
		assert.NotNil(t, actor.doguClient)
		assert.NotNil(t, actor.doguRestartClient)
	})
}

func Test_defaultDoguInterActor_RestartDogu(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		// given
		expectedDoguRestartToCreate := &v2.DoguRestart{ObjectMeta: metav1.ObjectMeta{GenerateName: "postgresql-"}, Spec: v2.DoguRestartSpec{DoguName: "postgresql"}}

		doguRestartClientMock := NewMockDoguRestartInterface(t)
		doguRestartClientMock.EXPECT().Create(testCtx, expectedDoguRestartToCreate, metav1.CreateOptions{}).Return(expectedDoguRestartToCreate, nil)

		sut := defaultDoguInterActor{
			doguRestartClient: doguRestartClientMock,
		}

		// when
		err := sut.RestartDogu(testCtx, "postgresql")

		// then
		require.NoError(t, err)
	})

	t.Run("should return error on empty dogu name", func(t *testing.T) {
		// given
		sut := defaultDoguInterActor{}

		// when
		err := sut.RestartDogu(testCtx, "")

		// then
		require.Error(t, err)
		assert.ErrorContains(t, err, "dogu name must not be empty")
	})

	t.Run("should fail to restart for error creating restart-cr", func(t *testing.T) {
		// given
		expectedDoguRestartToCreate := &v2.DoguRestart{ObjectMeta: metav1.ObjectMeta{GenerateName: "redmine-"}, Spec: v2.DoguRestartSpec{DoguName: "redmine"}}

		doguRestartClientMock := NewMockDoguRestartInterface(t)
		doguRestartClientMock.EXPECT().Create(testCtx, expectedDoguRestartToCreate, metav1.CreateOptions{}).Return(expectedDoguRestartToCreate, assert.AnError)

		sut := defaultDoguInterActor{
			doguRestartClient: doguRestartClientMock,
		}

		// when
		err := sut.RestartDogu(testCtx, "redmine")

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "failed to restart dogu redmine:")
	})
}

func Test_defaultDoguInterActor_startStopDogu(t *testing.T) {
	t.Run("should fail to start/stop for error getting dogu", func(t *testing.T) {
		// given
		doguClientMock := NewMockDoguInterface(t)
		doguClientMock.EXPECT().Get(testCtx, "postgresql", metav1.GetOptions{}).Return(nil, assert.AnError)

		sut := defaultDoguInterActor{
			doguClient: doguClientMock,
		}

		// when
		err := sut.startStopDogu(testCtx, "postgresql", true)

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "failed to get dogu postgresql:")
	})

	t.Run("should fail to start/stop for error updating dogu-spec", func(t *testing.T) {
		// given
		dogu := &v2.Dogu{
			Spec: v2.DoguSpec{
				Name:    "postgresql",
				Stopped: true,
			},
		}

		expectedUpdateDogu := &v2.Dogu{
			Spec: v2.DoguSpec{
				Name:    "postgresql",
				Stopped: false,
			},
		}

		doguClientMock := NewMockDoguInterface(t)
		doguClientMock.EXPECT().Get(testCtx, "postgresql", metav1.GetOptions{}).Return(dogu, nil)
		doguClientMock.EXPECT().UpdateSpecWithRetry(testCtx, expectedUpdateDogu, mock.Anything, metav1.UpdateOptions{}).Return(nil, assert.AnError)

		sut := defaultDoguInterActor{
			doguClient: doguClientMock,
		}

		// when
		err := sut.startStopDogu(testCtx, "postgresql", false)

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "failed to start/stop dogu postgresql:")
	})
}

func Test_defaultDoguInterActor_StartDogu(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		// given
		dogu := &v2.Dogu{
			Spec: v2.DoguSpec{
				Name:    "postgresql",
				Stopped: true,
			},
		}

		expectedUpdateDogu := &v2.Dogu{
			Spec: v2.DoguSpec{
				Name:    "postgresql",
				Stopped: false,
			},
		}

		doguClientMock := NewMockDoguInterface(t)
		doguClientMock.EXPECT().Get(testCtx, "postgresql", metav1.GetOptions{}).Return(dogu, nil)
		doguClientMock.EXPECT().UpdateSpecWithRetry(testCtx, expectedUpdateDogu, mock.Anything, metav1.UpdateOptions{}).Return(dogu, nil)

		sut := defaultDoguInterActor{
			doguClient: doguClientMock,
		}

		// when
		err := sut.StartDogu(testCtx, "postgresql")

		// then
		require.NoError(t, err)
	})

	t.Run("should return error on empty dogu name", func(t *testing.T) {
		// given
		sut := defaultDoguInterActor{}

		// when
		err := sut.StartDogu(testCtx, "")

		// then
		require.Error(t, err)
		assert.ErrorContains(t, err, "dogu name must not be empty")
	})
}

func Test_defaultDoguInterActor_StopDogu(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		// given
		dogu := &v2.Dogu{
			Spec: v2.DoguSpec{
				Name:    "postgresql",
				Stopped: false,
			},
		}

		expectedUpdateDogu := &v2.Dogu{
			Spec: v2.DoguSpec{
				Name:    "postgresql",
				Stopped: true,
			},
		}

		doguClientMock := NewMockDoguInterface(t)
		doguClientMock.EXPECT().Get(testCtx, "postgresql", metav1.GetOptions{}).Return(dogu, nil)
		doguClientMock.EXPECT().UpdateSpecWithRetry(testCtx, expectedUpdateDogu, mock.Anything, metav1.UpdateOptions{}).Return(dogu, nil)

		sut := defaultDoguInterActor{
			doguClient: doguClientMock,
		}

		// when
		err := sut.StopDogu(testCtx, "postgresql")

		// then
		require.NoError(t, err)
	})

	t.Run("should return error on empty dogu name", func(t *testing.T) {
		// given
		sut := defaultDoguInterActor{}

		// when
		err := sut.StopDogu(testCtx, "")

		// then
		require.Error(t, err)
		assert.ErrorContains(t, err, "dogu name must not be empty")
	})
}
