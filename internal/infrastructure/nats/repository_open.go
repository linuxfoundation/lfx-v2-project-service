// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package nats

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/linuxfoundation/lfx-v2-project-service/pkg/constants"
	"github.com/nats-io/nats.go/jetstream"
)

// OpenRepository opens all NATS KV and object stores used by the project repository.
// Every store is required except the project-formation bucket: while that one is not
// provisioned, only formation reads and writes are unavailable.
func OpenRepository(ctx context.Context, js jetstream.JetStream) (*NatsRepository, error) {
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

	repo.openProjectFormation = func(ctx context.Context) (INatsKeyValue, error) {
		kv, err := js.KeyValue(ctx, constants.KVStoreNameProjectFormation)
		if err != nil {
			return nil, err
		}
		return kv, nil
	}
	projectFormationKV, err := repo.openProjectFormation(ctx)
	switch {
	case err == nil:
		repo.ProjectFormation = projectFormationKV
	case errors.Is(err, jetstream.ErrBucketNotFound):
		slog.WarnContext(ctx, "project formation bucket not found, formation records are unavailable until it exists",
			"bucket", constants.KVStoreNameProjectFormation)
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
