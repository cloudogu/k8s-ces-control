package doguinteraction

import (
	"context"
	"errors"
	"fmt"
	"strings"

	common "github.com/cloudogu/ces-commons-lib/dogu"
	"github.com/cloudogu/k8s-registry-lib/config"
	"github.com/sirupsen/logrus"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const v2LogLevelConfigKey = "logging/root"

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
// For a V3 dogu, LevelUnknown is returned.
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
		return LevelUnknown, nil
	}

	_, level, err := d.readLogLevel(ctx, doguName)
	return level, err
}

// SetLogLevel sets the log level of the given dogu and restarts the dogu if the log level changed and the dogu is not stopped.
// It does not wait for the restart to take effect.
func (d *Interactor) SetLogLevel(ctx context.Context, doguName string, level LogLevel) error {
	changed, err := d.writeLogLevel(ctx, doguName, level)
	if err != nil {
		return fmt.Errorf("unable to set log level: %w", err)
	}
	if !changed {
		return nil
	}

	dogu, err := d.doguClient.Get(ctx, doguName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("unable to set log level: could not get dogu to check status: %w", err)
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
