// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	fgaconstants "github.com/linuxfoundation/lfx-v2-fga-sync/pkg/constants"
	fgatypes "github.com/linuxfoundation/lfx-v2-fga-sync/pkg/types"
	indexerTypes "github.com/linuxfoundation/lfx-v2-indexer-service/pkg/types"
	projsvc "github.com/linuxfoundation/lfx-v2-project-service/api/project/v1/gen/project_service"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain"
	domainmocks "github.com/linuxfoundation/lfx-v2-project-service/internal/domain/mocks"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain/models"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/constants"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/events"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/misc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestProjectsService_GetProjects(t *testing.T) {
	tests := []struct {
		name        string
		principal   string
		setupMocks  func(*domainmocks.MockProjectRepository, *domainmocks.MockMessageBuilder)
		expectedLen int
		wantErr     bool
		expectedErr error
		validate    func(*testing.T, []*projsvc.ProjectFull)
	}{
		{
			name:      "anonymous caller gets restricted fields redacted",
			principal: constants.AnonymousPrincipal,
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("ListAllProjects", mock.Anything).Return(
					[]*models.ProjectBase{anonymousRedactionTestProject()},
					[]*models.ProjectSettings{{UID: anonymousRedactionTestProject().UID, MissionStatement: "Mission"}},
					nil,
				)
			},
			expectedLen: 1,
			validate: func(t *testing.T, projects []*projsvc.ProjectFull) {
				assertProjectFullRedacted(t, projects[0], true)
				assert.Equal(t, "Mission", *projects[0].MissionStatement)
			},
		},
		{
			name:      "authenticated caller gets the whole project",
			principal: "test-user",
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("ListAllProjects", mock.Anything).Return(
					[]*models.ProjectBase{anonymousRedactionTestProject()},
					[]*models.ProjectSettings{},
					nil,
				)
			},
			expectedLen: 1,
			validate: func(t *testing.T, projects []*projsvc.ProjectFull) {
				assertProjectFullRedacted(t, projects[0], false)
			},
		},
		{
			name: "successful get all projects",
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				now := time.Now()
				mockRepo.On("ListAllProjects", mock.Anything).Return(
					[]*models.ProjectBase{
						{
							UID:         "project-1",
							Slug:        "test-project-1",
							Name:        "Test Project 1",
							Description: "Description 1",
							Public:      true,
							CreatedAt:   &now,
							UpdatedAt:   &now,
						},
						{
							UID:         "project-2",
							Slug:        "test-project-2",
							Name:        "Test Project 2",
							Description: "Description 2",
							Public:      false,
							CreatedAt:   &now,
							UpdatedAt:   &now,
						},
					},
					[]*models.ProjectSettings{
						{
							UID:              "project-1",
							MissionStatement: "Mission 1",
							Writers: []models.UserInfo{
								{Username: "writer1", Name: "Writer One", Email: "writer1@example.com", Avatar: ""},
							},
							CreatedAt: &now,
							UpdatedAt: &now,
						},
					},
					nil,
				)
			},
			expectedLen: 2,
			wantErr:     false,
		},
		{
			name: "service not ready",
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// Don't set up repository - will make service not ready
			},
			expectedLen: 0,
			wantErr:     true,
			expectedErr: domain.ErrServiceUnavailable,
		},
		{
			name: "repository error",
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("ListAllProjects", mock.Anything).Return(
					nil, nil, domain.ErrInternal,
				)
			},
			expectedLen: 0,
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name: "empty projects list",
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("ListAllProjects", mock.Anything).Return(
					[]*models.ProjectBase{},
					[]*models.ProjectSettings{},
					nil,
				)
			},
			expectedLen: 0,
			wantErr:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, mockRepo, mockBuilder := setupServiceForTesting()

			if tt.name == "service not ready" {
				service.ProjectRepository = nil
			}

			tt.setupMocks(mockRepo, mockBuilder)

			ctx := context.Background()
			if tt.principal != "" {
				ctx = context.WithValue(ctx, constants.PrincipalContextID, tt.principal)
			}
			result, err := service.GetProjects(ctx)

			if tt.wantErr {
				assert.Error(t, err)
				if tt.expectedErr != nil {
					assert.Equal(t, tt.expectedErr, err)
				}
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				require.Len(t, result, tt.expectedLen)
				if tt.validate != nil {
					tt.validate(t, result)
				}
			}

			mockRepo.AssertExpectations(t)
			mockBuilder.AssertExpectations(t)
		})
	}
}

func TestProjectsService_CreateProject(t *testing.T) {
	const legalParentUID = "00000000-0000-0000-0000-000000000002"
	// Fixed clock for the temporary archived dissolution-date waiver cases.
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	waiverActive := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	waiverExpired := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name            string
		payload         *projsvc.CreateProjectPayload
		requiredFrom    time.Time
		setupMocks      func(*domainmocks.MockProjectRepository, *domainmocks.MockMessageBuilder)
		setupUserReader func(*domainmocks.MockUserReader)
		wantErr         bool
		expectedErr     error
		validate        func(*testing.T, *projsvc.ProjectFull)
	}{
		{
			name: "successful project creation",
			payload: &projsvc.CreateProjectPayload{
				Slug:                  "test-project",
				Name:                  "Test Project",
				Description:           "Test Description",
				Public:                misc.BoolPtr(true),
				Stage:                 misc.StringPtr("incubating"),
				Category:              misc.StringPtr("foundation"),
				LegalParentUID:        misc.StringPtr(legalParentUID),
				ContactEmail:          misc.StringPtr("project-lead@example.com"),
				Industry:              []string{"Energy & Climate", "Manufacturing"},
				Technology:            []string{"Blockchain"},
				TechnicalActivityType: []string{"Open Data"},
				XSync:                 misc.BoolPtr(true), //nolint:staticcheck // SA1019: deprecated no-op field the API still accepts
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectSlugExists", mock.Anything, "test-project").Return(false, nil)
				mockRepo.On("ProjectExists", mock.Anything, legalParentUID).Return(true, nil).Once()
				mockRepo.On("GetProjectUIDFromSlug", mock.Anything, "lfprojects").Return("", domain.ErrProjectNotFound).Maybe()
				mockRepo.On("GetProjectUIDFromSlug", mock.Anything, "jdf-llc").Return("", domain.ErrProjectNotFound).Maybe()
				mockRepo.On("CreateProject", mock.Anything, mock.MatchedBy(func(p *models.ProjectBase) bool {
					return p.LegalParentUID == legalParentUID &&
						assert.ObjectsAreEqual([]string{"Energy & Climate", "Manufacturing"}, p.Industry) &&
						assert.ObjectsAreEqual([]string{"Blockchain"}, p.Technology) &&
						assert.ObjectsAreEqual([]string{"Open Data"}, p.TechnicalActivityType)
				}), mock.AnythingOfType("*models.ProjectSettings")).Return(nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil).Times(2)
				mockBuilder.On("PublishAccessMessage",
					mock.Anything,
					"lfx.fga-sync.update_access",
					mock.MatchedBy(func(msg fgatypes.GenericFGAMessage) bool {
						data, ok := msg.Data.(fgatypes.GenericAccessData)
						return ok &&
							msg.ObjectType == "project" &&
							msg.Operation == "update_access" &&
							data.UID != "" &&
							data.Public
					}),
				).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, constants.ProjectSettingsUpdatedSubject, mock.MatchedBy(func(msg events.ProjectSettingsUpdatedMessage) bool {
					return msg.NewSettings.UID != "" &&
						len(msg.NewSettings.Writers) == 0 &&
						len(msg.NewSettings.Auditors) == 0 &&
						len(msg.NewSettings.MeetingCoordinators) == 0 &&
						len(msg.NewSettings.MentorshipProgramAdmins) == 0 &&
						len(msg.NotificationRoles) == 1 && msg.NotificationRoles[0] == roleMentorshipAdmin
				})).Return(nil).Once()
			},
			wantErr: false,
			validate: func(t *testing.T, result *projsvc.ProjectFull) {
				assert.NotNil(t, result)
				assert.NotNil(t, result.UID)
				assert.Equal(t, "test-project", *result.Slug)
				assert.Equal(t, misc.StringPtr(legalParentUID), result.LegalParentUID)
				assert.Equal(t, "Test Project", *result.Name)
				assert.Equal(t, "Test Description", *result.Description)
				assert.Equal(t, true, *result.Public)
				assert.Equal(t, "project-lead@example.com", *result.ContactEmail)
				assert.Equal(t, []string{"Energy & Climate", "Manufacturing"}, result.Industry)
				assert.Equal(t, []string{"Blockchain"}, result.Technology)
				assert.Equal(t, []string{"Open Data"}, result.TechnicalActivityType)
			},
		},
		{
			name: "archived project without legal fields is rejected once the waiver has expired",
			payload: &projsvc.CreateProjectPayload{
				Slug:                  "test-project",
				Name:                  "Test Project",
				Stage:                 misc.StringPtr("Archived"),
				EntityDissolutionDate: misc.StringPtr("2021-12-31"),
			},
			requiredFrom: waiverExpired,
			setupMocks: func(repo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				repo.On("ProjectSlugExists", mock.Anything, "test-project").Return(false, nil).Once()
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectRuleViolation,
		},
		{
			name: "legal entity rule violation on create",
			payload: &projsvc.CreateProjectPayload{
				Slug:  "test-project",
				Name:  "Test Project",
				Stage: misc.StringPtr("Active"),
			},
			setupMocks: func(repo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				repo.On("ProjectSlugExists", mock.Anything, "test-project").Return(false, nil).Once()
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectRuleViolation,
		},
		{
			name: "legacy empty dissolution date does not satisfy the archived requirement",
			payload: &projsvc.CreateProjectPayload{
				Slug:                  "test-project",
				Name:                  "Test Project",
				Stage:                 misc.StringPtr("Archived"),
				EntityDissolutionDate: misc.StringPtr("0001-01-01"),
			},
			setupMocks:  func(*domainmocks.MockProjectRepository, *domainmocks.MockMessageBuilder) {},
			wantErr:     true,
			expectedErr: domain.ErrArchivedRequiresDissolutionDate,
		},
		{
			name: "legal parent project not found on create",
			payload: &projsvc.CreateProjectPayload{
				Slug:           "test-project",
				Name:           "Test Project",
				LegalParentUID: misc.StringPtr(legalParentUID),
			},
			setupMocks: func(repo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				repo.On("ProjectSlugExists", mock.Anything, "test-project").Return(false, nil).Once()
				repo.On("ProjectExists", mock.Anything, legalParentUID).Return(false, nil).Once()
			},
			wantErr:     true,
			expectedErr: domain.ErrInvalidLegalParentProject,
		},
		{
			name: "FGA publish failure after repository creation returns internal error",
			payload: &projsvc.CreateProjectPayload{
				Slug: "publish-failure",
				Name: "Publish Failure",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectSlugExists", mock.Anything, "publish-failure").Return(false, nil)
				mockRepo.On("CreateProject", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), mock.AnythingOfType("*models.ProjectSettings")).Return(nil).Once()
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil).Times(2)
				mockBuilder.On("PublishAccessMessage", mock.Anything, "lfx.fga-sync.update_access", mock.AnythingOfType("types.GenericFGAMessage")).Return(domain.ErrInternal).Once()
				mockBuilder.On("SendProjectEventMessage", mock.Anything, constants.ProjectSettingsUpdatedSubject, mock.AnythingOfType("events.ProjectSettingsUpdatedMessage")).Return(nil).Once()
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name: "service not ready",
			payload: &projsvc.CreateProjectPayload{
				Slug: "test-project",
				Name: "Test Project",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// Service will not be ready
			},
			wantErr:     true,
			expectedErr: domain.ErrServiceUnavailable,
		},
		{
			name: "invalid parent UID",
			payload: &projsvc.CreateProjectPayload{
				Slug:      "test-project",
				Name:      "Test Project",
				ParentUID: "invalid-uuid",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// Slug check happens first, then validation
				mockRepo.On("ProjectSlugExists", mock.Anything, "test-project").Return(false, nil)
			},
			wantErr:     true,
			expectedErr: domain.ErrValidationFailed,
		},
		{
			name: "slug already exists",
			payload: &projsvc.CreateProjectPayload{
				Slug: "existing-project",
				Name: "Test Project",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectSlugExists", mock.Anything, "existing-project").Return(true, nil)
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectSlugExists,
		},
		{
			name: "archived stage without dissolution date is rejected",
			payload: &projsvc.CreateProjectPayload{
				Slug:  "archived-project",
				Name:  "Archived Project",
				Stage: misc.StringPtr("Archived"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// Validation fails before any DB call; no mocks required.
			},
			wantErr:     true,
			expectedErr: domain.ErrArchivedRequiresDissolutionDate,
		},
		{
			name: "archived stage with empty dissolution date is rejected",
			payload: &projsvc.CreateProjectPayload{
				Slug:                  "archived-empty-date",
				Name:                  "Archived Project",
				Stage:                 misc.StringPtr("Archived"),
				EntityDissolutionDate: misc.StringPtr("   "),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// Validation fails before any DB call; no mocks required.
			},
			wantErr:     true,
			expectedErr: domain.ErrArchivedRequiresDissolutionDate,
		},
		{
			name: "archived stage without dissolution date succeeds while waiver is active",
			payload: &projsvc.CreateProjectPayload{
				Slug:  "example-project",
				Name:  "Archived Project",
				Stage: misc.StringPtr("Archived"),
			},
			requiredFrom: waiverActive,
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectSlugExists", mock.Anything, "example-project").Return(false, nil)
				mockRepo.On("CreateProject", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), mock.AnythingOfType("*models.ProjectSettings")).Return(nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil).Times(2)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.GenericFGAMessage")).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, constants.ProjectSettingsUpdatedSubject, mock.AnythingOfType("events.ProjectSettingsUpdatedMessage")).Return(nil).Once()
			},
			wantErr: false,
			validate: func(t *testing.T, result *projsvc.ProjectFull) {
				require.NotNil(t, result)
				assert.Equal(t, "Archived", *result.Stage)
				assert.Nil(t, result.EntityDissolutionDate)
			},
		},
		{
			name: "archived stage without dissolution date is rejected once waiver has expired",
			payload: &projsvc.CreateProjectPayload{
				Slug:  "example-project",
				Name:  "Archived Project",
				Stage: misc.StringPtr("Archived"),
			},
			requiredFrom: waiverExpired,
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// Validation fails before any DB call; no mocks required.
			},
			wantErr:     true,
			expectedErr: domain.ErrArchivedRequiresDissolutionDate,
		},
		{
			name: "invalid name is rejected even while waiver is active",
			payload: &projsvc.CreateProjectPayload{
				Slug:  "example-project",
				Name:  "{oops}",
				Stage: misc.StringPtr("Archived"),
			},
			requiredFrom: waiverActive,
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// Validation fails before any DB call; no mocks required.
			},
			wantErr:     true,
			expectedErr: domain.ErrValidationFailed,
		},
		{
			name: "archived stage with dissolution date succeeds",
			payload: &projsvc.CreateProjectPayload{
				Slug:            "archived-with-date",
				Name:            "Archived Project",
				Description:     "Desc",
				Stage:           misc.StringPtr("Archived"),
				LegalEntityType: misc.StringPtr("Incorporated Entity"), LegalEntityName: misc.StringPtr("Example Entity"), FormationDate: misc.StringPtr("2020-01-01"),
				EntityDissolutionDate: misc.StringPtr("2021-12-31"),
				XSync:                 misc.BoolPtr(false), //nolint:staticcheck // SA1019: deprecated no-op field the API still accepts
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectSlugExists", mock.Anything, "archived-with-date").Return(false, nil)
				mockRepo.On("CreateProject", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), mock.AnythingOfType("*models.ProjectSettings")).Return(nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil).Times(2)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.GenericFGAMessage")).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, constants.ProjectSettingsUpdatedSubject, mock.AnythingOfType("events.ProjectSettingsUpdatedMessage")).Return(nil).Once()
			},
			wantErr: false,
			validate: func(t *testing.T, result *projsvc.ProjectFull) {
				require.NotNil(t, result)
				assert.Equal(t, "Archived", *result.Stage)
			},
		},
		{
			name: "repository creation error",
			payload: &projsvc.CreateProjectPayload{
				Slug: "test-project",
				Name: "Test Project",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectSlugExists", mock.Anything, "test-project").Return(false, nil)
				mockRepo.On("CreateProject", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), mock.AnythingOfType("*models.ProjectSettings")).Return(domain.ErrInternal)
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name: "create project — writer username enriched from email",
			payload: &projsvc.CreateProjectPayload{
				Slug:        "new-project",
				Name:        "New Project",
				Description: "Desc",
				Writers: []*projsvc.UserInfo{
					{Username: misc.StringPtr("UNTRUSTED"), Name: misc.StringPtr("Carol"), Email: misc.StringPtr("carol@example.com")},
				},
			},
			setupUserReader: func(mockUserReader *domainmocks.MockUserReader) {
				mockUserReader.On("UsernameByEmail", mock.Anything, "carol@example.com").Return("carol-lfid", nil)
				mockUserReader.On("UserMetadataByPrincipal", mock.Anything, "carol-lfid").Return((*domain.UserMetadata)(nil), nil)
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectSlugExists", mock.Anything, "new-project").Return(false, nil)
				mockRepo.On("CreateProject", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return len(s.Writers) == 1 && s.Writers[0].Username == "carol-lfid"
				})).Return(nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil).Times(2)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, constants.ProjectSettingsUpdatedSubject, mock.MatchedBy(func(msg events.ProjectSettingsUpdatedMessage) bool {
					return msg.NewSettings.UID != "" &&
						len(msg.NewSettings.Writers) == 1 &&
						msg.NewSettings.Writers[0].Username == "carol-lfid" &&
						msg.NewSettings.Writers[0].Email == "carol@example.com" &&
						len(msg.NewSettings.Auditors) == 0 &&
						len(msg.NewSettings.MeetingCoordinators) == 0 &&
						len(msg.NewSettings.MentorshipProgramAdmins) == 0 &&
						len(msg.NotificationRoles) == 1 && msg.NotificationRoles[0] == roleMentorshipAdmin
				})).Return(nil).Once()
			},
			wantErr: false,
			validate: func(t *testing.T, result *projsvc.ProjectFull) {
				require.NotNil(t, result)
			},
		},
		{
			name: "create project publishes settings event with email-only mentorship admin",
			payload: &projsvc.CreateProjectPayload{
				Slug: "mentor-project",
				Name: "Mentor Project",
				MentorshipProgramAdmins: []*projsvc.UserInfo{
					{Name: misc.StringPtr("Mentor Admin"), Email: misc.StringPtr("mentor-admin@example.com")},
				},
			},
			setupUserReader: func(mockUserReader *domainmocks.MockUserReader) {
				mockUserReader.On("UsernameByEmail", mock.Anything, "mentor-admin@example.com").Return("", domain.ErrUserNotFound)
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectSlugExists", mock.Anything, "mentor-project").Return(false, nil)
				mockRepo.On("CreateProject", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), mock.AnythingOfType("*models.ProjectSettings")).Return(nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil).Times(2)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.GenericFGAMessage")).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, constants.ProjectSettingsUpdatedSubject, mock.MatchedBy(func(msg events.ProjectSettingsUpdatedMessage) bool {
					if msg.ProjectUID == "" {
						return false
					}
					if len(msg.OldSettings.MentorshipProgramAdmins) != 0 {
						return false
					}
					if len(msg.NewSettings.MentorshipProgramAdmins) != 1 || len(msg.NewSettings.Writers) != 0 || len(msg.NewSettings.Auditors) != 0 || len(msg.NewSettings.MeetingCoordinators) != 0 || len(msg.NotificationRoles) != 1 || msg.NotificationRoles[0] != roleMentorshipAdmin {
						return false
					}
					admin := msg.NewSettings.MentorshipProgramAdmins[0]
					return admin.Email == "mentor-admin@example.com" && admin.Username == ""
				})).Return(nil).Once()
			},
			wantErr: false,
		},
		{
			name:    "slug existence check fails",
			payload: &projsvc.CreateProjectPayload{Slug: "slug-check-fails", Name: "Slug Check Fails"},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectSlugExists", mock.Anything, "slug-check-fails").Return(false, errors.New("kv unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name: "parent existence check fails",
			payload: &projsvc.CreateProjectPayload{
				Slug:      "parent-check-fails",
				Name:      "Parent Check Fails",
				ParentUID: "11111111-2222-3333-4444-555555555555",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectSlugExists", mock.Anything, "parent-check-fails").Return(false, nil)
				mockRepo.On("ProjectExists", mock.Anything, "11111111-2222-3333-4444-555555555555").Return(false, errors.New("kv unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name: "parent project not found",
			payload: &projsvc.CreateProjectPayload{
				Slug:      "missing-parent",
				Name:      "Missing Parent",
				ParentUID: "11111111-2222-3333-4444-555555555555",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectSlugExists", mock.Anything, "missing-parent").Return(false, nil)
				mockRepo.On("ProjectExists", mock.Anything, "11111111-2222-3333-4444-555555555555").Return(false, nil)
			},
			wantErr:     true,
			expectedErr: domain.ErrInvalidParentProject,
		},
		{
			name: "role enrichment fails when auth lookup errors",
			payload: &projsvc.CreateProjectPayload{
				Slug: "enrich-fails",
				Name: "Enrich Fails",
				Writers: []*projsvc.UserInfo{
					{Name: misc.StringPtr("Test User"), Email: misc.StringPtr("test.user@example.com")},
				},
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectSlugExists", mock.Anything, "enrich-fails").Return(false, nil)
			},
			setupUserReader: func(mockUserReader *domainmocks.MockUserReader) {
				mockUserReader.On("UsernameByEmail", mock.Anything, "test.user@example.com").Return("", errors.New("auth unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "repository reports slug conflict during creation",
			payload: &projsvc.CreateProjectPayload{Slug: "slug-race", Name: "Slug Race"},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectSlugExists", mock.Anything, "slug-race").Return(false, nil)
				mockRepo.On("CreateProject", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), mock.AnythingOfType("*models.ProjectSettings")).Return(domain.ErrProjectSlugExists)
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectSlugExists,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, mockRepo, mockBuilder := setupServiceForTesting()
			mockUserReader := service.UserReader.(*domainmocks.MockUserReader)
			service.Config.ArchivedDissolutionDateRequiredFrom = tt.requiredFrom
			service.now = func() time.Time { return now }

			if tt.name == "service not ready" {
				service.ProjectRepository = nil
			}

			if tt.setupUserReader != nil {
				tt.setupUserReader(mockUserReader)
			}
			tt.setupMocks(mockRepo, mockBuilder)

			result, err := service.CreateProject(context.Background(), tt.payload)

			if tt.wantErr {
				assert.Error(t, err)
				if tt.expectedErr != nil {
					assert.ErrorIs(t, err, tt.expectedErr)
				}
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				require.NotNil(t, result)
				if tt.validate != nil {
					tt.validate(t, result)
				}
			}

			mockRepo.AssertExpectations(t)
			mockBuilder.AssertExpectations(t)
			mockUserReader.AssertExpectations(t)
		})
	}

	successIndex := -1
	for i := range tests {
		if tests[i].name == "successful project creation" {
			successIndex = i
			break
		}
	}
	require.NotEqual(t, -1, successIndex, "successful project creation fixture must exist")
	successCase := tests[successIndex]
	require.False(t, successCase.wantErr, "origin fixture must expect success")

	// The same human may write through either product: origin never replaces actor.
	for _, origin := range []string{"", events.OriginV1SyncHelper} {
		t.Run("event origin "+origin, func(t *testing.T) {
			svc, repo, publisher := setupServiceForTesting()
			svc.Resolver = NewUserResolver(nil)
			tt := successCase
			if tt.setupUserReader != nil {
				tt.setupUserReader(svc.UserReader.(*domainmocks.MockUserReader))
			}
			tt.setupMocks(repo, publisher)
			ctx := context.WithValue(t.Context(), constants.PrincipalContextID, "test-user")
			if origin != "" {
				ctx = context.WithValue(ctx, constants.OriginContextID, origin)
			}
			_, err := svc.CreateProject(ctx, tt.payload)
			require.NoError(t, err)
			var settingsEvents int
			for _, call := range publisher.Calls {
				if call.Method == "SendProjectEventMessage" {
					msg := call.Arguments.Get(2).(events.ProjectSettingsUpdatedMessage)
					assert.Equal(t, "test-user", msg.Actor.Username)
					assert.Equal(t, origin, msg.Origin)
					settingsEvents++
				}
			}
			assert.Equal(t, 1, settingsEvents)
			repo.AssertExpectations(t)
			publisher.AssertExpectations(t)
		})
	}

	for _, stage := range []string{"Prospect", "Formation - Confidential"} {
		for _, origin := range []string{"", events.OriginV1SyncHelper} {
			t.Run(fmt.Sprintf("public %s project is not public, origin %q", stage, origin), func(t *testing.T) {
				svc, repo, publisher := setupServiceForTesting()
				repo.On("ProjectSlugExists", mock.Anything, "test-project").Return(false, nil)
				repo.On("CreateProject", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), mock.AnythingOfType("*models.ProjectSettings")).Return(nil)
				publisher.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				publisher.On("PublishAccessMessage", mock.Anything, fgaconstants.GenericUpdateAccessSubject, mock.Anything).Return(nil)
				publisher.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)

				ctx := context.WithValue(t.Context(), constants.PrincipalContextID, "alice")
				if origin != "" {
					ctx = context.WithValue(ctx, constants.OriginContextID, origin)
				}
				_, err := svc.CreateProject(ctx, &projsvc.CreateProjectPayload{
					Slug:   "test-project",
					Name:   "Test Project",
					Stage:  misc.StringPtr(stage),
					Public: misc.BoolPtr(true),
				})
				require.NoError(t, err)

				var checked int
				for _, call := range publisher.Calls {
					switch msg := call.Arguments.Get(2).(type) {
					case fgatypes.GenericFGAMessage:
						assert.False(t, msg.Data.(fgatypes.GenericAccessData).Public)
						checked++
					case indexerTypes.IndexerMessageEnvelope:
						if call.Arguments.String(1) == constants.IndexProjectSubject {
							assert.False(t, *msg.IndexingConfig.Public)
							checked++
						}
					}
				}
				assert.Equal(t, 2, checked)
			})
		}
	}
}

