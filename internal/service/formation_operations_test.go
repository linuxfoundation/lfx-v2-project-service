// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	indexerConstants "github.com/linuxfoundation/lfx-v2-indexer-service/pkg/constants"
	indexerTypes "github.com/linuxfoundation/lfx-v2-indexer-service/pkg/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	projsvc "github.com/linuxfoundation/lfx-v2-project-service/api/project/v1/gen/project_service"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain"
	domainmocks "github.com/linuxfoundation/lfx-v2-project-service/internal/domain/mocks"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain/models"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/constants"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/misc"
)

// newFormationTestService returns a service with a formation repository wired in.
func newFormationTestService() (*ProjectsService, *domainmocks.MockProjectRepository, *domainmocks.MockFormationRepository, *domainmocks.MockMessageBuilder) {
	svc, projectRepo, builder := setupServiceForTesting()
	formationRepo := &domainmocks.MockFormationRepository{}
	svc.FormationRepository = formationRepo
	return svc, projectRepo, formationRepo, builder
}

func TestProjectsService_GetProjectFormation(t *testing.T) {
	storedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	t.Run("service without a formation repository is unavailable", func(t *testing.T) {
		svc, _, _ := setupServiceForTesting()

		_, err := svc.GetProjectFormation(context.Background(), &projsvc.GetProjectFormationPayload{UID: "proj-1"})

		assert.Equal(t, domain.ErrServiceUnavailable, err)
	})

	t.Run("missing project uid is a validation error", func(t *testing.T) {
		svc, _, _, _ := newFormationTestService()

		_, err := svc.GetProjectFormation(context.Background(), &projsvc.GetProjectFormationPayload{})

		assert.Equal(t, domain.ErrValidationFailed, err)
	})

	t.Run("unknown project is not found", func(t *testing.T) {
		svc, projectRepo, _, _ := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(false, nil)

		_, err := svc.GetProjectFormation(context.Background(), &projsvc.GetProjectFormationPayload{UID: "proj-1"})

		assert.Equal(t, domain.ErrProjectNotFound, err)
	})

	t.Run("project existence check failure is internal", func(t *testing.T) {
		svc, projectRepo, _, _ := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(false, errors.New("kv unavailable"))

		_, err := svc.GetProjectFormation(context.Background(), &projsvc.GetProjectFormationPayload{UID: "proj-1"})

		assert.Equal(t, domain.ErrInternal, err)
	})

	t.Run("project without a record reads as empty with etag 0", func(t *testing.T) {
		svc, projectRepo, formationRepo, _ := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil)
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(nil, uint64(0), domain.ErrProjectFormationNotFound)

		got, err := svc.GetProjectFormation(context.Background(), &projsvc.GetProjectFormationPayload{UID: "proj-1"})

		require.NoError(t, err)
		assert.Equal(t, "0", *got.Etag)
		assert.Equal(t, "proj-1", *got.ProjectFormation.UID)
		assert.Nil(t, got.ProjectFormation.SoftwareLicense)
		assert.Nil(t, got.ProjectFormation.CreatedAt)
	})

	t.Run("store failure is internal", func(t *testing.T) {
		svc, projectRepo, formationRepo, _ := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil)
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(nil, uint64(0), errors.New("kv unavailable"))

		_, err := svc.GetProjectFormation(context.Background(), &projsvc.GetProjectFormationPayload{UID: "proj-1"})

		assert.Equal(t, domain.ErrInternal, err)
	})

	t.Run("unavailable store stays unavailable", func(t *testing.T) {
		svc, projectRepo, formationRepo, _ := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil)
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(nil, uint64(0), domain.ErrServiceUnavailable)

		_, err := svc.GetProjectFormation(context.Background(), &projsvc.GetProjectFormationPayload{UID: "proj-1"})

		assert.Equal(t, domain.ErrServiceUnavailable, err)
	})

	t.Run("stored record is returned with its revision", func(t *testing.T) {
		svc, projectRepo, formationRepo, _ := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil)
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(&models.ProjectFormation{
			UID:             "proj-1",
			SoftwareLicense: "MIT",
			HasRepositories: misc.BoolPtr(false),
			CreatedAt:       &storedAt,
			UpdatedAt:       &storedAt,
		}, uint64(12), nil)

		got, err := svc.GetProjectFormation(context.Background(), &projsvc.GetProjectFormationPayload{UID: "proj-1"})

		require.NoError(t, err)
		assert.Equal(t, "12", *got.Etag)
		assert.Equal(t, "MIT", *got.ProjectFormation.SoftwareLicense)
		assert.Equal(t, false, *got.ProjectFormation.HasRepositories)
		assert.Equal(t, "2026-01-02T03:04:05Z", *got.ProjectFormation.CreatedAt)
	})
}

