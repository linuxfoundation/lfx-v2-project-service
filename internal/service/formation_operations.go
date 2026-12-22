// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"errors"
	"log/slog"
	"strconv"

	indexerConstants "github.com/linuxfoundation/lfx-v2-indexer-service/pkg/constants"
	indexerTypes "github.com/linuxfoundation/lfx-v2-indexer-service/pkg/types"
	projsvc "github.com/linuxfoundation/lfx-v2-project-service/api/project/v1/gen/project_service"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain/models"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/infrastructure/log"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/constants"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/misc"
)

// formationReady reports whether the service can serve formation requests. It is checked
// next to ServiceReady so a service built without a formation repository answers
// "unavailable" instead of failing on a nil dereference.
func (s *ProjectsService) formationReady() bool {
	return s.ServiceReady() && s.FormationRepository != nil
}

// resolveFormationRevision turns the If-Match header into the revision a formation write
// expects. Unlike the older endpoints, a missing header is 428 (ErrPreconditionRequired);
// a non-numeric value is still a validation error. With SKIP_ETAG_VALIDATION the current
// revision is fetched instead.
func (s *ProjectsService) resolveFormationRevision(ctx context.Context, ifMatch *string, fetchFn func() (uint64, error)) (uint64, error) {
	if !s.Config.SkipEtagValidation && ifMatch == nil {
		slog.WarnContext(ctx, "If-Match header is missing")
		return 0, domain.ErrPreconditionRequired
	}
	return s.resolveRevision(ctx, ifMatch, fetchFn)
}

// requireProject returns domain.ErrProjectNotFound when the project does not exist.
func (s *ProjectsService) requireProject(ctx context.Context, projectUID string) error {
	exists, err := s.ProjectRepository.ProjectExists(ctx, projectUID)
	if err != nil {
		slog.ErrorContext(ctx, "error checking if project exists", constants.ErrKey, err)
		return domain.ErrInternal
	}
	if !exists {
		slog.WarnContext(ctx, "project not found")
		return domain.ErrProjectNotFound
	}
	return nil
}

// GetProjectFormation gets a project's formation record. A project that has no record yet
// reads as an empty record with revision 0, which is the revision a first PUT must send.
func (s *ProjectsService) GetProjectFormation(ctx context.Context, payload *projsvc.GetProjectFormationPayload) (*projsvc.GetProjectFormationResult, error) {
	if !s.formationReady() {
		slog.ErrorContext(ctx, "NATS connection or store not initialized")
		return nil, domain.ErrServiceUnavailable
	}

	if payload == nil || payload.UID == "" {
		slog.WarnContext(ctx, "project UID is required")
		return nil, domain.ErrValidationFailed
	}

	ctx = log.AppendCtx(ctx, slog.String("project_uid", payload.UID))

	if err := s.requireProject(ctx, payload.UID); err != nil {
		return nil, err
	}

	formation, revision, err := s.FormationRepository.GetProjectFormation(ctx, payload.UID)
	if err != nil {
		if errors.Is(err, domain.ErrServiceUnavailable) {
			return nil, domain.ErrServiceUnavailable
		}
		if !errors.Is(err, domain.ErrProjectFormationNotFound) {
			slog.ErrorContext(ctx, "error getting project formation from store", constants.ErrKey, err)
			return nil, domain.ErrInternal
		}
		formation, revision = &models.ProjectFormation{UID: payload.UID}, 0
	}

	revisionStr := strconv.FormatUint(revision, 10)

	return &projsvc.GetProjectFormationResult{
		ProjectFormation: ConvertToServiceProjectFormation(formation),
		Etag:             &revisionStr,
	}, nil
}

