package doguAdministration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cloudogu/ces-control-api/generated/doguAdministration"
	"github.com/cloudogu/ces-control-api/generated/types"
	blueprintcrv3 "github.com/cloudogu/k8s-blueprint-lib/v3/api/v3"
	"github.com/cloudogu/k8s-ces-control/packages/doguinteraction"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var testCtx = context.TODO()

func TestNewDoguAdministrationServer(t *testing.T) {
	t.Run("server should not be empty", func(t *testing.T) {
		// given
		bluePrintListerMock := NewMockBlueprintLister(t)
		listerMock := newMockInstalledDoguLister(t)
		lifecycleMock := newMockDoguLifecycle(t)
		logLevelGetterMock := newMockDoguLogLevelGetter(t)

		// when
		actual := NewDoguAdministrationServer(bluePrintListerMock, listerMock, lifecycleMock, logLevelGetterMock)

		// then
		assert.NotEmpty(t, actual)
		assert.Equal(t, bluePrintListerMock, actual.blueprintLister)
		assert.Equal(t, listerMock, actual.installedDoguLister)
		assert.Equal(t, lifecycleMock, actual.doguLifecycle)
		assert.Equal(t, logLevelGetterMock, actual.doguLogLevelGetter)
	})
}

func Test_server_GetDoguList(t *testing.T) {
	t.Run("should return empty response for empty dogu list", func(t *testing.T) {
		// given
		listerMock := newMockInstalledDoguLister(t)
		listerMock.EXPECT().List(testCtx).Return([]doguinteraction.Dogu{}, nil)
		sut := &server{installedDoguLister: listerMock}

		// when
		actual, err := sut.GetDoguList(testCtx, nil)

		// then
		require.NoError(t, err)
		assert.Equal(t, &doguAdministration.DoguListResponse{}, actual)
	})

	t.Run("should fail to list the installed dogus", func(t *testing.T) {
		// given
		listerMock := newMockInstalledDoguLister(t)
		listerMock.EXPECT().List(testCtx).Return(nil, assert.AnError)
		sut := &server{installedDoguLister: listerMock}

		// when
		actual, err := sut.GetDoguList(testCtx, nil)

		// then
		require.Error(t, err)
		assert.Nil(t, actual)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "failed to list installed dogus")
	})

	t.Run("should map the installed dogus with their log level", func(t *testing.T) {
		// given
		listerMock := newMockInstalledDoguLister(t)
		listerMock.EXPECT().List(testCtx).Return([]doguinteraction.Dogu{
			{Name: "will-succeed", DisplayName: "WillSucceed", Version: "1.2.3-2", Description: "asdf", Tags: []string{"example"}, Category: "Development Apps"},
			{Name: "will-succeed-too", DisplayName: "WillSucceedToo", Version: "3.2.1-1", Description: "qwert", Tags: []string{"example", "banana"}},
		}, nil)
		logLevelGetterMock := newMockDoguLogLevelGetter(t)
		logLevelGetterMock.EXPECT().GetLogLevel(testCtx, "will-succeed").Return(doguinteraction.LevelDebug, nil)
		logLevelGetterMock.EXPECT().GetLogLevel(testCtx, "will-succeed-too").Return(doguinteraction.LevelError, assert.AnError)
		sut := &server{installedDoguLister: listerMock, doguLogLevelGetter: logLevelGetterMock}

		// when
		actual, err := sut.GetDoguList(testCtx, nil)

		// then
		require.NoError(t, err)
		assert.Equal(t, &doguAdministration.DoguListResponse{
			Dogus: []*doguAdministration.Dogu{
				{Name: "will-succeed", DisplayName: "WillSucceed", Version: "1.2.3-2", Description: "asdf", Tags: []string{"example"}, LogLevel: "DEBUG", Category: "Development Apps"},
				{Name: "will-succeed-too", DisplayName: "WillSucceedToo", Version: "3.2.1-1", Description: "qwert", Tags: []string{"example", "banana"}, LogLevel: "ERROR"},
			},
		}, actual)
	})

	t.Run("should map a V3 dogu with unknown log level", func(t *testing.T) {
		// given
		listerMock := newMockInstalledDoguLister(t)
		listerMock.EXPECT().List(testCtx).Return([]doguinteraction.Dogu{
			{Name: "grafana", DisplayName: "Grafana", Version: "1.4.0", AppVersion: "12.1.0", Description: "Dashboards", Tags: []string{"monitoring", "warp"}, Category: "Monitoring", DoguApiVersion: doguinteraction.DoguApiVersionV3, HasMetadata: true},
		}, nil)
		logLevelGetterMock := newMockDoguLogLevelGetter(t)
		logLevelGetterMock.EXPECT().GetLogLevel(testCtx, "grafana").Return(doguinteraction.LevelUnknown, nil)
		sut := &server{installedDoguLister: listerMock, doguLogLevelGetter: logLevelGetterMock}

		// when
		actual, err := sut.GetDoguList(testCtx, nil)

		// then
		require.NoError(t, err)
		assert.Equal(t, &doguAdministration.DoguListResponse{
			Dogus: []*doguAdministration.Dogu{
				{Name: "grafana", DisplayName: "Grafana", Version: "1.4.0", AppVersion: "12.1.0", Description: "Dashboards", Tags: []string{"monitoring", "warp"}, LogLevel: "UNKNOWN", Category: "Monitoring"},
			},
		}, actual)
	})
}

