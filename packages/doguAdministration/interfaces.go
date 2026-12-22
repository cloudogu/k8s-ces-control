package doguAdministration

import (
	"context"

	v3 "github.com/cloudogu/k8s-blueprint-lib/v3/api/v3"
	"github.com/cloudogu/k8s-ces-control/packages/doguinteraction"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type BlueprintLister interface {
	List(ctx context.Context, opts metav1.ListOptions) (*v3.BlueprintList, error)
}

type installedDoguLister interface {
	// List returns all installed dogus.
	List(ctx context.Context) ([]doguinteraction.Dogu, error)
}

type doguLifecycle interface {
	// StartDogu starts the specified dogu
	StartDogu(ctx context.Context, doguName string) error
	// StopDogu stops the specified dogu
	StopDogu(ctx context.Context, doguName string) error
	// RestartDogu restarts the specified dogu
	RestartDogu(ctx context.Context, doguName string) error
}

type doguLogLevelGetter interface {
	// GetLogLevel returns the log level currently set for the specified dogu.
	GetLogLevel(ctx context.Context, doguName string) (doguinteraction.LogLevel, error)
}
