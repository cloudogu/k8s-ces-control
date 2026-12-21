package doguinteraction

import (
	"context"
	"strings"
	"testing"

	common "github.com/cloudogu/ces-commons-lib/dogu"
	"github.com/cloudogu/cesapp-lib/core"
	doguv2 "github.com/cloudogu/k8s-dogu-lib/v3/api/v2"
	"github.com/cloudogu/k8s-dogu-lib/v3/api/v3beta1"
	v3beta1ac "github.com/cloudogu/k8s-dogu-lib/v3/applyconfiguration/api/v3beta1"
	"github.com/cloudogu/k8s-registry-lib/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func doguConfigWithLogLevel(level string) config.DoguConfig {
	entries := config.Entries{}
	if level != "" {
		entries["logging/root"] = config.Value(level)
	}
	return config.CreateDoguConfig("test", entries)
}

func descriptorWithDefaultLogLevel(level string) *core.Dogu {
	return &core.Dogu{Name: "official/test", Configuration: []core.ConfigurationField{{Name: "logging/root", Default: level}}}
}

func expectLogLevelWritten(t *testing.T, repoMock *mockDoguConfigRepository, expected string) {
	repoMock.EXPECT().Update(testCtx, mock.Anything).RunAndReturn(func(_ context.Context, doguConfig config.DoguConfig) (config.DoguConfig, error) {
		value, ok := doguConfig.Get("logging/root")
		require.True(t, ok)
		assert.Equal(t, expected, value.String())
		assert.Equal(t, common.SimpleName("test"), doguConfig.DoguName)
		return doguConfig, nil
	})
}

func descriptorWithConfigurableKeys(keys ...string) string {
	quoted := make([]string, len(keys))
	for i, key := range keys {
		quoted[i] = `"` + key + `"`
	}
	return `{"DoguNamespace": "official", "Name": "test", "Version": "1.0.0", "ConfigurableKeys": [` + strings.Join(quoted, ",") + `]}`
}

func v3DoguWithDescriptor(descriptor string) *v3beta1.Dogu {
	return &v3beta1.Dogu{
		Spec:   v3beta1.DoguSpec{Name: "test", DoguApiVersion: v3beta1.DoguApiVersionV3, MappedValues: map[string]string{"other": "keep"}},
		Status: v3beta1.DoguStatus{Descriptor: descriptor},
	}
}

func runningDogu() *v3beta1.Dogu {
	return &v3beta1.Dogu{Spec: v3beta1.DoguSpec{Name: "test"}}
}

// v2DoguClient returns a dogu client that provides the dogu "test" as v2 dogu.
func v2DoguClient(t *testing.T) *mockDoguClient {
	doguClientMock := newMockDoguClient(t)
	doguClientMock.EXPECT().Get(testCtx, "test", metav1.GetOptions{}).Return(runningDogu(), nil)
	return doguClientMock
}

