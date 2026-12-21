// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package domain

import (
	"context"

	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain/models"
)

// ProjectRepository defines the interface for project storage operations.
// This interface can be implemented by different storage backends (NATS, PostgreSQL, etc.)
type ProjectRepository interface {
	// Project full operations
	CreateProject(ctx context.Context, projectBase *models.ProjectBase, projectSettings *models.ProjectSettings) error
	ProjectExists(ctx context.Context, projectUID string) (bool, error)
	DeleteProject(ctx context.Context, projectUID string, revision uint64) error

	// Project base operations
	GetProjectBase(ctx context.Context, projectUID string) (*models.ProjectBase, error)
	GetProjectBaseWithRevision(ctx context.Context, projectUID string) (*models.ProjectBase, uint64, error)
	UpdateProjectBase(ctx context.Context, projectBase *models.ProjectBase, revision uint64) error

	// Project settings operations
	GetProjectSettings(ctx context.Context, projectUID string) (*models.ProjectSettings, error)
	GetProjectSettingsWithRevision(ctx context.Context, projectUID string) (*models.ProjectSettings, uint64, error)
	UpdateProjectSettings(ctx context.Context, projectSettings *models.ProjectSettings, revision uint64) error

	// Slug operations
	GetProjectUIDFromSlug(ctx context.Context, projectSlug string) (string, error)
	ProjectSlugExists(ctx context.Context, projectSlug string) (bool, error)

	// Bulk operations
	ListAllProjects(ctx context.Context) ([]*models.ProjectBase, []*models.ProjectSettings, error)
	ListAllProjectsBase(ctx context.Context) ([]*models.ProjectBase, error)
	ListAllProjectsSettings(ctx context.Context) ([]*models.ProjectSettings, error)
}

// FormationRepository defines the interface for project formation record storage operations.
// A project has at most one formation record, keyed by the project UID; a project that has
// none yet reads as ErrProjectFormationNotFound.
type FormationRepository interface {
	GetProjectFormation(ctx context.Context, projectUID string) (*models.ProjectFormation, uint64, error)
	// PutProjectFormation writes the record. A zero revision creates it and fails with
	// ErrRevisionMismatch when one already exists; a non-zero revision replaces the stored
	// record and fails with ErrRevisionMismatch when it is no longer current.
	PutProjectFormation(ctx context.Context, formation *models.ProjectFormation, revision uint64) error
	// DeleteProjectFormation removes the record and reports whether there was one.
	DeleteProjectFormation(ctx context.Context, projectUID string) (bool, error)
}

// DocumentRepository defines the interface for project document storage operations.
type DocumentRepository interface {
	GetDocumentMetadata(ctx context.Context, projectUID, documentUID string) (*models.ProjectDocument, uint64, error)
	GetDocumentFile(ctx context.Context, documentUID string) ([]byte, error)
	ListDocuments(ctx context.Context, projectUID string) ([]*models.ProjectDocument, error)
	CreateDocumentMetadata(ctx context.Context, doc *models.ProjectDocument) error
	UpdateDocumentMetadata(ctx context.Context, doc *models.ProjectDocument, revision uint64) error
	PutDocumentFile(ctx context.Context, documentUID string, fileData []byte) error
	DeleteDocumentMetadata(ctx context.Context, projectUID, documentUID string, revision uint64) error
	DeleteDocumentFile(ctx context.Context, documentUID string) error
	UniqueDocumentName(ctx context.Context, doc *models.ProjectDocument) (string, error)
	DeleteUniqueDocumentName(ctx context.Context, uniqueKey string) error
}

// LinkRepository defines the interface for project link storage operations.
type LinkRepository interface {
	GetLink(ctx context.Context, projectUID, linkUID string) (*models.ProjectLink, uint64, error)
	ListLinks(ctx context.Context, projectUID string) ([]*models.ProjectLink, error)
	CreateLink(ctx context.Context, link *models.ProjectLink) error
	UpdateLink(ctx context.Context, link *models.ProjectLink, revision uint64) error
	DeleteLink(ctx context.Context, projectUID, linkUID string, revision uint64) error
}

// FolderRepository defines the interface for project folder storage operations.
type FolderRepository interface {
	GetFolder(ctx context.Context, projectUID, folderUID string) (*models.ProjectFolder, uint64, error)
	CreateFolder(ctx context.Context, folder *models.ProjectFolder) error
	UpdateFolder(ctx context.Context, folder *models.ProjectFolder, revision uint64) error
	DeleteFolder(ctx context.Context, projectUID, folderUID string, revision uint64) error
	UniqueFolderName(ctx context.Context, folder *models.ProjectFolder) (string, error)
	DeleteUniqueFolderName(ctx context.Context, uniqueKey string) error
}
