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

func TestProjectFolder_BuildIndexKey(t *testing.T) {
	// Note: BuildIndexKey dereferences the receiver without a nil check; calling it
	// on a nil *ProjectFolder panics by design (same as the standard library's
	// behaviour for value-receiver methods on zero-value structs).
	ctx := context.Background()

	tests := []struct {
		name       string
		folder     *ProjectFolder
		wantDigest string // non-empty pins the exact expected digest
		notEqual   *ProjectFolder
	}{
		{
			name:   "pinned SHA-256 of projectUID|name",
			folder: &ProjectFolder{ProjectUID: "proj-001", Name: "Meeting Notes"},
			// SHA-256("proj-001|Meeting Notes") pre-computed and pinned.
			wantDigest: "9ea1819bc013cd079e9f90e269a26126f39dca10f36477bddca7e728982756d2",
		},
		{
			name:     "different project UIDs produce different keys",
			folder:   &ProjectFolder{ProjectUID: "proj-001", Name: "Meeting Notes"},
			notEqual: &ProjectFolder{ProjectUID: "proj-002", Name: "Meeting Notes"},
		},
		{
			name:     "different names produce different keys",
			folder:   &ProjectFolder{ProjectUID: "proj-001", Name: "Meeting Notes"},
			notEqual: &ProjectFolder{ProjectUID: "proj-001", Name: "Design Docs"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := tt.folder.BuildIndexKey(ctx)
			// Determinism — same input always produces the same key.
			assert.Equal(t, key, tt.folder.BuildIndexKey(ctx), "BuildIndexKey must be deterministic")
			if tt.wantDigest != "" {
				assert.Equal(t, tt.wantDigest, key)
			}
			if tt.notEqual != nil {
				assert.NotEqual(t, key, tt.notEqual.BuildIndexKey(ctx))
			}
		})
	}
}

func TestProjectFolder_Tags(t *testing.T) {
	tests := []struct {
		name     string
		folder   *ProjectFolder
		wantTags []string
	}{
		{
			name:     "nil folder returns nil",
			folder:   nil,
			wantTags: nil,
		},
		{
			name:     "empty folder returns no tags",
			folder:   &ProjectFolder{},
			wantTags: nil,
		},
		{
			name:   "UID produces uid and uid-prefixed tag",
			folder: &ProjectFolder{UID: "folder-001"},
			wantTags: []string{
				"folder-001",
				"project_folder_uid:folder-001",
			},
		},
		{
			name:   "projectUID produces project_uid tag",
			folder: &ProjectFolder{ProjectUID: "proj-001"},
			wantTags: []string{
				"project_uid:proj-001",
			},
		},
		{
			name:   "createdBy username produces uploaded_by tag",
			folder: &ProjectFolder{CreatedBy: &UserInfo{Username: "alice"}},
			wantTags: []string{
				"uploaded_by:alice",
			},
		},
		{
			name: "all fields produce all expected tags",
			folder: &ProjectFolder{
				UID:        "folder-001",
				ProjectUID: "proj-001",
				CreatedBy:  &UserInfo{Username: "alice"},
			},
			wantTags: []string{
				"folder-001",
				"project_folder_uid:folder-001",
				"project_uid:proj-001",
				"uploaded_by:alice",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantTags, tt.folder.Tags())
		})
	}
}