func TestProjectsService_GetOneProjectBase(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name        string
		principal   string
		payload     *projsvc.GetOneProjectBasePayload
		setupMocks  func(*domainmocks.MockProjectRepository, *domainmocks.MockMessageBuilder)
		wantErr     bool
		expectedErr error
		validate    func(*testing.T, *projsvc.GetOneProjectBaseResult)
	}{
		{
			name:      "anonymous caller gets restricted fields redacted",
			principal: constants.AnonymousPrincipal,
			payload:   &projsvc.GetOneProjectBasePayload{UID: misc.StringPtr(anonymousRedactionTestProject().UID)},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, anonymousRedactionTestProject().UID).Return(
					anonymousRedactionTestProject(), uint64(7), nil,
				)
			},
			validate: func(t *testing.T, result *projsvc.GetOneProjectBaseResult) {
				assertProjectBaseRedacted(t, result.Project, true)
				assert.Equal(t, "7", *result.Etag)
			},
		},
		{
			name:      "authenticated caller gets the whole project",
			principal: "test-user",
			payload:   &projsvc.GetOneProjectBasePayload{UID: misc.StringPtr(anonymousRedactionTestProject().UID)},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, anonymousRedactionTestProject().UID).Return(
					anonymousRedactionTestProject(), uint64(7), nil,
				)
			},
			validate: func(t *testing.T, result *projsvc.GetOneProjectBaseResult) {
				assertProjectBaseRedacted(t, result.Project, false)
			},
		},
		{
			name: "successful get project base",
			payload: &projsvc.GetOneProjectBasePayload{
				UID: misc.StringPtr("test-project-uid"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "test-project-uid").Return(
					&models.ProjectBase{
						UID:         "test-project-uid",
						Slug:        "test-project",
						Name:        "Test Project",
						Description: "Test Description",
						Public:      true,
						CreatedAt:   &now,
						UpdatedAt:   &now,
					},
					uint64(123),
					nil,
				)
			},
			wantErr: false,
			validate: func(t *testing.T, result *projsvc.GetOneProjectBaseResult) {
				assert.NotNil(t, result)
				assert.NotNil(t, result.Project)
				assert.Equal(t, "test-project-uid", *result.Project.UID)
				assert.Equal(t, "test-project", *result.Project.Slug)
				assert.NotNil(t, result.Etag)
				assert.Equal(t, "123", *result.Etag)
			},
		},
		{
			name: "project not found",
			payload: &projsvc.GetOneProjectBasePayload{
				UID: misc.StringPtr("non-existent-uid"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "non-existent-uid").Return(
					nil, uint64(0), domain.ErrProjectNotFound,
				)
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectNotFound,
		},
		{
			name:    "nil payload",
			payload: nil,
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// No repo calls expected
			},
			wantErr:     true,
			expectedErr: domain.ErrValidationFailed,
		},
		{
			name: "empty UID",
			payload: &projsvc.GetOneProjectBasePayload{
				UID: misc.StringPtr(""),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// Repository is called even with empty UID, but returns error
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "").Return(
					nil, uint64(0), domain.ErrValidationFailed,
				)
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:        "service not ready",
			payload:     &projsvc.GetOneProjectBasePayload{UID: misc.StringPtr("test-project-uid")},
			setupMocks:  func(_ *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {},
			wantErr:     true,
			expectedErr: domain.ErrServiceUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, mockRepo, mockBuilder := setupServiceForTesting()

			if errors.Is(tt.expectedErr, domain.ErrServiceUnavailable) {
				service.ProjectRepository = nil
			}
			tt.setupMocks(mockRepo, mockBuilder)

			ctx := context.Background()
			if tt.principal != "" {
				ctx = context.WithValue(ctx, constants.PrincipalContextID, tt.principal)
			}
			result, err := service.GetOneProjectBase(ctx, tt.payload)

			if tt.wantErr {
				assert.Error(t, err)
				if tt.expectedErr != nil {
					assert.Equal(t, tt.expectedErr, err)
				}
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				require.NotNil(t, result)
				if tt.validate != nil {
					tt.validate(t, result)
				}
			}

			mockRepo.AssertExpectations(t)
			mockBuilder.AssertExpectations(t)
		})
	}
}

func TestProjectsService_GetOneProjectSettings(t *testing.T) {
	tests := []struct {
		name        string
		payload     *projsvc.GetOneProjectSettingsPayload
		setupMocks  func(*domainmocks.MockProjectRepository)
		expectedErr error
		validate    func(*testing.T, *projsvc.GetOneProjectSettingsResult)
	}{
		{
			name:    "successful get project settings",
			payload: &projsvc.GetOneProjectSettingsPayload{UID: misc.StringPtr("test-project-uid")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository) {
				mockRepo.On("ProjectExists", mock.Anything, "test-project-uid").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "test-project-uid").Return(
					&models.ProjectSettings{UID: "test-project-uid", MissionStatement: "Test Mission"},
					uint64(7),
					nil,
				)
			},
			validate: func(t *testing.T, result *projsvc.GetOneProjectSettingsResult) {
				require.NotNil(t, result.ProjectSettings)
				assert.Equal(t, "test-project-uid", *result.ProjectSettings.UID)
				assert.Equal(t, "Test Mission", *result.ProjectSettings.MissionStatement)
				require.NotNil(t, result.Etag)
				assert.Equal(t, "7", *result.Etag)
			},
		},
		{
			name:        "nil payload",
			payload:     nil,
			setupMocks:  func(*domainmocks.MockProjectRepository) {},
			expectedErr: domain.ErrValidationFailed,
		},
		{
			name:        "nil UID",
			payload:     &projsvc.GetOneProjectSettingsPayload{},
			setupMocks:  func(*domainmocks.MockProjectRepository) {},
			expectedErr: domain.ErrValidationFailed,
		},
		{
			name:    "existence check fails",
			payload: &projsvc.GetOneProjectSettingsPayload{UID: misc.StringPtr("test-project-uid")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository) {
				mockRepo.On("ProjectExists", mock.Anything, "test-project-uid").Return(false, errors.New("kv down"))
			},
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "project does not exist",
			payload: &projsvc.GetOneProjectSettingsPayload{UID: misc.StringPtr("missing-uid")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository) {
				mockRepo.On("ProjectExists", mock.Anything, "missing-uid").Return(false, nil)
			},
			expectedErr: domain.ErrProjectNotFound,
		},
		{
			name:    "settings not found",
			payload: &projsvc.GetOneProjectSettingsPayload{UID: misc.StringPtr("test-project-uid")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository) {
				mockRepo.On("ProjectExists", mock.Anything, "test-project-uid").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "test-project-uid").Return(
					nil, uint64(0), domain.ErrProjectNotFound,
				)
			},
			expectedErr: domain.ErrProjectNotFound,
		},
		{
			name:    "settings read fails",
			payload: &projsvc.GetOneProjectSettingsPayload{UID: misc.StringPtr("test-project-uid")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository) {
				mockRepo.On("ProjectExists", mock.Anything, "test-project-uid").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "test-project-uid").Return(
					nil, uint64(0), errors.New("kv down"),
				)
			},
			expectedErr: domain.ErrInternal,
		},
		{
			name:        "service not ready",
			payload:     &projsvc.GetOneProjectSettingsPayload{UID: misc.StringPtr("test-project-uid")},
			setupMocks:  func(_ *domainmocks.MockProjectRepository) {},
			expectedErr: domain.ErrServiceUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, mockRepo, _ := setupServiceForTesting()

			if errors.Is(tt.expectedErr, domain.ErrServiceUnavailable) {
				service.ProjectRepository = nil
			}
			tt.setupMocks(mockRepo)

			result, err := service.GetOneProjectSettings(context.Background(), tt.payload)

			if tt.expectedErr != nil {
				assert.Equal(t, tt.expectedErr, err)
				assert.Nil(t, result)
			} else {
				require.NoError(t, err)
				require.NotNil(t, result)
				tt.validate(t, result)
			}
			mockRepo.AssertExpectations(t)
		})
	}
}