func Test_server_StartDogu(t *testing.T) {
	t.Run("should fail if dogu name is empty", func(t *testing.T) {
		// given
		bluePrintListerMock := NewMockBlueprintLister(t)

		sut := &server{
			blueprintLister: bluePrintListerMock,
		}
		request := &doguAdministration.DoguAdministrationRequest{DoguName: ""}

		// when
		actual, err := sut.StartDogu(context.TODO(), request)

		// then
		require.Error(t, err)
		assert.Nil(t, actual)
		assert.ErrorContains(t, err, "rpc error: code = InvalidArgument desc = dogu name is empty")
	})

	t.Run("should fail to start dogu", func(t *testing.T) {
		// given
		doguInterActorMock := newMockDoguLifecycle(t)
		doguInterActorMock.EXPECT().StartDogu(testCtx, "my-dogu").Return(assert.AnError)

		sut := &server{
			doguLifecycle: doguInterActorMock,
		}
		request := &doguAdministration.DoguAdministrationRequest{DoguName: "my-dogu"}

		// when
		actual, err := sut.StartDogu(testCtx, request)

		// then
		require.Error(t, err)
		assert.Equal(t, &types.BasicResponse{}, actual)
		assert.ErrorContains(t, err, assert.AnError.Error())
		assert.Equal(t, codes.Internal, status.Code(err))
	})

	t.Run("should succeed", func(t *testing.T) {
		// given
		doguInterActorMock := newMockDoguLifecycle(t)
		doguInterActorMock.EXPECT().StartDogu(testCtx, "my-dogu").Return(nil)

		sut := &server{
			doguLifecycle: doguInterActorMock,
		}
		request := &doguAdministration.DoguAdministrationRequest{DoguName: "my-dogu"}

		// when
		actual, err := sut.StartDogu(testCtx, request)

		// then
		require.NoError(t, err)
		assert.Equal(t, &types.BasicResponse{}, actual)
	})
}

func Test_server_StopDogu(t *testing.T) {
	t.Run("should fail if dogu name is empty", func(t *testing.T) {
		// given
		bluePrintListerMock := NewMockBlueprintLister(t)
		sut := &server{
			blueprintLister: bluePrintListerMock,
		}
		request := &doguAdministration.DoguAdministrationRequest{DoguName: ""}

		// when
		actual, err := sut.StopDogu(context.TODO(), request)

		// then
		require.Error(t, err)
		assert.Nil(t, actual)
		assert.ErrorContains(t, err, "rpc error: code = InvalidArgument desc = dogu name is empty")
	})

	t.Run("should fail to stop dogu", func(t *testing.T) {
		// given
		doguInterActorMock := newMockDoguLifecycle(t)
		doguInterActorMock.EXPECT().StopDogu(testCtx, "my-dogu").Return(assert.AnError)

		sut := &server{
			doguLifecycle: doguInterActorMock,
		}
		request := &doguAdministration.DoguAdministrationRequest{DoguName: "my-dogu"}

		// when
		actual, err := sut.StopDogu(testCtx, request)

		// then
		require.Error(t, err)
		assert.Equal(t, &types.BasicResponse{}, actual)
		assert.ErrorContains(t, err, assert.AnError.Error())
		assert.Equal(t, codes.Internal, status.Code(err))
	})

	t.Run("should succeed", func(t *testing.T) {
		// given
		doguInterActorMock := newMockDoguLifecycle(t)
		doguInterActorMock.EXPECT().StopDogu(testCtx, "my-dogu").Return(nil)

		sut := &server{
			doguLifecycle: doguInterActorMock,
		}
		request := &doguAdministration.DoguAdministrationRequest{DoguName: "my-dogu"}

		// when
		actual, err := sut.StopDogu(testCtx, request)

		// then
		require.NoError(t, err)
		assert.Equal(t, &types.BasicResponse{}, actual)
	})
}

