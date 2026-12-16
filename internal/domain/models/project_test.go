// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package models

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProjectBaseTags(t *testing.T) {
	tests := []struct {
		name     string
		project  *ProjectBase
		expected []string
	}{
		{
			name:     "nil project",
			project:  nil,
			expected: nil,
		},
		{
			name:     "empty project",
			project:  &ProjectBase{},
			expected: nil,
		},
		{
			name: "project with UID only",
			project: &ProjectBase{
				UID: "project-123",
			},
			expected: nil,
		},
		{
			name: "project with Slug only",
			project: &ProjectBase{
				Slug: "test-project",
			},
			expected: []string{
				"project_slug:test-project",
			},
		},
		{
			name: "project with Name only",
			project: &ProjectBase{
				Name: "Test Project",
			},
			expected: nil,
		},
		{
			name: "project with Description only",
			project: &ProjectBase{
				Description: "This is a test project",
			},
			expected: nil,
		},
		{
			name: "project with all tag fields",
			project: &ProjectBase{
				UID:         "project-123",
				Slug:        "test-project",
				Name:        "Test Project",
				Description: "This is a test project",
				ParentUID:   "parent-456",
			},
			expected: []string{
				"project_slug:test-project",
			},
		},
		{
			name: "project with ParentUID",
			project: &ProjectBase{
				UID:       "project-123",
				ParentUID: "parent-456",
			},
			expected: nil,
		},
		{
			name: "project with all fields including non-tag fields",
			project: &ProjectBase{
				UID:                        "project-123",
				Slug:                       "test-project",
				Name:                       "Test Project",
				Description:                "This is a test project",
				Public:                     true,
				ParentUID:                  "parent-456",
				Stage:                      "incubating",
				Category:                   "software",
				LegalEntityType:            "foundation",
				LegalEntityName:            "Test Foundation",
				LegalParentUID:             "legal-789",
				FundingModel:               []string{"membership", "donation"},
				EntityFormationDocumentURL: "https://example.com/docs",
				AutojoinEnabled:            true,
				CharterURL:                 "https://example.com/charter",
				LogoURL:                    "https://example.com/logo.png",
				WebsiteURL:                 "https://example.com",
				RepositoryURL:              "https://github.com/example/repo",
			},
			expected: []string{
				"project_slug:test-project",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tags := tt.project.Tags()
			// Check length first
			assert.Equal(t, len(tt.expected), len(tags), "Tag count mismatch")

			// Check each expected tag is present in the result
			for _, expectedTag := range tt.expected {
				assert.Contains(t, tags, expectedTag, "Expected tag %s not found", expectedTag)
			}

			// Check each result tag is present in the expected list
			for _, resultTag := range tags {
				assert.Contains(t, tt.expected, resultTag, "Unexpected tag %s found", resultTag)
			}
		})
	}
}

func TestProjectSettingsTags(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name     string
		settings *ProjectSettings
		expected []string
	}{
		{
			name:     "nil settings",
			settings: nil,
			expected: nil,
		},
		{
			name:     "empty settings",
			settings: &ProjectSettings{},
			expected: nil,
		},
		{
			name: "settings with UID only",
			settings: &ProjectSettings{
				UID: "settings-123",
			},
			expected: []string{"settings-123"},
		},
		{
			name: "settings with MissionStatement only",
			settings: &ProjectSettings{
				MissionStatement: "Our mission is to test",
			},
			expected: []string{"Our mission is to test"},
		},
		{
			name: "settings with all tag fields",
			settings: &ProjectSettings{
				UID:              "settings-123",
				MissionStatement: "Our mission is to test",
			},
			expected: []string{"settings-123", "Our mission is to test"},
		},
		{
			name: "settings with all fields including non-tag fields",
			settings: &ProjectSettings{
				UID:              "settings-123",
				MissionStatement: "Our mission is to test",
				AnnouncementDate: &now,
				Auditors: []UserInfo{
					{Name: "Auditor One", Email: "auditor1@example.com", Username: "auditor1", Avatar: "https://example.com/avatar1.jpg"},
					{Name: "Auditor Two", Email: "auditor2@example.com", Username: "auditor2", Avatar: "https://example.com/avatar2.jpg"},
				},
				Writers: []UserInfo{
					{Name: "Writer One", Email: "writer1@example.com", Username: "writer1", Avatar: "https://example.com/avatar3.jpg"},
					{Name: "Writer Two", Email: "writer2@example.com", Username: "writer2", Avatar: "https://example.com/avatar4.jpg"},
				},
				MeetingCoordinators: []UserInfo{
					{Name: "Coordinator One", Email: "coordinator1@example.com", Username: "coordinator1", Avatar: "https://example.com/avatar5.jpg"},
				},
				CreatedAt: &now,
				UpdatedAt: &now,
			},
			expected: []string{"settings-123", "Our mission is to test"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tags := tt.settings.Tags()
			assert.Equal(t, tt.expected, tags)
		})
	}
}

