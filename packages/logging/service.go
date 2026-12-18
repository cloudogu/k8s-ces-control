package logging

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cloudogu/k8s-ces-control/packages/doguinteraction"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/cloudogu/ces-control-api/generated/logging"
	"github.com/cloudogu/k8s-ces-control/packages/stream"
	"github.com/sirupsen/logrus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	errMissingDoguName = errors.New("dogu name should not be empty")
)

type doguLogMessagesServer interface {
	pb.DoguLogMessages_GetForDoguServer
}

//nolint:unused
//goland:noinspection GoUnusedType
type doguLogMessagesQueryServer interface {
	pb.DoguLogMessages_QueryForDoguServer
}

type doguLogLevelSetter interface {
	// SetLogLevel sets the log level of the given dogu and restarts it if necessary.
	SetLogLevel(ctx context.Context, doguName string, level doguinteraction.LogLevel) error
}

// NewLoggingService creates a new logging service.
func NewLoggingService(provider logProvider, doguLogLevelSetter doguLogLevelSetter) *loggingService {
	return &loggingService{
		logProvider:        provider,
		doguLogLevelSetter: doguLogLevelSetter,
	}
}

type loggingService struct {
	pb.UnimplementedDoguLogMessagesServer
	logProvider        logProvider
	doguLogLevelSetter doguLogLevelSetter
}

// QueryForDogu writes dogu log messages into the stream of the given server.
func (s *loggingService) QueryForDogu(request *pb.DoguLogMessageQueryRequest, server pb.DoguLogMessages_QueryForDoguServer) error {
	doguName := request.DoguName
	if doguName == "" {
		return createInternalErr(errMissingDoguName, codes.InvalidArgument)
	}

	var filter = ""
	if request.Filter != nil {
		filter = request.GetFilter()
	}

	var startDate time.Time
	if request.GetStartDate() != nil {
		startDate = request.GetStartDate().AsTime()
	}

	var endDate time.Time
	if request.GetEndDate() != nil {
		endDate = request.GetEndDate().AsTime()
	}

	logrus.Debugf("retrieving log messages from %s to %s for dogu '%s' with filter %s", startDate, endDate, doguName, filter)

	logLines, err := s.logProvider.queryLogs(doguName, startDate, endDate, filter)
	if err != nil {
		logrus.Errorf("error reading logs: %v", err)
		return createInternalErr(err, codes.InvalidArgument)
	}

	for _, line := range logLines {
		err := server.Send(&pb.DoguLogMessage{
			Timestamp: timestamppb.New(line.timestamp),
			Message:   line.value,
		})
		if err != nil {
			logrus.Errorf("error writing log-lines to stream: %v", err)
			return createInternalErr(err, codes.InvalidArgument)
		}
	}

	return nil
}

// GetForDogu writes dogu log messages into the stream of the given server.
func (s *loggingService) GetForDogu(request *pb.DoguLogMessageRequest, server pb.DoguLogMessages_GetForDoguServer) error {
	linesCount := int(request.LineCount)
	doguName := request.DoguName
	// delegate to an orderly named method because GetForDogu is misleading but cannot be renamed due to the
	// distributed nature of GRPC definitions
	return writeLogLinesToStream(s.logProvider, doguName, linesCount, server)
}

// ApplyLogLevelWithRestart sets the log level for a specific dogu. Restarting the dogu, if needed, is up to
// the dogu interactor.
// FailedPrecondition is returned if the dogu does not support setting the log level.
func (s *loggingService) ApplyLogLevelWithRestart(ctx context.Context, req *pb.LogLevelRequest) (res *emptypb.Empty, err error) {
	doguName := req.DoguName

	createInternalErrWithCtx := wrapCreateInternalErrWithContext(fmt.Sprintf("error occurred in ApplyLogLevelWithRestart for dogu \"%s\"", doguName))

	if strings.TrimSpace(doguName) == "" {
		return nil, createInternalErrWithCtx(errMissingDoguName, codes.InvalidArgument)
	}

	lLevel, err := CreateLogLevelFromProto(req.GetLogLevel())
	if err != nil {
		return nil, createInternalErrWithCtx(fmt.Errorf("unable to map log level from proto message: %w", err), codes.InvalidArgument)
	}

	if err = s.doguLogLevelSetter.SetLogLevel(ctx, doguName, lLevel); err != nil {
		if errors.Is(err, doguinteraction.ErrLogLevelNotSupported) {
			return nil, createInternalErrWithCtx(err, codes.FailedPrecondition)
		}

		return nil, createInternalErrWithCtx(err, codes.Internal)
	}

	return &emptypb.Empty{}, nil
}

func writeLogLinesToStream(logProvider logProvider, doguName string, linesCount int, server doguLogMessagesServer) error {
	if doguName == "" {
		return createInternalErr(errMissingDoguName, codes.InvalidArgument)
	}
	logrus.Debugf("retrieving %d line(s) of log messages for dogu '%s'", linesCount, doguName)

	logLines, err := logProvider.getLogs(doguName, linesCount)
	if err != nil {
		logrus.Errorf("error reading logs: %v", err)
		return createInternalErr(err, codes.InvalidArgument)
	}

	compressedMessagesBytes, err := compressMessages(doguName, logLines)
	if err != nil {
		logrus.Errorf("error compressing message: %v", err)
		return createInternalErr(err, codes.Internal)
	}

	err = stream.WriteToStream(compressedMessagesBytes, server)
	if err != nil {
		logrus.Errorf("error writing logs to stream: %v", err)
		return createInternalErr(err, codes.Internal)
	}

	return nil
}

func compressMessages(doguName string, logLines []logLine) ([]byte, error) {
	if len(logLines) <= 0 {
		return []byte{}, nil
	}

	compressedMessages := bytes.NewBuffer(nil)
	zipWriter := zip.NewWriter(compressedMessages)
	logFileMetadata := zip.FileHeader{
		Name:     fmt.Sprintf("%s.log", doguName),
		Modified: time.Now(),
		Method:   zip.Deflate,
	}

	writer, err := zipWriter.CreateHeader(&logFileMetadata)
	if err != nil {
		return nil, err
	}

	totalWrittenBytes := 0
	for _, line := range logLines {
		writtenBytes, err := writer.Write([]byte(line.value + "\n"))
		if err != nil {
			return nil, err
		}
		totalWrittenBytes += writtenBytes
	}

	_ = zipWriter.Close()
	logrus.Debugf("wrote %d byte(s) to archive", totalWrittenBytes)
	return compressedMessages.Bytes(), nil
}

func createInternalErr(err error, code codes.Code) error {
	logrus.Error(err)
	return status.Error(code, err.Error())
}

func wrapCreateInternalErrWithContext(errCtx string) func(error, codes.Code) error {
	return func(err error, code codes.Code) error {
		contextError := fmt.Errorf("%s : %w", errCtx, err)

		return createInternalErr(contextError, code)
	}
}