func TestProjectsService_DeleteProject(t *testing.T) {
	tests := []struct {
		name               string
		payload            *projsvc.DeleteProjectPayload
		skipEtagValidation bool
		setupMocks         func(*domainmocks.MockProjectRepository, *domainmocks.MockMessageBuilder)
		wantErr            bool
		expectedErr        error
	}{
		{
			name: "successful deletion - project with Crowdfunding funding model",
			payload: &projsvc.DeleteProjectPayload{
				UID:     misc.StringPtr("test-project-uid"),
				IfMatch: misc.StringPtr("123"),
				XSync:   misc.BoolPtr(true), //nolint:staticcheck // SA1019: deprecated no-op field the API still accepts
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// Project has Crowdfunding in funding model - deletion allowed
				mockRepo.On("GetProjectBase", mock.Anything, "test-project-uid").Return(
					&models.ProjectBase{
						UID:          "test-project-uid",
						Slug:         "test-project",
						Name:         "Test Project",
						FundingModel: []string{"Crowdfunding"},
					},
					nil,
				)
				mockRepo.On("DeleteProject", mock.Anything, "test-project-uid", uint64(123)).Return(nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), "test-project-uid").Return(nil).Times(2)
				mockBuilder.On("PublishAccessMessage", mock.Anything, "lfx.fga-sync.delete_access", fgatypes.GenericFGAMessage{
					ObjectType: "project",
					Operation:  "delete_access",
					Data:       fgatypes.GenericDeleteData{UID: "test-project-uid"},
				}).Return(nil)
			},
			wantErr: false,
		},
		{
			name: "FGA publish failure after repository deletion returns internal error",
			payload: &projsvc.DeleteProjectPayload{
				UID:     misc.StringPtr("test-project-uid"),
				IfMatch: misc.StringPtr("123"),
				XSync:   misc.BoolPtr(false), //nolint:staticcheck // SA1019: deprecated no-op field the API still accepts
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBase", mock.Anything, "test-project-uid").Return(
					&models.ProjectBase{
						UID:          "test-project-uid",
						FundingModel: []string{"Crowdfunding"},
					},
					nil,
				)
				mockRepo.On("DeleteProject", mock.Anything, "test-project-uid", uint64(123)).Return(nil).Once()
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), "test-project-uid").Return(nil).Times(2)
				mockBuilder.On("PublishAccessMessage", mock.Anything, "lfx.fga-sync.delete_access", mock.AnythingOfType("types.GenericFGAMessage")).Return(domain.ErrInternal).Once()
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name: "deletion rejected - project with Crowdfunding and other funding models",
			payload: &projsvc.DeleteProjectPayload{
				UID:     misc.StringPtr("test-project-uid"),
				IfMatch: misc.StringPtr("123"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// Project has Crowdfunding plus other models - deletion NOT allowed (must be ONLY Crowdfunding)
				mockRepo.On("GetProjectBase", mock.Anything, "test-project-uid").Return(
					&models.ProjectBase{
						UID:          "test-project-uid",
						Slug:         "test-project",
						Name:         "Test Project",
						FundingModel: []string{"Membership", "Crowdfunding", "Alternate Funding"},
					},
					nil,
				)
			},
			wantErr:     true,
			expectedErr: domain.ErrCannotDeleteNonCrowdfundingProject,
		},
		{
			name: "deletion rejected - project without Crowdfunding funding model",
			payload: &projsvc.DeleteProjectPayload{
				UID:     misc.StringPtr("test-project-uid"),
				IfMatch: misc.StringPtr("123"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// Project has only Membership - deletion not allowed
				mockRepo.On("GetProjectBase", mock.Anything, "test-project-uid").Return(
					&models.ProjectBase{
						UID:          "test-project-uid",
						Slug:         "test-project",
						Name:         "Test Project",
						FundingModel: []string{"Membership"},
					},
					nil,
				)
			},
			wantErr:     true,
			expectedErr: domain.ErrCannotDeleteNonCrowdfundingProject,
		},
		{
			name: "deletion rejected - project with empty funding model",
			payload: &projsvc.DeleteProjectPayload{
				UID:     misc.StringPtr("test-project-uid"),
				IfMatch: misc.StringPtr("123"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// Project has empty funding model - deletion not allowed
				mockRepo.On("GetProjectBase", mock.Anything, "test-project-uid").Return(
					&models.ProjectBase{
						UID:          "test-project-uid",
						Slug:         "test-project",
						Name:         "Test Project",
						FundingModel: []string{},
					},
					nil,
				)
			},
			wantErr:     true,
			expectedErr: domain.ErrCannotDeleteNonCrowdfundingProject,
		},
		{
			name: "deletion rejected - project with nil funding model",
			payload: &projsvc.DeleteProjectPayload{
				UID:     misc.StringPtr("test-project-uid"),
				IfMatch: misc.StringPtr("123"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// Project has nil funding model - deletion not allowed
				mockRepo.On("GetProjectBase", mock.Anything, "test-project-uid").Return(
					&models.ProjectBase{
						UID:          "test-project-uid",
						Slug:         "test-project",
						Name:         "Test Project",
						FundingModel: nil,
					},
					nil,
				)
			},
			wantErr:     true,
			expectedErr: domain.ErrCannotDeleteNonCrowdfundingProject,
		},
		{
			name: "project not found",
			payload: &projsvc.DeleteProjectPayload{
				UID:     misc.StringPtr("non-existent-uid"),
				IfMatch: misc.StringPtr("123"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBase", mock.Anything, "non-existent-uid").Return(
					nil, domain.ErrProjectNotFound,
				)
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectNotFound,
		},
		{
			name: "service not ready",
			payload: &projsvc.DeleteProjectPayload{
				UID:     misc.StringPtr("test-project-uid"),
				IfMatch: misc.StringPtr("123"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// Service will not be ready
			},
			wantErr:     true,
			expectedErr: domain.ErrServiceUnavailable,
		},
		{
			name:    "nil payload",
			payload: nil,
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// No repo calls expected
			},
			wantErr:     true,
			expectedErr: domain.ErrValidationFailed,
		},
		{
			name: "revision mismatch",
			payload: &projsvc.DeleteProjectPayload{
				UID:     misc.StringPtr("test-project-uid"),
				IfMatch: misc.StringPtr("123"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBase", mock.Anything, "test-project-uid").Return(
					&models.ProjectBase{
						UID:          "test-project-uid",
						Slug:         "test-project",
						Name:         "Test Project",
						FundingModel: []string{"Crowdfunding"},
					},
					nil,
				)
				mockRepo.On("DeleteProject", mock.Anything, "test-project-uid", uint64(123)).Return(domain.ErrRevisionMismatch)
			},
			wantErr:     true,
			expectedErr: domain.ErrRevisionMismatch,
		},
		// SkipEtagValidation branch tests - using GetProjectBaseWithRevision
		{
			name:               "skip etag - successful deletion with Crowdfunding only",
			skipEtagValidation: true,
			payload: &projsvc.DeleteProjectPayload{
				UID: misc.StringPtr("test-project-uid"),
				// No IfMatch header when skipping validation
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// GetProjectBaseWithRevision returns both project and revision
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "test-project-uid").Return(
					&models.ProjectBase{
						UID:          "test-project-uid",
						Slug:         "test-project",
						Name:         "Test Project",
						FundingModel: []string{"Crowdfunding"},
					},
					uint64(456), // revision from store
					nil,
				)
				mockRepo.On("DeleteProject", mock.Anything, "test-project-uid", uint64(456)).Return(nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), "test-project-uid").Return(nil).Times(2)
				mockBuilder.On("PublishAccessMessage", mock.Anything, "lfx.fga-sync.delete_access", fgatypes.GenericFGAMessage{
					ObjectType: "project",
					Operation:  "delete_access",
					Data:       fgatypes.GenericDeleteData{UID: "test-project-uid"},
				}).Return(nil)
			},
			wantErr: false,
		},
		{
			name:               "skip etag - deletion rejected with mixed funding models",
			skipEtagValidation: true,
			payload: &projsvc.DeleteProjectPayload{
				UID: misc.StringPtr("test-project-uid"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				// GetProjectBaseWithRevision returns project with mixed funding
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "test-project-uid").Return(
					&models.ProjectBase{
						UID:          "test-project-uid",
						Slug:         "test-project",
						Name:         "Test Project",
						FundingModel: []string{"Crowdfunding", "Membership"},
					},
					uint64(456),
					nil,
				)
				// No DeleteProject call expected - validation should fail first
			},
			wantErr:     true,
			expectedErr: domain.ErrCannotDeleteNonCrowdfundingProject,
		},
		{
			name:               "skip etag - project not found",
			skipEtagValidation: true,
			payload: &projsvc.DeleteProjectPayload{
				UID: misc.StringPtr("non-existent-uid"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "non-existent-uid").Return(
					nil,
					uint64(0),
					domain.ErrProjectNotFound,
				)
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectNotFound,
		},
		{
			name:               "skip etag — revision fetch reports project not found",
			payload:            &projsvc.DeleteProjectPayload{UID: misc.StringPtr("test-project-uid")},
			skipEtagValidation: true,
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "test-project-uid").Return(nil, uint64(0), domain.ErrProjectNotFound)
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectNotFound,
		},
		{
			name:               "skip etag — revision fetch fails",
			payload:            &projsvc.DeleteProjectPayload{UID: misc.StringPtr("test-project-uid")},
			skipEtagValidation: true,
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "test-project-uid").Return(nil, uint64(0), errors.New("kv unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "project not found when loading funding model",
			payload: &projsvc.DeleteProjectPayload{UID: misc.StringPtr("test-project-uid"), IfMatch: misc.StringPtr("123")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBase", mock.Anything, "test-project-uid").Return(nil, domain.ErrProjectNotFound)
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectNotFound,
		},
		{
			name:    "project read fails when loading funding model",
			payload: &projsvc.DeleteProjectPayload{UID: misc.StringPtr("test-project-uid"), IfMatch: misc.StringPtr("123")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBase", mock.Anything, "test-project-uid").Return(nil, errors.New("kv unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "repository reports project not found on delete",
			payload: &projsvc.DeleteProjectPayload{UID: misc.StringPtr("test-project-uid"), IfMatch: misc.StringPtr("123")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBase", mock.Anything, "test-project-uid").Return(&models.ProjectBase{UID: "test-project-uid", FundingModel: []string{"Crowdfunding"}}, nil)
				mockRepo.On("DeleteProject", mock.Anything, "test-project-uid", uint64(123)).Return(domain.ErrProjectNotFound)
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectNotFound,
		},
		{
			name:    "repository delete fails with internal error",
			payload: &projsvc.DeleteProjectPayload{UID: misc.StringPtr("test-project-uid"), IfMatch: misc.StringPtr("123")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBase", mock.Anything, "test-project-uid").Return(&models.ProjectBase{UID: "test-project-uid", FundingModel: []string{"Crowdfunding"}}, nil)
				mockRepo.On("DeleteProject", mock.Anything, "test-project-uid", uint64(123)).Return(domain.ErrInternal)
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "repository delete fails with unclassified error",
			payload: &projsvc.DeleteProjectPayload{UID: misc.StringPtr("test-project-uid"), IfMatch: misc.StringPtr("123")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBase", mock.Anything, "test-project-uid").Return(&models.ProjectBase{UID: "test-project-uid", FundingModel: []string{"Crowdfunding"}}, nil)
				mockRepo.On("DeleteProject", mock.Anything, "test-project-uid", uint64(123)).Return(errors.New("kv unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create service with appropriate config based on test case
			var service *ProjectsService
			var mockRepo *domainmocks.MockProjectRepository
			var mockBuilder *domainmocks.MockMessageBuilder

			if tt.skipEtagValidation {
				// Create service with SkipEtagValidation enabled
				mockRepo = &domainmocks.MockProjectRepository{}
				mockBuilder = &domainmocks.MockMessageBuilder{}
				mockUserReader := &domainmocks.MockUserReader{}
				resolver := NewUserResolver(mockUserReader)

				service = NewProjectsService(ServiceConfig{SkipEtagValidation: true}, ServiceDeps{
					ProjectRepository:  mockRepo,
					DocumentRepository: &domainmocks.MockDocumentRepository{},
					LinkRepository:     &domainmocks.MockLinkRepository{},
					FolderRepository:   &domainmocks.MockFolderRepository{},
					Publisher:          mockBuilder,
					Sender:             mockBuilder,
					UserReader:         mockUserReader,
					Resolver:           resolver,
					Dispatcher:         NewNotificationDispatcher(mockBuilder, resolver, false, false),
				})
			} else {
				// Use default setup
				service, mockRepo, mockBuilder = setupServiceForTesting()
			}

			if tt.name == "service not ready" {
				service.ProjectRepository = nil
			}

			tt.setupMocks(mockRepo, mockBuilder)

			err := service.DeleteProject(context.Background(), tt.payload)

			if tt.wantErr {
				assert.Error(t, err)
				if tt.expectedErr != nil {
					assert.Equal(t, tt.expectedErr, err)
				}
			} else {
				assert.NoError(t, err)
			}

			mockRepo.AssertExpectations(t)
			mockBuilder.AssertExpectations(t)
		})
	}

	t.Run("formation record cleanup", func(t *testing.T) {
		setup := func(deleted bool) (*ProjectsService, *domainmocks.MockFormationRepository, *domainmocks.MockMessageBuilder) {
			svc, mockRepo, mockBuilder := setupServiceForTesting()
			formationRepo := &domainmocks.MockFormationRepository{}
			svc.FormationRepository = formationRepo
			mockRepo.On("GetProjectBase", mock.Anything, "test-project-uid").Return(
				&models.ProjectBase{UID: "test-project-uid", FundingModel: []string{"Crowdfunding"}}, nil)
			mockRepo.On("DeleteProject", mock.Anything, "test-project-uid", uint64(123)).Return(nil)
			mockBuilder.On("PublishAccessMessage", mock.Anything, "lfx.fga-sync.delete_access", mock.Anything).Return(nil)
			mockBuilder.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSubject, "test-project-uid").Return(nil)
			mockBuilder.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSettingsSubject, "test-project-uid").Return(nil)
			formationRepo.On("DeleteProjectFormation", mock.Anything, "test-project-uid").Return(deleted, nil)
			return svc, formationRepo, mockBuilder
		}
		payload := &projsvc.DeleteProjectPayload{UID: misc.StringPtr("test-project-uid"), IfMatch: misc.StringPtr("123")}

		t.Run("a project with a formation record has its search document removed", func(t *testing.T) {
			svc, formationRepo, mockBuilder := setup(true)
			mockBuilder.On("SendIndexerMessage", mock.Anything, constants.IndexProjectFormationSubject, "test-project-uid").Return(nil)

			err := svc.DeleteProject(context.Background(), payload)

			assert.NoError(t, err)
			formationRepo.AssertExpectations(t)
			mockBuilder.AssertExpectations(t)
		})

		t.Run("a project without a formation record sends no formation index message", func(t *testing.T) {
			svc, formationRepo, mockBuilder := setup(false)

			err := svc.DeleteProject(context.Background(), payload)

			assert.NoError(t, err)
			formationRepo.AssertExpectations(t)
			mockBuilder.AssertNotCalled(t, "SendIndexerMessage", mock.Anything, constants.IndexProjectFormationSubject, mock.Anything)
		})
	})
}

func TestProjectsService_ProjectValidation(t *testing.T) {
	tests := []struct {
		name     string
		testFunc func(*testing.T, *ProjectsService)
	}{
		{
			name: "service validates project creation",
			testFunc: func(t *testing.T, service *ProjectsService) {
				// Test that the service properly validates inputs
				// This is a placeholder for validation logic tests
				assert.NotNil(t, service)
			},
		},
		{
			name: "service handles concurrent operations",
			testFunc: func(t *testing.T, service *ProjectsService) {
				// Test that the service can handle multiple concurrent operations
				// This is a placeholder for concurrency tests
				assert.NotNil(t, service)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, mockRepo, mockBuilder := setupServiceForTesting()
			// Setup basic mocks to ensure service is ready
			_ = mockRepo
			_ = mockBuilder

			tt.testFunc(t, service)
		})
	}
}

func TestProjectsService_UpdateProjectBase(t *testing.T) {
	const legalParentUID = "00000000-0000-0000-0000-000000000002"
	// Fixed clock for the temporary archived dissolution-date waiver cases.
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	waiverActive := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name         string
		payload      *projsvc.UpdateProjectBasePayload
		requiredFrom time.Time
		setupMocks   func(*domainmocks.MockProjectRepository, *domainmocks.MockMessageBuilder)
		fgaChecker   *domainmocks.MockAccessChecker
		origin       string
		skipEtag     bool
		wantErr      bool
		expectedErr  error
		validate     func(*testing.T, *projsvc.ProjectBase)
	}{
		{
			name: "update is not covered by the creation waiver",
			payload: &projsvc.UpdateProjectBasePayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project",
				Stage: misc.StringPtr("Active"),
			},
			requiredFrom: waiverActive,
			setupMocks: func(repo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				repo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project"}, uint64(1), nil).Once()
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectRuleViolation,
		},
		{
			name: "update requires the parent reaching the legal rules",
			payload: &projsvc.UpdateProjectBasePayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project",
				Stage: misc.StringPtr("Formation - Engaged"), LegalEntityType: misc.StringPtr("Subproject"),
				LegalParentUID: misc.StringPtr(legalParentUID),
			},
			setupMocks: func(repo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				repo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", LegalParentUID: legalParentUID}, uint64(1), nil).Once()
				repo.On("GetProjectUIDFromSlug", mock.Anything, "lfprojects").Return("", domain.ErrProjectNotFound).Maybe()
				repo.On("GetProjectUIDFromSlug", mock.Anything, "jdf-llc").Return("", domain.ErrProjectNotFound).Maybe()
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectRuleViolation,
		},
		{
			name: "update requires the legal parent reaching the legal rules",
			payload: &projsvc.UpdateProjectBasePayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project",
				Stage: misc.StringPtr("Formation - Engaged"), LegalEntityType: misc.StringPtr("Subproject"),
				ParentUID: "11111111-2222-3333-4444-555555555555",
			},
			setupMocks: func(repo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				repo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", ParentUID: "11111111-2222-3333-4444-555555555555"}, uint64(1), nil).Once()
				repo.On("ProjectExists", mock.Anything, "11111111-2222-3333-4444-555555555555").Return(true, nil).Once()
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectRuleViolation,
		},
		{
			name: "legacy empty formation date clears the stored date on update",
			payload: &projsvc.UpdateProjectBasePayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project",
				FormationDate: misc.StringPtr("0001-01-01"),
			},
			setupMocks: func(repo *domainmocks.MockProjectRepository, publisher *domainmocks.MockMessageBuilder) {
				formationDate := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
				repo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{
					UID: "project-uid-1", Slug: "test-project", FormationDate: &formationDate,
				}, uint64(1), nil).Once()
				repo.On("UpdateProjectBase", mock.Anything, mock.MatchedBy(func(p *models.ProjectBase) bool {
					return p.FormationDate == nil
				}), uint64(1)).Return(nil).Once()
				publisher.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSubject, mock.Anything).Return(nil)
			},
		},
		{
			name: "new legal parent project not found on update",
			payload: &projsvc.UpdateProjectBasePayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project",
				LegalParentUID: misc.StringPtr(legalParentUID),
			},
			setupMocks: func(repo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				repo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project"}, uint64(1), nil).Once()
				repo.On("ProjectExists", mock.Anything, legalParentUID).Return(false, nil).Once()
			},
			wantErr:     true,
			expectedErr: domain.ErrInvalidLegalParentProject,
		},
		{
			name: "unchanged legal parent does not block unrelated edit",
			payload: &projsvc.UpdateProjectBasePayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Updated Project",
				LegalParentUID: misc.StringPtr(legalParentUID),
			},
			setupMocks: func(repo *domainmocks.MockProjectRepository, publisher *domainmocks.MockMessageBuilder) {
				repo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{
					UID: "project-uid-1", Slug: "test-project", Name: "Test Project", LegalParentUID: legalParentUID,
				}, uint64(1), nil).Once()
				repo.On("GetProjectUIDFromSlug", mock.Anything, "lfprojects").Return("", domain.ErrProjectNotFound).Maybe()
				repo.On("GetProjectUIDFromSlug", mock.Anything, "jdf-llc").Return("", domain.ErrProjectNotFound).Maybe()
				repo.On("UpdateProjectBase", mock.Anything, mock.MatchedBy(func(p *models.ProjectBase) bool {
					return p.Name == "Updated Project" && p.LegalParentUID == legalParentUID
				}), uint64(1)).Return(nil).Once()
				publisher.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSubject, mock.Anything).Return(nil)
			},
		},
		{
			name: "omitted classifications preserve stored values on base PUT",
			payload: &projsvc.UpdateProjectBasePayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project",
			},
			setupMocks: func(repo *domainmocks.MockProjectRepository, publisher *domainmocks.MockMessageBuilder) {
				repo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{
					UID: "project-uid-1", Slug: "test-project", Industry: []string{"Energy & Climate"},
					Technology: []string{"Blockchain"}, TechnicalActivityType: []string{"Open Data"},
				}, uint64(1), nil)
				repo.On("UpdateProjectBase", mock.Anything, mock.MatchedBy(func(p *models.ProjectBase) bool {
					return assert.ObjectsAreEqual([]string{"Energy & Climate"}, p.Industry) &&
						assert.ObjectsAreEqual([]string{"Blockchain"}, p.Technology) &&
						assert.ObjectsAreEqual([]string{"Open Data"}, p.TechnicalActivityType)
				}), uint64(1)).Return(nil)
				publisher.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSubject, mock.Anything).Return(nil)
			},
			validate: func(t *testing.T, result *projsvc.ProjectBase) {
				assert.Equal(t, []string{"Energy & Climate"}, result.Industry)
				assert.Equal(t, []string{"Blockchain"}, result.Technology)
				assert.Equal(t, []string{"Open Data"}, result.TechnicalActivityType)
			},
		},
		{
			name: "explicit empty classification arrays clear and other fields update independently",
			payload: &projsvc.UpdateProjectBasePayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project",
				Industry: []string{}, Technology: []string{"Linux Kernel"}, TechnicalActivityType: []string{},
			},
			setupMocks: func(repo *domainmocks.MockProjectRepository, publisher *domainmocks.MockMessageBuilder) {
				repo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{
					UID: "project-uid-1", Slug: "test-project", Industry: []string{"Energy & Climate"},
					Technology: []string{"Blockchain"}, TechnicalActivityType: []string{"Open Data"},
				}, uint64(1), nil)
				repo.On("UpdateProjectBase", mock.Anything, mock.MatchedBy(func(p *models.ProjectBase) bool {
					return p.Industry != nil && len(p.Industry) == 0 &&
						assert.ObjectsAreEqual([]string{"Linux Kernel"}, p.Technology) &&
						p.TechnicalActivityType != nil && len(p.TechnicalActivityType) == 0
				}), uint64(1)).Return(nil)
				publisher.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSubject, mock.Anything).Return(nil)
			},
			validate: func(t *testing.T, result *projsvc.ProjectBase) {
				assert.Equal(t, []string{}, result.Industry)
				assert.Equal(t, []string{"Linux Kernel"}, result.Technology)
				assert.Equal(t, []string{}, result.TechnicalActivityType)
			},
		},
		{
			// Public changes false→true: FGA update_access must be published.
			name: "successful update — Public changed — publishes FGA update_access message",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:          misc.StringPtr("project-uid-1"),
				IfMatch:      misc.StringPtr("1"),
				Slug:         "test-project",
				Name:         "Test Project",
				Public:       misc.BoolPtr(true),
				ContactEmail: misc.StringPtr("project-lead@example.com"),
				XSync:        misc.BoolPtr(true), //nolint:staticcheck // SA1019: deprecated no-op field the API still accepts
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				projectDB := &models.ProjectBase{
					UID:    "project-uid-1",
					Slug:   "test-project",
					Name:   "Test Project",
					Public: false, // existing is false; payload sets true → FGA-relevant change
				}
				settingsDB := &models.ProjectSettings{
					UID: "project-uid-1",
				}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(projectDB, uint64(1), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(nil)
				mockRepo.On("GetProjectSettings", mock.Anything, "project-uid-1").Return(settingsDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil)
				mockBuilder.On("PublishAccessMessage",
					mock.Anything,
					"lfx.fga-sync.update_access",
					fgatypes.GenericFGAMessage{
						ObjectType: "project",
						Operation:  "update_access",
						Data: fgatypes.GenericAccessData{
							UID:        "project-uid-1",
							Public:     true,
							Relations:  make(map[string][]string),
							References: wantAllGrants,
						},
					},
				).Return(nil)
			},
			wantErr: false,
			validate: func(t *testing.T, result *projsvc.ProjectBase) {
				require.NotNil(t, result)
				assert.Equal(t, "project-uid-1", *result.UID)
				assert.Equal(t, "project-lead@example.com", *result.ContactEmail)
			},
		},
		{
			// ParentUID changes ""→"11111111-...": FGA update_access must be published
			// and the parent reference must appear in the message.
			name: "successful update — ParentUID added — publishes FGA message with parent reference",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:       misc.StringPtr("aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"),
				IfMatch:   misc.StringPtr("5"),
				Slug:      "child-project",
				Name:      "Child Project",
				ParentUID: "11111111-2222-3333-4444-555555555555",
				XSync:     misc.BoolPtr(false), //nolint:staticcheck // SA1019: deprecated no-op field the API still accepts
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				projectDB := &models.ProjectBase{
					UID:       "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
					Slug:      "child-project",
					Name:      "Child Project",
					ParentUID: "", // existing has no parent; payload adds one → FGA-relevant change
				}
				settingsDB := &models.ProjectSettings{UID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee").Return(projectDB, uint64(5), nil)
				mockRepo.On("ProjectExists", mock.Anything, "11111111-2222-3333-4444-555555555555").Return(true, nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(5)).Return(nil)
				mockRepo.On("GetProjectSettings", mock.Anything, "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee").Return(settingsDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil)
				mockBuilder.On("PublishAccessMessage",
					mock.Anything,
					"lfx.fga-sync.update_access",
					fgatypes.GenericFGAMessage{
						ObjectType: "project",
						Operation:  "update_access",
						Data: fgatypes.GenericAccessData{
							UID:        "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
							Public:     false,
							Relations:  make(map[string][]string),
							References: wantAllGrantsWithParent("11111111-2222-3333-4444-555555555555"),
						},
					},
				).Return(nil)
			},
			wantErr: false,
		},
		{
			name:        "service not ready",
			payload:     &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1")},
			setupMocks:  func(_ *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {},
			wantErr:     true,
			expectedErr: domain.ErrServiceUnavailable,
		},
		{
			name:        "missing UID",
			payload:     &projsvc.UpdateProjectBasePayload{},
			setupMocks:  func(_ *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {},
			wantErr:     true,
			expectedErr: domain.ErrValidationFailed,
		},
		{
			name:        "missing If-Match header",
			payload:     &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1"), Name: "Test Project"},
			setupMocks:  func(_ *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {},
			wantErr:     true,
			expectedErr: domain.ErrValidationFailed,
		},
		{
			name: "malformed If-Match header",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:     misc.StringPtr("project-uid-1"),
				Name:    "Test Project",
				IfMatch: misc.StringPtr("not-a-number"),
			},
			setupMocks:  func(_ *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {},
			wantErr:     true,
			expectedErr: domain.ErrValidationFailed,
		},
		{
			name: "archived stage without dissolution date is rejected",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Slug:    "test-project",
				Name:    "Test Project",
				Stage:   misc.StringPtr("Archived"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				// Validation fails before any DB call; no mocks required.
			},
			wantErr:     true,
			expectedErr: domain.ErrArchivedRequiresDissolutionDate,
		},
		{
			name: "archived stage without dissolution date is rejected even while waiver is active",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Slug:    "example-project",
				Name:    "Test Project",
				Stage:   misc.StringPtr("Archived"),
			},
			requiredFrom: waiverActive,
			setupMocks: func(_ *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				// The waiver applies to create only; validation fails before any DB call.
			},
			wantErr:     true,
			expectedErr: domain.ErrArchivedRequiresDissolutionDate,
		},
		{
			name: "archived stage with dissolution date succeeds",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:             misc.StringPtr("project-uid-1"),
				IfMatch:         misc.StringPtr("1"),
				Slug:            "test-project",
				Name:            "Test Project",
				Stage:           misc.StringPtr("Archived"),
				LegalEntityType: misc.StringPtr("Incorporated Entity"), LegalEntityName: misc.StringPtr("Example Entity"), FormationDate: misc.StringPtr("2020-01-01"),
				EntityDissolutionDate: misc.StringPtr("2021-12-31"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				projectDB := &models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project"}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(projectDB, uint64(1), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(nil)
				// Public and ParentUID unchanged — FGA publish must NOT happen.
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil)
			},
			wantErr: false,
			validate: func(t *testing.T, result *projsvc.ProjectBase) {
				require.NotNil(t, result)
				assert.Equal(t, "Archived", *result.Stage)
			},
		},
		{
			name: "non-archived stage without dissolution date succeeds",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:             misc.StringPtr("project-uid-1"),
				IfMatch:         misc.StringPtr("1"),
				Slug:            "test-project",
				Name:            "Test Project",
				Stage:           misc.StringPtr("Active"),
				LegalEntityType: misc.StringPtr("Incorporated Entity"), LegalEntityName: misc.StringPtr("Example Entity"), FormationDate: misc.StringPtr("2020-01-01"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				projectDB := &models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project"}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(projectDB, uint64(1), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(nil)
				// Public and ParentUID unchanged — FGA publish must NOT happen.
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil)
			},
			wantErr: false,
		},
		{
			name: "self-referential parent_uid is rejected",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:       misc.StringPtr("aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"),
				IfMatch:   misc.StringPtr("1"),
				Slug:      "my-project",
				Name:      "My Project",
				ParentUID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				projectDB := &models.ProjectBase{
					UID:  "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
					Slug: "my-project",
					Name: "My Project",
				}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee").Return(projectDB, uint64(1), nil)
			},
			wantErr:     true,
			expectedErr: domain.ErrValidationFailed,
		},
		{
			name: "parent change authorized — writer_guard on both old and new parent",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:       misc.StringPtr("aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"),
				IfMatch:   misc.StringPtr("3"),
				Slug:      "child-project",
				Name:      "Child Project",
				ParentUID: "22222222-3333-4444-5555-666666666666",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				projectDB := &models.ProjectBase{
					UID:       "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
					Slug:      "child-project",
					Name:      "Child Project",
					ParentUID: "11111111-2222-3333-4444-555555555555",
				}
				settingsDB := &models.ProjectSettings{UID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee").Return(projectDB, uint64(3), nil)
				mockRepo.On("ProjectExists", mock.Anything, "22222222-3333-4444-5555-666666666666").Return(true, nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(3)).Return(nil)
				mockRepo.On("GetProjectSettings", mock.Anything, "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee").Return(settingsDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.GenericFGAMessage")).Return(nil)
			},
			fgaChecker: func() *domainmocks.MockAccessChecker {
				m := &domainmocks.MockAccessChecker{}
				m.On("Check", mock.Anything, "user:alice", "writer_guard", "project:11111111-2222-3333-4444-555555555555").Return(true, nil)
				m.On("Check", mock.Anything, "user:alice", "writer_guard", "project:22222222-3333-4444-5555-666666666666").Return(true, nil)
				return m
			}(),
			wantErr: false,
		},
		{
			name: "stage change by a formation team member is allowed",
			payload: &projsvc.UpdateProjectBasePayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project",
				Stage: misc.StringPtr("Formation - Exploratory"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project", Stage: "Formation - Engaged"}, uint64(1), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil)
			},
			fgaChecker: func() *domainmocks.MockAccessChecker {
				m := &domainmocks.MockAccessChecker{}
				m.On("Check", mock.Anything, "user:alice", "member", "team:formation").Return(true, nil)
				return m
			}(),
			wantErr: false,
		},
		{
			name: "stage change by a caller outside the formation team is rejected",
			payload: &projsvc.UpdateProjectBasePayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project",
				Stage: misc.StringPtr("Formation - Exploratory"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project", Stage: "Formation - Engaged"}, uint64(1), nil)
			},
			fgaChecker: func() *domainmocks.MockAccessChecker {
				m := &domainmocks.MockAccessChecker{}
				m.On("Check", mock.Anything, "user:alice", "member", "team:formation").Return(false, nil)
				return m
			}(),
			wantErr:     true,
			expectedErr: domain.ErrStageChangeForbidden,
		},
		{
			name: "omitting stage on a staged project counts as a change and is rejected for a non-member",
			payload: &projsvc.UpdateProjectBasePayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project", Stage: "Formation - Engaged"}, uint64(1), nil)
			},
			fgaChecker: func() *domainmocks.MockAccessChecker {
				m := &domainmocks.MockAccessChecker{}
				m.On("Check", mock.Anything, "user:alice", "member", "team:formation").Return(false, nil)
				return m
			}(),
			wantErr:     true,
			expectedErr: domain.ErrStageChangeForbidden,
		},
		{
			name: "stage change fails with an internal error when the team check fails",
			payload: &projsvc.UpdateProjectBasePayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project",
				Stage: misc.StringPtr("Formation - Exploratory"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project", Stage: "Formation - Engaged"}, uint64(1), nil)
			},
			fgaChecker: func() *domainmocks.MockAccessChecker {
				m := &domainmocks.MockAccessChecker{}
				m.On("Check", mock.Anything, "user:alice", "member", "team:formation").Return(false, errors.New("nats down"))
				return m
			}(),
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name: "unchanged stage skips the team check",
			payload: &projsvc.UpdateProjectBasePayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project",
				Stage: misc.StringPtr("Formation - Exploratory"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project", Stage: "Formation - Exploratory"}, uint64(1), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil)
			},
			fgaChecker: &domainmocks.MockAccessChecker{},
			wantErr:    false,
		},
		{
			name: "stage change from the v1 sync origin skips the team check",
			payload: &projsvc.UpdateProjectBasePayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project",
				Stage: misc.StringPtr("Formation - Exploratory"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project", Stage: "Formation - Engaged"}, uint64(1), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil)
			},
			fgaChecker: &domainmocks.MockAccessChecker{},
			origin:     events.OriginV1SyncHelper,
			wantErr:    false,
		},
		{
			name: "stale project read is rejected before the stage check can be skipped",
			payload: &projsvc.UpdateProjectBasePayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("2"), Slug: "test-project", Name: "Test Project",
				Stage: misc.StringPtr("Formation - Exploratory"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project", Stage: "Formation - Exploratory"}, uint64(1), nil)
			},
			fgaChecker:  &domainmocks.MockAccessChecker{},
			wantErr:     true,
			expectedErr: domain.ErrRevisionMismatch,
		},
		{
			name: "stage moves into Prospect — publishes owner-only global grants",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Slug:    "test-project",
				Name:    "Test Project",
				Stage:   misc.StringPtr("Prospect"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				projectDB := &models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project", Stage: "Active"}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(projectDB, uint64(1), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(nil)
				mockRepo.On("GetProjectSettings", mock.Anything, "project-uid-1").Return(&models.ProjectSettings{UID: "project-uid-1"}, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, "lfx.fga-sync.update_access",
					mock.MatchedBy(func(msg fgatypes.GenericFGAMessage) bool {
						data, ok := msg.Data.(fgatypes.GenericAccessData)
						return ok && assert.ObjectsAreEqual(wantOwnerOnlyGrants, data.References)
					}),
				).Return(nil).Once()
			},
			wantErr: false,
		},
		{
			name: "stage moves out of Formation - Confidential — publishes every global grant",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:             misc.StringPtr("project-uid-1"),
				IfMatch:         misc.StringPtr("1"),
				Slug:            "test-project",
				Name:            "Test Project",
				Stage:           misc.StringPtr("Active"),
				LegalEntityType: misc.StringPtr("Incorporated Entity"), LegalEntityName: misc.StringPtr("Example Entity"), FormationDate: misc.StringPtr("2020-01-01"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				projectDB := &models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project", Stage: "Formation - Confidential"}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(projectDB, uint64(1), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(nil)
				mockRepo.On("GetProjectSettings", mock.Anything, "project-uid-1").Return(&models.ProjectSettings{UID: "project-uid-1"}, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, "lfx.fga-sync.update_access",
					mock.MatchedBy(func(msg fgatypes.GenericFGAMessage) bool {
						data, ok := msg.Data.(fgatypes.GenericAccessData)
						return ok && assert.ObjectsAreEqual(wantAllGrants, data.References)
					}),
				).Return(nil).Once()
			},
			wantErr: false,
		},
		{
			name: "stage moves between withheld stages — re-sends access without user relations",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Slug:    "test-project",
				Name:    "Test Project",
				Stage:   misc.StringPtr("Formation - Confidential"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				projectDB := &models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project", Stage: "Prospect"}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(projectDB, uint64(1), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil)
				// GetProjectSettings must NOT be called.
				mockBuilder.On("PublishAccessMessage", mock.Anything, "lfx.fga-sync.update_access",
					mock.MatchedBy(func(msg fgatypes.GenericFGAMessage) bool {
						data, ok := msg.Data.(fgatypes.GenericAccessData)
						return ok && !data.Public && len(data.Relations) == 0 &&
							assert.ObjectsAreEqual(directUserRelations, data.ExcludeRelations) &&
							assert.ObjectsAreEqual(wantOwnerOnlyGrants, data.References)
					}),
				).Return(nil).Once()
			},
			wantErr: false,
		},
		{
			// Neither Public nor ParentUID changes: FGA must NOT be published.
			name: "successful update — no FGA-relevant fields changed — skips FGA publish",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Slug:    "test-project",
				Name:    "Renamed Project",
				Public:  misc.BoolPtr(false),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				projectDB := &models.ProjectBase{
					UID:    "project-uid-1",
					Slug:   "test-project",
					Name:   "Test Project",
					Public: false,
				}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(projectDB, uint64(1), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil)
				// GetProjectSettings and PublishAccessMessage must NOT be called.
			},
			wantErr: false,
			validate: func(t *testing.T, result *projsvc.ProjectBase) {
				require.NotNil(t, result)
			},
		},
		{
			// Public changes false→true and the FGA publish fails: must return ErrInternal.
			name: "FGA publish error when Public changes — returns ErrInternal",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Slug:    "test-project",
				Name:    "Test Project",
				Public:  misc.BoolPtr(true),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				projectDB := &models.ProjectBase{
					UID:    "project-uid-1",
					Slug:   "test-project",
					Name:   "Test Project",
					Public: false,
				}
				settingsDB := &models.ProjectSettings{UID: "project-uid-1"}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(projectDB, uint64(1), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(nil)
				mockRepo.On("GetProjectSettings", mock.Anything, "project-uid-1").Return(settingsDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, "lfx.fga-sync.update_access", mock.AnythingOfType("types.GenericFGAMessage")).Return(domain.ErrInternal).Once()
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name: "parent change blocked — caller lacks writer_guard on current parent",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:       misc.StringPtr("aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"),
				IfMatch:   misc.StringPtr("3"),
				Slug:      "child-project",
				Name:      "Child Project",
				ParentUID: "22222222-3333-4444-5555-666666666666",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				projectDB := &models.ProjectBase{
					UID:       "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
					Slug:      "child-project",
					Name:      "Child Project",
					ParentUID: "11111111-2222-3333-4444-555555555555",
				}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee").Return(projectDB, uint64(3), nil)
			},
			fgaChecker: func() *domainmocks.MockAccessChecker {
				m := &domainmocks.MockAccessChecker{}
				m.On("Check", mock.Anything, "user:alice", "writer_guard", "project:11111111-2222-3333-4444-555555555555").Return(false, nil)
				return m
			}(),
			wantErr:     true,
			expectedErr: domain.ErrForbidden,
		},
		{
			name: "parent change blocked — caller lacks writer_guard on new parent",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:       misc.StringPtr("aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"),
				IfMatch:   misc.StringPtr("3"),
				Slug:      "child-project",
				Name:      "Child Project",
				ParentUID: "22222222-3333-4444-5555-666666666666",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				projectDB := &models.ProjectBase{
					UID:       "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
					Slug:      "child-project",
					Name:      "Child Project",
					ParentUID: "11111111-2222-3333-4444-555555555555",
				}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee").Return(projectDB, uint64(3), nil)
			},
			fgaChecker: func() *domainmocks.MockAccessChecker {
				m := &domainmocks.MockAccessChecker{}
				m.On("Check", mock.Anything, "user:alice", "writer_guard", "project:11111111-2222-3333-4444-555555555555").Return(true, nil)
				m.On("Check", mock.Anything, "user:alice", "writer_guard", "project:22222222-3333-4444-5555-666666666666").Return(false, nil)
				return m
			}(),
			wantErr:     true,
			expectedErr: domain.ErrForbidden,
		},
		{
			name: "detach to root blocked — caller lacks writer_guard on current parent",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:       misc.StringPtr("aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"),
				IfMatch:   misc.StringPtr("3"),
				Slug:      "child-project",
				Name:      "Child Project",
				ParentUID: "",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				projectDB := &models.ProjectBase{
					UID:       "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
					Slug:      "child-project",
					Name:      "Child Project",
					ParentUID: "11111111-2222-3333-4444-555555555555",
				}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee").Return(projectDB, uint64(3), nil)
			},
			fgaChecker: func() *domainmocks.MockAccessChecker {
				m := &domainmocks.MockAccessChecker{}
				m.On("Check", mock.Anything, "user:alice", "writer_guard", "project:11111111-2222-3333-4444-555555555555").Return(false, nil)
				return m
			}(),
			wantErr:     true,
			expectedErr: domain.ErrForbidden,
		},
		{
			name: "fga check error on current parent returns internal error",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:       misc.StringPtr("aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"),
				IfMatch:   misc.StringPtr("3"),
				Slug:      "child-project",
				Name:      "Child Project",
				ParentUID: "22222222-3333-4444-5555-666666666666",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				projectDB := &models.ProjectBase{
					UID:       "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
					Slug:      "child-project",
					Name:      "Child Project",
					ParentUID: "11111111-2222-3333-4444-555555555555",
				}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee").Return(projectDB, uint64(3), nil)
			},
			fgaChecker: func() *domainmocks.MockAccessChecker {
				m := &domainmocks.MockAccessChecker{}
				m.On("Check", mock.Anything, "user:alice", "writer_guard", "project:11111111-2222-3333-4444-555555555555").
					Return(false, errors.New("nats: no responders"))
				return m
			}(),
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name: "fga check error on new parent returns internal error",
			payload: &projsvc.UpdateProjectBasePayload{
				UID:       misc.StringPtr("aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"),
				IfMatch:   misc.StringPtr("3"),
				Slug:      "child-project",
				Name:      "Child Project",
				ParentUID: "22222222-3333-4444-5555-666666666666",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				projectDB := &models.ProjectBase{
					UID:       "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
					Slug:      "child-project",
					Name:      "Child Project",
					ParentUID: "11111111-2222-3333-4444-555555555555",
				}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee").Return(projectDB, uint64(3), nil)
			},
			fgaChecker: func() *domainmocks.MockAccessChecker {
				m := &domainmocks.MockAccessChecker{}
				m.On("Check", mock.Anything, "user:alice", "writer_guard", "project:11111111-2222-3333-4444-555555555555").Return(true, nil)
				m.On("Check", mock.Anything, "user:alice", "writer_guard", "project:22222222-3333-4444-5555-666666666666").
					Return(false, errors.New("nats: no responders"))
				return m
			}(),
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:     "skip etag — revision fetch reports project not found",
			skipEtag: true,
			payload:  &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1"), Slug: "test-project", Name: "Test Project"},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(nil, uint64(0), domain.ErrProjectNotFound)
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectNotFound,
		},
		{
			name:     "skip etag — revision fetch fails",
			skipEtag: true,
			payload:  &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1"), Slug: "test-project", Name: "Test Project"},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(nil, uint64(0), errors.New("kv unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "existing project not found",
			payload: &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project"},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(nil, uint64(0), domain.ErrProjectNotFound)
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectNotFound,
		},
		{
			name:    "existing project read fails",
			payload: &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project"},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(nil, uint64(0), errors.New("kv unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "new slug existence check fails",
			payload: &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "renamed-project", Name: "Test Project"},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project"}, uint64(1), nil)
				mockRepo.On("ProjectSlugExists", mock.Anything, "renamed-project").Return(false, errors.New("kv unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "new slug already taken",
			payload: &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "taken-slug", Name: "Test Project"},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project"}, uint64(1), nil)
				mockRepo.On("ProjectSlugExists", mock.Anything, "taken-slug").Return(true, nil)
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectSlugExists,
		},
		{
			name:    "parent UID is not a valid UUID",
			payload: &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project", ParentUID: "not-a-uuid"},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project"}, uint64(1), nil)
			},
			wantErr:     true,
			expectedErr: domain.ErrValidationFailed,
		},
		{
			name:    "parent existence check fails",
			payload: &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project", ParentUID: "11111111-2222-3333-4444-555555555555"},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project"}, uint64(1), nil)
				mockRepo.On("ProjectExists", mock.Anything, "11111111-2222-3333-4444-555555555555").Return(false, errors.New("kv unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "parent project not found",
			payload: &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project", ParentUID: "11111111-2222-3333-4444-555555555555"},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project"}, uint64(1), nil)
				mockRepo.On("ProjectExists", mock.Anything, "11111111-2222-3333-4444-555555555555").Return(false, nil)
			},
			wantErr:     true,
			expectedErr: domain.ErrInvalidParentProject,
		},
		{
			name:    "repository reports revision mismatch",
			payload: &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project"},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project"}, uint64(1), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(domain.ErrRevisionMismatch)
			},
			wantErr:     true,
			expectedErr: domain.ErrRevisionMismatch,
		},
		{
			name:    "repository update fails with internal error",
			payload: &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project"},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project"}, uint64(1), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(domain.ErrInternal)
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "repository update fails with unclassified error",
			payload: &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project"},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project"}, uint64(1), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(errors.New("kv unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "settings read fails when FGA state changed",
			payload: &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project", Public: misc.BoolPtr(true)},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project"}, uint64(1), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(nil)
				mockRepo.On("GetProjectSettings", mock.Anything, "project-uid-1").Return(nil, errors.New("kv unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "indexer publish failure returns internal error",
			payload: &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"), Slug: "test-project", Name: "Test Project"},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project"}, uint64(1), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSubject, mock.Anything).Return(errors.New("nats unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:     "skip etag — uses fetched revision and preserves created_at",
			skipEtag: true,
			payload:  &projsvc.UpdateProjectBasePayload{UID: misc.StringPtr("project-uid-1"), Slug: "test-project", Name: "Test Project"},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				createdAt := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
				existing := &models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project", CreatedAt: &createdAt}
				mockRepo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(existing, uint64(9), nil)
				mockRepo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(9)).Return(nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSubject, mock.Anything).Return(nil)
			},
			validate: func(t *testing.T, result *projsvc.ProjectBase) {
				require.NotNil(t, result)
				require.NotNil(t, result.CreatedAt)
				assert.Equal(t, "2024-01-02T03:04:05Z", *result.CreatedAt)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, mockRepo, mockBuilder := setupServiceForTesting()

			service.Config.SkipEtagValidation = tt.skipEtag
			service.Config.ArchivedDissolutionDateRequiredFrom = tt.requiredFrom
			service.now = func() time.Time { return now }

			if tt.fgaChecker != nil {
				service.FGAChecker = tt.fgaChecker
				defer tt.fgaChecker.AssertExpectations(t)
			}

			if errors.Is(tt.expectedErr, domain.ErrServiceUnavailable) {
				service.ProjectRepository = nil
			}

			tt.setupMocks(mockRepo, mockBuilder)

			ctx := context.WithValue(context.Background(), constants.PrincipalContextID, "alice")
			if tt.origin != "" {
				ctx = context.WithValue(ctx, constants.OriginContextID, tt.origin)
			}
			result, err := service.UpdateProjectBase(ctx, tt.payload)

			if tt.wantErr {
				assert.Error(t, err)
				if tt.expectedErr != nil {
					assert.ErrorIs(t, err, tt.expectedErr)
				}
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				if tt.validate != nil {
					tt.validate(t, result)
				}
			}

			mockRepo.AssertExpectations(t)
			mockBuilder.AssertExpectations(t)
		})
	}

	// Every move into and out of the withheld stages, with the public flag both ways, for
	// a direct write and for one carrying the v1 sync origin.
	transitions := []struct{ from, to string }{
		{from: "Active", to: "Prospect"},
		{from: "Prospect", to: "Active"},
		{from: "Active", to: "Formation - Confidential"},
		{from: "Formation - Confidential", to: "Active"},
		{from: "Formation - Exploratory", to: "Formation - Confidential"},
		{from: "Formation - Confidential", to: "Formation - Exploratory"},
		{from: "Prospect", to: "Formation - Confidential"},
		{from: "Formation - Confidential", to: "Prospect"},
		// An ordinary edit, or the retry of a write whose access publish failed.
		{from: "Prospect", to: "Prospect"},
		{from: "Formation - Confidential", to: "Formation - Confidential"},
	}
	for _, tr := range transitions {
		for _, public := range []bool{true, false} {
			for _, origin := range []string{"", events.OriginV1SyncHelper} {
				name := fmt.Sprintf("%s to %s, public %t, origin %q", tr.from, tr.to, public, origin)
				t.Run(name, func(t *testing.T) {
					svc, repo, publisher := setupServiceForTesting()
					existing := &models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project", Stage: tr.from, Public: public}
					repo.On("GetProjectBaseWithRevision", mock.Anything, "project-uid-1").Return(existing, uint64(1), nil)
					repo.On("UpdateProjectBase", mock.Anything, mock.AnythingOfType("*models.ProjectBase"), uint64(1)).Return(nil)

					var indexed *bool
					publisher.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSubject, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
						indexed = args.Get(2).(indexerTypes.IndexerMessageEnvelope).IndexingConfig.Public
					})

					var access *fgatypes.GenericAccessData
					publisher.On("PublishAccessMessage", mock.Anything, fgaconstants.GenericUpdateAccessSubject, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
						data := args.Get(2).(fgatypes.GenericFGAMessage).Data.(fgatypes.GenericAccessData)
						access = &data
					})
					// Settings are read only when the grants change. A project that stays
					// withheld has its access re-sent from the base alone, leaving direct
					// users as they are.
					crossed := models.StageWithholdsPublicAccess(tr.from) != models.StageWithholdsPublicAccess(tr.to)
					if crossed {
						repo.On("GetProjectSettings", mock.Anything, "project-uid-1").Return(&models.ProjectSettings{UID: "project-uid-1"}, nil)
					}

					ctx := context.WithValue(t.Context(), constants.PrincipalContextID, "alice")
					if origin != "" {
						ctx = context.WithValue(ctx, constants.OriginContextID, origin)
					}
					result, err := svc.UpdateProjectBase(ctx, &projsvc.UpdateProjectBasePayload{
						UID:             misc.StringPtr("project-uid-1"),
						IfMatch:         misc.StringPtr("1"),
						Slug:            "test-project",
						Name:            "Test Project",
						Stage:           misc.StringPtr(tr.to),
						Public:          misc.BoolPtr(public),
						LegalEntityType: misc.StringPtr("Unofficial Subproject"),
					})
					require.NoError(t, err)

					want := public && !models.StageWithholdsPublicAccess(tr.to)
					require.NotNil(t, indexed)
					assert.Equal(t, want, *indexed)
					require.NotNil(t, access)
					assert.Equal(t, want, access.Public)
					assert.Equal(t, wantOwnerGrants, access.References["global_owner"])
					if !crossed {
						assert.ElementsMatch(t, directUserRelations, access.ExcludeRelations)
						assert.Empty(t, access.Relations)
					}
					require.NotNil(t, result.Public)
					assert.Equal(t, public, *result.Public, "the stored flag is left as written")
					repo.AssertExpectations(t)
					publisher.AssertExpectations(t)
				})
			}
		}
	}
}

