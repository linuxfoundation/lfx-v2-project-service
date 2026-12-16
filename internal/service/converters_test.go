// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"testing"
	"time"

	fgaconstants "github.com/linuxfoundation/lfx-v2-fga-sync/pkg/constants"
	fgatypes "github.com/linuxfoundation/lfx-v2-fga-sync/pkg/types"
	projsvc "github.com/linuxfoundation/lfx-v2-project-service/api/project/v1/gen/project_service"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain/models"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/events"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/misc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertToDBProjectBase(t *testing.T) {
	tests := []struct {
		name     string
		input    *projsvc.ProjectBase
		expected *models.ProjectBase
		wantErr  bool
	}{
		{
			name: "valid project base conversion",
			input: &projsvc.ProjectBase{
				UID:          misc.StringPtr("test-uid"),
				Slug:         misc.StringPtr("test-slug"),
				Name:         misc.StringPtr("Test Project"),
				Description:  misc.StringPtr("Test Description"),
				Public:       misc.BoolPtr(true),
				ParentUID:    misc.StringPtr("parent-uid"),
				ContactEmail: misc.StringPtr("project-lead@example.com"),
			},
			expected: &models.ProjectBase{
				UID:          "test-uid",
				Slug:         "test-slug",
				Name:         "Test Project",
				Description:  "Test Description",
				Public:       true,
				ParentUID:    "parent-uid",
				ContactEmail: "project-lead@example.com",
			},
			wantErr: false,
		},
		{
			name: "multi-value classifications and explicit clear",
			input: &projsvc.ProjectBase{
				Industry:              []string{"Energy & Climate", "Manufacturing"},
				Technology:            []string{"Blockchain", "Linux Kernel"},
				TechnicalActivityType: []string{},
			},
			expected: &models.ProjectBase{
				Industry:              []string{"Energy & Climate", "Manufacturing"},
				Technology:            []string{"Blockchain", "Linux Kernel"},
				TechnicalActivityType: []string{},
			},
		},
		{
			name: "license, agreement and governance fields",
			input: &projsvc.ProjectBase{
				SoftwareLicense:             misc.StringPtr("Apache-2.0"),
				SpecificationLicense:        misc.StringPtr("Community Specification License"),
				DocumentationLicense:        misc.StringPtr("CC-BY-4.0"),
				DataLicense:                 misc.StringPtr("CDLA-Permissive-2.0"),
				ContributionAgreementNeeded: misc.StringPtr("Not Defined"),
				ContributionAgreementURL:    misc.StringPtr("https://example.com/agreement.pdf"),
				GovernanceDocumentURL:       misc.StringPtr("https://example.com/governance.pdf"),
				HasRepositories:             misc.BoolPtr(false),
			},
			expected: &models.ProjectBase{
				SoftwareLicense:             "Apache-2.0",
				SpecificationLicense:        "Community Specification License",
				DocumentationLicense:        "CC-BY-4.0",
				DataLicense:                 "CDLA-Permissive-2.0",
				ContributionAgreementNeeded: "Not Defined",
				ContributionAgreementURL:    "https://example.com/agreement.pdf",
				GovernanceDocumentURL:       "https://example.com/governance.pdf",
				HasRepositories:             misc.BoolPtr(false),
			},
		},
		{
			name:     "nil input",
			input:    nil,
			expected: &models.ProjectBase{},
			wantErr:  false,
		},
		{
			name: "with dates",
			input: &projsvc.ProjectBase{
				UID:                   misc.StringPtr("test-uid"),
				FormationDate:         misc.StringPtr("2020-01-15"),
				EntityDissolutionDate: misc.StringPtr("2023-12-31"),
			},
			expected: &models.ProjectBase{
				UID: "test-uid",
			},
			wantErr: false,
		},
		{
			name: "invalid formation date",
			input: &projsvc.ProjectBase{
				UID:           misc.StringPtr("test-uid"),
				FormationDate: misc.StringPtr("invalid-date"),
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ConvertToDBProjectBase(tt.input)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			if tt.expected != nil {
				assert.Equal(t, tt.expected.UID, result.UID)
				assert.Equal(t, tt.expected.Slug, result.Slug)
				assert.Equal(t, tt.expected.Name, result.Name)
				assert.Equal(t, tt.expected.Description, result.Description)
				assert.Equal(t, tt.expected.Public, result.Public)
				assert.Equal(t, tt.expected.ParentUID, result.ParentUID)
				assert.Equal(t, tt.expected.ContactEmail, result.ContactEmail)
				assert.Equal(t, tt.expected.Industry, result.Industry)
				assert.Equal(t, tt.expected.Technology, result.Technology)
				assert.Equal(t, tt.expected.TechnicalActivityType, result.TechnicalActivityType)
				assert.Equal(t, tt.expected.SoftwareLicense, result.SoftwareLicense)
				assert.Equal(t, tt.expected.SpecificationLicense, result.SpecificationLicense)
				assert.Equal(t, tt.expected.DocumentationLicense, result.DocumentationLicense)
				assert.Equal(t, tt.expected.DataLicense, result.DataLicense)
				assert.Equal(t, tt.expected.ContributionAgreementNeeded, result.ContributionAgreementNeeded)
				assert.Equal(t, tt.expected.ContributionAgreementURL, result.ContributionAgreementURL)
				assert.Equal(t, tt.expected.GovernanceDocumentURL, result.GovernanceDocumentURL)
				assert.Equal(t, tt.expected.HasRepositories, result.HasRepositories)
			}
		})
	}
}

