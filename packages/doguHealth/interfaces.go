package doguHealth

import (
	"context"

	"github.com/cloudogu/k8s-dogu-lib/v3/api/v3beta1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// doguClient reads Dogu CRs in the v3beta1 representation.
type doguClient interface {
	Get(ctx context.Context, name string, opts metav1.GetOptions) (*v3beta1.Dogu, error)
	List(ctx context.Context, opts metav1.ListOptions) (*v3beta1.DoguList, error)
}
