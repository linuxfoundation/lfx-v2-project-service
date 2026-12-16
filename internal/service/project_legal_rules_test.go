// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"errors"
	"testing"

	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain"
	domainmocks "github.com/linuxfoundation/lfx-v2-project-service/internal/domain/mocks"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/misc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestProjectsService_validateLegalRules(t *testing.T) {
	const (
		lfUID     = "00000000-0000-0000-0000-0000000000a1"
		jdfUID    = "00000000-0000-0000-0000-0000000000a2"
		otherUID  = "00000000-0000-0000-0000-0000000000a3"
		parentUID = "00000000-0000-0000-0000-0000000000b1"
	)

	tests := []struct {
		name     string
		in       legalRuleInput
		slugErr  error
		wantErr  error
		wantRule string
	}{
		{name: "no legal data in an early stage is accepted", in: legalRuleInput{Stage: "Prospect"}},
		{name: "entity type required for Active", in: legalRuleInput{Stage: "Active"}, wantRule: "legal_entity_type is required"},
		{name: "None entity type is undefined for Archived", in: legalRuleInput{Stage: "Archived", EntityType: "None"}, wantRule: "legal_entity_type is required"},
		{name: "entity type required for Formation - Engaged", in: legalRuleInput{Stage: "Formation - Engaged"}, wantRule: "legal_entity_type is required"},
		{
			name:     "designated legal parent requires Series LLC",
			in:       legalRuleInput{Stage: "Prospect", EntityType: "Subproject", LegalParentUID: lfUID},
			wantRule: "must be Series LLC",
		},
		{
			name:     "Series LLC without legal parent is rejected at any stage",
			in:       legalRuleInput{Stage: "Prospect", EntityType: "Series LLC"},
			wantRule: "must be LF Projects, LLC or JDF Projects LLC",
		},
		{
			name:     "Series LLC with a non-designated legal parent is rejected",
			in:       legalRuleInput{Stage: "Prospect", EntityType: "Series LLC", LegalParentUID: otherUID},
			wantRule: "must be LF Projects, LLC or JDF Projects LLC",
		},
		{
			name: "Series LLC with LF Projects parent and valid name is accepted",
			in: legalRuleInput{
				Stage: "Active", EntityType: "Series LLC", LegalParentUID: lfUID, ParentUID: parentUID,
				EntityName: "Example Project, A SERIES OF LF PROJECTS, LLC",
			},
		},
		{
			name: "LF Projects parent requires the series suffix",
			in: legalRuleInput{
				Stage: "Prospect", EntityType: "Series LLC", LegalParentUID: lfUID, EntityName: "Example Project",
			},
			wantRule: "must end with",
		},
		{
			name: "JDF Projects parent requires the prefix",
			in: legalRuleInput{
				Stage: "Prospect", EntityType: "Series LLC", LegalParentUID: jdfUID, EntityName: "Example Project",
			},
			wantRule: "must start with",
		},
		{
			name: "JDF Projects parent accepts the prefix case-insensitively",
			in: legalRuleInput{
				Stage: "Prospect", EntityType: "Series LLC", LegalParentUID: jdfUID,
				EntityName: "joint development foundation projects, llc, Example",
			},
		},
		{
			name:     "Subproject requires legal parent in Active",
			in:       legalRuleInput{Stage: "Active", EntityType: "Subproject", ParentUID: parentUID, EntityName: "Example", FormationDate: "2020-01-01"},
			wantRule: "legal_parent_uid is required",
		},
		{
			name:     "Subproject requires parent in Formation - Engaged",
			in:       legalRuleInput{Stage: "Formation - Engaged", EntityType: "Subproject", LegalParentUID: otherUID},
			wantRule: "parent_uid is required for this legal entity type",
		},
		{
			name: "Incorporated Entity does not require parents",
			in:   legalRuleInput{Stage: "Active", EntityType: "Incorporated Entity", EntityName: "Example Inc.", FormationDate: "2020-01-01"},
		},
		{
			name:     "Incorporated Entity requires name when Active",
			in:       legalRuleInput{Stage: "Active", EntityType: "Incorporated Entity", FormationDate: "2020-01-01"},
			wantRule: "legal_entity_name is required",
		},
		{
			name:     "Incorporated Entity requires formation date when Archived",
			in:       legalRuleInput{Stage: "Archived", EntityType: "Incorporated Entity", EntityName: "Example Inc."},
			wantRule: "formation_date is required",
		},
		{
			name: "Unofficial Subproject needs neither parents, name nor formation date",
			in:   legalRuleInput{Stage: "Active", EntityType: "Unofficial Subproject"},
		},
		{
			name: "Internal Allocation needs neither parents, name nor formation date",
			in:   legalRuleInput{Stage: "Active", EntityType: "Internal Allocation"},
		},
		{
			name:     "Supported by Parent Project funding requires a parent",
			in:       legalRuleInput{Stage: "Prospect", Funding: "Supported by Parent Project"},
			wantRule: "parent_uid is required when funding",
		},
		{
			name:     "charter URL must be http or https",
			in:       legalRuleInput{Stage: "Prospect", CharterURL: "ftp://example.com/charter.pdf"},
			wantRule: "charter_url must be an http or https URL",
		},
		{
			name:     "URL without a hostname is rejected",
			in:       legalRuleInput{Stage: "Prospect", CharterURL: "http://:80/charter.pdf"},
			wantRule: "charter_url must be an http or https URL",
		},
		{
			name:     "formation document URL must be http or https",
			in:       legalRuleInput{Stage: "Prospect", FormationDocumentURL: "javascript:alert(1)"},
			wantRule: "entity_formation_document_url must be an http or https URL",
		},
		{
			name:     "contribution agreement URL must be http or https",
			in:       legalRuleInput{Stage: "Prospect", ContributionAgreementURL: "ftp://example.com/agreement.pdf"},
			wantRule: "contribution_agreement_url must be an http or https URL",
		},
		{
			name:     "contribution agreement URL rejects javascript scheme",
			in:       legalRuleInput{Stage: "Prospect", ContributionAgreementURL: "javascript:alert(1)"},
			wantRule: "contribution_agreement_url must be an http or https URL",
		},
		{
			name:     "governance document URL must be http or https",
			in:       legalRuleInput{Stage: "Prospect", GovernanceDocumentURL: "data:text/html,<script>alert(1)</script>"},
			wantRule: "governance_document_url must be an http or https URL",
		},
		{
			name:     "governance document URL without a hostname is rejected",
			in:       legalRuleInput{Stage: "Prospect", GovernanceDocumentURL: "https:///governance.pdf"},
			wantRule: "governance_document_url must be an http or https URL",
		},
		{
			name: "valid https URLs are accepted",
			in: legalRuleInput{
				Stage: "Prospect", CharterURL: "https://example.com/charter.pdf", FormationDocumentURL: "http://example.com/formation.pdf",
				ContributionAgreementURL: "https://example.com/agreement.pdf", GovernanceDocumentURL: "http://example.com/governance.pdf",
			},
		},
		{
			name: "waived completeness rules do not skip the Series LLC parent rule",
			in: legalRuleInput{
				Stage: "Archived", EntityType: "Series LLC", WaiveCompleteness: true,
			},
			wantRule: "must be LF Projects, LLC or JDF Projects LLC",
		},
		{
			name: "waived completeness rules allow an archived project without legal fields",
			in:   legalRuleInput{Stage: "Archived", WaiveCompleteness: true},
		},
		{
			name: "waived completeness rules still enforce URL formats",
			in: legalRuleInput{
				Stage: "Archived", WaiveCompleteness: true, CharterURL: "ftp://example.com/charter.pdf",
			},
			wantRule: "charter_url must be an http or https URL",
		},
		{
			name: "waived completeness rules still enforce the new document URL formats",
			in: legalRuleInput{
				Stage: "Archived", WaiveCompleteness: true, GovernanceDocumentURL: "javascript:alert(1)",
			},
			wantRule: "governance_document_url must be an http or https URL",
		},
		{
			name:    "designated parent lookup failure is internal",
			in:      legalRuleInput{Stage: "Prospect", LegalParentUID: otherUID},
			slugErr: errors.New("kv unavailable"),
			wantErr: domain.ErrInternal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &domainmocks.MockProjectRepository{}
			if tt.slugErr != nil {
				repo.On("GetProjectUIDFromSlug", mock.Anything, "lfprojects").Return("", tt.slugErr).Maybe()
			} else {
				repo.On("GetProjectUIDFromSlug", mock.Anything, "lfprojects").Return(lfUID, nil).Maybe()
				repo.On("GetProjectUIDFromSlug", mock.Anything, "jdf-llc").Return(jdfUID, nil).Maybe()
			}
			svc := &ProjectsService{ProjectRepository: repo}

			err := svc.validateLegalRules(context.Background(), tt.in)

			switch {
			case tt.wantErr != nil:
				assert.ErrorIs(t, err, tt.wantErr)
			case tt.wantRule != "":
				assert.ErrorIs(t, err, domain.ErrProjectRuleViolation)
				assert.ErrorContains(t, err, tt.wantRule)
			default:
				assert.NoError(t, err)
			}
		})
	}
}

