// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package constants

// NATS Key-Value store bucket names.
const (
	// KVStoreNameProjects is the name of the KV store for projects.
	KVStoreNameProjects = "projects"

	// KVStoreNameProjectSettings is the name of the KV store for project settings.
	KVStoreNameProjectSettings = "project-settings"

	// KVStoreNameProjectFormation is the name of the KV store for project formation records.
	KVStoreNameProjectFormation = "project-formation"

	// KVStoreNameProjectLinks is the name of the KV store for project links.
	KVStoreNameProjectLinks = "project-links"

	// KVStoreNameProjectFolders is the name of the KV store for project folders.
	KVStoreNameProjectFolders = "project-folders"

	// KVStoreNameProjectDocuments is the name of the KV store for project document metadata.
	KVStoreNameProjectDocuments = "project-documents-metadata"

	// ObjectStoreNameProjectDocuments is the name of the object store for project document files.
	ObjectStoreNameProjectDocuments = "project-documents"

	// KVSlugKey is the projects-bucket key mapping a project slug to its UID.
	KVSlugKey = KVSlugPrefix + "%s"

	// KVSlugPrefix is the key prefix shared by all slug mappings in the projects bucket.
	KVSlugPrefix = "slug/"

	// KVLookupPrefix is the key prefix shared by all lookup and index keys that sit next to
	// records in a KV bucket.
	KVLookupPrefix = "lookup/"

	// KVLookupFolderPrefix is the lookup key prefix for project folder name uniqueness.
	KVLookupFolderPrefix = "lookup/project-folders/%s"

	// KVLookupDocumentPrefix is the lookup key prefix for project document name uniqueness.
	KVLookupDocumentPrefix = "lookup/project-documents/%s"

	// KVLookupLinkKey is the per-project link index key.
	// Format: lookup/project-links/<projectUID>/<linkUID>
	KVLookupLinkKey = "lookup/project-links/%s/%s"
)

// NATS subjects that the project service sends messages about.
const (
	// IndexProjectSubject is the subject for the project indexing.
	// The subject is of the form: lfx.index.project
	IndexProjectSubject = "lfx.index.project"

	// IndexProjectSettingsSubject is the subject for the project settings indexing.
	// The subject is of the form: lfx.index.project_settings
	IndexProjectSettingsSubject = "lfx.index.project_settings"

	// IndexProjectFormationSubject is the subject for the project formation record indexing.
	// The subject is of the form: lfx.index.project_formation
	IndexProjectFormationSubject = "lfx.index.project_formation"

	// ProjectSettingsUpdatedSubject is the subject for project settings change events.
	// This event is published when project settings are updated, containing both before and after states.
	// The subject is of the form: lfx.projects-api.project_settings.updated
	ProjectSettingsUpdatedSubject = "lfx.projects-api.project_settings.updated"

	// IndexProjectLinkSubject is the subject for project link indexing.
	IndexProjectLinkSubject = "lfx.index.project_link"

	// IndexProjectFolderSubject is the subject for project folder indexing.
	IndexProjectFolderSubject = "lfx.index.project_folder"

	// IndexProjectDocumentSubject is the subject for project document indexing.
	IndexProjectDocumentSubject = "lfx.index.project_document"

	// ProjectDocumentCreatedSubject is emitted after a file document is successfully uploaded to a project.
	// The payload is the marshalled events.ProjectDocumentCreatedMessage.
	// The subject is of the form: lfx.projects-api.project_document.created
	ProjectDocumentCreatedSubject = "lfx.projects-api.project_document.created"

	// ProjectLinkCreatedSubject is emitted after a link is successfully added to a project.
	// The payload is the marshalled events.ProjectLinkCreatedMessage.
	// The subject is of the form: lfx.projects-api.project_link.created
	ProjectLinkCreatedSubject = "lfx.projects-api.project_link.created"
)

// NATS wildcard subjects that the project service handles messages about.
const (
	// ProjectsAPIQueue is the subject name for the projects API.
	// The subject is of the form: lfx.projects-api.queue
	ProjectsAPIQueue = "lfx.projects-api.queue"
)