func TestProjectsService_UpdateProjectFormation(t *testing.T) {
	storedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	now := time.Date(2026, 6, 7, 8, 9, 10, 0, time.UTC)

	t.Run("service without a formation repository is unavailable", func(t *testing.T) {
		svc, _, _ := setupServiceForTesting()

		_, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{UID: "proj-1", IfMatch: misc.StringPtr("0")})

		assert.Equal(t, domain.ErrServiceUnavailable, err)
	})

	t.Run("missing project uid is a validation error", func(t *testing.T) {
		svc, _, _, _ := newFormationTestService()

		_, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{IfMatch: misc.StringPtr("0")})

		assert.Equal(t, domain.ErrValidationFailed, err)
	})

	for _, tt := range []struct {
		name    string
		payload projsvc.UpdateProjectFormationPayload
	}{
		{"contribution agreement url must be http or https", projsvc.UpdateProjectFormationPayload{UID: "proj-1", IfMatch: misc.StringPtr("0"), ContributionAgreementURL: misc.StringPtr("ftp://example.com/a.pdf")}},
		{"governance document url must be http or https", projsvc.UpdateProjectFormationPayload{UID: "proj-1", IfMatch: misc.StringPtr("0"), GovernanceDocumentURL: misc.StringPtr("not a url")}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc, _, formationRepo, _ := newFormationTestService()

			_, err := svc.UpdateProjectFormation(context.Background(), &tt.payload)

			assert.ErrorIs(t, err, domain.ErrProjectRuleViolation)
			formationRepo.AssertNotCalled(t, "PutProjectFormation", mock.Anything, mock.Anything, mock.Anything)
		})
	}

	t.Run("missing If-Match is precondition required", func(t *testing.T) {
		svc, _, formationRepo, _ := newFormationTestService()

		_, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{UID: "proj-1"})

		assert.Equal(t, domain.ErrPreconditionRequired, err)
		formationRepo.AssertNotCalled(t, "PutProjectFormation", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("non-numeric If-Match is a validation error", func(t *testing.T) {
		svc, _, _, _ := newFormationTestService()

		_, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{UID: "proj-1", IfMatch: misc.StringPtr("abc")})

		assert.Equal(t, domain.ErrValidationFailed, err)
	})

	t.Run("unknown project is not found", func(t *testing.T) {
		svc, projectRepo, formationRepo, _ := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(false, nil)

		_, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{UID: "proj-1", IfMatch: misc.StringPtr("0")})

		assert.Equal(t, domain.ErrProjectNotFound, err)
		formationRepo.AssertNotCalled(t, "PutProjectFormation", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("first write with If-Match 0 creates the record and indexes it as created", func(t *testing.T) {
		svc, projectRepo, formationRepo, builder := newFormationTestService()
		svc.now = func() time.Time { return now }
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil)
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(nil, uint64(0), domain.ErrProjectFormationNotFound)
		formationRepo.On("PutProjectFormation", mock.Anything, mock.MatchedBy(func(f *models.ProjectFormation) bool {
			return f.UID == "proj-1" && f.SoftwareLicense == "Apache-2.0" && f.CreatedAt.Equal(now) && f.UpdatedAt.Equal(now)
		}), uint64(0)).Return(nil)
		builder.On("SendIndexerMessage", mock.Anything, constants.IndexProjectFormationSubject, mock.MatchedBy(func(m indexerTypes.IndexerMessageEnvelope) bool {
			return m.Action == indexerConstants.ActionCreated && m.IndexingConfig != nil && m.IndexingConfig.AccessCheckRelation == "auditor_guard"
		})).Return(nil)

		got, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{
			UID: "proj-1", IfMatch: misc.StringPtr("0"), SoftwareLicense: misc.StringPtr("Apache-2.0"),
		})

		require.NoError(t, err)
		assert.Equal(t, "Apache-2.0", *got.SoftwareLicense)
		formationRepo.AssertExpectations(t)
		builder.AssertExpectations(t)
	})

	t.Run("unset has_repositories is indexed as true while the stored record keeps it unset", func(t *testing.T) {
		svc, projectRepo, formationRepo, builder := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil)
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(nil, uint64(0), domain.ErrProjectFormationNotFound)
		formationRepo.On("PutProjectFormation", mock.Anything, mock.MatchedBy(func(f *models.ProjectFormation) bool {
			return f.HasRepositories == nil
		}), uint64(0)).Return(nil)
		builder.On("SendIndexerMessage", mock.Anything, constants.IndexProjectFormationSubject, mock.MatchedBy(func(m indexerTypes.IndexerMessageEnvelope) bool {
			data, ok := m.Data.(models.ProjectFormation)
			return ok && data.HasRepositories != nil && *data.HasRepositories
		})).Return(nil)

		got, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{UID: "proj-1", IfMatch: misc.StringPtr("0")})

		require.NoError(t, err)
		assert.Nil(t, got.HasRepositories)
		builder.AssertExpectations(t)
	})

	t.Run("an explicit false has_repositories is indexed as false", func(t *testing.T) {
		svc, projectRepo, formationRepo, builder := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil)
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(nil, uint64(0), domain.ErrProjectFormationNotFound)
		formationRepo.On("PutProjectFormation", mock.Anything, mock.Anything, uint64(0)).Return(nil)
		builder.On("SendIndexerMessage", mock.Anything, constants.IndexProjectFormationSubject, mock.MatchedBy(func(m indexerTypes.IndexerMessageEnvelope) bool {
			data, ok := m.Data.(models.ProjectFormation)
			return ok && data.HasRepositories != nil && !*data.HasRepositories
		})).Return(nil)

		_, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{
			UID: "proj-1", IfMatch: misc.StringPtr("0"), HasRepositories: misc.BoolPtr(false),
		})

		require.NoError(t, err)
		builder.AssertExpectations(t)
	})

	t.Run("a project deleted during the first write has its new record and search document removed", func(t *testing.T) {
		svc, projectRepo, formationRepo, builder := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil).Once()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(false, nil).Once()
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(nil, uint64(0), domain.ErrProjectFormationNotFound)
		formationRepo.On("PutProjectFormation", mock.Anything, mock.Anything, uint64(0)).Return(nil)
		formationRepo.On("DeleteProjectFormation", mock.Anything, "proj-1").Return(true, nil)

		builder.On("SendIndexerMessage", mock.Anything, constants.IndexProjectFormationSubject, "proj-1").Return(nil).Once()

		_, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{UID: "proj-1", IfMatch: misc.StringPtr("0")})

		assert.Equal(t, domain.ErrProjectNotFound, err)
		formationRepo.AssertCalled(t, "DeleteProjectFormation", mock.Anything, "proj-1")
		builder.AssertExpectations(t)
	})

	t.Run("a failed cleanup of a record created for a deleted project is internal", func(t *testing.T) {
		svc, projectRepo, formationRepo, _ := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil).Once()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(false, nil).Once()
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(nil, uint64(0), domain.ErrProjectFormationNotFound)
		formationRepo.On("PutProjectFormation", mock.Anything, mock.Anything, uint64(0)).Return(nil)
		formationRepo.On("DeleteProjectFormation", mock.Anything, "proj-1").Return(false, errors.New("kv unavailable"))

		_, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{UID: "proj-1", IfMatch: misc.StringPtr("0")})

		assert.Equal(t, domain.ErrInternal, err)
	})

	t.Run("update replaces the record: omitted fields are cleared and the creation time is kept", func(t *testing.T) {
		svc, projectRepo, formationRepo, builder := newFormationTestService()
		svc.now = func() time.Time { return now }
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil)
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(&models.ProjectFormation{
			UID: "proj-1", SoftwareLicense: "MIT", DataLicense: "CC0-1.0", HasRepositories: misc.BoolPtr(false), CreatedAt: &storedAt, UpdatedAt: &storedAt,
		}, uint64(4), nil)
		formationRepo.On("PutProjectFormation", mock.Anything, mock.MatchedBy(func(f *models.ProjectFormation) bool {
			return f.SoftwareLicense == "Apache-2.0" && f.DataLicense == "" && f.HasRepositories == nil &&
				f.CreatedAt.Equal(storedAt) && f.UpdatedAt.Equal(now)
		}), uint64(4)).Return(nil)
		builder.On("SendIndexerMessage", mock.Anything, constants.IndexProjectFormationSubject, mock.MatchedBy(func(m indexerTypes.IndexerMessageEnvelope) bool {
			return m.Action == indexerConstants.ActionUpdated
		})).Return(nil)

		got, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{
			UID: "proj-1", IfMatch: misc.StringPtr("4"), SoftwareLicense: misc.StringPtr("Apache-2.0"),
		})

		require.NoError(t, err)
		assert.Nil(t, got.DataLicense)
		assert.Nil(t, got.HasRepositories)
		assert.Equal(t, "2026-01-02T03:04:05Z", *got.CreatedAt)
		formationRepo.AssertExpectations(t)
	})

	t.Run("If-Match that is not the stored revision is precondition failed without writing", func(t *testing.T) {
		svc, projectRepo, formationRepo, _ := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil)
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(&models.ProjectFormation{UID: "proj-1"}, uint64(9), nil)

		_, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{UID: "proj-1", IfMatch: misc.StringPtr("4")})

		assert.Equal(t, domain.ErrPreconditionFailed, err)
		formationRepo.AssertNotCalled(t, "PutProjectFormation", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("a second create with If-Match 0 is precondition failed", func(t *testing.T) {
		svc, projectRepo, formationRepo, _ := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil)
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(&models.ProjectFormation{UID: "proj-1"}, uint64(3), nil)

		_, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{UID: "proj-1", IfMatch: misc.StringPtr("0")})

		assert.Equal(t, domain.ErrPreconditionFailed, err)
	})

	t.Run("revision conflict at write time is precondition failed", func(t *testing.T) {
		svc, projectRepo, formationRepo, _ := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil)
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(&models.ProjectFormation{UID: "proj-1"}, uint64(4), nil)
		formationRepo.On("PutProjectFormation", mock.Anything, mock.Anything, uint64(4)).Return(domain.ErrRevisionMismatch)

		_, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{UID: "proj-1", IfMatch: misc.StringPtr("4")})

		assert.Equal(t, domain.ErrPreconditionFailed, err)
	})

	t.Run("store failure while reading the stored record is internal", func(t *testing.T) {
		svc, projectRepo, formationRepo, _ := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil)
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(nil, uint64(0), errors.New("kv unavailable"))

		_, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{UID: "proj-1", IfMatch: misc.StringPtr("4")})

		assert.Equal(t, domain.ErrInternal, err)
	})

	t.Run("unavailable store stays unavailable", func(t *testing.T) {
		for _, ifMatch := range []string{"0", "4"} {
			svc, projectRepo, formationRepo, _ := newFormationTestService()
			projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil)
			formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(nil, uint64(0), domain.ErrServiceUnavailable)

			_, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{UID: "proj-1", IfMatch: misc.StringPtr(ifMatch)})

			assert.Equal(t, domain.ErrServiceUnavailable, err, "If-Match %s", ifMatch)
			formationRepo.AssertNotCalled(t, "PutProjectFormation", mock.Anything, mock.Anything, mock.Anything)
		}
	})

	t.Run("store failure while writing is internal", func(t *testing.T) {
		svc, projectRepo, formationRepo, _ := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil)
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(nil, uint64(0), domain.ErrProjectFormationNotFound)
		formationRepo.On("PutProjectFormation", mock.Anything, mock.Anything, uint64(0)).Return(errors.New("kv unavailable"))

		_, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{UID: "proj-1", IfMatch: misc.StringPtr("0")})

		assert.Equal(t, domain.ErrInternal, err)
	})

	t.Run("indexer publish failure is internal", func(t *testing.T) {
		svc, projectRepo, formationRepo, builder := newFormationTestService()
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil)
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(nil, uint64(0), domain.ErrProjectFormationNotFound)
		formationRepo.On("PutProjectFormation", mock.Anything, mock.Anything, uint64(0)).Return(nil)
		builder.On("SendIndexerMessage", mock.Anything, constants.IndexProjectFormationSubject, mock.Anything).Return(errors.New("nats down"))

		_, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{UID: "proj-1", IfMatch: misc.StringPtr("0")})

		assert.Equal(t, domain.ErrInternal, err)
	})

	t.Run("with etag validation skipped the stored revision is used", func(t *testing.T) {
		svc, projectRepo, formationRepo, builder := newFormationTestService()
		svc.Config.SkipEtagValidation = true
		projectRepo.On("ProjectExists", mock.Anything, "proj-1").Return(true, nil)
		formationRepo.On("GetProjectFormation", mock.Anything, "proj-1").Return(&models.ProjectFormation{UID: "proj-1", CreatedAt: &storedAt}, uint64(8), nil).Once()
		formationRepo.On("PutProjectFormation", mock.Anything, mock.Anything, uint64(8)).Return(nil)
		builder.On("SendIndexerMessage", mock.Anything, constants.IndexProjectFormationSubject, mock.Anything).Return(nil)

		_, err := svc.UpdateProjectFormation(context.Background(), &projsvc.UpdateProjectFormationPayload{UID: "proj-1"})

		require.NoError(t, err)
		formationRepo.AssertExpectations(t)
	})
}

