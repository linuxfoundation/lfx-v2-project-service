// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"testing"
	"time"

	projsvc "github.com/linuxfoundation/lfx-v2-project-service/api/project/v1/gen/project_service"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain/models"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/constants"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/misc"
	"github.com/stretchr/testify/assert"
)

// anonymousRedactionTestProject returns a project with every field that is
// redacted for anonymous callers populated.
func anonymousRedactionTestProject() *models.ProjectBase {
	ts := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return &models.ProjectBase{
		UID:                         "00000000-0000-0000-0000-000000000001",
		Slug:                        "example-foundation",
		Name:                        "Example Foundation",
		Description:                 "An example project",
		Public:                      true,
		IsFoundation:                true,
		Stage:                       "Active",
		LegalEntityType:             "Subsidiary",
		LegalEntityName:             "Example Foundation Inc.",
		LegalParentUID:              "00000000-0000-0000-0000-000000000002",
		Funding:                     "Funded",
		FundingModel:                []string{"Membership"},
		EntityDissolutionDate:       &ts,
		EntityFormationDocumentURL:  "https://example.com/formation.pdf",
		FormationDate:               &ts,
		AutojoinEnabled:             true,
		SoftwareLicense:             "Apache-2.0",
		SpecificationLicense:        "Community Specification License 1.0",
		DocumentationLicense:        "CC-BY-4.0",
		DataLicense:                 "CDLA-Permissive-2.0",
		ContributionAgreementNeeded: "Yes",
		ContributionAgreementURL:    "https://example.com/agreement.pdf",
		GovernanceDocumentURL:       "https://example.com/governance.pdf",
		HasRepositories:             misc.BoolPtr(false),
		WebsiteURL:                  "https://example.com",
		ContactEmail:                "contact@example.com",
		CreatedAt:                   &ts,
		UpdatedAt:                   &ts,
	}
}

// restrictedProjectFields returns the anonymously redacted fields of a
// project, keyed by their JSON name, as "is the field set".
func restrictedProjectFields(p *projsvc.ProjectBase) map[string]bool {
	return map[string]bool{
		"autojoin_enabled":              p.AutojoinEnabled != nil,
		"contact_email":                 p.ContactEmail != nil,
		"contribution_agreement_needed": p.ContributionAgreementNeeded != nil,
		"contribution_agreement_url":    p.ContributionAgreementURL != nil,
		"created_at":                    p.CreatedAt != nil,
		"data_license":                  p.DataLicense != nil,
		"documentation_license":         p.DocumentationLicense != nil,
		"entity_dissolution_date":       p.EntityDissolutionDate != nil,
		"entity_formation_document_url": p.EntityFormationDocumentURL != nil,
		"formation_date":                p.FormationDate != nil,
		"funding":                       p.Funding != nil,
		"funding_model":                 p.FundingModel != nil,
		"governance_document_url":       p.GovernanceDocumentURL != nil,
		"has_repositories":              p.HasRepositories != nil,
		"is_foundation":                 p.IsFoundation != nil,
		"legal_entity_name":             p.LegalEntityName != nil,
		"legal_entity_type":             p.LegalEntityType != nil,
		"legal_parent_uid":              p.LegalParentUID != nil,
		"software_license":              p.SoftwareLicense != nil,
		"specification_license":         p.SpecificationLicense != nil,
		"updated_at":                    p.UpdatedAt != nil,
	}
}

func assertProjectBaseRedacted(t *testing.T, p *projsvc.ProjectBase, redacted bool) {
	t.Helper()
	if assert.NotNil(t, p) {
		assert.Equal(t, "00000000-0000-0000-0000-000000000001", *p.UID, "uid is never redacted")
		assert.Equal(t, "example-foundation", *p.Slug)
		assert.Equal(t, "https://example.com", *p.WebsiteURL)
		for field, set := range restrictedProjectFields(p) {
			assert.Equal(t, !redacted, set, "field %s", field)
		}
	}
}

func assertProjectFullRedacted(t *testing.T, p *projsvc.ProjectFull, redacted bool) {
	t.Helper()
	if assert.NotNil(t, p) {
		assertProjectBaseRedacted(t, &projsvc.ProjectBase{
			UID:                         p.UID,
			Slug:                        p.Slug,
			WebsiteURL:                  p.WebsiteURL,
			AutojoinEnabled:             p.AutojoinEnabled,
			ContactEmail:                p.ContactEmail,
			ContributionAgreementNeeded: p.ContributionAgreementNeeded,
			ContributionAgreementURL:    p.ContributionAgreementURL,
			CreatedAt:                   p.CreatedAt,
			DataLicense:                 p.DataLicense,
			DocumentationLicense:        p.DocumentationLicense,
			EntityDissolutionDate:       p.EntityDissolutionDate,
			EntityFormationDocumentURL:  p.EntityFormationDocumentURL,
			FormationDate:               p.FormationDate,
			Funding:                     p.Funding,
			FundingModel:                p.FundingModel,
			GovernanceDocumentURL:       p.GovernanceDocumentURL,
			HasRepositories:             p.HasRepositories,
			IsFoundation:                p.IsFoundation,
			LegalEntityName:             p.LegalEntityName,
			LegalEntityType:             p.LegalEntityType,
			LegalParentUID:              p.LegalParentUID,
			SoftwareLicense:             p.SoftwareLicense,
			SpecificationLicense:        p.SpecificationLicense,
			UpdatedAt:                   p.UpdatedAt,
		}, redacted)
	}
}

func TestIsAnonymous(t *testing.T) {
	tests := []struct {
		name string
		ctx  context.Context
		want bool
	}{
		{name: "anonymous principal", ctx: context.WithValue(context.Background(), constants.PrincipalContextID, constants.AnonymousPrincipal), want: true},
		{name: "authenticated principal", ctx: context.WithValue(context.Background(), constants.PrincipalContextID, "test-user")},
		{name: "no principal", ctx: context.Background()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isAnonymous(tt.ctx))
		})
	}
}

func TestRedactProjectBaseForAnonymous(t *testing.T) {
	project := ConvertToServiceProjectBase(anonymousRedactionTestProject())
	assertProjectBaseRedacted(t, project, false)

	redactProjectBaseForAnonymous(project)
	assertProjectBaseRedacted(t, project, true)
	assert.Equal(t, "Example Foundation", *project.Name)
	assert.Equal(t, "An example project", *project.Description)
	assert.True(t, *project.Public)
	assert.Equal(t, "Active", *project.Stage)

	assert.NotPanics(t, func() { redactProjectBaseForAnonymous(nil) })
}

func TestRedactProjectFullForAnonymous(t *testing.T) {
	project := ConvertToProjectFull(anonymousRedactionTestProject(), nil)
	assertProjectFullRedacted(t, project, false)

	redactProjectFullForAnonymous(project)
	assertProjectFullRedacted(t, project, true)
	assert.Equal(t, "Example Foundation", *project.Name)

	assert.NotPanics(t, func() { redactProjectFullForAnonymous(nil) })
}