func TestProjectFolder_UnmarshalJSON(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    ProjectFolder
		wantErr bool
	}{
		{
			name:  "current format keeps audit users",
			input: `{"uid":"f1","project_uid":"p1","name":"Reports","created_by":{"username":"alice"},"updated_by":{"username":"bob"}}`,
			want: ProjectFolder{
				UID: "f1", ProjectUID: "p1", Name: "Reports",
				CreatedBy: &UserInfo{Username: "alice"}, UpdatedBy: &UserInfo{Username: "bob"},
			},
		},
		{
			name:  "legacy created_by_username migrates to created_by and updated_by",
			input: `{"uid":"f1","project_uid":"p1","name":"Reports","created_by_username":"alice"}`,
			want: ProjectFolder{
				UID: "f1", ProjectUID: "p1", Name: "Reports",
				CreatedBy: &UserInfo{Username: "alice"}, UpdatedBy: &UserInfo{Username: "alice"},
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
			var got ProjectFolder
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

func TestProjectFolder_MarshalJSON(t *testing.T) {
	t.Run("nil folder marshals to null", func(t *testing.T) {
		var f *ProjectFolder
		out, err := json.Marshal(f)
		require.NoError(t, err)
		assert.Equal(t, "null", string(out))
	})

	t.Run("round trip preserves fields and drops legacy key", func(t *testing.T) {
		in := &ProjectFolder{
			UID: "f1", ProjectUID: "p1", Name: "Reports",
			CreatedBy: &UserInfo{Username: "alice"}, UpdatedBy: &UserInfo{Username: "bob"},
			CreatedAt: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC),
		}
		out, err := json.Marshal(in)
		require.NoError(t, err)
		assert.NotContains(t, string(out), "created_by_username")

		var got ProjectFolder
		require.NoError(t, json.Unmarshal(out, &got))
		assert.Equal(t, *in, got)
	})
}

func TestProjectFolder_IndexingConfig(t *testing.T) {
	t.Run("nil folder returns nil", func(t *testing.T) {
		var f *ProjectFolder
		assert.Nil(t, f.IndexingConfig())
	})

	t.Run("populates access, parent and tags from the folder", func(t *testing.T) {
		f := &ProjectFolder{UID: "f1", ProjectUID: "p1", Name: "Reports"}
		cfg := f.IndexingConfig()
		require.NotNil(t, cfg)
		assert.Equal(t, "f1", cfg.ObjectID)
		assert.Equal(t, "project:p1", cfg.AccessCheckObject)
		assert.Equal(t, "viewer", cfg.AccessCheckRelation)
		assert.Equal(t, "project:p1", cfg.HistoryCheckObject)
		assert.Equal(t, "auditor_guard", cfg.HistoryCheckRelation)
		assert.Equal(t, "Reports", cfg.SortName)
		assert.Equal(t, []string{"project:p1"}, cfg.ParentRefs)
		assert.Equal(t, f.Tags(), cfg.Tags)
	})
}

func TestProjectFolder_IndexData(t *testing.T) {
	created := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		name   string
		folder *ProjectFolder
		want   ProjectFolderIndexData
	}{
		{name: "nil folder", folder: nil, want: ProjectFolderIndexData{}},
		{
			name: "copies the record and drops audit user email and invite",
			folder: &ProjectFolder{
				UID: "f1", ProjectUID: "p1", Name: "Board",
				CreatedBy: &UserInfo{Username: "alice", Name: "Alice Example", Email: "alice@example.com", Avatar: "a.png",
					Invite: &InviteInfo{UID: "i1", Email: "alice@example.com"}},
				UpdatedBy: &UserInfo{Username: "bob", Email: "bob@example.com"},
				CreatedAt: created, UpdatedAt: created,
			},
			want: ProjectFolderIndexData{
				UID: "f1", ProjectUID: "p1", Name: "Board",
				CreatedBy: &IndexAuditUser{Username: "alice", Name: "Alice Example", Avatar: "a.png"},
				UpdatedBy: &IndexAuditUser{Username: "bob"},
				CreatedAt: created, UpdatedAt: created,
			},
		},
		{
			name:   "no audit users",
			folder: &ProjectFolder{UID: "f1", ProjectUID: "p1", Name: "Board"},
			want:   ProjectFolderIndexData{UID: "f1", ProjectUID: "p1", Name: "Board"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.folder.IndexData()
			assert.Equal(t, tt.want, got)
			out, err := json.Marshal(got)
			require.NoError(t, err)
			assert.NotContains(t, string(out), "email")
			assert.NotContains(t, string(out), "invite")
		})
	}
}
