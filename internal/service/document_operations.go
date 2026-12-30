// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	indexerConstants "github.com/linuxfoundation/lfx-v2-indexer-service/pkg/constants"
	indexerTypes "github.com/linuxfoundation/lfx-v2-indexer-service/pkg/types"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain/models"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/infrastructure/log"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/constants"
)

// UploadDocument validates and stores a new project document (metadata + binary file).
func (s *ProjectsService) UploadDocument(
	ctx context.Context,
	projectUID string,
	name, description, fileName, contentType string,
	folderUID *string,
	fileData []byte,
) (*models.ProjectDocument, error) {
	if !s.ServiceReady() {
		slog.ErrorContext(ctx, "service not ready")
		return nil, domain.ErrServiceUnavailable
	}

	ctx = log.AppendCtx(ctx, slog.String("project_uid", projectUID))

	if name == "" || fileName == "" {
		return nil, domain.NewValidationError("name and file_name are required")
	}

	if len(fileData) == 0 {
		return nil, domain.NewValidationError("file is empty")
	}
	if !models.AllowedDocumentContentTypes[contentType] {
		return nil, domain.ErrInvalidContentType
	}
	if int64(len(fileData)) > models.MaxDocumentFileSize {
		return nil, domain.ErrFileTooLarge
	}

	// Sniff actual content type as layered defence against client-supplied MIME spoofing.
	sniffed := http.DetectContentType(fileData)
	if idx := strings.Index(sniffed, ";"); idx != -1 {
		sniffed = strings.TrimSpace(sniffed[:idx])
	}
	switch {
	case models.AllowedDocumentContentTypes[sniffed]:
		contentType = sniffed
	case sniffed == "application/octet-stream":
		// Cannot reliably detect format (e.g. .doc, .xls, .ppt). Keep declared type.
	default:
		slog.WarnContext(ctx, "sniffed content type not in allowlist", "sniffed", sniffed, "declared", contentType)
		return nil, domain.ErrInvalidContentType
	}

	exists, err := s.ProjectRepository.ProjectExists(ctx, projectUID)
	if err != nil {
		slog.ErrorContext(ctx, "error checking if project exists", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}
	if !exists {
		return nil, domain.ErrProjectNotFound
	}

	if folderUID != nil && *folderUID == "" {
		folderUID = nil
	}
	if folderUID != nil && !domain.IsValidUID(*folderUID) {
		return nil, domain.ErrValidationFailed
	}
	if folderUID != nil {
		_, _, err := s.FolderRepository.GetFolder(ctx, projectUID, *folderUID)
		if err != nil {
			if errors.Is(err, domain.ErrFolderNotFound) {
				return nil, domain.ErrFolderNotFound
			}
			return nil, domain.ErrInternal
		}
	}

	createdBy, updatedBy := s.stampAuditUsers(ctx)
	now := time.Now().UTC()
	doc := &models.ProjectDocument{
		UID:         uuid.NewString(),
		ProjectUID:  projectUID,
		FolderUID:   folderUID,
		Name:        name,
		Description: description,
		FileName:    fileName,
		FileSize:    int64(len(fileData)),
		ContentType: contentType,
		CreatedBy:   createdBy,
		UpdatedBy:   updatedBy,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	// Reserve the unique document name before writing any data.
	uniqueKey, err := s.DocumentRepository.UniqueDocumentName(ctx, doc)
	if err != nil {
		return nil, err
	}

	// Store the binary file first; metadata points to it.
	if err := s.DocumentRepository.PutDocumentFile(ctx, doc.UID, fileData); err != nil {
		if rbErr := s.DocumentRepository.DeleteUniqueDocumentName(ctx, uniqueKey); rbErr != nil {
			slog.ErrorContext(ctx, "error rolling back document name reservation", constants.ErrKey, rbErr)
		}
		return nil, err
	}

	if err := s.DocumentRepository.CreateDocumentMetadata(ctx, doc); err != nil {
		if rbErr := s.DocumentRepository.DeleteDocumentFile(ctx, doc.UID); rbErr != nil {
			slog.ErrorContext(ctx, "error rolling back document file upload", constants.ErrKey, rbErr)
		}
		if rbErr := s.DocumentRepository.DeleteUniqueDocumentName(ctx, uniqueKey); rbErr != nil {
			slog.ErrorContext(ctx, "error rolling back document name reservation", constants.ErrKey, rbErr)
		}
		return nil, err
	}

	msg := indexerTypes.IndexerMessageEnvelope{
		Action:         indexerConstants.ActionCreated,
		Data:           doc.IndexData(),
		IndexingConfig: doc.IndexingConfig(),
	}
	s.publishIndexer(ctx, constants.IndexProjectDocumentSubject, msg)

	bgCtx := context.WithoutCancel(ctx)
	go func() {
		sendCtx, cancel := context.WithTimeout(bgCtx, notificationTimeout)
		defer cancel()
		if err := s.Publisher.SendProjectEventMessage(sendCtx, constants.ProjectDocumentCreatedSubject, DomainDocumentToEvent(doc)); err != nil {
			slog.WarnContext(sendCtx, "error sending document created event", constants.ErrKey, err)
		}
	}()

	return doc, nil
}

// GetDocumentMetadata retrieves document metadata.
func (s *ProjectsService) GetDocumentMetadata(ctx context.Context, projectUID, documentUID string) (*models.ProjectDocument, string, error) {
	if !s.ServiceReady() {
		slog.ErrorContext(ctx, "service not ready")
		return nil, "", domain.ErrServiceUnavailable
	}

	ctx = log.AppendCtx(ctx, slog.String("project_uid", projectUID))
	ctx = log.AppendCtx(ctx, slog.String("document_uid", documentUID))

	doc, revision, err := s.DocumentRepository.GetDocumentMetadata(ctx, projectUID, documentUID)
	if err != nil {
		if errors.Is(err, domain.ErrDocumentNotFound) {
			return nil, "", domain.ErrDocumentNotFound
		}
		slog.ErrorContext(ctx, "error getting document metadata", constants.ErrKey, err)
		return nil, "", domain.ErrInternal
	}

	doc.CreatedBy, doc.UpdatedBy = s.normalizeAuditUsers(ctx, doc.CreatedBy, doc.UpdatedBy, "", "")

	revisionStr := strconv.FormatUint(revision, 10)
	return doc, revisionStr, nil
}

// UpdateDocument replaces a document's name, description and folder with optimistic concurrency. A nil or empty
// folderUID moves the document to the project root. The uploaded file and the creation audit fields are kept.
func (s *ProjectsService) UpdateDocument(ctx context.Context, projectUID, documentUID string, ifMatch *string, name, description string, folderUID *string) (*models.ProjectDocument, error) {
	if !s.ServiceReady() {
		slog.ErrorContext(ctx, "service not ready")
		return nil, domain.ErrServiceUnavailable
	}

	if name == "" {
		return nil, domain.ErrValidationFailed
	}

	ctx = log.AppendCtx(ctx, slog.String("project_uid", projectUID))
	ctx = log.AppendCtx(ctx, slog.String("document_uid", documentUID))

	doc, currentRevision, err := s.DocumentRepository.GetDocumentMetadata(ctx, projectUID, documentUID)
	if err != nil {
		if errors.Is(err, domain.ErrDocumentNotFound) {
			return nil, domain.ErrDocumentNotFound
		}
		slog.ErrorContext(ctx, "error getting document metadata", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}

	revision, err := s.resolveRevision(ctx, ifMatch, func() (uint64, error) { return currentRevision, nil })
	if err != nil {
		return nil, err
	}

	folderUID, err = s.resolveFolder(ctx, projectUID, folderUID)
	if err != nil {
		return nil, err
	}

	if _, updatedBy := s.stampAuditUsers(ctx); updatedBy != nil {
		doc.UpdatedBy = updatedBy
	}
	doc.Name = name
	doc.Description = description
	doc.FolderUID = folderUID
	doc.UpdatedAt = time.Now().UTC()

	if err := s.DocumentRepository.UpdateDocumentMetadata(ctx, doc, revision); err != nil {
		return nil, err
	}

	msg := indexerTypes.IndexerMessageEnvelope{
		Action:         indexerConstants.ActionUpdated,
		Data:           doc.IndexData(),
		IndexingConfig: doc.IndexingConfig(),
	}
	s.publishIndexer(ctx, constants.IndexProjectDocumentSubject, msg)

	return doc, nil
}

// GetDocumentFile retrieves the binary file content for a document.
func (s *ProjectsService) GetDocumentFile(ctx context.Context, projectUID, documentUID string) ([]byte, *models.ProjectDocument, error) {
	if !s.ServiceReady() {
		slog.ErrorContext(ctx, "service not ready")
		return nil, nil, domain.ErrServiceUnavailable
	}

	ctx = log.AppendCtx(ctx, slog.String("project_uid", projectUID))
	ctx = log.AppendCtx(ctx, slog.String("document_uid", documentUID))

	doc, _, err := s.DocumentRepository.GetDocumentMetadata(ctx, projectUID, documentUID)
	if err != nil {
		if errors.Is(err, domain.ErrDocumentNotFound) {
			return nil, nil, domain.ErrDocumentNotFound
		}
		slog.ErrorContext(ctx, "error getting document metadata", constants.ErrKey, err)
		return nil, nil, domain.ErrInternal
	}

	fileData, err := s.DocumentRepository.GetDocumentFile(ctx, documentUID)
	if err != nil {
		return nil, nil, err
	}

	return fileData, doc, nil
}

// DeleteDocument deletes document metadata and its binary file.
func (s *ProjectsService) DeleteDocument(ctx context.Context, projectUID, documentUID string, ifMatch *string) error {
	if !s.ServiceReady() {
		slog.ErrorContext(ctx, "service not ready")
		return domain.ErrServiceUnavailable
	}

	ctx = log.AppendCtx(ctx, slog.String("project_uid", projectUID))
	ctx = log.AppendCtx(ctx, slog.String("document_uid", documentUID))

	var revision uint64
	var err error

	if !s.Config.SkipEtagValidation {
		if ifMatch == nil {
			slog.WarnContext(ctx, "If-Match header is missing")
			return domain.NewValidationError("If-Match header is required")
		}
		revision, err = strconv.ParseUint(*ifMatch, 10, 64)
		if err != nil {
			slog.ErrorContext(ctx, "error parsing If-Match header", constants.ErrKey, err)
			return domain.NewValidationError("If-Match header must be a revision number")
		}
	} else {
		_, revision, err = s.DocumentRepository.GetDocumentMetadata(ctx, projectUID, documentUID)
		if err != nil {
			return err
		}
	}

	if err := s.DocumentRepository.DeleteDocumentMetadata(ctx, projectUID, documentUID, revision); err != nil {
		return err
	}

	// Delete the binary file fire-and-forget; failure is logged but not propagated.
	bgCtx := context.WithoutCancel(ctx)
	go func() {
		if err := s.DocumentRepository.DeleteDocumentFile(bgCtx, documentUID); err != nil {
			slog.WarnContext(bgCtx, "error deleting document file from object store", constants.ErrKey, err)
		}
	}()

	deleteMsg := indexerTypes.IndexerMessageEnvelope{
		Action: indexerConstants.ActionDeleted,
		Data:   documentUID,
		IndexingConfig: (&models.ProjectDocument{
			UID:        documentUID,
			ProjectUID: projectUID,
		}).IndexingConfig(),
	}
	s.publishIndexer(ctx, constants.IndexProjectDocumentSubject, deleteMsg)
	return nil
}
