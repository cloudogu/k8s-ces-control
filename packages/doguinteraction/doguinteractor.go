package doguinteraction

import (
	"context"
	"fmt"

	v2 "github.com/cloudogu/k8s-dogu-lib/v2/api/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type defaultDoguInterActor struct {
	doguClient        DoguInterface
	doguRestartClient DoguRestartInterface
}

// NewDefaultDoguInterActor creates a new instance of defaultDoguInterActor.
func NewDefaultDoguInterActor(doguClient DoguInterface, doguRestartClient DoguRestartInterface) *defaultDoguInterActor {
	return &defaultDoguInterActor{
		doguClient:        doguClient,
		doguRestartClient: doguRestartClient,
	}
}

// StartDogu starts the specified dogu.
func (ddi *defaultDoguInterActor) StartDogu(ctx context.Context, doguName string) error {
	if doguName == "" {
		return emptyDoguNameError()
	}

	return ddi.startStopDogu(ctx, doguName, false)
}

// StopDogu stops the specified dogu.
func (ddi *defaultDoguInterActor) StopDogu(ctx context.Context, doguName string) error {
	if doguName == "" {
		return emptyDoguNameError()
	}

	return ddi.startStopDogu(ctx, doguName, true)
}

// RestartDogu restarts the specified dogu.
func (ddi *defaultDoguInterActor) RestartDogu(ctx context.Context, doguName string) error {
	if doguName == "" {
		return emptyDoguNameError()
	}

	doguRestart := &v2.DoguRestart{
		ObjectMeta: metav1.ObjectMeta{
			GenerateName: fmt.Sprintf("%s-", doguName),
		},
		Spec: v2.DoguRestartSpec{
			DoguName: doguName,
		},
	}
	if _, err := ddi.doguRestartClient.Create(ctx, doguRestart, metav1.CreateOptions{}); err != nil {
		return fmt.Errorf("failed to restart dogu %s: %w", doguName, err)
	}

	return nil
}

func emptyDoguNameError() error {
	return fmt.Errorf("dogu name must not be empty")
}

func (ddi *defaultDoguInterActor) startStopDogu(ctx context.Context, doguName string, shouldStop bool) error {
	dogu, err := ddi.doguClient.Get(ctx, doguName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("failed to get dogu %s: %w", doguName, err)
	}

	dogu.Spec.Stopped = shouldStop

	_, err = ddi.doguClient.UpdateSpecWithRetry(ctx, dogu, func(spec v2.DoguSpec) v2.DoguSpec {
		spec.Stopped = shouldStop
		return spec
	}, metav1.UpdateOptions{})

	if err != nil {
		return fmt.Errorf("failed to start/stop dogu %s: %w", doguName, err)
	}

	return nil
}
