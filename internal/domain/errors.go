// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package domain

import (
	"errors"
	"fmt"
)

// Domain errors
var (
	// ErrProjectNotFound is returned when a project is not found.
	ErrProjectNotFound = errors.New("project not found")
	// ErrProjectFormationNotFound is returned when a project has no formation record yet.
	ErrProjectFormationNotFound = errors.New("project formation record not found")
	// ErrInvalidParentProject is returned when a parent project is invalid.
	ErrInvalidParentProject = errors.New("invalid parent project")
	// ErrProjectRuleViolation is returned when a project write breaks a business rule; the message names the rule.
	ErrProjectRuleViolation = errors.New("project rule violation")
	// ErrInvalidLegalParentProject is returned when legal_parent_uid does not reference an existing project.
	ErrInvalidLegalParentProject = errors.New("legal_parent_uid must reference an existing project")
	// ErrProjectSlugExists is returned when a project slug already exists.
	ErrProjectSlugExists = errors.New("project slug already exists")
	// ErrInternal is returned when an internal error occurs.
	ErrInternal = errors.New("internal error")
	// ErrRevisionMismatch is returned when a revision mismatch occurs.
	ErrRevisionMismatch = errors.New("revision mismatch")
	// ErrPreconditionFailed is returned when an If-Match value is stale, on endpoints that follow the 412/428 update-semantics convention.
	ErrPreconditionFailed = errors.New("precondition failed")
	// ErrPreconditionRequired is returned when a required If-Match header is missing, on endpoints that follow the 412/428 convention.
	ErrPreconditionRequired = errors.New("precondition required")
	// ErrUnmarshal is returned when an unmarshal error occurs.
	ErrUnmarshal = errors.New("unmarshal error")
	// ErrServiceUnavailable is returned when a service is unavailable.
	ErrServiceUnavailable = errors.New("service unavailable")
	// ErrValidationFailed is returned when a validation failed.
	ErrValidationFailed = errors.New("validation failed")
	// ErrForbidden is returned when the caller lacks the required relation on a resource.
	ErrForbidden = errors.New("forbidden")
	// ErrStageChangeForbidden is returned when a caller outside the formation team changes a project's stage.
	ErrStageChangeForbidden = errors.New("only the formation team can change a project's stage")
	// ErrCannotDeleteNonCrowdfundingProject is returned when attempting to delete a project whose funding model is not exactly ["Crowdfunding"].
	ErrCannotDeleteNonCrowdfundingProject = errors.New("project can only be deleted if its funding model is Crowdfunding only")
	// ErrArchivedRequiresDissolutionDate is returned when a project's stage is set to "Archived" without an entity dissolution date.
	// It is not returned on create while the temporary ARCHIVED_DISSOLUTION_DATE_REQUIRED_FROM waiver (LFXV2-1733) is active; updates always return it.
	ErrArchivedRequiresDissolutionDate = errors.New("entity dissolution date is required when project stage is 'Archived'")

	// ErrDocumentNotFound is returned when a document is not found.
	ErrDocumentNotFound = errors.New("document not found")
	// ErrDocumentNameExists is returned when a document with the same name already exists.
	ErrDocumentNameExists = errors.New("document with the same name already exists for this project")
	// ErrInvalidContentType is returned when the uploaded file has a disallowed MIME type.
	ErrInvalidContentType = errors.New("content type is not allowed")
	// ErrFileTooLarge is returned when the uploaded file exceeds the maximum allowed size.
	ErrFileTooLarge = errors.New("file size exceeds maximum allowed size")

	// ErrLinkNotFound is returned when a link is not found.
	ErrLinkNotFound = errors.New("link not found")

	// ErrFolderNotFound is returned when a folder is not found.
	ErrFolderNotFound = errors.New("folder not found")
	// ErrFolderNameExists is returned when a folder with the same name already exists.
	ErrFolderNameExists = errors.New("folder with the same name already exists for this project")
	// ErrFolderNotEmpty is returned when attempting to delete a folder that still contains links or documents.
	ErrFolderNotEmpty = errors.New("folder cannot be deleted because it contains links or documents; remove all items from the folder first")

	// ErrUserNotFound is returned by UserReader when no registered user matches the given lookup criteria.
	// It is handled internally (treated as a lookup miss) and is never surfaced to the HTTP layer.
	ErrUserNotFound = errors.New("user not found")
)

// NewValidationError wraps ErrValidationFailed with a debug reason logged at the HTTP layer.
// The client still receives the generic "validation failed" message.
func NewValidationError(reason string) error {
	if reason == "" {
		return ErrValidationFailed
	}
	return fmt.Errorf("%w: %s", ErrValidationFailed, reason)
}

// RuleViolationError is a business-rule failure whose static message is safe to return to the client.
type RuleViolationError struct {
	Message string
}

func (e *RuleViolationError) Error() string { return e.Message }

// Is reports whether target is ErrProjectRuleViolation.
func (e *RuleViolationError) Is(target error) bool { return target == ErrProjectRuleViolation }

// NewRuleViolation returns a RuleViolationError with the given message.
func NewRuleViolation(message string) error {
	return &RuleViolationError{Message: message}
}