func TestProjectsService_UpdateProjectSettings(t *testing.T) {
	tests := []struct {
		name            string
		payload         *projsvc.UpdateProjectSettingsPayload
		setupMocks      func(*domainmocks.MockProjectRepository, *domainmocks.MockMessageBuilder)
		setupUserReader func(*domainmocks.MockUserReader)
		skipEtag        bool
		wantErr         bool
		expectedErr     error
		validate        func(*testing.T, *projsvc.ProjectSettings)
	}{
		{
			name: "successful update — publishes FGA update_access message with writers",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("3"),
				XSync:   misc.BoolPtr(true), //nolint:staticcheck // SA1019: deprecated no-op field the API still accepts
				Writers: []*projsvc.UserInfo{
					{Username: misc.StringPtr("alice"), Name: misc.StringPtr("Alice"), Email: misc.StringPtr("alice@example.com"), Avatar: misc.StringPtr("")},
				},
			},
			setupUserReader: func(mockUserReader *domainmocks.MockUserReader) {
				mockUserReader.On("UsernameByEmail", mock.Anything, "alice@example.com").Return("alice", nil)
				mockUserReader.On("UserMetadataByPrincipal", mock.Anything, "alice").Return((*domain.UserMetadata)(nil), nil)
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{UID: "project-uid-1", CreatedAt: func() *time.Time { t := time.Now(); return &t }()}
				projectDB := &models.ProjectBase{UID: "project-uid-1", Public: true}

				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(3), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.AnythingOfType("*models.ProjectSettings"), uint64(3)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("types.IndexerMessageEnvelope")).Return(nil)
				mockBuilder.On("PublishAccessMessage",
					mock.Anything,
					"lfx.fga-sync.update_access",
					mock.AnythingOfType("types.GenericFGAMessage"),
				).Return(nil).Run(func(args mock.Arguments) {
					msg, ok := args.Get(2).(fgatypes.GenericFGAMessage)
					require.True(t, ok)
					assert.Equal(t, "project", msg.ObjectType)
					assert.Equal(t, "update_access", msg.Operation)
					data, ok := msg.Data.(fgatypes.GenericAccessData)
					require.True(t, ok)
					assert.Equal(t, "project-uid-1", data.UID)
					assert.Equal(t, []string{"alice"}, data.Relations["writer"])
				})
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.AnythingOfType("string"), mock.Anything).Return(nil)
			},
			wantErr: false,
		},
		{
			name: "username enriched from email — caller-supplied username is replaced",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				XSync:   misc.BoolPtr(false), //nolint:staticcheck // SA1019: deprecated no-op field the API still accepts
				Writers: []*projsvc.UserInfo{
					{Username: misc.StringPtr("UNTRUSTED"), Name: misc.StringPtr("Bob"), Email: misc.StringPtr("bob@example.com")},
				},
			},
			setupUserReader: func(mockUserReader *domainmocks.MockUserReader) {
				mockUserReader.On("UsernameByEmail", mock.Anything, "bob@example.com").Return("real-bob", nil)
				mockUserReader.On("UserMetadataByPrincipal", mock.Anything, "real-bob").Return((*domain.UserMetadata)(nil), nil)
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{UID: "project-uid-1"}
				projectDB := &models.ProjectBase{UID: "project-uid-1", Public: false}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return len(s.Writers) == 1 && s.Writers[0].Username == "real-bob"
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, "lfx.fga-sync.update_access", mock.AnythingOfType("types.GenericFGAMessage")).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			wantErr: false,
		},
		{
			name: "unknown email with no stored username — pending invite, username stays empty",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Writers: []*projsvc.UserInfo{
					{Name: misc.StringPtr("Unknown"), Email: misc.StringPtr("nobody@example.com")},
				},
			},
			setupUserReader: func(mockUserReader *domainmocks.MockUserReader) {
				mockUserReader.On("UsernameByEmail", mock.Anything, "nobody@example.com").Return("", domain.ErrUserNotFound)
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{UID: "project-uid-1"}
				projectDB := &models.ProjectBase{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return len(s.Writers) == 1 && s.Writers[0].Username == ""
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, "lfx.fga-sync.update_access", mock.AnythingOfType("types.GenericFGAMessage")).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			wantErr: false,
		},
		{
			name: "missing email — username cleared",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Auditors: []*projsvc.UserInfo{
					{Name: misc.StringPtr("NoEmail")},
				},
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{UID: "project-uid-1"}
				projectDB := &models.ProjectBase{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return len(s.Auditors) == 1 && s.Auditors[0].Username == ""
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			wantErr: false,
		},
		{
			name: "auth service transport error — request fails",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Writers: []*projsvc.UserInfo{
					{Name: misc.StringPtr("Eve"), Email: misc.StringPtr("eve@example.com")},
				},
			},
			setupUserReader: func(mockUserReader *domainmocks.MockUserReader) {
				mockUserReader.On("UsernameByEmail", mock.Anything, "eve@example.com").Return("", assert.AnError)
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			// GH-2301: a lookup miss must not clear a stored LFID, and must not keep a
			// caller-supplied username. Clearing the stored LFID omits the writer key from
			// update_access; trusting the request would grant an unverified principal.
			// Conflicting stored duplicates are not reused, so the lookup still runs.
			name: "unknown email with conflicting stored duplicates — lookup runs, stored LFID preserved",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Writers: []*projsvc.UserInfo{
					{Username: misc.StringPtr("caller-supplied-lfid"), Name: misc.StringPtr("Old User"), Email: misc.StringPtr("gone@example.com")},
				},
			},
			setupUserReader: func(mockUserReader *domainmocks.MockUserReader) {
				mockUserReader.On("UsernameByEmail", mock.Anything, "gone@example.com").Return("", domain.ErrUserNotFound)
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{
					UID: "project-uid-1",
					Writers: []models.UserInfo{
						{Email: "gone@example.com", Username: "stored-lfid", Name: "Old User"},
						{Email: "gone@example.com", Username: "stored-lfid", Name: "Other Name"},
					},
				}
				projectDB := &models.ProjectBase{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return len(s.Writers) == 1 && s.Writers[0].Username == "stored-lfid"
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
					msg, ok := args.Get(2).(fgatypes.GenericFGAMessage)
					require.True(t, ok)
					data, ok := msg.Data.(fgatypes.GenericAccessData)
					require.True(t, ok)
					assert.Equal(t, []string{"stored-lfid"}, data.Relations["writer"])
				})
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			wantErr: false,
			validate: func(t *testing.T, result *projsvc.ProjectSettings) {
				require.Len(t, result.Writers, 1)
				assert.Equal(t, "stored-lfid", *result.Writers[0].Username)
			},
		},
		{
			// The stored same-role identity is reused without a lookup; the caller's username,
			// name and avatar are replaced by the stored values, including the empty name.
			name: "unchanged executive director — stored identity reused, caller fields ignored",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				ExecutiveDirector: &projsvc.UserInfo{
					Username: misc.StringPtr("caller-supplied-ed"),
					Name:     misc.StringPtr("Old ED"),
					Email:    misc.StringPtr("ed-gone@example.com"),
					Avatar:   misc.StringPtr("https://forged.example.com/ed.png"),
				},
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{
					UID: "project-uid-1",
					ExecutiveDirector: &models.UserInfo{
						Email:    "ed-gone@example.com",
						Username: "stored-ed",
					},
				}
				projectDB := &models.ProjectBase{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return s.ExecutiveDirector != nil && s.ExecutiveDirector.Username == "stored-ed" &&
						s.ExecutiveDirector.Name == "" && s.ExecutiveDirector.Avatar == ""
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
					msg, ok := args.Get(2).(fgatypes.GenericFGAMessage)
					require.True(t, ok)
					data, ok := msg.Data.(fgatypes.GenericAccessData)
					require.True(t, ok)
					assert.Equal(t, []string{"stored-ed"}, data.Relations["executive_director"])
				})
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			wantErr: false,
		},
		{
			// Companion to GH-2301: a lookup miss on a new email must not publish a
			// caller-supplied username as an FGA principal.
			name: "unknown email with caller-supplied username and no stored record — username stays empty",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Writers: []*projsvc.UserInfo{
					{Username: misc.StringPtr("victim"), Name: misc.StringPtr("Unknown"), Email: misc.StringPtr("nobody@example.com")},
				},
			},
			setupUserReader: func(mockUserReader *domainmocks.MockUserReader) {
				mockUserReader.On("UsernameByEmail", mock.Anything, "nobody@example.com").Return("", domain.ErrUserNotFound)
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{UID: "project-uid-1"}
				projectDB := &models.ProjectBase{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return len(s.Writers) == 1 && s.Writers[0].Username == ""
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			wantErr: false,
		},
		{
			name: "explicit empty mentorship admins field clears stored admins",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:                     misc.StringPtr("project-uid-1"),
				IfMatch:                 misc.StringPtr("1"),
				MentorshipProgramAdmins: []*projsvc.UserInfo{},
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{
					UID:                     "project-uid-1",
					MentorshipProgramAdmins: []models.UserInfo{{Username: "mentor-admin", Email: "mentor-admin@example.com"}},
				}
				projectDB := &models.ProjectBase{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return len(s.MentorshipProgramAdmins) == 0
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
					msg, ok := args.Get(2).(fgatypes.GenericFGAMessage)
					require.True(t, ok)
					data, ok := msg.Data.(fgatypes.GenericAccessData)
					require.True(t, ok)
					assert.NotContains(t, data.Relations, "mentorship_program_admin")
				})
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			wantErr: false,
			validate: func(t *testing.T, result *projsvc.ProjectSettings) {
				assert.Empty(t, result.MentorshipProgramAdmins)
			},
		},
		{
			name: "omitted mentorship admins field preserves stored admins",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Writers: []*projsvc.UserInfo{
					{Name: misc.StringPtr("Writer"), Email: misc.StringPtr("writer@example.com")},
				},
				MentorshipProgramAdmins: nil,
			},
			setupUserReader: func(mockUserReader *domainmocks.MockUserReader) {
				mockUserReader.On("UsernameByEmail", mock.Anything, "writer@example.com").Return("writer-lfid", nil)
				mockUserReader.On("UserMetadataByPrincipal", mock.Anything, "writer-lfid").Return((*domain.UserMetadata)(nil), nil)
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{
					UID: "project-uid-1",
					MentorshipProgramAdmins: []models.UserInfo{
						{Username: "mentor-admin", Name: "Mentor Admin", Email: "mentor-admin@example.com"},
					},
				}
				projectDB := &models.ProjectBase{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return len(s.MentorshipProgramAdmins) == 1 && s.MentorshipProgramAdmins[0].Username == "mentor-admin"
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
					msg, ok := args.Get(2).(fgatypes.GenericFGAMessage)
					require.True(t, ok)
					data, ok := msg.Data.(fgatypes.GenericAccessData)
					require.True(t, ok)
					assert.Equal(t, []string{"mentor-admin"}, data.Relations["mentorship_program_admin"])
				})
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			wantErr: false,
			validate: func(t *testing.T, result *projsvc.ProjectSettings) {
				require.Len(t, result.MentorshipProgramAdmins, 1)
				assert.Equal(t, "mentor-admin", *result.MentorshipProgramAdmins[0].Username)
			},
		},
		{
			// Regression: M2M clients have no email but carry a valid username (Auth0 client principal).
			// The enrichment step must not clear or override the username when no email is present.
			name: "no email with existing username — M2M client username preserved",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Writers: []*projsvc.UserInfo{
					{Username: misc.StringPtr("client-credentials|my-service"), Name: misc.StringPtr("My Service")},
				},
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{UID: "project-uid-1"}
				projectDB := &models.ProjectBase{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
				// Username must be preserved unchanged — no Auth0 lookup should have been attempted.
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return len(s.Writers) == 1 && s.Writers[0].Username == "client-credentials|my-service"
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			wantErr: false,
		},
		{
			name: "metadata enriched from auth service — name and avatar overwritten",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Writers: []*projsvc.UserInfo{
					{Username: misc.StringPtr("caller-name"), Name: misc.StringPtr("Caller Supplied Name"), Email: misc.StringPtr("carol@example.com"), Avatar: misc.StringPtr("http://bad-avatar.example.com")},
				},
			},
			setupUserReader: func(mockUserReader *domainmocks.MockUserReader) {
				mockUserReader.On("UsernameByEmail", mock.Anything, "carol@example.com").Return("carol-lfid", nil)
				mockUserReader.On("UserMetadataByPrincipal", mock.Anything, "carol-lfid").Return(&domain.UserMetadata{
					Name:    "Carol Real Name",
					Picture: "https://auth.example.com/carol.png",
				}, nil)
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{UID: "project-uid-1"}
				projectDB := &models.ProjectBase{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
				// Username, name, and avatar must all come from auth service, not the caller.
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return len(s.Writers) == 1 &&
						s.Writers[0].Username == "carol-lfid" &&
						s.Writers[0].Name == "Carol Real Name" &&
						s.Writers[0].Avatar == "https://auth.example.com/carol.png"
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			wantErr: false,
		},
		{
			name: "metadata lookup fails — request still succeeds, name/avatar unchanged",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Writers: []*projsvc.UserInfo{
					{Name: misc.StringPtr("Dave"), Email: misc.StringPtr("dave@example.com")},
				},
			},
			setupUserReader: func(mockUserReader *domainmocks.MockUserReader) {
				mockUserReader.On("UsernameByEmail", mock.Anything, "dave@example.com").Return("dave-lfid", nil)
				mockUserReader.On("UserMetadataByPrincipal", mock.Anything, "dave-lfid").Return((*domain.UserMetadata)(nil), assert.AnError)
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{UID: "project-uid-1"}
				projectDB := &models.ProjectBase{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
				// Username is enriched; name/avatar keep caller-supplied values when metadata fails.
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return len(s.Writers) == 1 &&
						s.Writers[0].Username == "dave-lfid" &&
						s.Writers[0].Name == "Dave" && // caller-supplied — not overwritten on metadata failure
						s.Writers[0].Avatar == "" // caller supplied no avatar — still empty
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			wantErr: false,
		},
		{
			// Unchanged roster: every entry matches a stored same-role identity, so no auth
			// lookup runs. Request emails are re-cased, padded and reordered; forged usernames,
			// names and avatars are replaced by the stored values.
			name: "unchanged verified roster — stored identities reused without auth lookups",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("5"),
				Writers: []*projsvc.UserInfo{
					{Username: misc.StringPtr("forged-bob"), Name: misc.StringPtr("Forged"), Email: misc.StringPtr("bob@example.com"), Avatar: misc.StringPtr("https://forged.example.com/b.png")},
					{Username: misc.StringPtr("alice"), Name: misc.StringPtr("Alice Example"), Email: misc.StringPtr(" Alice@Example.COM ")},
				},
				Auditors: []*projsvc.UserInfo{
					{Name: misc.StringPtr("Auditor"), Email: misc.StringPtr("auditor@example.com")},
				},
				MeetingCoordinators: []*projsvc.UserInfo{
					{Name: misc.StringPtr("Coordinator"), Email: misc.StringPtr("mc@example.com")},
				},
				MentorshipProgramAdmins: []*projsvc.UserInfo{
					{Name: misc.StringPtr("Mentor"), Email: misc.StringPtr("mentor@example.com")},
				},
				ExecutiveDirector: &projsvc.UserInfo{Username: misc.StringPtr("forged-ed"), Name: misc.StringPtr("ED"), Email: misc.StringPtr("ed@example.com")},
				ProgramManager:    &projsvc.UserInfo{Name: misc.StringPtr("PM"), Email: misc.StringPtr("pm@example.com")},
				OpportunityOwner:  &projsvc.UserInfo{Name: misc.StringPtr("OO"), Email: misc.StringPtr("oo@example.com")},
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{
					UID: "project-uid-1",
					Writers: []models.UserInfo{
						{Username: "alice-lfid", Name: "Alice Example", Email: "alice@example.com", Avatar: "https://example.com/alice.png"},
						{Username: "bob-lfid", Name: "Bob Fixture", Email: "bob@example.com"},
					},
					Auditors:                []models.UserInfo{{Username: "auditor-lfid", Name: "Test Auditor", Email: "auditor@example.com"}},
					MeetingCoordinators:     []models.UserInfo{{Username: "mc-lfid", Name: "Test Coordinator", Email: "mc@example.com"}},
					MentorshipProgramAdmins: []models.UserInfo{{Username: "mentor-lfid", Name: "Test Mentor", Email: "mentor@example.com"}},
					ExecutiveDirector:       &models.UserInfo{Username: "ed-lfid", Name: "Test ED", Email: "ed@example.com"},
					ProgramManager:          &models.UserInfo{Username: "pm-lfid", Name: "Test PM", Email: "pm@example.com"},
					OpportunityOwner:        &models.UserInfo{Username: "oo-lfid", Name: "Test OO", Email: "oo@example.com"},
				}
				projectDB := &models.ProjectBase{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(5), nil).Once()
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return len(s.Writers) == 2 &&
						s.Writers[0] == models.UserInfo{Username: "bob-lfid", Name: "Bob Fixture", Email: "bob@example.com"} &&
						s.Writers[1].Username == "alice-lfid" && s.Writers[1].Avatar == "https://example.com/alice.png" &&
						s.Auditors[0].Username == "auditor-lfid" && s.Auditors[0].Name == "Test Auditor" &&
						s.MeetingCoordinators[0].Username == "mc-lfid" &&
						s.MentorshipProgramAdmins[0].Username == "mentor-lfid" &&
						s.ExecutiveDirector.Username == "ed-lfid" && s.ExecutiveDirector.Name == "Test ED" &&
						s.ProgramManager.Username == "pm-lfid" &&
						s.OpportunityOwner.Username == "oo-lfid"
				}), uint64(5)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
					msg, ok := args.Get(2).(fgatypes.GenericFGAMessage)
					require.True(t, ok)
					data, ok := msg.Data.(fgatypes.GenericAccessData)
					require.True(t, ok)
					assert.ElementsMatch(t, []string{"alice-lfid", "bob-lfid"}, data.Relations["writer"])
					assert.Equal(t, []string{"ed-lfid"}, data.Relations["executive_director"])
				})
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
					msg, ok := args.Get(2).(events.ProjectSettingsUpdatedMessage)
					require.True(t, ok)
					// OldSettings is the untouched stored snapshot.
					assert.Equal(t, "Bob Fixture", msg.OldSettings.Writers[1].Name)
					assert.Equal(t, "ed-lfid", msg.OldSettings.ExecutiveDirector.Username)
				})
			},
			wantErr: false,
		},
		{
			// Replacing the ED and adding one writer looks up only those two emails; the
			// unchanged writer and PM are reused, and the dropped writer is removed.
			name: "ED replaced and writer added — only new emails looked up, siblings preserved",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("2"),
				Writers: []*projsvc.UserInfo{
					{Email: misc.StringPtr("alice@example.com")},
					{Username: misc.StringPtr("forged-carol"), Email: misc.StringPtr("carol@example.com")},
				},
				ExecutiveDirector: &projsvc.UserInfo{Username: misc.StringPtr("forged-ed"), Email: misc.StringPtr("new-ed@example.com")},
				ProgramManager:    &projsvc.UserInfo{Email: misc.StringPtr("pm@example.com")},
			},
			setupUserReader: func(mockUserReader *domainmocks.MockUserReader) {
				mockUserReader.On("UsernameByEmail", mock.Anything, "carol@example.com").Return("carol-lfid", nil).Once()
				mockUserReader.On("UserMetadataByPrincipal", mock.Anything, "carol-lfid").Return(&domain.UserMetadata{Name: "Carol Example"}, nil).Once()
				mockUserReader.On("UsernameByEmail", mock.Anything, "new-ed@example.com").Return("new-ed-lfid", nil).Once()
				mockUserReader.On("UserMetadataByPrincipal", mock.Anything, "new-ed-lfid").Return((*domain.UserMetadata)(nil), nil).Once()
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{
					UID: "project-uid-1",
					Writers: []models.UserInfo{
						{Username: "alice-lfid", Name: "Alice Example", Email: "alice@example.com"},
						{Username: "bob-lfid", Name: "Bob Fixture", Email: "bob@example.com"},
					},
					ExecutiveDirector: &models.UserInfo{Username: "old-ed-lfid", Email: "old-ed@example.com"},
					ProgramManager:    &models.UserInfo{Username: "pm-lfid", Name: "Test PM", Email: "pm@example.com"},
				}
				projectDB := &models.ProjectBase{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(2), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return len(s.Writers) == 2 &&
						s.Writers[0].Username == "alice-lfid" && s.Writers[0].Name == "Alice Example" &&
						s.Writers[1].Username == "carol-lfid" && s.Writers[1].Name == "Carol Example" &&
						s.ExecutiveDirector.Username == "new-ed-lfid" &&
						s.ProgramManager.Username == "pm-lfid" && s.ProgramManager.Name == "Test PM"
				}), uint64(2)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
					msg, ok := args.Get(2).(fgatypes.GenericFGAMessage)
					require.True(t, ok)
					data, ok := msg.Data.(fgatypes.GenericAccessData)
					require.True(t, ok)
					assert.ElementsMatch(t, []string{"alice-lfid", "carol-lfid"}, data.Relations["writer"])
					assert.Equal(t, []string{"new-ed-lfid"}, data.Relations["executive_director"])
				})
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			wantErr: false,
		},
		{
			// Clearing the PM (omitted from the full-replace PUT) keeps the ED and writers.
			name: "PM cleared — ED and writers preserved without lookups",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:               misc.StringPtr("project-uid-1"),
				IfMatch:           misc.StringPtr("1"),
				Writers:           []*projsvc.UserInfo{{Email: misc.StringPtr("alice@example.com")}},
				ExecutiveDirector: &projsvc.UserInfo{Email: misc.StringPtr("ed@example.com")},
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{
					UID:               "project-uid-1",
					Writers:           []models.UserInfo{{Username: "alice-lfid", Email: "alice@example.com"}},
					ExecutiveDirector: &models.UserInfo{Username: "ed-lfid", Email: "ed@example.com"},
					ProgramManager:    &models.UserInfo{Username: "pm-lfid", Email: "pm@example.com"},
					FormationLead:     &models.FormationLead{Name: "Alice Example", Email: "alice@example.com"},
				}
				projectDB := &models.ProjectBase{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return s.ProgramManager == nil &&
						s.ExecutiveDirector != nil && s.ExecutiveDirector.Username == "ed-lfid" &&
						len(s.Writers) == 1 && s.Writers[0].Username == "alice-lfid" &&
						s.FormationLead != nil && s.FormationLead.Email == "alice@example.com"
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
					msg, ok := args.Get(2).(fgatypes.GenericFGAMessage)
					require.True(t, ok)
					data, ok := msg.Data.(fgatypes.GenericAccessData)
					require.True(t, ok)
					assert.Equal(t, []string{"ed-lfid"}, data.Relations["executive_director"])
					assert.Equal(t, []string{"alice-lfid"}, data.Relations["writer"])
				})
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
					msg, ok := args.Get(2).(events.ProjectSettingsUpdatedMessage)
					require.True(t, ok)
					assert.Nil(t, msg.NewSettings.ProgramManager)
					require.NotNil(t, msg.OldSettings.ProgramManager)
					assert.Equal(t, "pm-lfid", msg.OldSettings.ProgramManager.Username)
					require.NotNil(t, msg.NewSettings.FormationLead)
					assert.Equal(t, "alice@example.com", msg.NewSettings.FormationLead.Email)
				})
			},
			wantErr: false,
		},
		{
			name: "formation lead updated from supplied contact",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				FormationLead: &projsvc.FormationLead{
					Name: misc.StringPtr("Bob Fixture"), Email: misc.StringPtr("o'connor@example.com"),
					Avatar: misc.StringPtr("https://example.com/bob.png"),
				},
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existing := &models.ProjectSettings{UID: "project-uid-1", FormationLead: &models.FormationLead{
					Name: "Alice Example", Email: "alice@example.com",
				}}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existing, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return s.FormationLead != nil && *s.FormationLead == (models.FormationLead{
						Name: "Bob Fixture", Email: "o'connor@example.com", Avatar: "https://example.com/bob.png",
					})
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1"}, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
					msg, ok := args.Get(2).(events.ProjectSettingsUpdatedMessage)
					require.True(t, ok)
					require.NotNil(t, msg.OldSettings.FormationLead)
					assert.Equal(t, "alice@example.com", msg.OldSettings.FormationLead.Email)
					require.NotNil(t, msg.NewSettings.FormationLead)
					assert.Equal(t, "o'connor@example.com", msg.NewSettings.FormationLead.Email)
				})
			},
			validate: func(t *testing.T, settings *projsvc.ProjectSettings) {
				require.NotNil(t, settings.FormationLead)
				assert.Equal(t, "o'connor@example.com", *settings.FormationLead.Email)
			},
		},
		{
			name: "empty formation lead clears stored contact",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"),
				FormationLead: &projsvc.FormationLead{},
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existing := &models.ProjectSettings{UID: "project-uid-1", FormationLead: &models.FormationLead{
					Name: "Alice Example", Email: "alice@example.com",
				}}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existing, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return s.FormationLead == nil
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1"}, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
					msg, ok := args.Get(2).(events.ProjectSettingsUpdatedMessage)
					require.True(t, ok)
					require.NotNil(t, msg.OldSettings.FormationLead)
					assert.Equal(t, "alice@example.com", msg.OldSettings.FormationLead.Email)
					assert.Nil(t, msg.NewSettings.FormationLead)
				})
			},
			validate: func(t *testing.T, settings *projsvc.ProjectSettings) {
				assert.Nil(t, settings.FormationLead)
			},
		},
		{
			name: "formation committee and mailing list set from payload",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"),
				FormationCommitteeUID:   misc.StringPtr("11111111-1111-4111-8111-111111111111"),
				FormationMailingListUID: misc.StringPtr("22222222-2222-4222-8222-222222222222"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existing := &models.ProjectSettings{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existing, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return s.FormationCommitteeUID != nil && *s.FormationCommitteeUID == "11111111-1111-4111-8111-111111111111" &&
						s.FormationMailingListUID != nil && *s.FormationMailingListUID == "22222222-2222-4222-8222-222222222222"
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1"}, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			validate: func(t *testing.T, settings *projsvc.ProjectSettings) {
				require.NotNil(t, settings.FormationCommitteeUID)
				assert.Equal(t, "11111111-1111-4111-8111-111111111111", *settings.FormationCommitteeUID)
				require.NotNil(t, settings.FormationMailingListUID)
				assert.Equal(t, "22222222-2222-4222-8222-222222222222", *settings.FormationMailingListUID)
			},
		},
		{
			name: "omitted formation committee and mailing list keep stored values",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existing := &models.ProjectSettings{UID: "project-uid-1", FormationCommitteeUID: misc.StringPtr("11111111-1111-4111-8111-111111111111"), FormationMailingListUID: misc.StringPtr("22222222-2222-4222-8222-222222222222")}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existing, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return s.FormationCommitteeUID != nil && *s.FormationCommitteeUID == "11111111-1111-4111-8111-111111111111" &&
						s.FormationMailingListUID != nil && *s.FormationMailingListUID == "22222222-2222-4222-8222-222222222222"
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1"}, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			validate: func(t *testing.T, settings *projsvc.ProjectSettings) {
				require.NotNil(t, settings.FormationCommitteeUID)
				assert.Equal(t, "11111111-1111-4111-8111-111111111111", *settings.FormationCommitteeUID)
				require.NotNil(t, settings.FormationMailingListUID)
				assert.Equal(t, "22222222-2222-4222-8222-222222222222", *settings.FormationMailingListUID)
			},
		},
		{
			name: "empty formation committee and mailing list clear stored values",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1"),
				FormationCommitteeUID:   misc.StringPtr(""),
				FormationMailingListUID: misc.StringPtr(""),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existing := &models.ProjectSettings{UID: "project-uid-1", FormationCommitteeUID: misc.StringPtr("11111111-1111-4111-8111-111111111111"), FormationMailingListUID: misc.StringPtr("22222222-2222-4222-8222-222222222222")}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existing, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return s.FormationCommitteeUID == nil && s.FormationMailingListUID == nil
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1"}, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			validate: func(t *testing.T, settings *projsvc.ProjectSettings) {
				assert.Nil(t, settings.FormationCommitteeUID)
				assert.Nil(t, settings.FormationMailingListUID)
			},
		},
		{
			// Identities are reused within a role only: an auditor added as a writer is
			// looked up once (deduplicated) while the auditor entry itself is reused.
			name: "cross-role addition — looked up, not reused from another role",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:      misc.StringPtr("project-uid-1"),
				IfMatch:  misc.StringPtr("1"),
				Writers:  []*projsvc.UserInfo{{Username: misc.StringPtr("dan-lfid"), Email: misc.StringPtr("dan@example.com")}},
				Auditors: []*projsvc.UserInfo{{Email: misc.StringPtr("dan@example.com")}},
			},
			setupUserReader: func(mockUserReader *domainmocks.MockUserReader) {
				mockUserReader.On("UsernameByEmail", mock.Anything, "dan@example.com").Return("dan-current-lfid", nil).Once()
				mockUserReader.On("UserMetadataByPrincipal", mock.Anything, "dan-current-lfid").Return((*domain.UserMetadata)(nil), nil).Once()
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{
					UID:      "project-uid-1",
					Auditors: []models.UserInfo{{Username: "dan-lfid", Email: "dan@example.com"}},
				}
				projectDB := &models.ProjectBase{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return len(s.Writers) == 1 && s.Writers[0].Username == "dan-current-lfid" &&
						len(s.Auditors) == 1 && s.Auditors[0].Username == "dan-lfid"
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			wantErr: false,
		},
		{
			// A stored entry without a username (pending invite or scrubbed account) is not
			// reused: it is looked up so invite acceptance can promote it, and the
			// server-managed invite survives the PUT.
			name: "stored entry without username — looked up, invite preserved",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Writers: []*projsvc.UserInfo{{Username: misc.StringPtr("forged"), Email: misc.StringPtr("pending@example.com")}},
			},
			setupUserReader: func(mockUserReader *domainmocks.MockUserReader) {
				mockUserReader.On("UsernameByEmail", mock.Anything, "pending@example.com").Return("", domain.ErrUserNotFound).Once()
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{
					UID: "project-uid-1",
					Writers: []models.UserInfo{
						{Email: "pending@example.com", Invite: &models.InviteInfo{UID: "00000000-0000-0000-0000-000000000001", Email: "pending@example.com"}},
					},
				}
				projectDB := &models.ProjectBase{UID: "project-uid-1"}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return len(s.Writers) == 1 && s.Writers[0].Username == "" &&
						s.Writers[0].Invite != nil && s.Writers[0].Invite.UID == "00000000-0000-0000-0000-000000000001"
				}), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
					msg, ok := args.Get(2).(fgatypes.GenericFGAMessage)
					require.True(t, ok)
					data, ok := msg.Data.(fgatypes.GenericAccessData)
					require.True(t, ok)
					assert.NotContains(t, data.Relations, "writer")
				})
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			wantErr: false,
		},
		{
			// A required lookup for a new identity times out: nothing is written or published,
			// even though the unchanged entries were reused.
			name: "lookup timeout for new identity — no write or publish",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Writers: []*projsvc.UserInfo{
					{Email: misc.StringPtr("alice@example.com")},
					{Email: misc.StringPtr("new@example.com")},
				},
			},
			setupUserReader: func(mockUserReader *domainmocks.MockUserReader) {
				mockUserReader.On("UsernameByEmail", mock.Anything, "new@example.com").Return("", context.DeadlineExceeded).Once()
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{
					UID:     "project-uid-1",
					Writers: []models.UserInfo{{Username: "alice-lfid", Email: "alice@example.com"}},
				}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			// A stale If-Match is rejected before any auth lookup and the CAS write.
			name: "stale If-Match — conflict before lookups, nothing written",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("4"),
				Writers: []*projsvc.UserInfo{{Email: misc.StringPtr("new@example.com")}},
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectSettings{UID: "project-uid-1"}, uint64(5), nil)
			},
			wantErr:     true,
			expectedErr: domain.ErrRevisionMismatch,
		},
		{
			// Skip mode reads the snapshot once and writes with that snapshot's revision.
			name:     "skip etag — snapshot revision used for CAS and identity reuse",
			skipEtag: true,
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				Writers: []*projsvc.UserInfo{{Email: misc.StringPtr("alice@example.com")}},
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{
					UID:     "project-uid-1",
					Writers: []models.UserInfo{{Username: "alice-lfid", Email: "alice@example.com"}},
				}
				projectDB := &models.ProjectBase{UID: "project-uid-1"}
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(7), nil).Once()
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.MatchedBy(func(s *models.ProjectSettings) bool {
					return len(s.Writers) == 1 && s.Writers[0].Username == "alice-lfid"
				}), uint64(7)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(projectDB, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			wantErr: false,
		},
		{
			// The record changes after the snapshot (e.g. a deletion scrub): the CAS write
			// fails, so a reused identity is never stored over the newer record.
			name: "concurrent change after snapshot — CAS conflict, nothing published",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
				Writers: []*projsvc.UserInfo{{Email: misc.StringPtr("alice@example.com")}},
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				existingSettings := &models.ProjectSettings{
					UID:     "project-uid-1",
					Writers: []models.UserInfo{{Username: "alice-lfid", Email: "alice@example.com"}},
				}
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(existingSettings, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.AnythingOfType("*models.ProjectSettings"), uint64(1)).Return(domain.ErrRevisionMismatch)
			},
			wantErr:     true,
			expectedErr: domain.ErrRevisionMismatch,
		},
		{
			name:        "service not ready",
			payload:     &projsvc.UpdateProjectSettingsPayload{UID: misc.StringPtr("project-uid-1")},
			setupMocks:  func(_ *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {},
			wantErr:     true,
			expectedErr: domain.ErrServiceUnavailable,
		},
		{
			name:        "missing UID",
			payload:     &projsvc.UpdateProjectSettingsPayload{},
			setupMocks:  func(_ *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {},
			wantErr:     true,
			expectedErr: domain.ErrValidationFailed,
		},
		{
			name:        "missing If-Match header",
			payload:     &projsvc.UpdateProjectSettingsPayload{UID: misc.StringPtr("project-uid-1")},
			setupMocks:  func(_ *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {},
			wantErr:     true,
			expectedErr: domain.ErrValidationFailed,
		},
		{
			name: "project not found",
			payload: &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("missing-uid"),
				IfMatch: misc.StringPtr("1"),
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectExists", mock.Anything, "missing-uid").Return(false, nil)
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectNotFound,
		},
		{
			name:     "skip etag — revision fetch reports settings not found",
			skipEtag: true,
			payload:  &projsvc.UpdateProjectSettingsPayload{UID: misc.StringPtr("project-uid-1")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(nil, uint64(0), domain.ErrProjectNotFound)
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectNotFound,
		},
		{
			name:     "skip etag — revision fetch fails",
			skipEtag: true,
			payload:  &projsvc.UpdateProjectSettingsPayload{UID: misc.StringPtr("project-uid-1")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(nil, uint64(0), errors.New("kv unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "project existence check fails",
			payload: &projsvc.UpdateProjectSettingsPayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(false, errors.New("kv unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "existing settings not found",
			payload: &projsvc.UpdateProjectSettingsPayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(nil, uint64(0), domain.ErrProjectNotFound)
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectNotFound,
		},
		{
			name:    "existing settings read fails",
			payload: &projsvc.UpdateProjectSettingsPayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(nil, uint64(0), errors.New("kv unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "repository reports revision mismatch",
			payload: &projsvc.UpdateProjectSettingsPayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectSettings{UID: "project-uid-1"}, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.AnythingOfType("*models.ProjectSettings"), uint64(1)).Return(domain.ErrRevisionMismatch)
			},
			wantErr:     true,
			expectedErr: domain.ErrRevisionMismatch,
		},
		{
			name:    "repository update fails with internal error",
			payload: &projsvc.UpdateProjectSettingsPayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectSettings{UID: "project-uid-1"}, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.AnythingOfType("*models.ProjectSettings"), uint64(1)).Return(domain.ErrInternal)
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "repository update fails with unclassified error",
			payload: &projsvc.UpdateProjectSettingsPayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectSettings{UID: "project-uid-1"}, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.AnythingOfType("*models.ProjectSettings"), uint64(1)).Return(errors.New("kv unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "project read fails after settings update",
			payload: &projsvc.UpdateProjectSettingsPayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectSettings{UID: "project-uid-1"}, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.AnythingOfType("*models.ProjectSettings"), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(nil, errors.New("kv unavailable"))
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
		{
			name:    "indexer publish failure returns internal error",
			payload: &projsvc.UpdateProjectSettingsPayload{UID: misc.StringPtr("project-uid-1"), IfMatch: misc.StringPtr("1")},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, mockBuilder *domainmocks.MockMessageBuilder) {
				mockRepo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
				mockRepo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectSettings{UID: "project-uid-1"}, uint64(1), nil)
				mockRepo.On("UpdateProjectSettings", mock.Anything, mock.AnythingOfType("*models.ProjectSettings"), uint64(1)).Return(nil)
				mockRepo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Slug: "test-project", Name: "Test Project"}, nil)
				mockBuilder.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSettingsSubject, mock.Anything).Return(errors.New("nats unavailable"))
				mockBuilder.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				mockBuilder.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, mockRepo, mockBuilder := setupServiceForTesting()
			mockUserReader := service.UserReader.(*domainmocks.MockUserReader)

			service.Config.SkipEtagValidation = tt.skipEtag

			if errors.Is(tt.expectedErr, domain.ErrServiceUnavailable) {
				service.ProjectRepository = nil
			}

			if tt.setupUserReader != nil {
				tt.setupUserReader(mockUserReader)
			}
			tt.setupMocks(mockRepo, mockBuilder)

			result, err := service.UpdateProjectSettings(context.Background(), tt.payload)

			if tt.wantErr {
				assert.Error(t, err)
				if tt.expectedErr != nil {
					assert.Equal(t, tt.expectedErr, err)
				}
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, result)
				if tt.validate != nil {
					tt.validate(t, result)
				}
			}

			mockRepo.AssertExpectations(t)
			mockBuilder.AssertExpectations(t)
			mockUserReader.AssertExpectations(t)
		})
	}

	successIndex := -1
	for i := range tests {
		if tests[i].name == "successful update — publishes FGA update_access message with writers" {
			successIndex = i
			break
		}
	}
	require.NotEqual(t, -1, successIndex, "successful settings update fixture must exist")
	successCase := tests[successIndex]
	require.False(t, successCase.wantErr, "origin fixture must expect success")

	// The same human may write through either product: origin never replaces actor.
	for _, origin := range []string{"", events.OriginV1SyncHelper} {
		t.Run("event origin "+origin, func(t *testing.T) {
			svc, repo, publisher := setupServiceForTesting()
			svc.Resolver = NewUserResolver(nil)
			tt := successCase
			if tt.setupUserReader != nil {
				tt.setupUserReader(svc.UserReader.(*domainmocks.MockUserReader))
			}
			tt.setupMocks(repo, publisher)
			ctx := context.WithValue(t.Context(), constants.PrincipalContextID, "test-user")
			if origin != "" {
				ctx = context.WithValue(ctx, constants.OriginContextID, origin)
			}
			_, err := svc.UpdateProjectSettings(ctx, tt.payload)
			require.NoError(t, err)
			var settingsEvents int
			for _, call := range publisher.Calls {
				if call.Method == "SendProjectEventMessage" {
					msg := call.Arguments.Get(2).(events.ProjectSettingsUpdatedMessage)
					assert.Equal(t, "test-user", msg.Actor.Username)
					assert.Equal(t, origin, msg.Origin)
					settingsEvents++
				}
			}
			assert.Equal(t, 1, settingsEvents)
			repo.AssertExpectations(t)
			publisher.AssertExpectations(t)
		})
	}

	for _, stage := range []string{"Prospect", "Formation - Confidential"} {
		t.Run("settings update keeps a public "+stage+" project private", func(t *testing.T) {
			svc, repo, publisher := setupServiceForTesting()
			repo.On("ProjectExists", mock.Anything, "project-uid-1").Return(true, nil)
			repo.On("GetProjectSettingsWithRevision", mock.Anything, "project-uid-1").Return(&models.ProjectSettings{UID: "project-uid-1"}, uint64(1), nil)
			repo.On("UpdateProjectSettings", mock.Anything, mock.AnythingOfType("*models.ProjectSettings"), uint64(1)).Return(nil)
			repo.On("GetProjectBase", mock.Anything, "project-uid-1").Return(&models.ProjectBase{UID: "project-uid-1", Stage: stage, Public: true}, nil)
			publisher.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			publisher.On("PublishAccessMessage", mock.Anything, fgaconstants.GenericUpdateAccessSubject, mock.MatchedBy(func(msg fgatypes.GenericFGAMessage) bool {
				data, ok := msg.Data.(fgatypes.GenericAccessData)
				return ok && !data.Public
			})).Return(nil)
			publisher.On("SendProjectEventMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)

			ctx := context.WithValue(t.Context(), constants.PrincipalContextID, "alice")
			_, err := svc.UpdateProjectSettings(ctx, &projsvc.UpdateProjectSettingsPayload{
				UID:     misc.StringPtr("project-uid-1"),
				IfMatch: misc.StringPtr("1"),
			})
			require.NoError(t, err)
			publisher.AssertExpectations(t)
		})
	}
}

func TestProjectsService_ResolveProjectSlug(t *testing.T) {
	tests := []struct {
		name        string
		payload     *projsvc.ResolveProjectSlugPayload
		setupMocks  func(*domainmocks.MockProjectRepository, *domainmocks.MockMessageBuilder)
		wantErr     bool
		expectedErr error
		expectedUID string
	}{
		{
			name: "successful slug resolution",
			payload: &projsvc.ResolveProjectSlugPayload{
				Slug: "test-project",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectUIDFromSlug", mock.Anything, "test-project").
					Return("7cad5a8d-19d0-41a4-81a6-043453daf9ee", nil)
			},
			wantErr:     false,
			expectedUID: "7cad5a8d-19d0-41a4-81a6-043453daf9ee",
		},
		{
			name: "project not found by slug",
			payload: &projsvc.ResolveProjectSlugPayload{
				Slug: "nonexistent-slug",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectUIDFromSlug", mock.Anything, "nonexistent-slug").
					Return("", domain.ErrProjectNotFound)
			},
			wantErr:     true,
			expectedErr: domain.ErrProjectNotFound,
		},
		{
			name: "service not ready",
			payload: &projsvc.ResolveProjectSlugPayload{
				Slug: "test-project",
			},
			setupMocks:  func(_ *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {},
			wantErr:     true,
			expectedErr: domain.ErrServiceUnavailable,
		},
		{
			name:        "missing slug",
			payload:     &projsvc.ResolveProjectSlugPayload{},
			setupMocks:  func(_ *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {},
			wantErr:     true,
			expectedErr: domain.ErrValidationFailed,
		},
		{
			name: "internal error during resolution",
			payload: &projsvc.ResolveProjectSlugPayload{
				Slug: "test-project",
			},
			setupMocks: func(mockRepo *domainmocks.MockProjectRepository, _ *domainmocks.MockMessageBuilder) {
				mockRepo.On("GetProjectUIDFromSlug", mock.Anything, "test-project").
					Return("", domain.ErrInternal)
			},
			wantErr:     true,
			expectedErr: domain.ErrInternal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, mockRepo, mockBuilder := setupServiceForTesting()

			if errors.Is(tt.expectedErr, domain.ErrServiceUnavailable) {
				service.ProjectRepository = nil
			}

			tt.setupMocks(mockRepo, mockBuilder)

			result, err := service.ResolveProjectSlug(context.Background(), tt.payload)

			if tt.wantErr {
				assert.Error(t, err)
				if tt.expectedErr != nil {
					assert.Equal(t, tt.expectedErr, err)
				}
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, result)
				assert.Equal(t, tt.expectedUID, result.UID)
			}

			mockRepo.AssertExpectations(t)
			mockBuilder.AssertExpectations(t)
		})
	}
}

// Note: isCrowdfundingOnly helper is fully covered through TestProjectsService_DeleteProject
// test cases (successful deletion, rejection with mixed models, rejection without Crowdfunding,
// rejection with empty/nil funding models). Testing unexported helpers directly is avoided per
// project testing guidelines. The resolveRevision helper is covered through the exported
// UpdateProjectBase, UpdateProjectSettings, and DeleteProject tests (nil IfMatch, malformed
// IfMatch, valid IfMatch, and SkipEtagValidation branches are all exercised there).

func TestValidateProjectName(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{
			name:    "valid name is accepted",
			input:   "Kubernetes",
			wantErr: false,
		},
		{
			name:    "valid name with special chars is accepted",
			input:   "The Linux Foundation",
			wantErr: false,
		},
		{
			name:    "empty string is rejected",
			input:   "",
			wantErr: true,
		},
		{
			name:    "whitespace-only name is rejected",
			input:   "   ",
			wantErr: true,
		},
		{
			name:    "tab-only name is rejected",
			input:   "\t",
			wantErr: true,
		},
		{
			name:    "name starting with brace is rejected",
			input:   `{"error":"not_found"}`,
			wantErr: true,
		},
		{
			name:    "name with leading whitespace then brace is rejected",
			input:   ` {"error":"not_found"}`,
			wantErr: true,
		},
		{
			name:    "name with leading tab then brace is rejected",
			input:   "\t{not an error envelope but still rejected}",
			wantErr: true,
		},
		{
			name:    "U+00A0 NBSP then brace is rejected",
			input:   "\u00a0{test}",
			wantErr: true,
		},
		{
			name:    "name starting with brace but otherwise valid chars is still rejected",
			input:   "{project}",
			wantErr: true,
		},
		{
			name:    "name with CR is rejected",
			input:   "Evil\rProject",
			wantErr: true,
		},
		{
			name:    "name with LF is rejected",
			input:   "Evil\nProject",
			wantErr: true,
		},
		{
			name:    "name with CRLF is rejected",
			input:   "Evil\r\nBcc: attacker@example.com\r\nProject",
			wantErr: true,
		},
		{
			name:    "name with NUL is rejected",
			input:   "Evil\x00Project",
			wantErr: true,
		},
		{
			name:    "name with trailing LF is rejected",
			input:   "Project\n",
			wantErr: true,
		},
		{
			name:    "name with leading CR is rejected",
			input:   "\rProject",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateProjectName(tt.input)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestValidateProjectFields(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	waiverActive := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	waiverExpired := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name            string
		stage           *string
		dissolutionDate *string
		projectName     string
		requiredFrom    time.Time
		// update marks the update path, which is never eligible for the waiver.
		update  bool
		wantErr error
	}{
		{name: "valid fields", stage: misc.StringPtr("Active"), projectName: "Test Project"},
		{name: "nil stage and valid name", projectName: "Test Project"},
		{
			name:        "archived without dissolution date",
			stage:       misc.StringPtr("Archived"),
			projectName: "Test Project",
			wantErr:     domain.ErrArchivedRequiresDissolutionDate,
		},
		{
			name:            "archived with dissolution date",
			stage:           misc.StringPtr("Archived"),
			dissolutionDate: misc.StringPtr("2025-01-01"),
			projectName:     "Test Project",
		},
		{name: "blank name", stage: misc.StringPtr("Active"), projectName: "   ", wantErr: domain.ErrValidationFailed},
		{name: "brace-prefixed name", stage: misc.StringPtr("Active"), projectName: "{oops}", wantErr: domain.ErrValidationFailed},
		{
			name:        "archived check runs before name check",
			stage:       misc.StringPtr("Archived"),
			projectName: "",
			wantErr:     domain.ErrArchivedRequiresDissolutionDate,
		},
		{
			name:         "archived without dissolution date passes while waiver is active",
			stage:        misc.StringPtr("Archived"),
			projectName:  "Test Project",
			requiredFrom: waiverActive,
		},
		{
			name:            "archived with blank dissolution date passes while waiver is active",
			stage:           misc.StringPtr("Archived"),
			dissolutionDate: misc.StringPtr("   "),
			projectName:     "Test Project",
			requiredFrom:    waiverActive,
		},
		{
			name:         "archived without dissolution date is rejected once waiver has expired",
			stage:        misc.StringPtr("Archived"),
			projectName:  "Test Project",
			requiredFrom: waiverExpired,
			wantErr:      domain.ErrArchivedRequiresDissolutionDate,
		},
		{
			name:         "archived without dissolution date is rejected on the required-from date",
			stage:        misc.StringPtr("Archived"),
			projectName:  "Test Project",
			requiredFrom: now,
			wantErr:      domain.ErrArchivedRequiresDissolutionDate,
		},
		{
			name:            "archived with dissolution date passes while waiver is active",
			stage:           misc.StringPtr("Archived"),
			dissolutionDate: misc.StringPtr("2025-01-01"),
			projectName:     "Test Project",
			requiredFrom:    waiverActive,
		},
		{
			name:         "non-archived stage is unaffected by waiver",
			stage:        misc.StringPtr("Active"),
			projectName:  "Test Project",
			requiredFrom: waiverActive,
		},
		{
			name:         "waiver does not skip name validation",
			stage:        misc.StringPtr("Archived"),
			projectName:  "{oops}",
			requiredFrom: waiverActive,
			wantErr:      domain.ErrValidationFailed,
		},
		{
			name:         "update of archived project without dissolution date is rejected while waiver is active",
			stage:        misc.StringPtr("Archived"),
			projectName:  "Test Project",
			requiredFrom: waiverActive,
			update:       true,
			wantErr:      domain.ErrArchivedRequiresDissolutionDate,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &ProjectsService{
				Config: ServiceConfig{ArchivedDissolutionDateRequiredFrom: tt.requiredFrom},
				now:    func() time.Time { return now },
			}
			ctx := context.WithValue(context.Background(), constants.PrincipalContextID, "test-user")

			err := svc.validateProjectFields(ctx, "example-project", tt.stage, tt.dissolutionDate, tt.projectName, !tt.update)

			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestDissolutionDateWaived(t *testing.T) {
	requiredFrom := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name         string
		requiredFrom time.Time
		now          time.Time
		want         bool
	}{
		{name: "zero required-from means no waiver", now: time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC), want: false},
		{name: "now before required-from is waived", requiredFrom: requiredFrom, now: requiredFrom.Add(-time.Second), want: true},
		{name: "now equal to required-from is enforced", requiredFrom: requiredFrom, now: requiredFrom, want: false},
		{name: "now after required-from is enforced", requiredFrom: requiredFrom, now: requiredFrom.AddDate(0, 0, 1), want: false},
		{
			name:         "non-UTC now is compared as UTC",
			requiredFrom: requiredFrom,
			// 2026-11-30T20:00:00-05:00 is 2026-12-01T01:00:00Z, i.e. after required-from.
			now:  time.Date(2026, 11, 30, 20, 0, 0, 0, time.FixedZone("UTC-5", -5*60*60)),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, dissolutionDateWaived(tt.requiredFrom, tt.now))
		})
	}
}
