// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"strings"

	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/constants"
)

const (
	stageFormationEngaged = "Formation - Engaged"
	stageActive           = "Active"

	entityTypeSeriesLLC            = "series llc"
	entityTypeIncorporatedEntity   = "incorporated entity"
	entityTypeUnofficialSubproject = "unofficial subproject"
	entityTypeInternalAllocation   = "internal allocation"

	fundingSupportedByParent = "Supported by Parent Project"

	// legacyEmptyDate is the placeholder legacy clients send to clear a date.
	legacyEmptyDate = "0001-01-01"

	// lfProjectsSlug and jdfProjectsSlug identify the two designated legal
	// parents of a Series LLC.
	lfProjectsSlug  = "lfprojects"
	jdfProjectsSlug = "jdf-llc"

	// jdfFormalNamePrefix and lfFormalNameSuffix are the formal name formats
	// required by the designated legal parents (compared case-insensitively).
	jdfFormalNamePrefix = "Joint Development Foundation Projects, LLC,"
	lfFormalNameSuffix  = "a Series of LF Projects, LLC"
)

// legalRuleInput is the resulting project record that the legal-entity rules
// are evaluated against.
type legalRuleInput struct {
	Stage                string
	EntityType           string
	EntityName           string
	LegalParentUID       string
	ParentUID            string
	Funding              string
	FormationDate        string
	CharterURL           string
	FormationDocumentURL string
	// ContributionAgreementURL and GovernanceDocumentURL are document links that
	// must be http or https, like the two above.
	ContributionAgreementURL string
	GovernanceDocumentURL    string
	// WaiveCompleteness skips the stage-gated required-field rules. Only project
	// creation sets it, while the temporary LFXV2-1733 import waiver is active.
	WaiveCompleteness bool
}

// clearLegacyEmptyDate treats the legacy empty-date placeholder as a cleared date.
func clearLegacyEmptyDate(date *string) *string {
	if date != nil && strings.TrimSpace(*date) == legacyEmptyDate {
		return nil
	}
	return date
}

func isStageRequiringLegalEntity(stage string) bool {
	return stage == stageFormationEngaged || stage == stageActive || stage == projectStageArchived
}

// normalizeEntityType lowercases the type and treats the "no type" placeholders as empty.
func normalizeEntityType(entityType string) string {
	t := strings.ToLower(strings.TrimSpace(entityType))
	switch t {
	case "none", "nil", "n/a":
		return ""
	}
	return t
}

func isHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}

// designatedLegalParents returns the UIDs of the two designated legal parents.
// A configured UID is used as is, so a slug rename cannot break it; otherwise
// the parent is found by its slug. A designated project that cannot be found
// yields an empty UID.
func (s *ProjectsService) designatedLegalParents(ctx context.Context) (lfUID, jdfUID string, err error) {
	resolve := func(configured, slug string) (string, error) {
		if configured != "" {
			return configured, nil
		}
		uid, err := s.ProjectRepository.GetProjectUIDFromSlug(ctx, slug)
		if err != nil {
			if errors.Is(err, domain.ErrProjectNotFound) {
				return "", nil
			}
			slog.ErrorContext(ctx, "error resolving designated legal parent", constants.ErrKey, err, "slug", slug)
			return "", domain.ErrInternal
		}
		return uid, nil
	}
	if lfUID, err = resolve(s.Config.LFProjectsLegalParentUID, lfProjectsSlug); err != nil {
		return "", "", err
	}
	if jdfUID, err = resolve(s.Config.JDFProjectsLegalParentUID, jdfProjectsSlug); err != nil {
		return "", "", err
	}
	return lfUID, jdfUID, nil
}

