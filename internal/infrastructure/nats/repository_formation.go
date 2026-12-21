// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package nats

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain/models"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/constants"
	"github.com/nats-io/nats.go/jetstream"
)

func (s *NatsRepository) formations() kvCollection[models.ProjectFormation] {
	return kvCollection[models.ProjectFormation]{
		kv:         s.ProjectFormation,
		noun:       "project formation",
		notFound:   domain.ErrProjectFormationNotFound,
		projectUID: func(f *models.ProjectFormation) string { return f.UID },
	}
}

// GetProjectFormation gets a project's formation record along with its revision.
// A project that has no record yet returns domain.ErrProjectFormationNotFound.
func (s *NatsRepository) GetProjectFormation(ctx context.Context, projectUID string) (*models.ProjectFormation, uint64, error) {
	return s.formations().get(ctx, projectUID)
}

// PutProjectFormation stores a project's formation record. A zero revision creates the
// record and fails with domain.ErrRevisionMismatch when one already exists; a non-zero
// revision replaces the stored record and fails with domain.ErrRevisionMismatch when
// the revision is no longer current.
func (s *NatsRepository) PutProjectFormation(ctx context.Context, formation *models.ProjectFormation, revision uint64) error {
	if revision != 0 {
		return s.formations().update(ctx, formation.UID, formation, revision)
	}

	data, err := json.Marshal(formation)
	if err != nil {
		slog.ErrorContext(ctx, "error marshalling project formation into JSON", constants.ErrKey, err)
		return domain.ErrInternal
	}

	if _, err := s.ProjectFormation.Create(ctx, formation.UID, data); err != nil {
		if isJetStreamCASConflict(err) {
			slog.WarnContext(ctx, "project formation record already exists", constants.ErrKey, err)
			return domain.ErrRevisionMismatch
		}
		slog.ErrorContext(ctx, "error creating project formation in NATS KV store", constants.ErrKey, err)
		return domain.ErrInternal
	}

	return nil
}

// DeleteProjectFormation removes a project's formation record and reports whether there was one.
func (s *NatsRepository) DeleteProjectFormation(ctx context.Context, projectUID string) (bool, error) {
	if _, err := s.ProjectFormation.Get(ctx, projectUID); err != nil {
		if errors.Is(err, jetstream.ErrKeyNotFound) {
			return false, nil
		}
		slog.ErrorContext(ctx, "error getting project formation from NATS KV store before delete", constants.ErrKey, err)
		return false, domain.ErrInternal
	}

	if err := s.ProjectFormation.Delete(ctx, projectUID); err != nil {
		slog.ErrorContext(ctx, "error deleting project formation from NATS KV store", constants.ErrKey, err)
		return false, domain.ErrInternal
	}

	return true, nil
}
