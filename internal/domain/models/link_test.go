// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package models

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProjectLink_BuildIndexKey(t *testing.T) {
	// Note: ProjectLink.BuildIndexKey nil-guards the receiver and returns "" for nil,
	// unlike ProjectDocument and ProjectFolder which dereference without a nil check.
	ctx := context.Background()

	tests := []struct {
		name       string
		link       *ProjectLink
		wantDigest string // non-empty pins the exact expected digest; "" used for nil case
		nilInput   bool   // true → expect an empty string (nil-guard branch)
		notEqual   *ProjectLink
	}{
		{
			name:     "nil returns empty string",
			link:     nil,
			nilInput: true,
		},
		{
			name: "pinned SHA-256 of projectUID|uid",
			link: &ProjectLink{ProjectUID: "proj-001", UID: "link-001"},
			// SHA-256("proj-001|link-001") pre-computed and pinned.
			wantDigest: "13a23c5093d49babb8402cf4c82ff8213b1922f26f6e55ba15451c95cb0ae383",
		},
		{
			name:     "different project UIDs produce different keys",
			link:     &ProjectLink{ProjectUID: "proj-001", UID: "link-001"},
			notEqual: &ProjectLink{ProjectUID: "proj-002", UID: "link-001"},
		},
		{
			name:     "different link UIDs produce different keys",
			link:     &ProjectLink{ProjectUID: "proj-001", UID: "link-001"},
			notEqual: &ProjectLink{ProjectUID: "proj-001", UID: "link-002"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := tt.link.BuildIndexKey(ctx)
			if tt.nilInput {
				assert.Empty(t, key)
				return
			}
			// Determinism — same input always produces the same key.
			assert.Equal(t, key, tt.link.BuildIndexKey(ctx), "BuildIndexKey must be deterministic")
			if tt.wantDigest != "" {
				assert.Equal(t, tt.wantDigest, key)
			}
			if tt.notEqual != nil {
				assert.NotEqual(t, key, tt.notEqual.BuildIndexKey(ctx))
			}
		})
	}
}

func TestProjectLink_Tags(t *testing.T) {
	tests := []struct {
		name     string
		link     *ProjectLink
		wantTags []string
	}{
		{
			name:     "nil link returns nil",
			link:     nil,
			wantTags: nil,
		},
		{
			name:     "empty link returns no tags",
			link:     &ProjectLink{},
			wantTags: nil,
		},
		{
			name: "UID produces uid and uid-prefixed tag",
			link: &ProjectLink{UID: "link-001"},
			wantTags: []string{
				"link-001",
				"project_link_uid:link-001",
			},
		},
		{
			name: "projectUID produces project_uid tag",
			link: &ProjectLink{ProjectUID: "proj-001"},
			wantTags: []string{
				"project_uid:proj-001",
			},
		},
		{
			name: "empty folderUID pointer produces no folder_uid tag",
			link: func() *ProjectLink {
				f := ""
				return &ProjectLink{FolderUID: &f}
			}(),
			wantTags: nil,
		},
		{
			name: "folderUID produces folder_uid tag",
			link: func() *ProjectLink {
				f := "folder-001"
				return &ProjectLink{FolderUID: &f}
			}(),
			wantTags: []string{
				"folder_uid:folder-001",
			},
		},
		{
			name: "createdBy username produces uploaded_by tag",
			link: &ProjectLink{CreatedBy: &UserInfo{Username: "alice"}},
			wantTags: []string{
				"uploaded_by:alice",
			},
		},
		{
			name: "all fields produce all expected tags",
			link: func() *ProjectLink {
				f := "folder-001"
				return &ProjectLink{
					UID:        "link-001",
					ProjectUID: "proj-001",
					FolderUID:  &f,
					CreatedBy:  &UserInfo{Username: "alice"},
				}
			}(),
			wantTags: []string{
				"link-001",
				"project_link_uid:link-001",
				"project_uid:proj-001",
				"folder_uid:folder-001",
				"uploaded_by:alice",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantTags, tt.link.Tags())
		})
	}
}

