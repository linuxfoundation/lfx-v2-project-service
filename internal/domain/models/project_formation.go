// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package models

import (
	"fmt"
	"time"

	indexerTypes "github.com/linuxfoundation/lfx-v2-indexer-service/pkg/types"
)

// ProjectFormation is the key-value store representation of a project's formation record.
// It shares its UID with the parent project.
type ProjectFormation struct {
	UID                         string `json:"uid"`
	SoftwareLicense             string `json:"software_license,omitempty"`
	SpecificationLicense        string `json:"specification_license,omitempty"`
	DocumentationLicense        string `json:"documentation_license,omitempty"`
	DataLicense                 string `json:"data_license,omitempty"`
	ContributionAgreementNeeded string `json:"contribution_agreement_needed,omitempty"`
	ContributionAgreementURL    string `json:"contribution_agreement_url,omitempty"`
	GovernanceDocumentURL       string `json:"governance_document_url,omitempty"`
	// HasRepositories is nil when unset, which means the project has repositories.
	HasRepositories *bool      `json:"has_repositories,omitempty"`
	CreatedAt       *time.Time `json:"created_at"`
	UpdatedAt       *time.Time `json:"updated_at"`
}

// Tags generates a consistent set of tags for the project formation record.
// IMPORTANT: If you modify this method, please update the Project Formation Tags documentation in
// docs/indexer-contract.md to ensure consumers understand how to use these tags for searching.
func (p *ProjectFormation) Tags() []string {
	if p == nil {
		return nil
	}

	var tags []string
	if p.UID != "" {
		tags = append(tags, p.UID)
	}

	return tags
}

// IndexingConfig generates an IndexingConfig for indexing this project formation record.
// Note: the record uses the project UID for access checks, not its own UID.
func (p *ProjectFormation) IndexingConfig(projectUID string) *indexerTypes.IndexingConfig {
	if p == nil {
		return nil
	}

	return &indexerTypes.IndexingConfig{
		ObjectID:             p.UID,
		AccessCheckObject:    fmt.Sprintf("project:%s", projectUID),
		AccessCheckRelation:  "auditor_guard",
		HistoryCheckObject:   fmt.Sprintf("project:%s", projectUID),
		HistoryCheckRelation: "owner",
		ParentRefs:           p.ParentRefs(),
		Tags:                 p.Tags(),
	}
}

// Indexed returns the copy of the record that goes into the search index. Search
// filters match exact values and an unset has_repositories means true, so the copy
// carries true; the stored record and the API keep it unset.
func (p *ProjectFormation) Indexed() ProjectFormation {
	if p == nil {
		return ProjectFormation{}
	}

	indexed := *p
	if indexed.HasRepositories == nil {
		hasRepositories := true
		indexed.HasRepositories = &hasRepositories
	}
	return indexed
}

// ParentRefs generates the parent references for the project formation record.
func (p *ProjectFormation) ParentRefs() []string {
	if p == nil || p.UID == "" {
		return nil
	}
	return []string{fmt.Sprintf("project:%s", p.UID)}
}
