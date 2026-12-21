// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	projsvc "github.com/linuxfoundation/lfx-v2-project-service/api/project/v1/gen/project_service"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain"
	domainmocks "github.com/linuxfoundation/lfx-v2-project-service/internal/domain/mocks"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain/models"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/misc"
)

func setupFormationAPI() (*ProjectsAPI, *resourceMocks, *domainmocks.MockFormationRepository) {
	api, m := setupResourceAPI()
	formation := &domainmocks.MockFormationRepository{}
	api.service.FormationRepository = formation
	return api, m, formation
}

func TestGetProjectFormation(t *testing.T) {
	tests := []struct {
		name       string
		setupMocks func(*resourceMocks, *domainmocks.MockFormationRepository)
		wantEtag   string
		wantErr    any
	}{
		{
			name: "stored record is returned with its etag",
			setupMocks: func(m *resourceMocks, f *domainmocks.MockFormationRepository) {
				m.project.On("ProjectExists", mock.Anything, testProjectUID).Return(true, nil)
				f.On("GetProjectFormation", mock.Anything, testProjectUID).Return(&models.ProjectFormation{UID: testProjectUID, SoftwareLicense: "MIT"}, uint64(6), nil)
			},
			wantEtag: "6",
		},
		{
			name: "project without a record returns an empty record with etag 0",
			setupMocks: func(m *resourceMocks, f *domainmocks.MockFormationRepository) {
				m.project.On("ProjectExists", mock.Anything, testProjectUID).Return(true, nil)
				f.On("GetProjectFormation", mock.Anything, testProjectUID).Return(nil, uint64(0), domain.ErrProjectFormationNotFound)
			},
			wantEtag: "0",
		},
		{
			name: "unknown project is not found",
			setupMocks: func(m *resourceMocks, _ *domainmocks.MockFormationRepository) {
				m.project.On("ProjectExists", mock.Anything, testProjectUID).Return(false, nil)
			},
			wantErr: &projsvc.NotFoundError{},
		},
		{
			name: "repository failure is an internal error",
			setupMocks: func(m *resourceMocks, f *domainmocks.MockFormationRepository) {
				m.project.On("ProjectExists", mock.Anything, testProjectUID).Return(true, nil)
				f.On("GetProjectFormation", mock.Anything, testProjectUID).Return(nil, uint64(0), errors.New("kv unavailable"))
			},
			wantErr: &projsvc.InternalServerError{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api, m, f := setupFormationAPI()
			tt.setupMocks(m, f)

			got, err := api.GetProjectFormation(context.Background(), &projsvc.GetProjectFormationPayload{UID: testProjectUID})

			if tt.wantErr != nil {
				require.IsType(t, tt.wantErr, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantEtag, *got.Etag)
			assert.Equal(t, testProjectUID, *got.ProjectFormation.UID)
		})
	}
}

func TestUpdateProjectFormation(t *testing.T) {
	tests := []struct {
		name       string
		payload    *projsvc.UpdateProjectFormationPayload
		setupMocks func(*resourceMocks, *domainmocks.MockFormationRepository)
		wantErr    any
	}{
		{
			name:    "first write creates the record",
			payload: &projsvc.UpdateProjectFormationPayload{UID: testProjectUID, IfMatch: misc.StringPtr("0"), SoftwareLicense: misc.StringPtr("MIT")},
			setupMocks: func(m *resourceMocks, f *domainmocks.MockFormationRepository) {
				m.project.On("ProjectExists", mock.Anything, testProjectUID).Return(true, nil)
				f.On("GetProjectFormation", mock.Anything, testProjectUID).Return(nil, uint64(0), domain.ErrProjectFormationNotFound)
				f.On("PutProjectFormation", mock.Anything, mock.Anything, uint64(0)).Return(nil)
			},
		},
		{
			name:       "invalid url is a bad request",
			payload:    &projsvc.UpdateProjectFormationPayload{UID: testProjectUID, IfMatch: misc.StringPtr("0"), GovernanceDocumentURL: misc.StringPtr("ftp://example.com")},
			setupMocks: func(*resourceMocks, *domainmocks.MockFormationRepository) {},
			wantErr:    &projsvc.BadRequestError{},
		},
		{
			name:       "missing If-Match is precondition required",
			payload:    &projsvc.UpdateProjectFormationPayload{UID: testProjectUID},
			setupMocks: func(*resourceMocks, *domainmocks.MockFormationRepository) {},
			wantErr:    &projsvc.PreconditionRequiredError{},
		},
		{
			name:    "stale If-Match is precondition failed",
			payload: &projsvc.UpdateProjectFormationPayload{UID: testProjectUID, IfMatch: misc.StringPtr("2")},
			setupMocks: func(m *resourceMocks, f *domainmocks.MockFormationRepository) {
				m.project.On("ProjectExists", mock.Anything, testProjectUID).Return(true, nil)
				f.On("GetProjectFormation", mock.Anything, testProjectUID).Return(&models.ProjectFormation{UID: testProjectUID}, uint64(5), nil)
			},
			wantErr: &projsvc.PreconditionFailedError{},
		},
		{
			name:    "unknown project is not found",
			payload: &projsvc.UpdateProjectFormationPayload{UID: testProjectUID, IfMatch: misc.StringPtr("0")},
			setupMocks: func(m *resourceMocks, _ *domainmocks.MockFormationRepository) {
				m.project.On("ProjectExists", mock.Anything, testProjectUID).Return(false, nil)
			},
			wantErr: &projsvc.NotFoundError{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api, m, f := setupFormationAPI()
			tt.setupMocks(m, f)

			got, err := api.UpdateProjectFormation(context.Background(), tt.payload)

			if tt.wantErr != nil {
				require.IsType(t, tt.wantErr, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testProjectUID, *got.UID)
		})
	}
}