// validateLegalRules applies the legal-entity rules shared with the legacy
// project service to the resulting project record.
func (s *ProjectsService) validateLegalRules(ctx context.Context, in legalRuleInput) error {
	entityType := normalizeEntityType(in.EntityType)
	isSeriesLLC := entityType == entityTypeSeriesLLC
	stageRequires := isStageRequiringLegalEntity(in.Stage)
	name := strings.TrimSpace(in.EntityName)

	var lfUID, jdfUID string
	if in.LegalParentUID != "" {
		var err error
		if lfUID, jdfUID, err = s.designatedLegalParents(ctx); err != nil {
			return err
		}
	}
	isLFParent := in.LegalParentUID != "" && in.LegalParentUID == lfUID
	isJDFParent := in.LegalParentUID != "" && in.LegalParentUID == jdfUID

	if err := legalCompletenessRule(in, entityType, isSeriesLLC, stageRequires, name); err != nil {
		if !in.WaiveCompleteness {
			return err
		}
		slog.WarnContext(ctx, "legal entity completeness rule waived for project create (temporary waiver)",
			"rule", err.Error(),
		)
	}

	if (isLFParent || isJDFParent) && !isSeriesLLC {
		return domain.NewRuleViolation("legal_entity_type must be Series LLC when the legal parent is LF Projects, LLC or JDF Projects LLC")
	}
	if isSeriesLLC && !isLFParent && !isJDFParent {
		return domain.NewRuleViolation("legal_parent_uid must be LF Projects, LLC or JDF Projects LLC when legal_entity_type is Series LLC")
	}
	if in.Funding == fundingSupportedByParent && in.ParentUID == "" {
		return domain.NewRuleViolation("parent_uid is required when funding is Supported by Parent Project")
	}

	lowerName := strings.ToLower(name)
	if name != "" && isLFParent && !strings.HasSuffix(lowerName, strings.ToLower(lfFormalNameSuffix)) {
		return domain.NewRuleViolation("legal_entity_name must end with \"" + lfFormalNameSuffix + "\" when the legal parent is LF Projects, LLC")
	}
	if name != "" && isJDFParent && !strings.HasPrefix(lowerName, strings.ToLower(jdfFormalNamePrefix)) {
		return domain.NewRuleViolation("legal_entity_name must start with \"" + jdfFormalNamePrefix + "\" when the legal parent is JDF Projects LLC")
	}

	if in.CharterURL != "" && !isHTTPURL(in.CharterURL) {
		return domain.NewRuleViolation("charter_url must be an http or https URL")
	}
	if in.FormationDocumentURL != "" && !isHTTPURL(in.FormationDocumentURL) {
		return domain.NewRuleViolation("entity_formation_document_url must be an http or https URL")
	}
	if in.ContributionAgreementURL != "" && !isHTTPURL(in.ContributionAgreementURL) {
		return domain.NewRuleViolation("contribution_agreement_url must be an http or https URL")
	}
	if in.GovernanceDocumentURL != "" && !isHTTPURL(in.GovernanceDocumentURL) {
		return domain.NewRuleViolation("governance_document_url must be an http or https URL")
	}

	return nil
}

// legalCompletenessRule returns the first stage-gated required-field rule the
// record breaks.
func legalCompletenessRule(in legalRuleInput, entityType string, isSeriesLLC, stageRequires bool, name string) error {
	typeDefined := entityType != ""
	if stageRequires && !typeDefined {
		return domain.NewRuleViolation("legal_entity_type is required when the project stage is Formation - Engaged, Active or Archived")
	}

	needsParents := stageRequires && typeDefined &&
		entityType != entityTypeUnofficialSubproject &&
		entityType != entityTypeInternalAllocation &&
		entityType != entityTypeIncorporatedEntity
	if needsParents && in.LegalParentUID == "" {
		return domain.NewRuleViolation("legal_parent_uid is required for this legal entity type when the project stage is Formation - Engaged, Active or Archived")
	}
	if needsParents && in.ParentUID == "" {
		return domain.NewRuleViolation("parent_uid is required for this legal entity type when the project stage is Formation - Engaged, Active or Archived")
	}

	activeOrArchived := in.Stage == stageActive || in.Stage == projectStageArchived
	needsFormalFields := activeOrArchived && typeDefined &&
		entityType != entityTypeUnofficialSubproject &&
		entityType != entityTypeInternalAllocation &&
		!isSeriesLLC
	if needsFormalFields && name == "" {
		return domain.NewRuleViolation("legal_entity_name is required for this legal entity type when the project stage is Active or Archived")
	}
	if needsFormalFields && in.FormationDate == "" {
		return domain.NewRuleViolation("formation_date is required for this legal entity type when the project stage is Active or Archived")
	}
	return nil
}