func TestProjectsService_deleteProjectFormation(t *testing.T) {
	t.Run("a service without a formation repository has nothing to delete", func(t *testing.T) {
		svc, _, _ := setupServiceForTesting()

		assert.NoError(t, svc.deleteProjectFormation(context.Background(), "proj-1"))
	})

	t.Run("a project without a record sends no index message", func(t *testing.T) {
		svc, _, formationRepo, builder := newFormationTestService()
		formationRepo.On("DeleteProjectFormation", mock.Anything, "proj-1").Return(false, nil)

		err := svc.deleteProjectFormation(context.Background(), "proj-1")

		require.NoError(t, err)
		builder.AssertNotCalled(t, "SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("a deleted record has its search document removed", func(t *testing.T) {
		svc, _, formationRepo, builder := newFormationTestService()
		formationRepo.On("DeleteProjectFormation", mock.Anything, "proj-1").Return(true, nil)
		builder.On("SendIndexerMessage", mock.Anything, constants.IndexProjectFormationSubject, "proj-1").Return(nil)

		err := svc.deleteProjectFormation(context.Background(), "proj-1")

		require.NoError(t, err)
		builder.AssertExpectations(t)
	})

	t.Run("a repository failure is returned", func(t *testing.T) {
		svc, _, formationRepo, _ := newFormationTestService()
		formationRepo.On("DeleteProjectFormation", mock.Anything, "proj-1").Return(false, domain.ErrInternal)

		assert.Equal(t, domain.ErrInternal, svc.deleteProjectFormation(context.Background(), "proj-1"))
	})
}
