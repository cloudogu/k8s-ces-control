package util

import (
	"context"
	"fmt"
	common "github.com/cloudogu/ces-commons-lib/dogu"
	"github.com/cloudogu/cesapp-lib/core"
)

type doguGetter struct {
	versionRegistry doguVersionRegistry
	doguRepository  localDoguDescriptorRepository
}

func NewDoguGetter(versionRegistry doguVersionRegistry, doguRepository localDoguDescriptorRepository) *doguGetter {
	return &doguGetter{
		versionRegistry: versionRegistry,
		doguRepository:  doguRepository,
	}
}

func (r *doguGetter) GetCurrent(ctx context.Context, simpleDoguName string) (*core.Dogu, error) {
	current, err := r.versionRegistry.GetCurrent(ctx, common.SimpleName(simpleDoguName))
	if err != nil {
		return nil, fmt.Errorf("failed to get current version for dogu %s: %w", simpleDoguName, err)
	}
	get, err := r.doguRepository.Get(ctx, current)
	if err != nil {
		return nil, fmt.Errorf("failed to get current dogu %s: %w", simpleDoguName, err)
	}
	return get, nil
}