// UpdateProjectFormation replaces a project's formation record with optimistic concurrency.
// Every writable field that is omitted is cleared. A project with no record yet is created
// by sending If-Match 0.
func (s *ProjectsService) UpdateProjectFormation(ctx context.Context, payload *projsvc.UpdateProjectFormationPayload) (*projsvc.ProjectFormation, error) {
	if !s.formationReady() {
		slog.ErrorContext(ctx, "NATS connection or store not initialized")
		return nil, domain.ErrServiceUnavailable
	}

	if payload == nil || payload.UID == "" {
		slog.WarnContext(ctx, "project UID is required")
		return nil, domain.ErrValidationFailed
	}

	ctx = log.AppendCtx(ctx, slog.String("project_uid", payload.UID))

	if err := validateFormationURLs(payload); err != nil {
		slog.WarnContext(ctx, "invalid project formation payload", constants.ErrKey, err)
		return nil, err
	}

	// The stored record and its revision are read together: the snapshot seeds the creation
	// time, so it must be the exact record the CAS write replaces.
	var existing *models.ProjectFormation
	var existingRevision uint64
	loadExisting := func() error {
		record, rev, err := s.FormationRepository.GetProjectFormation(ctx, payload.UID)
		if err != nil {
			if errors.Is(err, domain.ErrProjectFormationNotFound) {
				existing, existingRevision = nil, 0
				return nil
			}
			if errors.Is(err, domain.ErrServiceUnavailable) {
				return domain.ErrServiceUnavailable
			}
			slog.ErrorContext(ctx, "error getting project formation from store", constants.ErrKey, err)
			return domain.ErrInternal
		}
		existing, existingRevision = record, rev
		return nil
	}

	loaded := false
	revision, err := s.resolveFormationRevision(ctx, payload.IfMatch, func() (uint64, error) {
		if err := loadExisting(); err != nil {
			return 0, err
		}
		loaded = true
		return existingRevision, nil
	})
	if err != nil {
		return nil, err
	}
	ctx = log.AppendCtx(ctx, slog.String("etag", strconv.FormatUint(revision, 10)))

	if err := s.requireProject(ctx, payload.UID); err != nil {
		return nil, err
	}

	if !loaded {
		if err := loadExisting(); err != nil {
			return nil, err
		}
		// A stale If-Match would fail the CAS write anyway; reject it before the write.
		if existingRevision != revision {
			slog.WarnContext(ctx, "etag header is invalid", "revision", existingRevision)
			return nil, domain.ErrPreconditionFailed
		}
	}

	formation := ConvertToDBProjectFormation(payload, existing, s.currentTime().UTC())

	if err := s.FormationRepository.PutProjectFormation(ctx, formation, revision); err != nil {
		if errors.Is(err, domain.ErrRevisionMismatch) {
			slog.WarnContext(ctx, "etag header is invalid", constants.ErrKey, err)
			return nil, domain.ErrPreconditionFailed
		}
		slog.ErrorContext(ctx, "error writing project formation to store", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}

	action := indexerConstants.ActionUpdated
	if existing == nil {
		action = indexerConstants.ActionCreated

		// The first write can pass the project check just before a concurrent delete removes
		// the project, and that delete finds no formation record to clean up. KV has no
		// multi-key transactions, so check again now that the record exists and remove it if the
		// project is gone.
		if err := s.requireProject(ctx, payload.UID); err != nil {
			if errors.Is(err, domain.ErrProjectNotFound) {
				if _, delErr := s.FormationRepository.DeleteProjectFormation(ctx, payload.UID); delErr != nil {
					slog.ErrorContext(ctx, "error removing project formation created for a deleted project",
						constants.ErrKey, delErr, "project_uid", payload.UID)
					return nil, domain.ErrInternal
				}
				// A later write may have indexed the record before this removal, leaving the
				// project delete nothing to clean up, so retract the search document too.
				if sendErr := s.Publisher.SendIndexerMessage(ctx, constants.IndexProjectFormationSubject, payload.UID); sendErr != nil {
					slog.ErrorContext(ctx, "error removing the search document of a deleted project's formation",
						constants.ErrKey, sendErr, "project_uid", payload.UID)
					return nil, domain.ErrInternal
				}
			}
			return nil, err
		}
	}

	// Search filters match exact values, and an unset has_repositories means true, so the
	// indexed copy carries true; the stored record and the API keep it unset.
	indexed := *formation
	if indexed.HasRepositories == nil {
		hasRepositories := true
		indexed.HasRepositories = &hasRepositories
	}
	msg := indexerTypes.IndexerMessageEnvelope{
		Action:         action,
		Data:           indexed,
		IndexingConfig: formation.IndexingConfig(payload.UID),
	}
	if err := s.Publisher.SendIndexerMessage(ctx, constants.IndexProjectFormationSubject, msg); err != nil {
		// The record is stored; the next write to it repairs the search document.
		slog.ErrorContext(ctx, "error sending project formation indexer message", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}

	slog.DebugContext(ctx, "returning updated project formation", "project_uid", formation.UID)

	return ConvertToServiceProjectFormation(formation), nil
}

// validateFormationURLs checks that the document URLs, when set, are http or https URLs.
func validateFormationURLs(payload *projsvc.UpdateProjectFormationPayload) error {
	if url := misc.ValueOrZero(payload.ContributionAgreementURL); url != "" && !isHTTPURL(url) {
		return domain.NewRuleViolation("contribution_agreement_url must be an http or https URL")
	}
	if url := misc.ValueOrZero(payload.GovernanceDocumentURL); url != "" && !isHTTPURL(url) {
		return domain.NewRuleViolation("governance_document_url must be an http or https URL")
	}
	return nil
}

// deleteProjectFormation removes a deleted project's formation record and its search
// document. A project that never had a record has nothing to remove.
func (s *ProjectsService) deleteProjectFormation(ctx context.Context, projectUID string) error {
	if s.FormationRepository == nil {
		return nil
	}

	deleted, err := s.FormationRepository.DeleteProjectFormation(ctx, projectUID)
	if err != nil {
		return err
	}
	if !deleted {
		return nil
	}

	return s.Publisher.SendIndexerMessage(ctx, constants.IndexProjectFormationSubject, projectUID)
}