func Test_server_RestartDogu(t *testing.T) {
	t.Run("should fail if dogu name is empty", func(t *testing.T) {
		// given
		bluePrintListerMock := NewMockBlueprintLister(t)
		sut := &server{
			blueprintLister: bluePrintListerMock,
		}
		request := &doguAdministration.DoguAdministrationRequest{DoguName: ""}

		// when
		actual, err := sut.RestartDogu(context.TODO(), request)

		// then
		require.Error(t, err)
		assert.Nil(t, actual)
		assert.ErrorContains(t, err, "rpc error: code = InvalidArgument desc = dogu name is empty")
	})

	t.Run("should fail to restart dogu", func(t *testing.T) {
		// given
		doguInterActorMock := newMockDoguLifecycle(t)
		doguInterActorMock.EXPECT().RestartDogu(testCtx, "my-dogu").Return(assert.AnError)

		sut := &server{
			doguLifecycle: doguInterActorMock,
		}
		request := &doguAdministration.DoguAdministrationRequest{DoguName: "my-dogu"}

		// when
		actual, err := sut.RestartDogu(testCtx, request)

		// then
		require.Error(t, err)
		assert.Equal(t, &types.BasicResponse{}, actual)
		assert.ErrorContains(t, err, assert.AnError.Error())
		assert.Equal(t, codes.Internal, status.Code(err))
	})

	t.Run("should succeed", func(t *testing.T) {
		// given
		doguInterActorMock := newMockDoguLifecycle(t)
		doguInterActorMock.EXPECT().RestartDogu(testCtx, "my-dogu").Return(nil)

		sut := &server{
			doguLifecycle: doguInterActorMock,
		}
		request := &doguAdministration.DoguAdministrationRequest{DoguName: "my-dogu"}

		// when
		actual, err := sut.RestartDogu(testCtx, request)

		// then
		require.NoError(t, err)
		assert.Equal(t, &types.BasicResponse{}, actual)
	})
}

