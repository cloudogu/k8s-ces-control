package doguinteraction

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	common "github.com/cloudogu/ces-commons-lib/dogu"
	"github.com/cloudogu/dogu-lib/doguv3"
	"github.com/cloudogu/k8s-dogu-lib/v3/api/v3beta1"
	v3beta1ac "github.com/cloudogu/k8s-dogu-lib/v3/applyconfiguration/api/v3beta1"
	"github.com/cloudogu/k8s-registry-lib/config"
	"github.com/sirupsen/logrus"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	v2LogLevelConfigKey      = "logging/root"
	v3LogLevelMappedValueKey = "mainLogLevel"
)

// ErrLogLevelNotSupported reports that the log level of a dogu cannot be set, e.g. because a V3 dogu does not support it.
var ErrLogLevelNotSupported = errors.New("log level not supported")

func logLevelNotFoundError(err error) error {
	return fmt.Errorf("could not get current log level: %w", err)
}

// LogLevel is the log level that can be defined for a dogu.
type LogLevel int

const (
	LevelError LogLevel = iota
	LevelWarn
	LevelInfo
	LevelDebug
	LevelUnknown
)

// String converts LogLevel type to a string
func (l LogLevel) String() string {
	switch l {
	case LevelDebug:
		return "DEBUG"
	case LevelInfo:
		return "INFO"
	case LevelWarn:
		return "WARN"
	case LevelError:
		return "ERROR"
	case LevelUnknown:
		return "UNKNOWN"
	default:
		return "WARN"
	}
}

// parseLogLevel maps a string to a LogLevel, ignoring case.
func parseLogLevel(sLevel string) (LogLevel, error) {
	switch strings.ToUpper(sLevel) {
	case LevelError.String():
		return LevelError, nil
	case LevelWarn.String():
		return LevelWarn, nil
	case LevelInfo.String():
		return LevelInfo, nil
	case LevelDebug.String():
		return LevelDebug, nil
	default:
		return LevelError, errors.New("unknown log level")
	}
}

// GetLogLevel returns the log level currently set for the given dogu.
//
// For a V3 dogu, the log level is read from the Mapped Value mainLogLevel, ignoring case.
// If it is not set or invalid, LevelUnknown is returned without an error.
//
// For a v2 dogu, the log level is read from the dogu config. If the dogu config has no log level, the default of the
// dogu.json is used. If neither is set or the value is invalid, LevelError is returned without an error.
//
// An error is only returned if the Dogu CR, the dogu config or the dogu.json cannot be read.
func (d *Interactor) GetLogLevel(ctx context.Context, doguName string) (LogLevel, error) {
	dogu, err := d.doguClient.Get(ctx, doguName, metav1.GetOptions{})
	if err != nil {
		return LevelError, logLevelNotFoundError(fmt.Errorf("could not get dogu %s: %w", doguName, err))
	}

	if dogu.IsV3() {
		return v3LogLevel(dogu), nil
	}

	_, level, err := d.readLogLevel(ctx, doguName)
	return level, err
}

func v3LogLevel(dogu *v3beta1.Dogu) LogLevel {
	levelStr, ok := dogu.Spec.MappedValues[v3LogLevelMappedValueKey]
	if !ok {
		return LevelUnknown
	}

	level, err := parseLogLevel(levelStr)
	if err != nil {
		logrus.Warnf("invalid log level set for V3 dogu %s in mapped value %s: %s", dogu.Spec.Name, v3LogLevelMappedValueKey, levelStr)
		return LevelUnknown
	}

	return level
}

// SetLogLevel sets the log level of the given dogu. It does not wait for the change to take effect.
//
// For a V3 dogu, the Mapped Value mainLogLevel is set.
// k8s-ces-control does not restart a V3 dogu.
//
// For a v2 dogu, the log level is written into the dogu config and the dogu is restarted if the log level changed
// and the dogu is not stopped.
func (d *Interactor) SetLogLevel(ctx context.Context, doguName string, level LogLevel) error {
	dogu, err := d.doguClient.Get(ctx, doguName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("unable to set log level: could not get dogu %s: %w", doguName, err)
	}

	if dogu.IsV3() {
		return d.setV3LogLevel(ctx, dogu, level)
	}

	return d.setV2LogLevel(ctx, dogu, level)
}

func (d *Interactor) setV3LogLevel(ctx context.Context, dogu *v3beta1.Dogu, level LogLevel) error {
	doguName := dogu.Spec.Name
	if err := checkV3LogLevelSupported(dogu); err != nil {
		return err
	}

	mappedValue := map[string]string{v3LogLevelMappedValueKey: strings.ToLower(level.String())}
	doguApplyConfig := v3beta1ac.Dogu(doguName, d.namespace).WithSpec(v3beta1ac.DoguSpec().WithMappedValues(mappedValue))
	if _, err := d.doguClient.Apply(ctx, doguApplyConfig, metav1.ApplyOptions{FieldManager: logLevelFieldManager, Force: true}); err != nil {
		return fmt.Errorf("unable to set log level of V3 dogu %s: %w", doguName, err)
	}

	logrus.Debugf("applied new log level %s for V3 dogu %s", level, doguName)
	return nil
}