func TestInteractor_GetLogLevel(t *testing.T) {
	v3Cases := []struct {
		name        string
		mappedValue map[string]string
		expected    LogLevel
	}{
		{"should read the log level of a V3 dogu from the mapped value mainLogLevel", map[string]string{"mainLogLevel": "debug", "other": "x"}, LevelDebug},
		{"should read the log level of a V3 dogu ignoring case", map[string]string{"mainLogLevel": "WaRn"}, LevelWarn},
		{"should return UNKNOWN for a V3 dogu without mainLogLevel", map[string]string{"other": "info"}, LevelUnknown},
		{"should return UNKNOWN for a V3 dogu without mapped values", nil, LevelUnknown},
		{"should return UNKNOWN for a V3 dogu with an invalid mainLogLevel", map[string]string{"mainLogLevel": "verbose"}, LevelUnknown},
	}
	for _, tc := range v3Cases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			doguClientMock := newMockDoguClient(t)
			doguClientMock.EXPECT().Get(testCtx, "test", metav1.GetOptions{}).Return(&v3beta1.Dogu{
				Spec: v3beta1.DoguSpec{Name: "test", DoguApiVersion: v3beta1.DoguApiVersionV3, MappedValues: tc.mappedValue},
			}, nil)
			sut := &Interactor{doguClient: doguClientMock}

			// when
			level, err := sut.GetLogLevel(testCtx, "test")

			// then
			require.NoError(t, err)
			assert.Equal(t, tc.expected, level)
		})
	}

	t.Run("should return error if the dogu CR cannot be read", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().Get(testCtx, "test", metav1.GetOptions{}).Return(nil, assert.AnError)
		sut := &Interactor{doguClient: doguClientMock}

		// when
		level, err := sut.GetLogLevel(testCtx, "test")

		// then
		require.Error(t, err)
		assert.Equal(t, LevelError, level)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "could not get current log level")
	})

	t.Run("should read the log level from the dogu config", func(t *testing.T) {
		// given
		repoMock := newMockDoguConfigRepository(t)
		repoMock.EXPECT().Get(testCtx, common.SimpleName("test")).Return(doguConfigWithLogLevel("info"), nil)
		sut := &Interactor{doguClient: v2DoguClient(t), doguConfigRepository: repoMock}

		// when
		level, err := sut.GetLogLevel(testCtx, "test")

		// then
		require.NoError(t, err)
		assert.Equal(t, LevelInfo, level)
	})

	t.Run("should fall back to the default of the dogu.json", func(t *testing.T) {
		// given
		repoMock := newMockDoguConfigRepository(t)
		repoMock.EXPECT().Get(testCtx, common.SimpleName("test")).Return(doguConfigWithLogLevel(""), nil)
		registryMock := newMockLocalDoguRegistry(t)
		registryMock.EXPECT().GetCurrent(testCtx, "test").Return(descriptorWithDefaultLogLevel("WARN"), nil)
		sut := &Interactor{doguClient: v2DoguClient(t), doguConfigRepository: repoMock, localDoguRegistry: registryMock}

		// when
		level, err := sut.GetLogLevel(testCtx, "test")

		// then
		require.NoError(t, err)
		assert.Equal(t, LevelWarn, level)
	})

	t.Run("should return ERROR if neither config nor default is set", func(t *testing.T) {
		// given
		repoMock := newMockDoguConfigRepository(t)
		repoMock.EXPECT().Get(testCtx, common.SimpleName("test")).Return(doguConfigWithLogLevel(""), nil)
		registryMock := newMockLocalDoguRegistry(t)
		registryMock.EXPECT().GetCurrent(testCtx, "test").Return(descriptorWithDefaultLogLevel(""), nil)
		sut := &Interactor{doguClient: v2DoguClient(t), doguConfigRepository: repoMock, localDoguRegistry: registryMock}

		// when
		level, err := sut.GetLogLevel(testCtx, "test")

		// then
		require.NoError(t, err)
		assert.Equal(t, LevelError, level)
	})

	t.Run("should return ERROR for an invalid log level", func(t *testing.T) {
		// given
		repoMock := newMockDoguConfigRepository(t)
		repoMock.EXPECT().Get(testCtx, common.SimpleName("test")).Return(doguConfigWithLogLevel("verbose"), nil)
		sut := &Interactor{doguClient: v2DoguClient(t), doguConfigRepository: repoMock}

		// when
		level, err := sut.GetLogLevel(testCtx, "test")

		// then
		require.NoError(t, err)
		assert.Equal(t, LevelError, level)
	})

	t.Run("should return error if the dogu config cannot be read", func(t *testing.T) {
		// given
		repoMock := newMockDoguConfigRepository(t)
		repoMock.EXPECT().Get(testCtx, common.SimpleName("test")).Return(config.DoguConfig{}, assert.AnError)
		sut := &Interactor{doguClient: v2DoguClient(t), doguConfigRepository: repoMock}

		// when
		_, err := sut.GetLogLevel(testCtx, "test")

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "could not get current log level")
	})

	t.Run("should return error if the default cannot be read", func(t *testing.T) {
		// given
		repoMock := newMockDoguConfigRepository(t)
		repoMock.EXPECT().Get(testCtx, common.SimpleName("test")).Return(doguConfigWithLogLevel(""), nil)
		registryMock := newMockLocalDoguRegistry(t)
		registryMock.EXPECT().GetCurrent(testCtx, "test").Return(nil, assert.AnError)
		sut := &Interactor{doguClient: v2DoguClient(t), doguConfigRepository: repoMock, localDoguRegistry: registryMock}

		// when
		_, err := sut.GetLogLevel(testCtx, "test")

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "could not get default log level from dogu.json")
	})
}

