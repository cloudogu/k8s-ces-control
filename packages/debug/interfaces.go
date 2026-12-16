package debug

import (
	debugClientV1 "github.com/cloudogu/k8s-debug-mode-cr-lib/pkg/client/v1"
)

type debugModeInterface interface {
	debugClientV1.DebugModeInterface
}