func TestProjectBase_IndexingConfig(t *testing.T) {
	t.Run("nil project returns nil", func(t *testing.T) {
		var p *ProjectBase
		assert.Nil(t, p.IndexingConfig())
	})

	t.Run("populates concrete values", func(t *testing.T) {
		p := &ProjectBase{UID: "proj-1", Public: true, Name: "Test Project", Slug: "test-project", Description: "desc", ParentUID: "parent-1"}
		cfg := p.IndexingConfig()
		require.NotNil(t, cfg)
		assert.Equal(t, "proj-1", cfg.ObjectID)
		require.NotNil(t, cfg.Public)
		assert.True(t, *cfg.Public)
		assert.Equal(t, "project:proj-1", cfg.AccessCheckObject)
		assert.Equal(t, "viewer", cfg.AccessCheckRelation)
		assert.Equal(t, "project:proj-1", cfg.HistoryCheckObject)
		assert.Equal(t, "writer_guard", cfg.HistoryCheckRelation)
		assert.Equal(t, "Test Project", cfg.SortName)
		assert.Equal(t, []string{"Test Project", "test-project"}, cfg.NameAndAliases)
		assert.Equal(t, []string{"project:parent-1"}, cfg.ParentRefs)
		assert.Equal(t, "Test Project test-project desc", cfg.Fulltext)
		assert.Equal(t, []string{"project_slug:test-project"}, cfg.Tags)
	})

	// User text is sent as-is, never as a template.
	t.Run("template-shaped user text is sent literally", func(t *testing.T) {
		p := &ProjectBase{UID: "proj-1", Name: "Acme {{ uid.x }}", Description: `C\{{ x }}`}
		cfg := p.IndexingConfig()
		require.NotNil(t, cfg)
		assert.Equal(t, "proj-1", cfg.ObjectID)
		assert.Equal(t, "Acme {{ uid.x }}", cfg.SortName)
		assert.Equal(t, []string{"Acme {{ uid.x }}"}, cfg.NameAndAliases)
		assert.Equal(t, `Acme {{ uid.x }} C\{{ x }}`, cfg.Fulltext)
	})
}

func TestProjectBase_ParentRefs(t *testing.T) {
	tests := []struct {
		name string
		obj  *ProjectBase
		want []string
	}{
		{name: "nil project", obj: nil, want: nil},
		{name: "no parent", obj: &ProjectBase{}, want: nil},
		{name: "parent set", obj: &ProjectBase{ParentUID: "parent-1"}, want: []string{"project:parent-1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.obj.ParentRefs())
		})
	}
}

func TestProjectBase_NameAndAliases(t *testing.T) {
	tests := []struct {
		name    string
		project *ProjectBase
		want    []string
	}{
		{name: "nil project", project: nil, want: nil},
		{name: "empty project", project: &ProjectBase{}, want: nil},
		{name: "name only", project: &ProjectBase{Name: "Test Project"}, want: []string{"Test Project"}},
		{name: "slug only", project: &ProjectBase{Slug: "test-project"}, want: []string{"test-project"}},
		{name: "name and slug", project: &ProjectBase{Name: "Test Project", Slug: "test-project"}, want: []string{"Test Project", "test-project"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.project.NameAndAliases())
		})
	}
}

