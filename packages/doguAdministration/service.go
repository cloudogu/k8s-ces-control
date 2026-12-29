package doguAdministration

import (
	"context"
	"fmt"

	v3 "github.com/cloudogu/k8s-blueprint-lib/v3/api/v3"

	pb "github.com/cloudogu/ces-control-api/generated/doguAdministration"
	"github.com/cloudogu/ces-control-api/generated/types"
	"github.com/cloudogu/k8s-ces-control/packages/doguinteraction"
	"github.com/sirupsen/logrus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const responseMessageMissingDoguName = "dogu name is empty"

// NewDoguAdministrationServer returns a new administration server instance to start/stop.. etc. Dogus.
func NewDoguAdministrationServer(blueprintLister BlueprintLister, installedDoguLister installedDoguLister, doguLifecycle doguLifecycle, doguLogLevelGetter doguLogLevelGetter) *server {
	return &server{
		blueprintLister:     blueprintLister,
		installedDoguLister: installedDoguLister,
		doguLifecycle:       doguLifecycle,
		doguLogLevelGetter:  doguLogLevelGetter,
	}
}

type server struct {
	pb.UnimplementedDoguAdministrationServer
	blueprintLister     BlueprintLister
	installedDoguLister installedDoguLister
	doguLifecycle       doguLifecycle
	doguLogLevelGetter  doguLogLevelGetter
}

// StartDogu starts the specified dogu
func (s *server) StartDogu(ctx context.Context, request *pb.DoguAdministrationRequest) (*types.BasicResponse, error) {
	doguName := request.DoguName
	if doguName == "" {
		return nil, status.Errorf(codes.InvalidArgument, responseMessageMissingDoguName)
	}

	err := s.doguLifecycle.StartDogu(ctx, doguName)
	if err != nil {
		return &types.BasicResponse{}, getGRPCInternalDoguActionError("start", err)
	}

	return &types.BasicResponse{}, err
}

// StopDogu stops the specified dogu
func (s *server) StopDogu(ctx context.Context, request *pb.DoguAdministrationRequest) (*types.BasicResponse, error) {
	doguName := request.DoguName
	if doguName == "" {
		return nil, status.Errorf(codes.InvalidArgument, responseMessageMissingDoguName)
	}

	err := s.doguLifecycle.StopDogu(ctx, doguName)
	if err != nil {
		return &types.BasicResponse{}, getGRPCInternalDoguActionError("stop", err)
	}

	return &types.BasicResponse{}, err
}

// RestartDogu restarts the specified dogu
func (s *server) RestartDogu(ctx context.Context, request *pb.DoguAdministrationRequest) (*types.BasicResponse, error) {
	doguName := request.DoguName
	if doguName == "" {
		return nil, status.Errorf(codes.InvalidArgument, responseMessageMissingDoguName)
	}

	err := s.doguLifecycle.RestartDogu(ctx, doguName)
	if err != nil {
		return &types.BasicResponse{}, getGRPCInternalDoguActionError("restart", err)
	}

	return &types.BasicResponse{}, nil
}

func getGRPCInternalDoguActionError(verb string, err error) error {
	return status.Errorf(codes.Internal, "%v", fmt.Errorf("failed to %s dogu: %w", verb, err).Error())
}

// GetDoguList returns the list of dogus to administrate (all)
func (s *server) GetDoguList(ctx context.Context, _ *pb.DoguListRequest) (*pb.DoguListResponse, error) {
	dogus, err := s.installedDoguLister.List(ctx)
	if err != nil {
		err = fmt.Errorf("failed to list installed dogus: %w", err)
		logrus.Error(err)
		return nil, err
	}

	return s.createDoguListResponse(ctx, dogus), nil
}

func (s *server) createDoguListResponse(ctx context.Context, dogus []doguinteraction.Dogu) *pb.DoguListResponse {
	var result []*pb.Dogu

	for _, dogu := range dogus {
		logLevel, err := s.doguLogLevelGetter.GetLogLevel(ctx, dogu.Name)
		if err != nil {
			logrus.Warn(err)
		}

		result = append(result, &pb.Dogu{
			Name:        dogu.Name,
			DisplayName: dogu.DisplayName,
			Version:     dogu.Version,
			AppVersion:  dogu.AppVersion,
			Description: dogu.Description,
			Tags:        dogu.Tags,
			LogLevel:    logLevel.String(),
			Category:    dogu.Category,
		})
	}

	return &pb.DoguListResponse{
		Dogus: result,
	}
}

func (s *server) GetBlueprintId(ctx context.Context, _ *pb.DoguBlueprinitIdRequest) (*pb.DoguBlueprintIdResponse, error) {
	bpList, err := s.blueprintLister.List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "could not get blueprint list")
	}

	if len(bpList.Items) == 0 {
		return nil, status.Errorf(codes.NotFound, "could not find blueprintID")
	}

	if len(bpList.Items) >= 2 {
		logrus.Warn("multiple blueprints found")
	}

	currentBlueprint := getLatestBlueprint(bpList)

	return &pb.DoguBlueprintIdResponse{BlueprintId: getResponseString(currentBlueprint)}, nil
}

func getResponseString(bp *v3.Blueprint) string {
	var currentBlueprintId string
	// For the rare case that the blueprint has an empty displayName, we return the name of the blueprint
	if bp.Spec.DisplayName == "" {
		currentBlueprintId = bp.Name
	} else {
		currentBlueprintId = bp.Spec.DisplayName
	}

	return currentBlueprintId
}

func getLatestBlueprint(list *v3.BlueprintList) *v3.Blueprint {
	var oldestBp *v3.Blueprint
	for _, bp := range list.Items {
		if oldestBp == nil {
			oldestBp = &bp
			continue
		}
		if bp.CreationTimestamp.Before(&oldestBp.CreationTimestamp) {
			oldestBp = &bp
		}
	}

	return oldestBp
}
