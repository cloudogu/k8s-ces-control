package main

import (
	backupClientV1 "github.com/cloudogu/k8s-backup-lib/client/typed/api/v1"
	"github.com/cloudogu/k8s-ces-control/packages/doguAdministration"
	componentClientV1 "github.com/cloudogu/k8s-component-lib/client"
	debugClientV1 "github.com/cloudogu/k8s-debug-mode-cr-lib/pkg/client/v1"
	doguV2Client "github.com/cloudogu/k8s-dogu-lib/v3/client/typed/api/v2"
	doguV3beta1Client "github.com/cloudogu/k8s-dogu-lib/v3/client/typed/api/v3beta1"
	supClientV1 "github.com/cloudogu/k8s-support-archive-lib/client/v1"
	"k8s.io/client-go/kubernetes"
	appsV1 "k8s.io/client-go/kubernetes/typed/apps/v1"
	batchv1 "k8s.io/client-go/kubernetes/typed/batch/v1"
	coreV1 "k8s.io/client-go/kubernetes/typed/core/v1"
)

//nolint:unused
//goland:noinspection GoUnusedType
type configMapInterface interface {
	coreV1.ConfigMapInterface
}

//nolint:unused
//goland:noinspection GoUnusedType
type coreV1Interface interface {
	coreV1.CoreV1Interface
}

//nolint:unused
//goland:noinspection GoUnusedType
type appsV1Interface interface {
	appsV1.AppsV1Interface
}

//nolint:unused
//goland:noinspection GoUnusedType
type batchV1Interface interface {
	batchv1.BatchV1Interface
}

//nolint:unused
//goland:noinspection GoUnusedType
type clusterClient interface {
	doguV3beta1Client.DogusGetter
	doguV2Client.DoguRestartsGetter
	doguAdministration.BlueprintLister
	kubernetes.Interface
	supClientV1.SupportArchiveV1Interface
	debugClientV1.DebugModeV1Interface
	backupClientV1.BackupsGetter
	backupClientV1.RestoresGetter
	backupClientV1.BackupSchedulesGetter
	componentClientV1.ComponentV1Alpha1Interface
}
