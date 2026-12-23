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

// formationKV returns the formation bucket, looking it up again if it was not there
// before. While the bucket does not exist it returns domain.ErrServiceUnavailable.
func (s *NatsRepository) formationKV(ctx context.Context) (INatsKeyValue, error) {
	s.formationMu.Lock()
	defer s.formationMu.Unlock()

	if s.ProjectFormation != nil {
		return s.ProjectFormation, nil
	}
	if s.openProjectFormation == nil {
		return nil, domain.ErrServiceUnavailable
	}

	kv, err := s.openProjectFormation(ctx)
	if err != nil {
		if errors.Is(err, jetstream.ErrBucketNotFound) {
			slog.WarnContext(ctx, "project formation bucket not found", constants.ErrKey, err)
			return nil, domain.ErrServiceUnavailable
		}
		slog.ErrorContext(ctx, "error opening project formation KV store", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}
	s.ProjectFormation = kv

	return kv, nil
}

func formations(kv INatsKeyValue) kvCollection[models.ProjectFormation] {
	return kvCollection[models.ProjectFormation]{
		kv:         kv,
		noun:       "project formation",
		notFound:   domain.ErrProjectFormationNotFound,
		projectUID: func(f *models.ProjectFormation) string { return f.UID },
	}
}

// GetProjectFormation gets a project's formation record along with its revision.
// A project that has no record yet returns domain.ErrProjectFormationNotFound.
func (s *NatsRepository) GetProjectFormation(ctx context.Context, projectUID string) (*models.ProjectFormation, uint64, error) {
	kv, err := s.formationKV(ctx)
	if err != nil {
		return nil, 0, err
	}
	return formations(kv).get(ctx, projectUID)
}

// ListAllProjectFormations returns every formation record. With no formation bucket
// there are no records, so the list is empty.
func (s *NatsRepository) ListAllProjectFormations(ctx context.Context) ([]*models.ProjectFormation, error) {
	kv, err := s.formationKV(ctx)
	if err != nil {
		if errors.Is(err, domain.ErrServiceUnavailable) {
			return []*models.ProjectFormation{}, nil
		}
		return nil, err
	}
	return formations(kv).list(ctx, func(*models.ProjectFormation) bool { return true })
}

// PutProjectFormation stores a project's formation record. A zero revision creates the
// record and fails with domain.ErrRevisionMismatch when one already exists; a non-zero
// revision replaces the stored record and fails with domain.ErrRevisionMismatch when
// the revision is no longer current.
func (s *NatsRepository) PutProjectFormation(ctx context.Context, formation *models.ProjectFormation, revision uint64) error {
	kv, err := s.formationKV(ctx)
	if err != nil {
		return err
	}

	if revision != 0 {
		return formations(kv).update(ctx, formation.UID, formation, revision)
	}

	data, err := json.Marshal(formation)
	if err != nil {
		slog.ErrorContext(ctx, "error marshalling project formation into JSON", constants.ErrKey, err)
		return domain.ErrInternal
	}

	if _, err := kv.Create(ctx, formation.UID, data); err != nil {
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
// With no formation bucket there is no record, so deleting a project is not blocked by it.
func (s *NatsRepository) DeleteProjectFormation(ctx context.Context, projectUID string) (bool, error) {
	kv, err := s.formationKV(ctx)
	if err != nil {
		if errors.Is(err, domain.ErrServiceUnavailable) {
			return false, nil
		}
		return false, err
	}

	if _, err := kv.Get(ctx, projectUID); err != nil {
		if errors.Is(err, jetstream.ErrKeyNotFound) {
			return false, nil
		}
		slog.ErrorContext(ctx, "error getting project formation from NATS KV store before delete", constants.ErrKey, err)
		return false, domain.ErrInternal
	}

	if err := kv.Delete(ctx, projectUID); err != nil {
		slog.ErrorContext(ctx, "error deleting project formation from NATS KV store", constants.ErrKey, err)
		return false, domain.ErrInternal
	}

	return true, nil
}
