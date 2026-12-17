package logging

import (
	"fmt"

	pb "github.com/cloudogu/ces-control-api/generated/logging"
	"github.com/cloudogu/k8s-ces-control/packages/doguinteraction"
)

// CreateLogLevelFromProto maps protobuf log level to an internal log level used in application
func CreateLogLevelFromProto(pLevel pb.LogLevel) (doguinteraction.LogLevel, error) {
	switch pLevel {
	case pb.LogLevel_DEBUG:
		return doguinteraction.LevelDebug, nil
	case pb.LogLevel_INFO:
		return doguinteraction.LevelInfo, nil
	case pb.LogLevel_WARN:
		return doguinteraction.LevelWarn, nil
	case pb.LogLevel_ERROR:
		return doguinteraction.LevelErrorUnspecified, nil
	default:
		return doguinteraction.LevelErrorUnspecified, fmt.Errorf("unknown log level: %v", pLevel)
	}
}
