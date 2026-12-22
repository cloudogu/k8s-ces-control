// Package doguinteraction encapsulates everything that differs between v2 dogus and V3 dogus.
// Callers list the installed dogus, start, stop and restart them and read and set their log level without knowing the Dogu API Version of a dogu.
package doguinteraction

import (
	"context"
	"errors"
	"fmt"

	doguv2 "github.com/cloudogu/k8s-dogu-lib/v3/api/v2"
	v3beta1ac "github.com/cloudogu/k8s-dogu-lib/v3/applyconfiguration/api/v3beta1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Field managers under which k8s-ces-control claims fields of Dogu CRs via Server-Side Apply.
const (
	stateFieldManager    = "k8s-ces-control-state"
	logLevelFieldManager = "k8s-ces-control-loglevel"
)

var errEmptyDoguName = errors.New("dogu name must not be empty")

// Interactor provides access to the dogus installed in the cluster.
type Interactor struct {
	namespace            string
	doguClient           doguClient
	doguRestartClient    doguRestartClient
	localDoguRegistry    localDoguRegistry
	doguConfigRepository doguConfigRepository
}

// New creates an Interactor.
func New(namespace string, doguClient doguClient, doguRestartClient doguRestartClient, localDoguRegistry localDoguRegistry, doguConfigRepository doguConfigRepository) *Interactor {
	return &Interactor{
		namespace:            namespace,
		doguClient:           doguClient,
		doguRestartClient:    doguRestartClient,
		localDoguRegistry:    localDoguRegistry,
		doguConfigRepository: doguConfigRepository,
	}
}

// StartDogu starts the given dogu. It does not wait for the dogu to be started.
func (d *Interactor) StartDogu(ctx context.Context, doguName string) error {
	return d.setStopped(ctx, doguName, false)
}

// StopDogu stops the given dogu. It does not wait for the dogu to be stopped.
func (d *Interactor) StopDogu(ctx context.Context, doguName string) error {
	return d.setStopped(ctx, doguName, true)
}

// setStopped claims only spec.stopped of the Dogu CR via Server-Side Apply, so that it does not compete with other controllers.
func (d *Interactor) setStopped(ctx context.Context, doguName string, stopped bool) error {
	if doguName == "" {
		return errEmptyDoguName
	}

	doguApplyConfig := v3beta1ac.Dogu(doguName, d.namespace).WithSpec(v3beta1ac.DoguSpec().WithStopped(stopped))
	if _, err := d.doguClient.Apply(ctx, doguApplyConfig, metav1.ApplyOptions{FieldManager: stateFieldManager, Force: true}); err != nil {
		action := "start"
		if stopped {
			action = "stop"
		}
		return fmt.Errorf("failed to %s dogu %s: %w", action, doguName, err)
	}

	return nil
}

// RestartDogu restarts the given dogu by creating a DoguRestart. It does not wait for the restart to take effect.
func (d *Interactor) RestartDogu(ctx context.Context, doguName string) error {
	if doguName == "" {
		return errEmptyDoguName
	}

	doguRestart := &doguv2.DoguRestart{
		GenerateName: fmt.Sprintf("%s-", doguName),
		Spec:         doguv2.DoguRestartSpec{DoguName: doguName},
	}

	if _, err := d.doguRestartClient.Create(ctx, doguRestart, metav1.CreateOptions{}); err != nil {
		return fmt.Errorf("failed to restart dogu %s: %w", doguName, err)
	}

	return nil
}