func TestClearLegacyEmptyDate(t *testing.T) {
	tests := []struct {
		name string
		in   *string
		want *string
	}{
		{name: "nil stays nil", in: nil, want: nil},
		{name: "legacy empty date is cleared", in: misc.StringPtr("0001-01-01"), want: nil},
		{name: "legacy empty date with whitespace is cleared", in: misc.StringPtr(" 0001-01-01 "), want: nil},
		{name: "real date is kept", in: misc.StringPtr("2021-12-31"), want: misc.StringPtr("2021-12-31")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, clearLegacyEmptyDate(tt.in))
		})
	}
}

func TestProjectsService_designatedLegalParents(t *testing.T) {
	const (
		configuredLF  = "00000000-0000-0000-0000-0000000000c1"
		configuredJDF = "00000000-0000-0000-0000-0000000000c2"
		slugLF        = "00000000-0000-0000-0000-0000000000d1"
		slugJDF       = "00000000-0000-0000-0000-0000000000d2"
	)

	tests := []struct {
		name    string
		config  ServiceConfig
		setup   func(*domainmocks.MockProjectRepository)
		wantLF  string
		wantJDF string
		wantErr error
	}{
		{
			name:   "configured UIDs are used without a slug lookup",
			config: ServiceConfig{LFProjectsLegalParentUID: configuredLF, JDFProjectsLegalParentUID: configuredJDF},
			setup:  func(*domainmocks.MockProjectRepository) {},
			wantLF: configuredLF, wantJDF: configuredJDF,
		},
		{
			name: "slugs are used when no UID is configured",
			setup: func(repo *domainmocks.MockProjectRepository) {
				repo.On("GetProjectUIDFromSlug", mock.Anything, "lfprojects").Return(slugLF, nil).Once()
				repo.On("GetProjectUIDFromSlug", mock.Anything, "jdf-llc").Return(slugJDF, nil).Once()
			},
			wantLF: slugLF, wantJDF: slugJDF,
		},
		{
			name:   "one configured UID falls back to the slug for the other",
			config: ServiceConfig{LFProjectsLegalParentUID: configuredLF},
			setup: func(repo *domainmocks.MockProjectRepository) {
				repo.On("GetProjectUIDFromSlug", mock.Anything, "jdf-llc").Return("", domain.ErrProjectNotFound).Once()
			},
			wantLF: configuredLF,
		},
		{
			name: "slug lookup failure is internal",
			setup: func(repo *domainmocks.MockProjectRepository) {
				repo.On("GetProjectUIDFromSlug", mock.Anything, "lfprojects").Return("", errors.New("kv unavailable")).Once()
			},
			wantErr: domain.ErrInternal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &domainmocks.MockProjectRepository{}
			tt.setup(repo)
			svc := &ProjectsService{ProjectRepository: repo, Config: tt.config}

			lf, jdf, err := svc.designatedLegalParents(context.Background())

			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.wantLF, lf)
				assert.Equal(t, tt.wantJDF, jdf)
			}
			repo.AssertExpectations(t)
		})
	}
}