func TestProjectBase_Fulltext(t *testing.T) {
	tests := []struct {
		name    string
		project *ProjectBase
		want    string
	}{
		{name: "nil project", project: nil, want: ""},
		{name: "empty project", project: &ProjectBase{}, want: ""},
		{name: "name only", project: &ProjectBase{Name: "Test Project"}, want: "Test Project"},
		{name: "slug only", project: &ProjectBase{Slug: "test-project"}, want: "test-project"},
		{name: "description only", project: &ProjectBase{Description: "desc"}, want: "desc"},
		{name: "all fields", project: &ProjectBase{Name: "Test Project", Slug: "test-project", Description: "desc"}, want: "Test Project test-project desc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.project.Fulltext())
		})
	}
}

func TestProjectSettings_ParentRefs(t *testing.T) {
	tests := []struct {
		name string
		obj  *ProjectSettings
		want []string
	}{
		{name: "nil settings", obj: nil, want: nil},
		{name: "no uid", obj: &ProjectSettings{}, want: nil},
		{name: "uid set", obj: &ProjectSettings{UID: "p1"}, want: []string{"project:p1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.obj.ParentRefs())
		})
	}
}

func TestProjectSettings_IndexingConfig(t *testing.T) {
	t.Run("nil settings returns nil", func(t *testing.T) {
		var p *ProjectSettings
		assert.Nil(t, p.IndexingConfig("p1"))
	})

	t.Run("access checks use the project uid, not the settings uid", func(t *testing.T) {
		p := &ProjectSettings{UID: "settings-1", MissionStatement: "m"}
		cfg := p.IndexingConfig("p1")
		require.NotNil(t, cfg)
		assert.Equal(t, "settings-1", cfg.ObjectID)
		assert.Equal(t, "project:p1", cfg.AccessCheckObject)
		assert.Equal(t, "auditor_guard", cfg.AccessCheckRelation)
		assert.Equal(t, "project:p1", cfg.HistoryCheckObject)
		assert.Equal(t, "writer_guard", cfg.HistoryCheckRelation)
		assert.Equal(t, []string{"project:settings-1"}, cfg.ParentRefs)
		assert.Equal(t, []string{"settings-1", "m"}, cfg.Tags)
	})

	// User text is sent as-is, never as a template.
	t.Run("template-shaped user text is sent literally", func(t *testing.T) {
		p := &ProjectSettings{UID: "s-1", MissionStatement: "Our {{ uid }} mission"}
		cfg := p.IndexingConfig("p1")
		require.NotNil(t, cfg)
		assert.Equal(t, []string{"s-1", "Our {{ uid }} mission"}, cfg.Tags)
	})
}

func TestProjectBase_LicenseAndAgreementJSON(t *testing.T) {
	noRepos := false
	withFields, err := json.Marshal(&ProjectBase{
		SoftwareLicense:             "Apache-2.0",
		SpecificationLicense:        "Not Applicable",
		DocumentationLicense:        "CC-BY-4.0",
		DataLicense:                 "ODbL-1.0",
		ContributionAgreementNeeded: "Not Defined",
		ContributionAgreementURL:    "https://example.com/agreement.pdf",
		GovernanceDocumentURL:       "https://example.com/governance.pdf",
		HasRepositories:             &noRepos,
	})
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(withFields, &got))
	assert.Equal(t, "Apache-2.0", got["software_license"])
	assert.Equal(t, "Not Applicable", got["specification_license"])
	assert.Equal(t, "CC-BY-4.0", got["documentation_license"])
	assert.Equal(t, "ODbL-1.0", got["data_license"])
	assert.Equal(t, "Not Defined", got["contribution_agreement_needed"])
	assert.Equal(t, "https://example.com/agreement.pdf", got["contribution_agreement_url"])
	assert.Equal(t, "https://example.com/governance.pdf", got["governance_document_url"])
	assert.Equal(t, false, got["has_repositories"], "an explicit false is kept, it differs from unset")

	unset, err := json.Marshal(&ProjectBase{})
	require.NoError(t, err)
	var gotUnset map[string]any
	require.NoError(t, json.Unmarshal(unset, &gotUnset))
	assert.NotContains(t, gotUnset, "has_repositories", "unset means the project has repositories, so the key is omitted")

	var roundTrip ProjectBase
	require.NoError(t, json.Unmarshal(withFields, &roundTrip))
	require.NotNil(t, roundTrip.HasRepositories)
	assert.False(t, *roundTrip.HasRepositories)
	assert.Equal(t, "Not Defined", roundTrip.ContributionAgreementNeeded)
}
