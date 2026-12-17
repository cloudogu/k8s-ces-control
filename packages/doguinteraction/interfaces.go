package doguinteraction

import (
	"context"

	common "github.com/cloudogu/ces-commons-lib/dogu"
	"github.com/cloudogu/cesapp-lib/core"
	doguv2 "github.com/cloudogu/k8s-dogu-lib/v3/api/v2"
	"github.com/cloudogu/k8s-dogu-lib/v3/api/v3beta1"
	v3beta1ac "github.com/cloudogu/k8s-dogu-lib/v3/applyconfiguration/api/v3beta1"
	"github.com/cloudogu/k8s-registry-lib/config"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// doguClient reads and writes Dogu CRs in the v3beta1 representation.
type doguClient interface {
	List(ctx context.Context, opts metav1.ListOptions) (*v3beta1.DoguList, error)
	Get(ctx context.Context, name string, opts metav1.GetOptions) (*v3beta1.Dogu, error)
	Apply(ctx context.Context, dogu *v3beta1ac.DoguApplyConfiguration, opts metav1.ApplyOptions) (*v3beta1.Dogu, error)
}

// doguRestartClient creates DoguRestart CRs, which only exist in the v2 API.
type doguRestartClient interface {
	Create(ctx context.Context, doguRestart *doguv2.DoguRestart, opts metav1.CreateOptions) (*doguv2.DoguRestart, error)
}

// localDoguRegistry provides the dogu.json of the v2 dogus from the Local Dogu Registry.
type localDoguRegistry interface {
	// GetCurrent retrieves the dogu.json of the currently installed version of the given dogu.
	GetCurrent(ctx context.Context, simpleDoguName string) (*core.Dogu, error)
}

type doguConfigRepository interface {
	Get(ctx context.Context, name common.SimpleName) (config.DoguConfig, error)
	Update(ctx context.Context, doguConfig config.DoguConfig) (config.DoguConfig, error)
}