// NATS specific subjects that the project service handles messages about.
const (
	// ProjectGetNameSubject is the subject for the project get name.
	// The subject is of the form: lfx.projects-api.get_name
	ProjectGetNameSubject = "lfx.projects-api.get_name"
	// ProjectGetSlugSubject is the subject for the project get slug.
	// The subject is of the form: lfx.projects-api.get_slug
	ProjectGetSlugSubject = "lfx.projects-api.get_slug"
	// ProjectGetLogoSubject is the subject for the project get logo.
	// The subject is of the form: lfx.projects-api.get_logo
	ProjectGetLogoSubject = "lfx.projects-api.get_logo"
	// ProjectSlugToUIDSubject is the subject for the project slug to UID.
	// The subject is of the form: lfx.projects-api.slug_to_uid
	ProjectSlugToUIDSubject = "lfx.projects-api.slug_to_uid"
	// ProjectGetParentUIDSubject is the subject for getting the parent project UID.
	// The subject is of the form: lfx.projects-api.get_parent_uid
	ProjectGetParentUIDSubject = "lfx.projects-api.get_parent_uid"
	// ProjectGetWritersSubject is the subject for getting the writers list from project settings.
	// Request: plain-text project UID. Reply: JSON-encoded []models.UserInfo (empty array when no writers).
	// The subject is of the form: lfx.projects-api.get_writers
	ProjectGetWritersSubject = "lfx.projects-api.get_writers"
	// ProjectGetSettingsSubject is the subject for getting a project's grant roster and
	// announcement date from project settings. It answers what get_writers cannot: the
	// auditors half of the roster, and the announcement date, both of which callers need
	// together and neither of which any other subject returns.
	// Request: plain-text project UID. Reply: JSON-encoded events.ProjectSettingsSummary.
	// The subject is of the form: lfx.projects-api.get_settings
	ProjectGetSettingsSubject = "lfx.projects-api.get_settings"
	// ProjectListProjectsSubject is the subject for listing projects by stage, by UID, or
	// by both at once.
	// Request: JSON-encoded events.ProjectListRequest. Reply: JSON-encoded []events.ProjectRef.
	// The subject is of the form: lfx.projects-api.list_projects
	ProjectListProjectsSubject = "lfx.projects-api.list_projects"
)

// NATS subjects for external service lookups.
const (
	// AuthUserMetadataReadSubject is the subject for looking up a user's profile metadata by principal.
	// The subject is of the form: lfx.auth-service.user_metadata.read
	AuthUserMetadataReadSubject = "lfx.auth-service.user_metadata.read"

	// AuthEmailToUsernameSubject resolves a registered LFID username by primary email.
	// Request: plain-text email. Reply: plain-text username on success, JSON error envelope on miss.
	AuthEmailToUsernameSubject = "lfx.auth-service.email_to_username"

	// AuthUserEmailsReadSubject resolves a user's primary email by username/principal.
	// Request: JSON {"user":{"auth_token":"<username>"}}. Reply: JSON envelope with primary_email.
	AuthUserEmailsReadSubject = "lfx.auth-service.user_emails.read"
)

// NATS subjects consumed from other services.
const (
	// V1SyncHelperUserDeletedSubject is emitted by v1-sync-helper when a merged user record is
	// soft-deleted. The project service subscribes to scrub the deleted user's username from
	// project settings writers/auditors/meeting coordinators and named role fields.
	// Payload: JSON-encoded events.V1UserDeletedEvent.
	V1SyncHelperUserDeletedSubject = "lfx.v1-sync-helper.user.deleted"

	// AuthUserEmailVerifiedSubject is emitted by the auth service once per user, when the user
	// is first seen with a verified primary email. The project service subscribes to promote
	// email-only role entries matching that email to the new account's LFID.
	// Payload: JSON-encoded events.UserEmailVerifiedEvent.
	AuthUserEmailVerifiedSubject = "lfx.auth-service.user_email_verified"
)
