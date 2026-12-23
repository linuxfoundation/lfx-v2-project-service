// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package models

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	indexerTypes "github.com/linuxfoundation/lfx-v2-indexer-service/pkg/types"
)

// ProjectFolder represents an organizational folder for project links and documents.
type ProjectFolder struct {
	UID        string    `json:"uid"`
	ProjectUID string    `json:"project_uid"`
	Name       string    `json:"name"`
	CreatedBy  *UserInfo `json:"created_by,omitempty"`
	UpdatedBy  *UserInfo `json:"updated_by,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type projectFolderJSON struct {
	UID               string    `json:"uid"`
	ProjectUID        string    `json:"project_uid"`
	Name              string    `json:"name"`
	CreatedBy         *UserInfo `json:"created_by,omitempty"`
	UpdatedBy         *UserInfo `json:"updated_by,omitempty"`
	CreatedByUsername string    `json:"created_by_username,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func (f *ProjectFolder) UnmarshalJSON(data []byte) error {
	var raw projectFolderJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	f.UID = raw.UID
	f.ProjectUID = raw.ProjectUID
	f.Name = raw.Name
	f.CreatedBy = raw.CreatedBy
	f.UpdatedBy = raw.UpdatedBy
	f.CreatedAt = raw.CreatedAt
	f.UpdatedAt = raw.UpdatedAt
	f.CreatedBy, f.UpdatedBy = NormalizeLegacyAuditUsers(f.CreatedBy, f.UpdatedBy, raw.CreatedByUsername, "")
	return nil
}

func (f *ProjectFolder) MarshalJSON() ([]byte, error) {
	if f == nil {
		return []byte("null"), nil
	}
	return json.Marshal(&projectFolderJSON{
		UID:        f.UID,
		ProjectUID: f.ProjectUID,
		Name:       f.Name,
		CreatedBy:  f.CreatedBy,
		UpdatedBy:  f.UpdatedBy,
		CreatedAt:  f.CreatedAt,
		UpdatedAt:  f.UpdatedAt,
	})
}

// BuildIndexKey returns a SHA-256 hash of projectUID|name for uniqueness enforcement.
func (f *ProjectFolder) BuildIndexKey(_ context.Context) string {
	data := fmt.Sprintf("%s|%s", f.ProjectUID, f.Name)
	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:])
}

// ProjectFolderIndexData is the data object published on lfx.index.project_folder.
// It mirrors ProjectFolder but carries IndexAuditUser for created_by/updated_by, so
// no email reaches a record readable at the viewer relation.
type ProjectFolderIndexData struct {
	UID        string          `json:"uid"`
	ProjectUID string          `json:"project_uid"`
	Name       string          `json:"name"`
	CreatedBy  *IndexAuditUser `json:"created_by,omitempty"`
	UpdatedBy  *IndexAuditUser `json:"updated_by,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

// IndexData returns the data object to publish to the indexer for the project folder.
func (f *ProjectFolder) IndexData() ProjectFolderIndexData {
	if f == nil {
		return ProjectFolderIndexData{}
	}
	return ProjectFolderIndexData{
		UID:        f.UID,
		ProjectUID: f.ProjectUID,
		Name:       f.Name,
		CreatedBy:  NewIndexAuditUser(f.CreatedBy),
		UpdatedBy:  NewIndexAuditUser(f.UpdatedBy),
		CreatedAt:  f.CreatedAt,
		UpdatedAt:  f.UpdatedAt,
	}
}

// IndexingConfig returns indexing configuration for the project folder.
func (f *ProjectFolder) IndexingConfig() *indexerTypes.IndexingConfig {
	if f == nil {
		return nil
	}
	return &indexerTypes.IndexingConfig{
		ObjectID:             f.UID,
		AccessCheckObject:    fmt.Sprintf("project:%s", f.ProjectUID),
		AccessCheckRelation:  "viewer",
		HistoryCheckObject:   fmt.Sprintf("project:%s", f.ProjectUID),
		HistoryCheckRelation: "auditor_guard",
		SortName:             f.Name,
		ParentRefs:           []string{fmt.Sprintf("project:%s", f.ProjectUID)},
		Tags:                 f.Tags(),
	}
}

// Tags generates a consistent set of tags for the project folder.
func (f *ProjectFolder) Tags() []string {
	if f == nil {
		return nil
	}

	var tags []string

	if f.UID != "" {
		tags = append(tags, f.UID)
		tags = append(tags, fmt.Sprintf("project_folder_uid:%s", f.UID))
	}

	if f.ProjectUID != "" {
		tags = append(tags, fmt.Sprintf("project_uid:%s", f.ProjectUID))
	}

	if username := AuditCreatorUsername(f.CreatedBy); username != "" {
		tags = append(tags, fmt.Sprintf("uploaded_by:%s", username))
	}

	return tags
}
