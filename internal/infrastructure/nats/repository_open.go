// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package nats

import (
	"context"
	"errors"
	"fmt"

	"github.com/linuxfoundation/lfx-v2-project-service/pkg/constants"
	"github.com/nats-io/nats.go/jetstream"
)

// OpenOption adjusts how OpenRepository opens the stores.
type OpenOption func(*openOptions)

type openOptions struct {
	optionalFormation bool
}

// WithOptionalFormation lets the repository open when the project-formation bucket has not
// been provisioned yet, leaving ProjectFormation nil. Tools that never touch formation
// records use it so they keep working against an environment that predates the bucket; the
// API keeps the bucket mandatory.
func WithOptionalFormation() OpenOption {
	return func(o *openOptions) { o.optionalFormation = true }
}

// OpenRepository opens all NATS KV and object stores used by the project repository.
func OpenRepository(ctx context.Context, js jetstream.JetStream, opts ...OpenOption) (*NatsRepository, error) {
	var options openOptions
	for _, opt := range opts {
		opt(&options)
	}

	repo := &NatsRepository{}

	projectsKV, err := js.KeyValue(ctx, constants.KVStoreNameProjects)
	if err != nil {
		return nil, fmt.Errorf("open KV store %q: %w", constants.KVStoreNameProjects, err)
	}
	repo.Projects = projectsKV

	projectSettingsKV, err := js.KeyValue(ctx, constants.KVStoreNameProjectSettings)
	if err != nil {
		return nil, fmt.Errorf("open KV store %q: %w", constants.KVStoreNameProjectSettings, err)
	}
	repo.ProjectSettings = projectSettingsKV

	projectFormationKV, err := js.KeyValue(ctx, constants.KVStoreNameProjectFormation)
	switch {
	case err == nil:
		repo.ProjectFormation = projectFormationKV
	case options.optionalFormation && errors.Is(err, jetstream.ErrBucketNotFound):
		// Leave ProjectFormation nil: the bucket is not provisioned in this environment.
	default:
		return nil, fmt.Errorf("open KV store %q: %w", constants.KVStoreNameProjectFormation, err)
	}

	linksKV, err := js.KeyValue(ctx, constants.KVStoreNameProjectLinks)
	if err != nil {
		return nil, fmt.Errorf("open KV store %q: %w", constants.KVStoreNameProjectLinks, err)
	}
	repo.Links = linksKV

	foldersKV, err := js.KeyValue(ctx, constants.KVStoreNameProjectFolders)
	if err != nil {
		return nil, fmt.Errorf("open KV store %q: %w", constants.KVStoreNameProjectFolders, err)
	}
	repo.Folders = foldersKV

	documentsKV, err := js.KeyValue(ctx, constants.KVStoreNameProjectDocuments)
	if err != nil {
		return nil, fmt.Errorf("open KV store %q: %w", constants.KVStoreNameProjectDocuments, err)
	}
	repo.Documents = documentsKV

	documentFiles, err := js.ObjectStore(ctx, constants.ObjectStoreNameProjectDocuments)
	if err != nil {
		return nil, fmt.Errorf("open object store %q: %w", constants.ObjectStoreNameProjectDocuments, err)
	}
	repo.DocumentFiles = documentFiles

	return repo, nil
}
