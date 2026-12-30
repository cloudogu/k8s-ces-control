package doguinteraction

import (
	"context"
	"fmt"
	"slices"

	cloudoguerrors "github.com/cloudogu/ces-commons-lib/errors"
	"github.com/cloudogu/dogu-lib/doguv3"
	"github.com/cloudogu/k8s-dogu-lib/v3/api/v3beta1"
	"github.com/sirupsen/logrus"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// warpTag marks a dogu as a regular dogu in the Admin dogu. Dogus without it are shown as System Dogus.
const warpTag = "warp"

// DoguApiVersion is the Dogu API Version of a dogu.
type DoguApiVersion string

const (
	DoguApiVersionV2 DoguApiVersion = "v2"
	DoguApiVersionV3 DoguApiVersion = "v3"
)

// Dogu describes an installed dogu independent of its Dogu API Version.
type Dogu struct {
	// Name is the simple name of the dogu, e.g. "redmine".
	Name        string
	DisplayName string
	Description string
	// Version is the dogu version. For V3 dogus it is the version of the dogu chart.
	Version string
	// AppVersion is the version of the application inside a V3 dogu. It is empty for v2 dogus and for V3 dogus whose app version is unknown.
	AppVersion     string
	Tags           []string
	Category       string
	DoguApiVersion DoguApiVersion
	HasMetadata    bool
}

// List returns all installed dogus, determined by their Dogu CRs.
// v2 dogus without a dogu.json in the Local Dogu Registry are skipped; any other error of the Local Dogu Registry is returned.
// V3 dogus are always listed as regular dogus, even without a Dogu Descriptor.
func (d *Interactor) List(ctx context.Context) ([]Dogu, error) {
	doguCRs, err := d.doguClient.List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list dogu CRs: %w", err)
	}

	dogus := make([]Dogu, 0, len(doguCRs.Items))
	for i := range doguCRs.Items {
		doguCR := &doguCRs.Items[i]
		if doguCR.IsV3() {
			dogus = append(dogus, v3Dogu(doguCR))
			continue
		}

		dogu, ok, err := d.v2Dogu(ctx, doguCR)
		if err != nil {
			return nil, err
		}
		if ok {
			dogus = append(dogus, dogu)
		}
	}

	return dogus, nil
}

// v2Dogu reads the metadata of a v2 dogu from its dogu.json. It reports false if the dogu.json does not exist.
func (d *Interactor) v2Dogu(ctx context.Context, doguCR *v3beta1.Dogu) (Dogu, bool, error) {
	doguJson, err := d.localDoguRegistry.GetCurrent(ctx, doguCR.Spec.Name)
	if cloudoguerrors.IsNotFoundError(err) {
		logrus.Warnf("skipping v2 dogu %s in dogu list, it has no dogu.json in the local dogu registry: %v", doguCR.Spec.Name, err)
		return Dogu{}, false, nil
	}
	if err != nil {
		return Dogu{}, false, fmt.Errorf("failed to read dogu.json of v2 dogu %s: %w", doguCR.Spec.Name, err)
	}

	return Dogu{
		Name:           doguJson.GetSimpleName(),
		DisplayName:    doguJson.DisplayName,
		Description:    doguJson.Description,
		Version:        doguJson.Version,
		Tags:           doguJson.Tags,
		Category:       doguJson.Category,
		DoguApiVersion: DoguApiVersionV2,
		HasMetadata:    true,
	}, true, nil
}

func v3Dogu(doguCR *v3beta1.Dogu) Dogu {
	dogu := Dogu{
		Name:           doguCR.Spec.Name,
		DisplayName:    doguCR.Spec.Name,
		Version:        doguCR.Status.InstalledVersion,
		AppVersion:     doguCR.Status.AppVersion,
		DoguApiVersion: DoguApiVersionV3,
	}
	if dogu.Version == "" {
		dogu.Version = doguCR.Spec.Version
	}

	descriptor, err := doguv3.Parse(doguCR.Status.Descriptor)
	if err != nil {
		logrus.Warnf("V3 dogu %s has no valid dogu descriptor, listing it without metadata: %v", doguCR.Spec.Name, err)
		dogu.Tags = []string{warpTag}
		return dogu
	}

	if descriptor.DisplayName != "" {
		dogu.DisplayName = descriptor.DisplayName
	}
	dogu.Description = descriptor.Description
	dogu.Tags = withWarpTag(descriptor.Tags)
	if len(descriptor.Categories) > 0 {
		dogu.Category = descriptor.Categories[0]
	}
	dogu.HasMetadata = true

	return dogu
}

// withWarpTag returns the tags with the warp tag, so that the Admin dogu never classifies a V3 dogu as System Dogu.
func withWarpTag(tags []string) []string {
	if slices.Contains(tags, warpTag) {
		return tags
	}
	return append(slices.Clone(tags), warpTag)
}