// checkV3LogLevelSupported returns ErrLogLevelNotSupported if the V3 dogu has no valid Dogu Descriptor or does not
// declare mainLogLevel in its ConfigurableKeys.
func checkV3LogLevelSupported(dogu *v3beta1.Dogu) error {
	descriptor, err := doguv3.Parse(dogu.Status.Descriptor)
	if err != nil {
		return fmt.Errorf("%w: V3 dogu %s has no valid dogu descriptor, it may not be ready yet: %w", ErrLogLevelNotSupported, dogu.Spec.Name, err)
	}

	if !slices.Contains(descriptor.ConfigurableKeys, v3LogLevelMappedValueKey) {
		return fmt.Errorf("%w: V3 dogu %s does not support the configurable key %s", ErrLogLevelNotSupported, dogu.Spec.Name, v3LogLevelMappedValueKey)
	}

	return nil
}

func (d *Interactor) setV2LogLevel(ctx context.Context, dogu *v3beta1.Dogu, level LogLevel) error {
	doguName := dogu.Spec.Name
	changed, err := d.writeLogLevel(ctx, doguName, level)
	if err != nil {
		return fmt.Errorf("unable to set log level: %w", err)
	}
	if !changed {
		return nil
	}

	if dogu.Spec.Stopped {
		logrus.Debugf("dogu %s is stopped, no restart needed for log level change", doguName)
		return nil
	}

	if err = d.RestartDogu(context.WithoutCancel(ctx), doguName); err != nil {
		return fmt.Errorf("unable to restart dogu %s after setting new log level: %w", doguName, err)
	}

	logrus.Debugf("Restarted dogu %s", doguName)
	return nil
}

// writeLogLevel writes the log level into the dogu config and reports whether it changed.
func (d *Interactor) writeLogLevel(ctx context.Context, doguName string, level LogLevel) (changed bool, err error) {
	doguConfig, currentLevel, err := d.readLogLevel(ctx, doguName)
	if err != nil {
		return false, err
	}

	if currentLevel == level {
		return false, nil
	}

	newConfig, err := doguConfig.Set(v2LogLevelConfigKey, config.Value(level.String()))
	if err != nil {
		return false, fmt.Errorf("could not set log level %s in dogu config: %w", level, err)
	}

	_, err = d.doguConfigRepository.Update(ctx, config.DoguConfig{DoguName: doguConfig.DoguName, Config: newConfig})
	if err != nil {
		return false, fmt.Errorf("could not change log level from %s to %s: %w", currentLevel, level, err)
	}

	logrus.Debugf("written new log level %s for dogu %s", level, doguName)
	return true, nil
}

func (d *Interactor) readLogLevel(ctx context.Context, doguName string) (config.DoguConfig, LogLevel, error) {
	doguConfig, err := d.doguConfigRepository.Get(ctx, common.SimpleName(doguName))
	if err != nil {
		return config.DoguConfig{}, LevelError, logLevelNotFoundError(err)
	}

	level, err := d.currentLogLevel(ctx, doguName, doguConfig)
	if err != nil {
		return config.DoguConfig{}, LevelError, logLevelNotFoundError(err)
	}

	return doguConfig, level, nil
}

func (d *Interactor) currentLogLevel(ctx context.Context, doguName string, doguConfig config.DoguConfig) (LogLevel, error) {
	configuredLevel, _ := doguConfig.Get(v2LogLevelConfigKey)
	levelStr := string(configuredLevel)

	if levelStr == "" {
		logrus.Debugf("config log level is empty, try to get default log level from dogu.json")
		var err error
		levelStr, err = d.defaultLogLevel(ctx, doguName)
		if err != nil {
			return LevelError, fmt.Errorf("could not get default log level from dogu.json: %w", err)
		}
	}

	if levelStr == "" {
		logrus.Warnf("log level for dogu %s is neither set in config nor in dogu.json", doguName)
		return LevelError, nil
	}

	level, err := parseLogLevel(levelStr)
	if err != nil {
		logrus.Warnf("invalid log level set for dogu %s: %s", doguName, levelStr)
		return LevelError, nil
	}

	return level, nil
}

func (d *Interactor) defaultLogLevel(ctx context.Context, doguName string) (string, error) {
	doguJson, err := d.localDoguRegistry.GetCurrent(ctx, doguName)
	if err != nil {
		return "", fmt.Errorf("could not get dogu.json of dogu %s: %w", doguName, err)
	}

	for _, field := range doguJson.Configuration {
		if field.Name == v2LogLevelConfigKey {
			return field.Default, nil
		}
	}

	return "", nil
}