func TestConvertToDBProjectSettings(t *testing.T) {
	tests := []struct {
		name     string
		input    *projsvc.ProjectSettings
		existing *models.ProjectSettings // simulates the stored record on a PUT
		expected *models.ProjectSettings
		wantErr  bool
	}{
		{
			name: "valid project settings conversion",
			input: &projsvc.ProjectSettings{
				UID:              misc.StringPtr("test-uid"),
				MissionStatement: misc.StringPtr("Test Mission"),
				Writers: []*projsvc.UserInfo{
					createTestAPIUserInfo("writer1", "Writer One", "writer1@example.com", ""),
					createTestAPIUserInfo("writer2", "Writer Two", "writer2@example.com", ""),
				},
				Auditors: []*projsvc.UserInfo{
					createTestAPIUserInfo("auditor1", "Auditor One", "auditor1@example.com", ""),
				},
				MeetingCoordinators: []*projsvc.UserInfo{
					createTestAPIUserInfo("coordinator1", "Coordinator One", "coordinator1@example.com", ""),
				},
			},
			expected: &models.ProjectSettings{
				UID:              "test-uid",
				MissionStatement: "Test Mission",
				Writers: []models.UserInfo{
					createTestUserInfo("writer1", "Writer One", "writer1@example.com", ""),
					createTestUserInfo("writer2", "Writer Two", "writer2@example.com", ""),
				},
				Auditors: []models.UserInfo{
					createTestUserInfo("auditor1", "Auditor One", "auditor1@example.com", ""),
				},
				MeetingCoordinators: []models.UserInfo{
					createTestUserInfo("coordinator1", "Coordinator One", "coordinator1@example.com", ""),
				},
			},
			wantErr: false,
		},
		{
			name:     "nil input",
			input:    nil,
			expected: &models.ProjectSettings{},
			wantErr:  false,
		},
		{
			name: "with announcement date",
			input: &projsvc.ProjectSettings{
				UID:              misc.StringPtr("test-uid"),
				AnnouncementDate: misc.StringPtr("2023-06-01"),
			},
			expected: &models.ProjectSettings{
				UID: "test-uid",
			},
			wantErr: false,
		},
		{
			name: "invalid announcement date",
			input: &projsvc.ProjectSettings{
				UID:              misc.StringPtr("test-uid"),
				AnnouncementDate: misc.StringPtr("invalid-date"),
			},
			wantErr: true,
		},
		{
			name: "with program_manager and opportunity_owner",
			input: &projsvc.ProjectSettings{
				UID:              misc.StringPtr("test-uid"),
				ProgramManager:   createTestAPIUserInfo("pm1", "PM One", "pm1@example.com", ""),
				OpportunityOwner: createTestAPIUserInfo("oo1", "OO One", "oo1@example.com", ""),
			},
			expected: &models.ProjectSettings{
				UID:              "test-uid",
				ProgramManager:   &models.UserInfo{Username: "pm1", Name: "PM One", Email: "pm1@example.com"},
				OpportunityOwner: &models.UserInfo{Username: "oo1", Name: "OO One", Email: "oo1@example.com"},
			},
			wantErr: false,
		},
		{
			name: "formation lead contact without LFID",
			input: &projsvc.ProjectSettings{UID: misc.StringPtr("test-uid"), FormationLead: &projsvc.FormationLead{
				Name: misc.StringPtr("Alice Example"), Email: misc.StringPtr("alice@example.com"), Avatar: misc.StringPtr("https://example.com/avatar.png"),
			}},
			expected: &models.ProjectSettings{UID: "test-uid", FormationLead: &models.FormationLead{
				Name: "Alice Example", Email: "alice@example.com", Avatar: "https://example.com/avatar.png",
			}},
		},
		{
			name: "formation committee and mailing list markers",
			input: &projsvc.ProjectSettings{
				UID:                     misc.StringPtr("test-uid"),
				FormationCommitteeUID:   misc.StringPtr("11111111-1111-4111-8111-111111111111"),
				FormationMailingListUID: misc.StringPtr("22222222-2222-4222-8222-222222222222"),
			},
			expected: &models.ProjectSettings{
				UID:                     "test-uid",
				FormationCommitteeUID:   misc.StringPtr("11111111-1111-4111-8111-111111111111"),
				FormationMailingListUID: misc.StringPtr("22222222-2222-4222-8222-222222222222"),
			},
		},
		{
			name: "empty formation committee and mailing list markers are cleared",
			input: &projsvc.ProjectSettings{
				UID: misc.StringPtr("test-uid"), FormationCommitteeUID: misc.StringPtr(""), FormationMailingListUID: misc.StringPtr(""),
			},
			expected: &models.ProjectSettings{UID: "test-uid"},
		},
		{
			name:     "empty formation lead clears contact",
			input:    &projsvc.ProjectSettings{UID: misc.StringPtr("test-uid"), FormationLead: &projsvc.FormationLead{}},
			expected: &models.ProjectSettings{UID: "test-uid"},
		},
		{
			name: "with mentorship program admins",
			input: &projsvc.ProjectSettings{
				UID: misc.StringPtr("test-uid"),
				MentorshipProgramAdmins: []*projsvc.UserInfo{
					createTestAPIUserInfo("mentor1", "Mentor One", "mentor1@example.com", ""),
				},
			},
			expected: &models.ProjectSettings{
				UID: "test-uid",
				MentorshipProgramAdmins: []models.UserInfo{
					createTestUserInfo("mentor1", "Mentor One", "mentor1@example.com", ""),
				},
			},
			wantErr: false,
		},
		{
			name: "mentorship admin stored LFID preserved on email lookup miss (empty username)",
			existing: &models.ProjectSettings{
				UID:                     "test-uid",
				MentorshipProgramAdmins: []models.UserInfo{{Username: "stored-mentor", Email: "mentor@example.com"}},
			},
			input: &projsvc.ProjectSettings{
				UID: misc.StringPtr("test-uid"),
				MentorshipProgramAdmins: []*projsvc.UserInfo{
					{Name: misc.StringPtr("Mentor"), Email: misc.StringPtr("mentor@example.com"), Username: misc.StringPtr("")},
				},
			},
			expected: &models.ProjectSettings{
				UID:                     "test-uid",
				MentorshipProgramAdmins: []models.UserInfo{{Name: "Mentor", Email: "mentor@example.com", Username: "stored-mentor"}},
			},
			wantErr: false,
		},
		{
			name: "invite preserved when user still in list (PUT does not wipe invite)",
			existing: &models.ProjectSettings{
				UID: "test-uid",
				Writers: []models.UserInfo{
					{Email: "w@example.com", Name: "Old Name", Invite: &models.InviteInfo{UID: "inv-1", Email: "w@example.com"}},
				},
			},
			input: &projsvc.ProjectSettings{
				UID: misc.StringPtr("test-uid"),
				Writers: []*projsvc.UserInfo{
					{Name: misc.StringPtr("New Name"), Email: misc.StringPtr("w@example.com"), Username: misc.StringPtr(""), Avatar: misc.StringPtr("")},
				},
			},
			expected: &models.ProjectSettings{
				UID: "test-uid",
				Writers: []models.UserInfo{
					{Name: "New Name", Email: "w@example.com", Invite: &models.InviteInfo{UID: "inv-1", Email: "w@example.com"}},
				},
			},
		},
		{
			name: "empty API username preserves stored LFID",
			existing: &models.ProjectSettings{
				UID: "test-uid",
				Writers: []models.UserInfo{
					{Email: "gone@example.com", Username: "stored-lfid", Name: "Old Name"},
				},
			},
			input: &projsvc.ProjectSettings{
				UID: misc.StringPtr("test-uid"),
				Writers: []*projsvc.UserInfo{
					{Name: misc.StringPtr("Old Name"), Email: misc.StringPtr("gone@example.com"), Username: misc.StringPtr("")},
				},
			},
			expected: &models.ProjectSettings{
				UID: "test-uid",
				Writers: []models.UserInfo{
					{Name: "Old Name", Email: "gone@example.com", Username: "stored-lfid"},
				},
			},
		},
		{
			name: "empty API executive director username preserves stored LFID",
			existing: &models.ProjectSettings{
				UID: "test-uid",
				ExecutiveDirector: &models.UserInfo{
					Email:    "ed@example.com",
					Username: "stored-ed",
					Name:     "Old ED",
				},
			},
			input: &projsvc.ProjectSettings{
				UID: misc.StringPtr("test-uid"),
				ExecutiveDirector: &projsvc.UserInfo{
					Name:     misc.StringPtr("Old ED"),
					Email:    misc.StringPtr("ed@example.com"),
					Username: misc.StringPtr(""),
				},
			},
			expected: &models.ProjectSettings{
				UID: "test-uid",
				ExecutiveDirector: &models.UserInfo{
					Name:     "Old ED",
					Email:    "ed@example.com",
					Username: "stored-ed",
				},
			},
		},
		{
			name: "invite gone when user removed from list",
			existing: &models.ProjectSettings{
				UID: "test-uid",
				Writers: []models.UserInfo{
					{Email: "gone@example.com", Invite: &models.InviteInfo{UID: "inv-2", Email: "gone@example.com"}},
				},
			},
			input: &projsvc.ProjectSettings{
				UID:     misc.StringPtr("test-uid"),
				Writers: []*projsvc.UserInfo{}, // user removed
			},
			expected: &models.ProjectSettings{
				UID:     "test-uid",
				Writers: nil,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ConvertToDBProjectSettings(tt.input, tt.existing)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			if tt.expected != nil {
				assert.Equal(t, tt.expected.UID, result.UID)
				assert.Equal(t, tt.expected.MissionStatement, result.MissionStatement)
				assert.Equal(t, tt.expected.Writers, result.Writers)
				assert.Equal(t, tt.expected.Auditors, result.Auditors)
				assert.Equal(t, tt.expected.MeetingCoordinators, result.MeetingCoordinators)
				assert.Equal(t, tt.expected.ExecutiveDirector, result.ExecutiveDirector)
				assert.Equal(t, tt.expected.MentorshipProgramAdmins, result.MentorshipProgramAdmins)
				assert.Equal(t, tt.expected.ProgramManager, result.ProgramManager)
				assert.Equal(t, tt.expected.OpportunityOwner, result.OpportunityOwner)
				assert.Equal(t, tt.expected.FormationLead, result.FormationLead)
				assert.Equal(t, tt.expected.FormationCommitteeUID, result.FormationCommitteeUID)
				assert.Equal(t, tt.expected.FormationMailingListUID, result.FormationMailingListUID)
			}
		})
	}
}