func TestInteractor_SetLogLevel(t *testing.T) {
	expectedRestart := &doguv2.DoguRestart{ObjectMeta: metav1.ObjectMeta{GenerateName: "test-"}, Spec: doguv2.DoguRestartSpec{DoguName: "test"}}

	t.Run("should apply only the lower case mapped value mainLogLevel of a V3 dogu without restart", func(t *testing.T) {
		// given
		expectedConfig := v3beta1ac.Dogu("test", "ecosystem").WithSpec(v3beta1ac.DoguSpec().WithMappedValues(map[string]string{"mainLogLevel": "debug"}))
		expectedOpts := metav1.ApplyOptions{FieldManager: "k8s-ces-control-loglevel", Force: true}
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().Get(testCtx, "test", metav1.GetOptions{}).Return(v3DoguWithDescriptor(descriptorWithConfigurableKeys("mainLogLevel")), nil)
		doguClientMock.EXPECT().Apply(testCtx, expectedConfig, expectedOpts).Return(&v3beta1.Dogu{}, nil)
		sut := &Interactor{doguClient: doguClientMock, namespace: "ecosystem"}

		// when
		err := sut.SetLogLevel(testCtx, "test", LevelDebug)

		// then
		require.NoError(t, err)
	})

	rejections := []struct {
		name       string
		descriptor string
	}{
		{"should reject setting the log level of a V3 dogu without dogu descriptor", ""},
		{"should reject setting the log level of a V3 dogu with an unparsable dogu descriptor", "{not json"},
		{"should reject setting the log level of a V3 dogu without mainLogLevel in its configurable keys", descriptorWithConfigurableKeys("otherKey")},
	}
	for _, tc := range rejections {
		t.Run(tc.name, func(t *testing.T) {
			// given
			doguClientMock := newMockDoguClient(t)
			doguClientMock.EXPECT().Get(testCtx, "test", metav1.GetOptions{}).Return(v3DoguWithDescriptor(tc.descriptor), nil)
			sut := &Interactor{doguClient: doguClientMock, namespace: "ecosystem"}

			// when
			err := sut.SetLogLevel(testCtx, "test", LevelDebug)

			// then
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrLogLevelNotSupported)
			assert.ErrorContains(t, err, "test")
		})
	}

	t.Run("should return error if applying the log level of a V3 dogu fails", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().Get(testCtx, "test", metav1.GetOptions{}).Return(v3DoguWithDescriptor(descriptorWithConfigurableKeys("mainLogLevel")), nil)
		doguClientMock.EXPECT().Apply(testCtx, mock.Anything, mock.Anything).Return(nil, assert.AnError)
		sut := &Interactor{doguClient: doguClientMock, namespace: "ecosystem"}

		// when
		err := sut.SetLogLevel(testCtx, "test", LevelInfo)

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.NotErrorIs(t, err, ErrLogLevelNotSupported)
	})

	t.Run("should write the log level and restart the dogu", func(t *testing.T) {
		// given
		repoMock := newMockDoguConfigRepository(t)
		repoMock.EXPECT().Get(testCtx, common.SimpleName("test")).Return(doguConfigWithLogLevel("ERROR"), nil)
		expectLogLevelWritten(t, repoMock, "DEBUG")
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().Get(testCtx, "test", metav1.GetOptions{}).Return(runningDogu(), nil)
		restartClientMock := newMockDoguRestartClient(t)
		restartClientMock.EXPECT().Create(context.WithoutCancel(testCtx), expectedRestart, metav1.CreateOptions{}).Return(expectedRestart, nil)
		sut := &Interactor{doguConfigRepository: repoMock, doguClient: doguClientMock, doguRestartClient: restartClientMock}

		// when
		err := sut.SetLogLevel(testCtx, "test", LevelDebug)

		// then
		require.NoError(t, err)
	})

	t.Run("should compare with the default of the dogu.json if no log level is configured", func(t *testing.T) {
		// given
		repoMock := newMockDoguConfigRepository(t)
		repoMock.EXPECT().Get(testCtx, common.SimpleName("test")).Return(doguConfigWithLogLevel(""), nil)
		registryMock := newMockLocalDoguRegistry(t)
		registryMock.EXPECT().GetCurrent(testCtx, "test").Return(descriptorWithDefaultLogLevel("WARN"), nil)
		expectLogLevelWritten(t, repoMock, "DEBUG")
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().Get(testCtx, "test", metav1.GetOptions{}).Return(runningDogu(), nil)
		restartClientMock := newMockDoguRestartClient(t)
		restartClientMock.EXPECT().Create(context.WithoutCancel(testCtx), expectedRestart, metav1.CreateOptions{}).Return(expectedRestart, nil)
		sut := &Interactor{doguConfigRepository: repoMock, localDoguRegistry: registryMock, doguClient: doguClientMock, doguRestartClient: restartClientMock}

		// when
		err := sut.SetLogLevel(testCtx, "test", LevelDebug)

		// then
		require.NoError(t, err)
	})

	t.Run("should neither write nor restart if the log level is unchanged", func(t *testing.T) {
		// given
		repoMock := newMockDoguConfigRepository(t)
		repoMock.EXPECT().Get(testCtx, common.SimpleName("test")).Return(doguConfigWithLogLevel("DEBUG"), nil)
		sut := &Interactor{doguConfigRepository: repoMock, doguClient: v2DoguClient(t)}

		// when
		err := sut.SetLogLevel(testCtx, "test", LevelDebug)

		// then
		require.NoError(t, err)
	})

	t.Run("should write but not restart a stopped dogu", func(t *testing.T) {
		// given
		repoMock := newMockDoguConfigRepository(t)
		repoMock.EXPECT().Get(testCtx, common.SimpleName("test")).Return(doguConfigWithLogLevel("ERROR"), nil)
		expectLogLevelWritten(t, repoMock, "WARN")
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().Get(testCtx, "test", metav1.GetOptions{}).Return(&v3beta1.Dogu{Spec: v3beta1.DoguSpec{Name: "test", Stopped: true}}, nil)
		sut := &Interactor{doguConfigRepository: repoMock, doguClient: doguClientMock}

		// when
		err := sut.SetLogLevel(testCtx, "test", LevelWarn)

		// then
		require.NoError(t, err)
	})

	t.Run("should return error if the dogu config cannot be read", func(t *testing.T) {
		// given
		repoMock := newMockDoguConfigRepository(t)
		repoMock.EXPECT().Get(testCtx, common.SimpleName("test")).Return(config.DoguConfig{}, assert.AnError)
		sut := &Interactor{doguConfigRepository: repoMock, doguClient: v2DoguClient(t)}

		// when
		err := sut.SetLogLevel(testCtx, "test", LevelDebug)

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "could not get current log level")
	})

	t.Run("should return error and not restart if the dogu config cannot be written", func(t *testing.T) {
		// given
		repoMock := newMockDoguConfigRepository(t)
		repoMock.EXPECT().Get(testCtx, common.SimpleName("test")).Return(doguConfigWithLogLevel("ERROR"), nil)
		repoMock.EXPECT().Update(testCtx, mock.Anything).Return(config.DoguConfig{}, assert.AnError)
		sut := &Interactor{doguConfigRepository: repoMock, doguClient: v2DoguClient(t)}

		// when
		err := sut.SetLogLevel(testCtx, "test", LevelDebug)

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "could not change log level from ERROR to DEBUG")
	})

	t.Run("should return error if the dogu cannot be read", func(t *testing.T) {
		// given
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().Get(testCtx, "test", metav1.GetOptions{}).Return(nil, assert.AnError)
		sut := &Interactor{doguClient: doguClientMock}

		// when
		err := sut.SetLogLevel(testCtx, "test", LevelDebug)

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "could not get dogu test")
	})

	t.Run("should return error if the restart fails", func(t *testing.T) {
		// given
		repoMock := newMockDoguConfigRepository(t)
		repoMock.EXPECT().Get(testCtx, common.SimpleName("test")).Return(doguConfigWithLogLevel("ERROR"), nil)
		expectLogLevelWritten(t, repoMock, "DEBUG")
		doguClientMock := newMockDoguClient(t)
		doguClientMock.EXPECT().Get(testCtx, "test", metav1.GetOptions{}).Return(runningDogu(), nil)
		restartClientMock := newMockDoguRestartClient(t)
		restartClientMock.EXPECT().Create(mock.Anything, mock.Anything, metav1.CreateOptions{}).Return(nil, assert.AnError)
		sut := &Interactor{doguConfigRepository: repoMock, doguClient: doguClientMock, doguRestartClient: restartClientMock}

		// when
		err := sut.SetLogLevel(testCtx, "test", LevelDebug)

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "unable to restart dogu test after setting new log level")
	})
}