func Test_server_GetBlueprintId(t *testing.T) {
	ctx := context.TODO()

	t.Run("client List returns error", func(t *testing.T) {
		bluePrintListerMock := NewMockBlueprintLister(t)
		bluePrintListerMock.EXPECT().List(ctx, metav1.ListOptions{}).Return(nil, errors.New("testError"))

		sut := &server{
			blueprintLister: bluePrintListerMock,
			doguLifecycle:   newMockDoguLifecycle(t),
		}

		request := &doguAdministration.DoguBlueprinitIdRequest{}

		// when
		actual, err := sut.GetBlueprintId(testCtx, request)
		require.Error(t, err)
		assert.Equal(t, codes.Internal, status.Code(err))

		require.Nil(t, actual)
	})

	t.Run("client List returns empty list", func(t *testing.T) {
		bluePrintListerMock := NewMockBlueprintLister(t)
		bluePrintListerMock.EXPECT().List(ctx, metav1.ListOptions{}).
			Return(&blueprintcrv3.BlueprintList{Items: make([]blueprintcrv3.Blueprint, 0)}, nil)

		sut := &server{
			blueprintLister: bluePrintListerMock,
			doguLifecycle:   newMockDoguLifecycle(t),
		}

		request := &doguAdministration.DoguBlueprinitIdRequest{}

		// when
		actual, err := sut.GetBlueprintId(testCtx, request)
		require.Error(t, err)
		assert.Equal(t, codes.NotFound, status.Code(err))

		require.Nil(t, actual)
	})

	now := metav1.Now()
	t.Run("client List returns one element without spec", func(t *testing.T) {
		bluePrintListerMock := NewMockBlueprintLister(t)
		bluePrintListerMock.EXPECT().List(ctx, metav1.ListOptions{}).
			Return(&blueprintcrv3.BlueprintList{Items: []blueprintcrv3.Blueprint{
				{ObjectMeta: metav1.ObjectMeta{
					Name:              "SIV1",
					CreationTimestamp: now,
				}},
			}}, nil)

		sut := &server{
			blueprintLister: bluePrintListerMock,
			doguLifecycle:   newMockDoguLifecycle(t),
		}

		request := &doguAdministration.DoguBlueprinitIdRequest{}

		// when
		actual, err := sut.GetBlueprintId(testCtx, request)
		assert.NoError(t, err)
		assert.NotNil(t, actual)
		assert.Equal(t, "SIV1", actual.GetBlueprintId())
	})

	t.Run("client List returns one element with spec but with empty displayName", func(t *testing.T) {
		bluePrintListerMock := NewMockBlueprintLister(t)
		bluePrintListerMock.EXPECT().List(ctx, metav1.ListOptions{}).
			Return(&blueprintcrv3.BlueprintList{Items: []blueprintcrv3.Blueprint{
				{ObjectMeta: metav1.ObjectMeta{
					Name:              "SIV1",
					CreationTimestamp: now,
				},
					Spec: blueprintcrv3.BlueprintSpec{}},
			}}, nil)

		sut := &server{
			blueprintLister: bluePrintListerMock,
			doguLifecycle:   newMockDoguLifecycle(t),
		}

		request := &doguAdministration.DoguBlueprinitIdRequest{}

		// when
		actual, err := sut.GetBlueprintId(testCtx, request)
		assert.NoError(t, err)
		assert.NotNil(t, actual)
		assert.Equal(t, "SIV1", actual.GetBlueprintId())
	})

	t.Run("client List returns one element with spec", func(t *testing.T) {
		bluePrintListerMock := NewMockBlueprintLister(t)
		bluePrintListerMock.EXPECT().List(ctx, metav1.ListOptions{}).
			Return(&blueprintcrv3.BlueprintList{Items: []blueprintcrv3.Blueprint{
				{ObjectMeta: metav1.ObjectMeta{
					Name:              "SIV1",
					CreationTimestamp: now,
				},
					Spec: blueprintcrv3.BlueprintSpec{
						DisplayName: "SIV1-DisplayName",
					},
				},
			}}, nil)

		sut := &server{
			blueprintLister: bluePrintListerMock,
			doguLifecycle:   newMockDoguLifecycle(t),
		}

		request := &doguAdministration.DoguBlueprinitIdRequest{}

		// when
		actual, err := sut.GetBlueprintId(testCtx, request)
		assert.NoError(t, err)
		assert.NotNil(t, actual)
		assert.Equal(t, "SIV1-DisplayName", actual.GetBlueprintId())
	})
	t.Run("should always return the id from the oldest blueprint", func(t *testing.T) {
		bluePrintListerMock := NewMockBlueprintLister(t)
		bluePrintListerMock.EXPECT().List(ctx, metav1.ListOptions{}).
			Return(&blueprintcrv3.BlueprintList{Items: []blueprintcrv3.Blueprint{
				{ObjectMeta: metav1.ObjectMeta{
					Name:              "SIV3",
					CreationTimestamp: metav1.NewTime(now.Add(time.Second * 2)),
				}},
				{ObjectMeta: metav1.ObjectMeta{
					Name:              "SIV2",
					CreationTimestamp: metav1.NewTime(now.Add(time.Second)),
				}},
				{ObjectMeta: metav1.ObjectMeta{
					Name:              "SIV1",
					CreationTimestamp: now,
				}},
			}}, nil)

		sut := &server{
			blueprintLister: bluePrintListerMock,
			doguLifecycle:   newMockDoguLifecycle(t),
		}

		request := &doguAdministration.DoguBlueprinitIdRequest{}

		// when
		actual, err := sut.GetBlueprintId(testCtx, request)
		assert.NoError(t, err)
		assert.Equal(t, "SIV1", actual.BlueprintId)
	})

}