func TestConvertToProjectFull(t *testing.T) {
	now := time.Now()
	announcementDate := time.Date(2023, 6, 1, 0, 0, 0, 0, time.UTC)
	formationDate := time.Date(2020, 1, 15, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		base     *models.ProjectBase
		settings *models.ProjectSettings
		expected *projsvc.ProjectFull
	}{
		{
			name: "classifications appear in full project without settings",
			base: &models.ProjectBase{
				UID: "test-uid", Industry: []string{"Energy & Climate"},
				Technology: []string{"Blockchain", "Linux Kernel"}, TechnicalActivityType: []string{},
			},
			expected: &projsvc.ProjectFull{
				UID: misc.StringPtr("test-uid"), Slug: misc.StringPtr(""), Public: misc.BoolPtr(false), AutojoinEnabled: misc.BoolPtr(false),
				Industry: []string{"Energy & Climate"}, Technology: []string{"Blockchain", "Linux Kernel"}, TechnicalActivityType: []string{},
			},
		},
		{
			name: "license, agreement and governance fields appear in full project",
			base: &models.ProjectBase{
				UID: "test-uid", SoftwareLicense: "MIT", SpecificationLicense: "Not Applicable", DocumentationLicense: "CC0-1.0",
				DataLicense: "ODbL-1.0", ContributionAgreementNeeded: "Yes", ContributionAgreementURL: "https://example.com/a.pdf",
				GovernanceDocumentURL: "https://example.com/g.pdf", HasRepositories: misc.BoolPtr(true),
			},
			expected: &projsvc.ProjectFull{
				UID: misc.StringPtr("test-uid"), Slug: misc.StringPtr(""), Public: misc.BoolPtr(false), AutojoinEnabled: misc.BoolPtr(false),
				SoftwareLicense: misc.StringPtr("MIT"), SpecificationLicense: misc.StringPtr("Not Applicable"), DocumentationLicense: misc.StringPtr("CC0-1.0"),
				DataLicense: misc.StringPtr("ODbL-1.0"), ContributionAgreementNeeded: misc.StringPtr("Yes"), ContributionAgreementURL: misc.StringPtr("https://example.com/a.pdf"),
				GovernanceDocumentURL: misc.StringPtr("https://example.com/g.pdf"), HasRepositories: misc.BoolPtr(true),
			},
		},
		{
			name: "complete project with settings",
			base: &models.ProjectBase{
				UID:           "test-uid",
				Slug:          "test-slug",
				Name:          "Test Project",
				Description:   "Test Description",
				Public:        true,
				ParentUID:     "parent-uid",
				ContactEmail:  "project-lead@example.com",
				FormationDate: &formationDate,
				CreatedAt:     &now,
				UpdatedAt:     &now,
			},
			settings: &models.ProjectSettings{
				UID:              "test-uid",
				MissionStatement: "Test Mission",
				AnnouncementDate: &announcementDate,
				Writers: []models.UserInfo{
					createTestUserInfo("writer1", "Writer One", "writer1@example.com", ""),
				},
				Auditors: []models.UserInfo{
					createTestUserInfo("auditor1", "Auditor One", "auditor1@example.com", ""),
				},
				MentorshipProgramAdmins: []models.UserInfo{
					createTestUserInfo("mentor1", "Mentor One", "mentor1@example.com", ""),
				},
			},
			expected: &projsvc.ProjectFull{
				UID:              misc.StringPtr("test-uid"),
				Slug:             misc.StringPtr("test-slug"),
				Name:             misc.StringPtr("Test Project"),
				Description:      misc.StringPtr("Test Description"),
				Public:           misc.BoolPtr(true),
				ParentUID:        misc.StringPtr("parent-uid"),
				MissionStatement: misc.StringPtr("Test Mission"),
				Writers: []*projsvc.UserInfo{
					createTestAPIUserInfo("writer1", "Writer One", "writer1@example.com", ""),
				},
				Auditors: []*projsvc.UserInfo{
					createTestAPIUserInfo("auditor1", "Auditor One", "auditor1@example.com", ""),
				},
				MentorshipProgramAdmins: []*projsvc.UserInfo{
					createTestAPIUserInfo("mentor1", "Mentor One", "mentor1@example.com", ""),
				},
				ContactEmail: misc.StringPtr("project-lead@example.com"),
			},
		},
		{
			name: "with program_manager and opportunity_owner",
			base: &models.ProjectBase{
				UID:  "test-uid",
				Slug: "test-slug",
			},
			settings: &models.ProjectSettings{
				UID:              "test-uid",
				ProgramManager:   &models.UserInfo{Username: "pm1", Name: "PM One", Email: "pm1@example.com"},
				OpportunityOwner: &models.UserInfo{Username: "oo1", Name: "OO One", Email: "oo1@example.com"},
			},
			expected: &projsvc.ProjectFull{
				UID:              misc.StringPtr("test-uid"),
				Slug:             misc.StringPtr("test-slug"),
				Public:           misc.BoolPtr(false),
				AutojoinEnabled:  misc.BoolPtr(false),
				ProgramManager:   createTestAPIUserInfo("pm1", "PM One", "pm1@example.com", ""),
				OpportunityOwner: createTestAPIUserInfo("oo1", "OO One", "oo1@example.com", ""),
			},
		},
		{
			name:     "nil base",
			base:     nil,
			settings: &models.ProjectSettings{},
			expected: nil,
		},
		{
			name: "base without settings",
			base: &models.ProjectBase{
				UID:    "test-uid",
				Slug:   "test-slug",
				Public: false,
			},
			settings: nil,
			expected: &projsvc.ProjectFull{
				UID:             misc.StringPtr("test-uid"),
				Slug:            misc.StringPtr("test-slug"),
				Public:          misc.BoolPtr(false),
				AutojoinEnabled: misc.BoolPtr(false),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ConvertToProjectFull(tt.base, tt.settings)
			if tt.expected == nil {
				assert.Nil(t, result)
			} else {
				assert.Equal(t, tt.expected.UID, result.UID)
				assert.Equal(t, tt.expected.Slug, result.Slug)
				assert.Equal(t, tt.expected.Public, result.Public)
				if tt.expected.Name != nil {
					assert.Equal(t, tt.expected.Name, result.Name)
				}
				if tt.expected.MissionStatement != nil {
					assert.Equal(t, tt.expected.MissionStatement, result.MissionStatement)
				}
				assert.Equal(t, tt.expected.MentorshipProgramAdmins, result.MentorshipProgramAdmins)
				assert.Equal(t, tt.expected.ProgramManager, result.ProgramManager)
				assert.Equal(t, tt.expected.OpportunityOwner, result.OpportunityOwner)
				assert.Equal(t, tt.expected.ContactEmail, result.ContactEmail)
				assert.Equal(t, tt.expected.Industry, result.Industry)
				assert.Equal(t, tt.expected.Technology, result.Technology)
				assert.Equal(t, tt.expected.TechnicalActivityType, result.TechnicalActivityType)
				assert.Equal(t, tt.expected.SoftwareLicense, result.SoftwareLicense)
				assert.Equal(t, tt.expected.SpecificationLicense, result.SpecificationLicense)
				assert.Equal(t, tt.expected.DocumentationLicense, result.DocumentationLicense)
				assert.Equal(t, tt.expected.DataLicense, result.DataLicense)
				assert.Equal(t, tt.expected.ContributionAgreementNeeded, result.ContributionAgreementNeeded)
				assert.Equal(t, tt.expected.ContributionAgreementURL, result.ContributionAgreementURL)
				assert.Equal(t, tt.expected.GovernanceDocumentURL, result.GovernanceDocumentURL)
				assert.Equal(t, tt.expected.HasRepositories, result.HasRepositories)
			}
		})
	}
}

