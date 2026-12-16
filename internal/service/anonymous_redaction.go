// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"

	projsvc "github.com/linuxfoundation/lfx-v2-project-service/api/project/v1/gen/project_service"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/constants"
)

// isAnonymous reports whether the request was made by the anonymous principal.
func isAnonymous(ctx context.Context) bool {
	principal, _ := ctx.Value(constants.PrincipalContextID).(string)
	return principal == constants.AnonymousPrincipal
}

// redactProjectBaseForAnonymous clears the project base fields withheld from
// anonymous callers. Authenticated callers get the whole project. Keep the
// field list in sync with the query service's anonymous redaction of
// "project" resources.
func redactProjectBaseForAnonymous(p *projsvc.ProjectBase) {
	if p == nil {
		return
	}
	p.AutojoinEnabled = nil
	p.ContactEmail = nil
	p.ContributionAgreementNeeded = nil
	p.ContributionAgreementURL = nil
	p.CreatedAt = nil
	p.DataLicense = nil
	p.DocumentationLicense = nil
	p.EntityDissolutionDate = nil
	p.EntityFormationDocumentURL = nil
	p.FormationDate = nil
	p.Funding = nil
	p.FundingModel = nil
	p.GovernanceDocumentURL = nil
	p.HasRepositories = nil
	p.IsFoundation = nil
	p.LegalEntityName = nil
	p.LegalEntityType = nil
	p.LegalParentUID = nil
	p.SoftwareLicense = nil
	p.SpecificationLicense = nil
	p.UpdatedAt = nil
}

// redactProjectFullForAnonymous clears the same base fields as
// redactProjectBaseForAnonymous on a full project.
func redactProjectFullForAnonymous(p *projsvc.ProjectFull) {
	if p == nil {
		return
	}
	p.AutojoinEnabled = nil
	p.ContactEmail = nil
	p.ContributionAgreementNeeded = nil
	p.ContributionAgreementURL = nil
	p.CreatedAt = nil
	p.DataLicense = nil
	p.DocumentationLicense = nil
	p.EntityDissolutionDate = nil
	p.EntityFormationDocumentURL = nil
	p.FormationDate = nil
	p.Funding = nil
	p.FundingModel = nil
	p.GovernanceDocumentURL = nil
	p.HasRepositories = nil
	p.IsFoundation = nil
	p.LegalEntityName = nil
	p.LegalEntityType = nil
	p.LegalParentUID = nil
	p.SoftwareLicense = nil
	p.SpecificationLicense = nil
	p.UpdatedAt = nil
}
