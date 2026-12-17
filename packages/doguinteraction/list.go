package doguinteraction

import (
	"context"
	"fmt"
)

// Dogu describes an installed dogu independent of its Dogu API Version.
type Dogu struct {
	// Name is the simple name of the dogu, e.g. "redmine".
	Name        string
	DisplayName string
	Description string
	Version     string
	Tags        []string
	Category    string
}

// List returns all installed dogus.
func (d *Interactor) List(ctx context.Context) ([]Dogu, error) {
	doguJsons, err := d.localDoguRegistry.GetCurrentOfAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to read the local dogu registry: %w", err)
	}

	dogus := make([]Dogu, 0, len(doguJsons))
	for _, doguJson := range doguJsons {
		dogus = append(dogus, Dogu{
			Name:        doguJson.GetSimpleName(),
			DisplayName: doguJson.DisplayName,
			Description: doguJson.Description,
			Version:     doguJson.Version,
			Tags:        doguJson.Tags,
			Category:    doguJson.Category,
		})
	}

	return dogus, nil
}