func Test_parseLogLevel(t *testing.T) {
	tests := []struct {
		input    string
		expected LogLevel
	}{
		{"DEBUG", LevelDebug},
		{"debug", LevelDebug},
		{"INFO", LevelInfo},
		{"WARN", LevelWarn},
		{"ERROR", LevelError},
	}
	for _, tt := range tests {
		t.Run("should parse "+tt.input, func(t *testing.T) {
			// when
			actual, err := parseLogLevel(tt.input)

			// then
			require.NoError(t, err)
			assert.Equal(t, tt.expected, actual)
		})
	}

	for _, input := range []string{"UNKNOWN", ""} {
		t.Run("should return error for "+input, func(t *testing.T) {
			// when
			_, err := parseLogLevel(input)

			// then
			require.Error(t, err)
			assert.ErrorContains(t, err, "unknown log level")
		})
	}
}

func TestLogLevel_String(t *testing.T) {
	tests := []struct {
		input    LogLevel
		expected string
	}{
		{LevelDebug, "DEBUG"},
		{LevelInfo, "INFO"},
		{LevelWarn, "WARN"},
		{LevelError, "ERROR"},
		{LevelUnknown, "UNKNOWN"},
		{LogLevel(100), "WARN"},
	}
	for _, tt := range tests {
		t.Run("should return "+tt.expected, func(t *testing.T) {
			// when
			actual := tt.input.String()

			// then
			assert.Equal(t, tt.expected, actual)
		})
	}
}