func TestConvertToServiceProjectBase(t *testing.T) {
	now := time.Now()
	formationDate := time.Date(2020, 1, 15, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		input    *models.ProjectBase
		expected *projsvc.ProjectBase
	}{
		{
			name: "complete project base",
			input: &models.ProjectBase{
				UID:             "test-uid",
				Slug:            "test-slug",
				Name:            "Test Project",
				Description:     "Test Description",
				Public:          true,
				ParentUID:       "parent-uid",
				Stage:           "sandbox",
				Category:        "infrastructure",
				ContactEmail:    "project-lead@example.com",
				FormationDate:   &formationDate,
				AutojoinEnabled: true,
				CreatedAt:       &now,
				UpdatedAt:       &now,
			},
			expected: &projsvc.ProjectBase{
				UID:             misc.StringPtr("test-uid"),
				Slug:            misc.StringPtr("test-slug"),
				Name:            misc.StringPtr("Test Project"),
				Description:     misc.StringPtr("Test Description"),
				Public:          misc.BoolPtr(true),
				ParentUID:       misc.StringPtr("parent-uid"),
				Stage:           misc.StringPtr("sandbox"),
				Category:        misc.StringPtr("infrastructure"),
				ContactEmail:    misc.StringPtr("project-lead@example.com"),
				AutojoinEnabled: misc.BoolPtr(true),
			},
		},
		{
			name: "minimal project base",
			input: &models.ProjectBase{
				UID:    "test-uid",
				Slug:   "test-slug",
				Public: false,
			},
			expected: &projsvc.ProjectBase{
				UID:             misc.StringPtr("test-uid"),
				Slug:            misc.StringPtr("test-slug"),
				Public:          misc.BoolPtr(false),
				AutojoinEnabled: misc.BoolPtr(false),
			},
		},
		{
			name: "classifications appear in project base",
			input: &models.ProjectBase{
				Industry: []string{"Energy & Climate"}, Technology: []string{"Blockchain"}, TechnicalActivityType: []string{},
			},
			expected: &projsvc.ProjectBase{
				UID: misc.StringPtr(""), Slug: misc.StringPtr(""), Public: misc.BoolPtr(false), AutojoinEnabled: misc.BoolPtr(false),
				Industry: []string{"Energy & Climate"}, Technology: []string{"Blockchain"}, TechnicalActivityType: []string{},
			},
		},
		{
			name: "license, agreement and governance fields appear in project base; unset stay nil",
			input: &models.ProjectBase{
				SoftwareLicense: "GPL-2.0", SpecificationLicense: "W3C Mode", ContributionAgreementNeeded: "No",
				GovernanceDocumentURL: "https://example.com/g.pdf", HasRepositories: misc.BoolPtr(false),
			},
			expected: &projsvc.ProjectBase{
				UID: misc.StringPtr(""), Slug: misc.StringPtr(""), Public: misc.BoolPtr(false), AutojoinEnabled: misc.BoolPtr(false),
				SoftwareLicense: misc.StringPtr("GPL-2.0"), SpecificationLicense: misc.StringPtr("W3C Mode"), ContributionAgreementNeeded: misc.StringPtr("No"),
				GovernanceDocumentURL: misc.StringPtr("https://example.com/g.pdf"), HasRepositories: misc.BoolPtr(false),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ConvertToServiceProjectBase(tt.input)
			assert.Equal(t, tt.expected.UID, result.UID)
			assert.Equal(t, tt.expected.Slug, result.Slug)
			assert.Equal(t, tt.expected.Public, result.Public)
			assert.Equal(t, tt.expected.AutojoinEnabled, result.AutojoinEnabled)
			if tt.expected.Name != nil {
				assert.Equal(t, tt.expected.Name, result.Name)
			}
			if tt.expected.Stage != nil {
				assert.Equal(t, tt.expected.Stage, result.Stage)
			}
			assert.Equal(t, tt.expected.ContactEmail, result.ContactEmail)
			assert.Equal(t, tt.expected.Industry, result.Industry)
			assert.Equal(t, tt.expected.Technology, result.Technology)
			assert.Equal(t, tt.expected.TechnicalActivityType, result.TechnicalActivityType)
			assert.Equal(t, tt.expected.SoftwareLicense, result.SoftwareLicense)
			assert.Equal(t, tt.expected.SpecificationLicense, result.SpecificationLicense)
			assert.Equal(t, tt.expected.DocumentationLicense, result.DocumentationLicense)
			assert.Equal(t, tt.expected.DataLicense, result.DataLicense)
			assert.Equal(t, tt.expected.ContributionAgreementNeeded, result.ContributionAgreementNeeded)
			assert.Equal(t, tt.expected.ContributionAgreementURL, result.ContributionAgreementURL)
			assert.Equal(t, tt.expected.GovernanceDocumentURL, result.GovernanceDocumentURL)
			assert.Equal(t, tt.expected.HasRepositories, result.HasRepositories)
		})
	}
}