func TestProjectLink_UnmarshalJSON(t *testing.T) {
	created := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		name    string
		input   string
		want    ProjectLink
		wantErr bool
	}{
		{
			name:  "current format keeps audit users",
			input: `{"uid":"l1","project_uid":"p1","name":"Docs","url":"https://example.com","created_by":{"username":"alice"},"updated_by":{"username":"bob"}}`,
			want: ProjectLink{
				UID: "l1", ProjectUID: "p1", Name: "Docs", URL: "https://example.com",
				CreatedBy: &UserInfo{Username: "alice"}, UpdatedBy: &UserInfo{Username: "bob"},
			},
		},
		{
			name:  "legacy created_by_username migrates to created_by and updated_by",
			input: `{"uid":"l1","project_uid":"p1","name":"Docs","url":"https://example.com","created_by_username":"alice"}`,
			want: ProjectLink{
				UID: "l1", ProjectUID: "p1", Name: "Docs", URL: "https://example.com",
				CreatedBy: &UserInfo{Username: "alice"}, UpdatedBy: &UserInfo{Username: "alice"},
			},
		},
		{
			name:  "folder uid and timestamps are preserved",
			input: `{"uid":"l1","project_uid":"p1","folder_uid":"f1","name":"Docs","url":"https://example.com","description":"d","created_at":"2024-01-02T03:04:05Z"}`,
			want: ProjectLink{
				UID: "l1", ProjectUID: "p1", FolderUID: func() *string { s := "f1"; return &s }(),
				Name: "Docs", URL: "https://example.com", Description: "d", CreatedAt: created,
			},
		},
		{
			name:    "invalid json returns error",
			input:   `{"uid":`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got ProjectLink
			err := json.Unmarshal([]byte(tt.input), &got)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestProjectLink_MarshalJSON(t *testing.T) {
	t.Run("nil link marshals to null", func(t *testing.T) {
		var l *ProjectLink
		out, err := json.Marshal(l)
		require.NoError(t, err)
		assert.Equal(t, "null", string(out))
	})

	t.Run("round trip preserves fields and drops legacy key", func(t *testing.T) {
		folder := "f1"
		in := &ProjectLink{
			UID: "l1", ProjectUID: "p1", FolderUID: &folder, Name: "Docs", URL: "https://example.com",
			Description: "d", CreatedBy: &UserInfo{Username: "alice"}, UpdatedBy: &UserInfo{Username: "bob"},
			CreatedAt: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC),
		}
		out, err := json.Marshal(in)
		require.NoError(t, err)
		assert.NotContains(t, string(out), "created_by_username")

		var got ProjectLink
		require.NoError(t, json.Unmarshal(out, &got))
		assert.Equal(t, *in, got)
	})
}

func TestProjectLink_IndexingConfig(t *testing.T) {
	t.Run("nil link returns nil", func(t *testing.T) {
		var l *ProjectLink
		assert.Nil(t, l.IndexingConfig())
	})

	t.Run("populates access, parent and tags from the link", func(t *testing.T) {
		l := &ProjectLink{UID: "l1", ProjectUID: "p1", Name: "Docs"}
		cfg := l.IndexingConfig()
		require.NotNil(t, cfg)
		assert.Equal(t, "l1", cfg.ObjectID)
		assert.Equal(t, "project:p1", cfg.AccessCheckObject)
		assert.Equal(t, "viewer", cfg.AccessCheckRelation)
		assert.Equal(t, "project:p1", cfg.HistoryCheckObject)
		assert.Equal(t, "auditor_guard", cfg.HistoryCheckRelation)
		assert.Equal(t, "Docs", cfg.SortName)
		assert.Equal(t, []string{"project:p1"}, cfg.ParentRefs)
		assert.Equal(t, l.Tags(), cfg.Tags)
	})
}

func TestProjectLink_IndexData(t *testing.T) {
	folder := "f1"
	created := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		name string
		link *ProjectLink
		want ProjectLinkIndexData
	}{
		{name: "nil link", link: nil, want: ProjectLinkIndexData{}},
		{
			name: "copies the record and drops audit user email and invite",
			link: &ProjectLink{
				UID: "l1", ProjectUID: "p1", FolderUID: &folder, Name: "Site", URL: "https://example.com", Description: "d",
				CreatedBy: &UserInfo{Username: "alice", Name: "Alice Example", Email: "alice@example.com", Avatar: "a.png",
					Invite: &InviteInfo{UID: "i1", Email: "alice@example.com"}},
				UpdatedBy: &UserInfo{Username: "bob", Email: "bob@example.com"},
				CreatedAt: created, UpdatedAt: created,
			},
			want: ProjectLinkIndexData{
				UID: "l1", ProjectUID: "p1", FolderUID: &folder, Name: "Site", URL: "https://example.com", Description: "d",
				CreatedBy: &IndexAuditUser{Username: "alice", Name: "Alice Example", Avatar: "a.png"},
				UpdatedBy: &IndexAuditUser{Username: "bob"},
				CreatedAt: created, UpdatedAt: created,
			},
		},
		{
			name: "no audit users",
			link: &ProjectLink{UID: "l1", ProjectUID: "p1", Name: "Site", URL: "https://example.com"},
			want: ProjectLinkIndexData{UID: "l1", ProjectUID: "p1", Name: "Site", URL: "https://example.com"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.link.IndexData()
			assert.Equal(t, tt.want, got)
			out, err := json.Marshal(got)
			require.NoError(t, err)
			assert.NotContains(t, string(out), "email")
			assert.NotContains(t, string(out), "invite")
		})
	}
}
