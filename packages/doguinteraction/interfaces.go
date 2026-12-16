package doguinteraction

import (
	"github.com/cloudogu/k8s-dogu-lib/v2/client"
)

type DoguInterface interface {
	client.DoguInterface
}

type DoguRestartInterface interface {
	client.DoguRestartInterface
}