func TestConvertToServiceProjectSettings(t *testing.T) {
	now := time.Now()
	announcementDate := time.Date(2023, 6, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		input    *models.ProjectSettings
		expected *projsvc.ProjectSettings
	}{
		{
			name: "complete project settings",
			input: &models.ProjectSettings{
				UID:              "test-uid",
				MissionStatement: "Test Mission",
				AnnouncementDate: &announcementDate,
				Writers: []models.UserInfo{
					createTestUserInfo("writer1", "Writer One", "writer1@example.com", ""),
					createTestUserInfo("writer2", "Writer Two", "writer2@example.com", ""),
				},
				Auditors: []models.UserInfo{
					createTestUserInfo("auditor1", "Auditor One", "auditor1@example.com", ""),
				},
				MeetingCoordinators: []models.UserInfo{
					createTestUserInfo("coordinator1", "Coordinator One", "coordinator1@example.com", ""),
				},
				MentorshipProgramAdmins: []models.UserInfo{
					createTestUserInfo("mentor1", "Mentor One", "mentor1@example.com", ""),
				},
				CreatedAt: &now,
				UpdatedAt: &now,
			},
			expected: &projsvc.ProjectSettings{
				UID:              misc.StringPtr("test-uid"),
				MissionStatement: misc.StringPtr("Test Mission"),
				Writers: []*projsvc.UserInfo{
					createTestAPIUserInfo("writer1", "Writer One", "writer1@example.com", ""),
					createTestAPIUserInfo("writer2", "Writer Two", "writer2@example.com", ""),
				},
				Auditors: []*projsvc.UserInfo{
					createTestAPIUserInfo("auditor1", "Auditor One", "auditor1@example.com", ""),
				},
				MeetingCoordinators: []*projsvc.UserInfo{
					createTestAPIUserInfo("coordinator1", "Coordinator One", "coordinator1@example.com", ""),
				},
				MentorshipProgramAdmins: []*projsvc.UserInfo{
					createTestAPIUserInfo("mentor1", "Mentor One", "mentor1@example.com", ""),
				},
			},
		},
		{
			name: "minimal project settings",
			input: &models.ProjectSettings{
				UID: "test-uid",
			},
			expected: &projsvc.ProjectSettings{
				UID: misc.StringPtr("test-uid"),
			},
		},
		{
			name: "with program_manager and opportunity_owner",
			input: &models.ProjectSettings{
				UID:              "test-uid",
				ProgramManager:   &models.UserInfo{Username: "pm1", Name: "PM One", Email: "pm1@example.com"},
				OpportunityOwner: &models.UserInfo{Username: "oo1", Name: "OO One", Email: "oo1@example.com"},
			},
			expected: &projsvc.ProjectSettings{
				UID:              misc.StringPtr("test-uid"),
				ProgramManager:   createTestAPIUserInfo("pm1", "PM One", "pm1@example.com", ""),
				OpportunityOwner: createTestAPIUserInfo("oo1", "OO One", "oo1@example.com", ""),
			},
		},
		{
			name: "writer with pending invite is included in response",
			input: &models.ProjectSettings{
				UID: "test-uid",
				Writers: []models.UserInfo{
					{
						Email: "nolfid@example.com",
						Name:  "No LFID User",
						Invite: &models.InviteInfo{
							UID:   "invite-uid-123",
							Email: "nolfid@example.com",
						},
					},
				},
			},
			expected: &projsvc.ProjectSettings{
				UID: misc.StringPtr("test-uid"),
				Writers: []*projsvc.UserInfo{
					{
						Name:     misc.StringPtr("No LFID User"),
						Email:    misc.StringPtr("nolfid@example.com"),
						Username: misc.StringPtr(""),
						Avatar:   misc.StringPtr(""),
						Invite: &projsvc.InviteInfo{
							UID:   misc.StringPtr("invite-uid-123"),
							Email: misc.StringPtr("nolfid@example.com"),
						},
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ConvertToServiceProjectSettings(tt.input)
			assert.Equal(t, tt.expected.UID, result.UID)
			if tt.expected.MissionStatement != nil {
				assert.Equal(t, tt.expected.MissionStatement, result.MissionStatement)
			}
			assert.Equal(t, tt.expected.Writers, result.Writers)
			assert.Equal(t, tt.expected.Auditors, result.Auditors)
			assert.Equal(t, tt.expected.MeetingCoordinators, result.MeetingCoordinators)
			assert.Equal(t, tt.expected.MentorshipProgramAdmins, result.MentorshipProgramAdmins)
			assert.Equal(t, tt.expected.ProgramManager, result.ProgramManager)
			assert.Equal(t, tt.expected.OpportunityOwner, result.OpportunityOwner)
		})
	}
}

func TestDomainSettingsToEvent(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name     string
		input    *models.ProjectSettings
		expected events.ProjectSettings
	}{
		{
			name:     "nil input returns zero value",
			input:    nil,
			expected: events.ProjectSettings{},
		},
		{
			name: "full settings mapped correctly",
			input: &models.ProjectSettings{
				UID:              "uid-1",
				MissionStatement: "test mission",
				AnnouncementDate: &now,
				Auditors: []models.UserInfo{
					{Name: "A", Email: "a@example.com", Username: "auser", Avatar: "a.png"},
				},
				Writers: []models.UserInfo{
					{Name: "W", Email: "w@example.com", Username: "wuser", Avatar: "w.png"},
				},
				MeetingCoordinators: []models.UserInfo{
					{Name: "M", Email: "m@example.com", Username: "muser", Avatar: "m.png"},
				},
				ExecutiveDirector: &models.UserInfo{Name: "ED", Email: "ed@example.com", Username: "eduser", Avatar: "ed.png"},
				MentorshipProgramAdmins: []models.UserInfo{
					{Name: "MA", Email: "ma@example.com", Username: "mauser", Avatar: "ma.png"},
				},
				ProgramManager:   &models.UserInfo{Name: "PM", Email: "pm@example.com", Username: "pmuser", Avatar: "pm.png"},
				OpportunityOwner: &models.UserInfo{Name: "OO", Email: "oo@example.com", Username: "oouser", Avatar: "oo.png"},
				CreatedAt:        &now,
				UpdatedAt:        &now,
			},
			expected: events.ProjectSettings{
				UID:              "uid-1",
				MissionStatement: "test mission",
				AnnouncementDate: &now,
				Auditors:         []events.UserInfo{{Name: "A", Email: "a@example.com", Username: "auser", Avatar: "a.png"}},
				Writers:          []events.UserInfo{{Name: "W", Email: "w@example.com", Username: "wuser", Avatar: "w.png"}},
				MeetingCoordinators: []events.UserInfo{
					{Name: "M", Email: "m@example.com", Username: "muser", Avatar: "m.png"},
				},
				ExecutiveDirector: &events.UserInfo{Name: "ED", Email: "ed@example.com", Username: "eduser", Avatar: "ed.png"},
				MentorshipProgramAdmins: []events.UserInfo{
					{Name: "MA", Email: "ma@example.com", Username: "mauser", Avatar: "ma.png"},
				},
				ProgramManager:   &events.UserInfo{Name: "PM", Email: "pm@example.com", Username: "pmuser", Avatar: "pm.png"},
				OpportunityOwner: &events.UserInfo{Name: "OO", Email: "oo@example.com", Username: "oouser", Avatar: "oo.png"},
				CreatedAt:        &now,
				UpdatedAt:        &now,
			},
		},
		{
			name: "nil optional pointers produce nil in output",
			input: &models.ProjectSettings{
				UID:              "uid-2",
				MissionStatement: "no optionals",
			},
			expected: events.ProjectSettings{
				UID:              "uid-2",
				MissionStatement: "no optionals",
			},
		},
		{
			name: "nil user slice preserves nil (serializes as JSON null not [])",
			input: &models.ProjectSettings{
				UID:     "uid-3",
				Writers: nil,
			},
			expected: events.ProjectSettings{
				UID: "uid-3",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := DomainSettingsToEvent(tt.input)
			assert.Equal(t, tt.expected.UID, result.UID)
			assert.Equal(t, tt.expected.MissionStatement, result.MissionStatement)
			assert.Equal(t, tt.expected.AnnouncementDate, result.AnnouncementDate)
			assert.Equal(t, tt.expected.Auditors, result.Auditors)
			assert.Equal(t, tt.expected.Writers, result.Writers)
			assert.Equal(t, tt.expected.MeetingCoordinators, result.MeetingCoordinators)
			assert.Equal(t, tt.expected.ExecutiveDirector, result.ExecutiveDirector)
			assert.Equal(t, tt.expected.ProgramManager, result.ProgramManager)
			assert.Equal(t, tt.expected.OpportunityOwner, result.OpportunityOwner)
			assert.Equal(t, tt.expected.CreatedAt, result.CreatedAt)
			assert.Equal(t, tt.expected.UpdatedAt, result.UpdatedAt)
		})
	}
}

func TestDomainDocumentToEvent(t *testing.T) {
	folderUID := "folder-1"
	tests := []struct {
		name     string
		input    *models.ProjectDocument
		expected events.ProjectDocumentCreatedMessage
	}{
		{
			name: "all fields mapped — no folder",
			input: &models.ProjectDocument{
				UID:        "doc-1",
				ProjectUID: "proj-1",
				Name:       "Charter",
				FileName:   "charter.pdf",
				CreatedBy:  &models.UserInfo{Username: "alice"},
			},
			expected: events.ProjectDocumentCreatedMessage{
				DocumentUID: "doc-1",
				ProjectUID:  "proj-1",
				Name:        "Charter",
				FileName:    "charter.pdf",
				FolderUID:   "",
				CreatedBy:   "alice",
			},
		},
		{
			name: "nil FolderUID coerced to empty string",
			input: &models.ProjectDocument{
				UID:        "doc-2",
				ProjectUID: "proj-2",
				Name:       "Spec",
				FileName:   "spec.pdf",
				FolderUID:  nil,
				CreatedBy:  &models.UserInfo{Username: "bob"},
			},
			expected: events.ProjectDocumentCreatedMessage{
				DocumentUID: "doc-2",
				ProjectUID:  "proj-2",
				Name:        "Spec",
				FileName:    "spec.pdf",
				FolderUID:   "",
				CreatedBy:   "bob",
			},
		},
		{
			name: "non-nil FolderUID passed through",
			input: &models.ProjectDocument{
				UID:        "doc-3",
				ProjectUID: "proj-3",
				Name:       "Report",
				FileName:   "report.pdf",
				FolderUID:  &folderUID,
				CreatedBy:  &models.UserInfo{Username: "carol"},
			},
			expected: events.ProjectDocumentCreatedMessage{
				DocumentUID: "doc-3",
				ProjectUID:  "proj-3",
				Name:        "Report",
				FileName:    "report.pdf",
				FolderUID:   "folder-1",
				CreatedBy:   "carol",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := DomainDocumentToEvent(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestDomainLinkToEvent(t *testing.T) {
	folderUID := "folder-1"
	tests := []struct {
		name     string
		input    *models.ProjectLink
		expected events.ProjectLinkCreatedMessage
	}{
		{
			name: "all fields mapped — no folder",
			input: &models.ProjectLink{
				UID:        "link-1",
				ProjectUID: "proj-1",
				Name:       "Governance",
				URL:        "https://example.com/governance",
				CreatedBy:  &models.UserInfo{Username: "alice"},
			},
			expected: events.ProjectLinkCreatedMessage{
				LinkUID:    "link-1",
				ProjectUID: "proj-1",
				Name:       "Governance",
				URL:        "https://example.com/governance",
				FolderUID:  "",
				CreatedBy:  "alice",
			},
		},
		{
			name: "nil FolderUID coerced to empty string",
			input: &models.ProjectLink{
				UID:        "link-2",
				ProjectUID: "proj-2",
				Name:       "Spec",
				URL:        "https://example.com/spec",
				FolderUID:  nil,
				CreatedBy:  &models.UserInfo{Username: "bob"},
			},
			expected: events.ProjectLinkCreatedMessage{
				LinkUID:    "link-2",
				ProjectUID: "proj-2",
				Name:       "Spec",
				URL:        "https://example.com/spec",
				FolderUID:  "",
				CreatedBy:  "bob",
			},
		},
		{
			name: "non-nil FolderUID passed through",
			input: &models.ProjectLink{
				UID:        "link-3",
				ProjectUID: "proj-3",
				Name:       "RFC",
				URL:        "https://example.com/rfc",
				FolderUID:  &folderUID,
				CreatedBy:  &models.UserInfo{Username: "carol"},
			},
			expected: events.ProjectLinkCreatedMessage{
				LinkUID:    "link-3",
				ProjectUID: "proj-3",
				Name:       "RFC",
				URL:        "https://example.com/rfc",
				FolderUID:  "folder-1",
				CreatedBy:  "carol",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := DomainLinkToEvent(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestProjectProjection(t *testing.T) {
	base := &models.ProjectBase{
		UID:    "00000000-0000-0000-0000-000000000001",
		Slug:   "test-project",
		Name:   "Test Project",
		Public: true,
	}
	settings := &models.ProjectSettings{
		UID:     "00000000-0000-0000-0000-000000000001",
		Writers: []models.UserInfo{{Username: "alice"}},
	}

	tests := []struct {
		name string
		run  func(t *testing.T)
	}{
		{
			name: "ToFull delegates to ConvertToProjectFull",
			run: func(t *testing.T) {
				proj := NewProjectProjection(base, settings)
				assert.Equal(t, ConvertToProjectFull(base, settings), proj.ToFull())
			},
		},
		{
			name: "ToServiceBase delegates to ConvertToServiceProjectBase",
			run: func(t *testing.T) {
				proj := NewProjectProjection(base, settings)
				assert.Equal(t, ConvertToServiceProjectBase(base), proj.ToServiceBase())
			},
		},
		{
			name: "ToServiceSettings delegates to ConvertToServiceProjectSettings",
			run: func(t *testing.T) {
				proj := NewProjectProjection(base, settings)
				assert.Equal(t, ConvertToServiceProjectSettings(settings), proj.ToServiceSettings())
			},
		},
		{
			name: "ToEventSettings delegates to DomainSettingsToEvent",
			run: func(t *testing.T) {
				proj := NewProjectProjection(base, settings)
				assert.Equal(t, DomainSettingsToEvent(settings), proj.ToEventSettings())
			},
		},
		{
			name: "ToFGAMessageKeepingDirectUsers excludes only the settings-derived user relations",
			run: func(t *testing.T) {
				proj := NewProjectProjection(base, settings)
				plain, ok := proj.ToFGAMessage().Data.(fgatypes.GenericAccessData)
				require.True(t, ok)
				assert.Empty(t, plain.ExcludeRelations)
				keep, ok := proj.ToFGAMessageKeepingDirectUsers().Data.(fgatypes.GenericAccessData)
				require.True(t, ok)
				assert.ElementsMatch(t, []string{"writer", "auditor", "meeting_coordinator", "executive_director", "mentorship_program_admin"}, keep.ExcludeRelations)
				keep.ExcludeRelations = nil
				assert.Equal(t, plain, keep, "only the exclusions differ")
			},
		},
		{
			name: "ToFGAMessage delegates to buildFGAUpdateAccessMessage",
			run: func(t *testing.T) {
				proj := NewProjectProjection(base, settings)
				assert.Equal(t, buildFGAUpdateAccessMessage(base, settings), proj.ToFGAMessage())
			},
		},
		{
			name: "ToFull with nil base returns nil",
			run: func(t *testing.T) {
				proj := NewProjectProjection(nil, settings)
				assert.Nil(t, proj.ToFull())
			},
		},
		{
			name: "ToEventSettings with nil settings returns empty struct",
			run: func(t *testing.T) {
				proj := NewProjectProjection(base, nil)
				assert.Equal(t, events.ProjectSettings{}, proj.ToEventSettings())
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.run(t)
		})
	}
}

func TestBuildFGAUpdateAccessMessage(t *testing.T) {
	base := &models.ProjectBase{UID: "project-1", Public: true}

	t.Run("includes resolvable writers and omits empty-username pending invitees", func(t *testing.T) {
		settings := &models.ProjectSettings{
			UID: "project-1",
			Writers: []models.UserInfo{
				{Username: "alice", Email: "alice@example.com"},
				{Email: "pending@example.com"},
			},
		}
		msg := buildFGAUpdateAccessMessage(base, settings)
		data, ok := msg.Data.(fgatypes.GenericAccessData)
		require.True(t, ok)
		assert.Equal(t, []string{"alice"}, data.Relations[fgaconstants.RelationWriter])
		_, hasAuditor := data.Relations[fgaconstants.RelationAuditor]
		assert.False(t, hasAuditor)
	})

	t.Run("omits writer key when the writers slice is empty", func(t *testing.T) {
		settings := &models.ProjectSettings{UID: "project-1"}
		msg := buildFGAUpdateAccessMessage(base, settings)
		data, ok := msg.Data.(fgatypes.GenericAccessData)
		require.True(t, ok)
		_, hasWriter := data.Relations[fgaconstants.RelationWriter]
		assert.False(t, hasWriter)
	})

	t.Run("omits writer key when every writer is a pending invite", func(t *testing.T) {
		settings := &models.ProjectSettings{
			UID:     "project-1",
			Writers: []models.UserInfo{{Email: "pending@example.com"}},
		}
		msg := buildFGAUpdateAccessMessage(base, settings)
		data, ok := msg.Data.(fgatypes.GenericAccessData)
		require.True(t, ok)
		_, hasWriter := data.Relations[fgaconstants.RelationWriter]
		assert.False(t, hasWriter)
	})

	t.Run("publishes mentorship project-admin relation during full sync", func(t *testing.T) {
		msg := buildFGAUpdateAccessMessage(base, &models.ProjectSettings{
			UID:                     "project-1",
			MentorshipProgramAdmins: []models.UserInfo{{Username: "admin1"}, {Username: "admin2"}},
		})
		data, ok := msg.Data.(fgatypes.GenericAccessData)
		require.True(t, ok)
		assert.Equal(t, []string{"admin1", "admin2"}, data.Relations["mentorship_program_admin"])
	})

	t.Run("omits mentorship admin key when the roster is empty", func(t *testing.T) {
		msg := buildFGAUpdateAccessMessage(base, &models.ProjectSettings{UID: "project-1"})
		data, ok := msg.Data.(fgatypes.GenericAccessData)
		require.True(t, ok)
		_, present := data.Relations["mentorship_program_admin"]
		assert.False(t, present)
	})

	t.Run("omits mentorship admin key when every admin is a pending invite", func(t *testing.T) {
		msg := buildFGAUpdateAccessMessage(base, &models.ProjectSettings{
			UID:                     "project-1",
			MentorshipProgramAdmins: []models.UserInfo{{Email: "pending@example.com"}},
		})
		data, ok := msg.Data.(fgatypes.GenericAccessData)
		require.True(t, ok)
		_, present := data.Relations["mentorship_program_admin"]
		assert.False(t, present)
	})

	t.Run("publishes only resolved mentorship admins", func(t *testing.T) {
		msg := buildFGAUpdateAccessMessage(base, &models.ProjectSettings{
			UID: "project-1",
			MentorshipProgramAdmins: []models.UserInfo{
				{Username: "admin1"},
				{Email: "pending@example.com"},
			},
		})
		data, ok := msg.Data.(fgatypes.GenericAccessData)
		require.True(t, ok)
		assert.Equal(t, []string{"admin1"}, data.Relations["mentorship_program_admin"])
	})

	// Foundations are created under the root project, so once root-inherited grants are removed
	// the root must carry the ordinary global grants itself.
	t.Run("root project carries every global grant", func(t *testing.T) {
		msg := buildFGAUpdateAccessMessage(&models.ProjectBase{UID: "root"}, &models.ProjectSettings{UID: "root"})
		data, ok := msg.Data.(fgatypes.GenericAccessData)
		require.True(t, ok)
		assert.Equal(t, wantAllGrants, data.References)
	})

	t.Run("carries global grants as team references next to the parent, never as user relations", func(t *testing.T) {
		msg := buildFGAUpdateAccessMessage(
			&models.ProjectBase{UID: "project-1", ParentUID: "parent-1", Stage: "Active"},
			&models.ProjectSettings{UID: "project-1", Writers: []models.UserInfo{{Username: "alice"}}},
		)
		data, ok := msg.Data.(fgatypes.GenericAccessData)
		require.True(t, ok)
		assert.Equal(t, wantAllGrantsWithParent("parent-1"), data.References)
		assert.Equal(t, map[string][]string{"writer": {"alice"}}, data.Relations)
	})

	t.Run("ordinary stage grants auditor, writer and marketing plus both owners", func(t *testing.T) {
		msg := buildFGAUpdateAccessMessage(&models.ProjectBase{UID: "project-1", Stage: "Active"}, &models.ProjectSettings{UID: "project-1"})
		data, ok := msg.Data.(fgatypes.GenericAccessData)
		require.True(t, ok)
		assert.Equal(t, wantAllGrants, data.References)
	})

	t.Run("confidential stage grants the owners only", func(t *testing.T) {
		msg := buildFGAUpdateAccessMessage(
			&models.ProjectBase{UID: "project-1", Stage: "Formation - Confidential"},
			&models.ProjectSettings{UID: "project-1"},
		)
		data, ok := msg.Data.(fgatypes.GenericAccessData)
		require.True(t, ok)
		assert.Equal(t, wantOwnerOnlyGrants, data.References)
	})

	// fga-sync deletes team tuples on global_* relations the message no longer carries, unless the
	// relation is excluded. So withdrawal needs the key absent and the relation not excluded.
	t.Run("moving into confidential withdraws the gated grants and moving out restores them", func(t *testing.T) {
		settings := &models.ProjectSettings{UID: "project-1"}
		build := func(stage string) fgatypes.GenericAccessData {
			msg := buildFGAUpdateAccessMessage(&models.ProjectBase{UID: "project-1", Stage: stage}, settings)
			data, ok := msg.Data.(fgatypes.GenericAccessData)
			require.True(t, ok)
			return data
		}

		before := build("Formation - Engaged")
		inside := build("Formation - Confidential")
		after := build("Formation - Engaged")

		assert.Equal(t, wantAllGrants, before.References)
		for _, relation := range []string{"global_writer", "global_auditor", "global_marketing_ops"} {
			_, present := inside.References[relation]
			assert.False(t, present, "%s still sent while confidential", relation)
			assert.NotContains(t, inside.ExcludeRelations, relation)
		}
		assert.Equal(t, wantOwnerOnlyGrants, inside.References)
		assert.Equal(t, wantAllGrants, after.References)
	})
}

func TestConvertAuditUserToAPI(t *testing.T) {
	tests := []struct {
		name          string
		input         *models.UserInfo
		wantNil       bool
		wantName      string
		wantUsername  string
		wantAvatar    string
		wantEmailNone bool
	}{
		{
			name:    "nil input returns nil",
			input:   nil,
			wantNil: true,
		},
		{
			name: "email is omitted; name username avatar are mapped",
			input: &models.UserInfo{
				Name:     "Alice Example",
				Username: "alice",
				Avatar:   "https://cdn.example/avatar.png",
				Email:    "alice@example.com",
			},
			wantName:      "Alice Example",
			wantUsername:  "alice",
			wantAvatar:    "https://cdn.example/avatar.png",
			wantEmailNone: true,
		},
		{
			name: "empty email on input is also absent on output",
			input: &models.UserInfo{
				Name:     "Bob Fixture",
				Username: "bob",
			},
			wantName:      "Bob Fixture",
			wantUsername:  "bob",
			wantEmailNone: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ConvertAuditUserToAPI(tt.input)
			if tt.wantNil {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, tt.wantName, *got.Name)
			assert.Equal(t, tt.wantUsername, *got.Username)
			assert.Equal(t, tt.wantAvatar, *got.Avatar)
			if tt.wantEmailNone {
				// AuditUserInfo has no Email field — verify by checking the struct type.
				type hasEmail interface{ GetEmail() string }
				_, hasEmailField := any(got).(hasEmail)
				assert.False(t, hasEmailField, "AuditUserInfo must not expose an email field")
			}
		})
	}
}

func TestConvertToServiceDocument(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	updated := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	user := &models.UserInfo{Name: "Alice Example", Username: "alice", Email: "alice@example.com"}

	t.Run("nil input returns nil", func(t *testing.T) {
		assert.Nil(t, ConvertToServiceDocument(nil))
	})

	t.Run("all fields are mapped", func(t *testing.T) {
		got := ConvertToServiceDocument(&models.ProjectDocument{
			UID:         "doc-1",
			ProjectUID:  "proj-1",
			FolderUID:   misc.StringPtr("folder-1"),
			Name:        "Charter",
			Description: "The charter",
			FileName:    "charter.pdf",
			FileSize:    1024,
			ContentType: "application/pdf",
			CreatedBy:   user,
			UpdatedBy:   user,
			CreatedAt:   created,
			UpdatedAt:   updated,
		})
		require.NotNil(t, got)
		assert.Equal(t, "doc-1", *got.UID)
		assert.Equal(t, "proj-1", *got.ProjectUID)
		assert.Equal(t, "folder-1", *got.FolderUID)
		assert.Equal(t, "Charter", *got.Name)
		assert.Equal(t, "The charter", *got.Description)
		assert.Equal(t, "charter.pdf", *got.FileName)
		assert.Equal(t, int64(1024), *got.FileSize)
		assert.Equal(t, "application/pdf", *got.ContentType)
		assert.Equal(t, "alice", *got.CreatedBy.Username)
		assert.Equal(t, "alice", *got.UpdatedBy.Username)
		assert.Equal(t, "2026-01-02T03:04:05Z", *got.CreatedAt)
		assert.Equal(t, "2026-02-03T04:05:06Z", *got.UpdatedAt)
	})

	t.Run("empty optional fields are omitted", func(t *testing.T) {
		got := ConvertToServiceDocument(&models.ProjectDocument{UID: "doc-1", CreatedAt: created, UpdatedAt: updated})
		require.NotNil(t, got)
		assert.Nil(t, got.Description)
		assert.Nil(t, got.ContentType)
		assert.Nil(t, got.FolderUID)
		assert.Nil(t, got.CreatedBy)
	})
}

func TestConvertToServiceLink(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	updated := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	user := &models.UserInfo{Name: "Alice Example", Username: "alice", Email: "alice@example.com"}

	t.Run("nil input returns nil", func(t *testing.T) {
		assert.Nil(t, ConvertToServiceLink(nil))
	})

	t.Run("all fields are mapped", func(t *testing.T) {
		got := ConvertToServiceLink(&models.ProjectLink{
			UID:         "link-1",
			ProjectUID:  "proj-1",
			FolderUID:   misc.StringPtr("folder-1"),
			Name:        "Website",
			URL:         "https://example.com",
			Description: "Project site",
			CreatedBy:   user,
			UpdatedBy:   user,
			CreatedAt:   created,
			UpdatedAt:   updated,
		})
		require.NotNil(t, got)
		assert.Equal(t, "link-1", *got.UID)
		assert.Equal(t, "proj-1", *got.ProjectUID)
		assert.Equal(t, "folder-1", *got.FolderUID)
		assert.Equal(t, "Website", *got.Name)
		assert.Equal(t, "https://example.com", *got.URL)
		assert.Equal(t, "Project site", *got.Description)
		assert.Equal(t, "alice", *got.CreatedBy.Username)
		assert.Equal(t, "2026-01-02T03:04:05Z", *got.CreatedAt)
		assert.Equal(t, "2026-02-03T04:05:06Z", *got.UpdatedAt)
	})

	t.Run("empty description is omitted", func(t *testing.T) {
		got := ConvertToServiceLink(&models.ProjectLink{UID: "link-1", CreatedAt: created, UpdatedAt: updated})
		require.NotNil(t, got)
		assert.Nil(t, got.Description)
		assert.Nil(t, got.FolderUID)
	})
}

func TestConvertToServiceFolder(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	updated := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	user := &models.UserInfo{Name: "Alice Example", Username: "alice", Email: "alice@example.com"}

	t.Run("nil input returns nil", func(t *testing.T) {
		assert.Nil(t, ConvertToServiceFolder(nil))
	})

	t.Run("all fields are mapped", func(t *testing.T) {
		got := ConvertToServiceFolder(&models.ProjectFolder{
			UID:        "folder-1",
			ProjectUID: "proj-1",
			Name:       "Legal",
			CreatedBy:  user,
			UpdatedBy:  user,
			CreatedAt:  created,
			UpdatedAt:  updated,
		})
		require.NotNil(t, got)
		assert.Equal(t, "folder-1", *got.UID)
		assert.Equal(t, "proj-1", *got.ProjectUID)
		assert.Equal(t, "Legal", *got.Name)
		assert.Equal(t, "alice", *got.CreatedBy.Username)
		assert.Equal(t, "alice", *got.UpdatedBy.Username)
		assert.Equal(t, "2026-01-02T03:04:05Z", *got.CreatedAt)
		assert.Equal(t, "2026-02-03T04:05:06Z", *got.UpdatedAt)
	})
}
