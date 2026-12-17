// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

// Package design contains the DSL for the project service Goa API generation.
package design

import (
	//nolint:staticcheck // ST1001: the recommended way of using the goa GSL package is with the . import
	. "goa.design/goa/v3/dsl"
)

// JWTAuth is the DSL JWT security type for authentication.
var JWTAuth = JWTSecurity("jwt", func() {
	Description("Heimdall authorization")
})

var _ = API("lfx-v2-project-service", func() {
	Title("LFX V2 - Project Service")
	Description("Create, manage, update, and delete LFX project resources")
})

var _ = Service("project-service", func() {
	Description("The project service provides LFX Project resources.")

	// TODO: delete this endpoint once the query service is implemented
	Method("get-projects", func() {
		Description("Get all projects.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			VersionAttribute()
		})

		Result(func() {
			Attribute("projects", ArrayOf(ProjectFull), "Resources found", func() {})
			Attribute("cache_control", String, "Cache control header", func() {
				Example("public, max-age=300")
			})
			Required("projects")
		})

		Error("BadRequest", BadRequestError, "Bad request")
		Error("InternalServerError", InternalServerError, "Internal server error")
		Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")

		HTTP(func() {
			GET("/projects")
			Param("version:v")
			Header("bearer_token:Authorization")
			Response(StatusOK, func() {
				Header("cache_control:Cache-Control")
			})
			Response("BadRequest", StatusBadRequest)
			Response("InternalServerError", StatusInternalServerError)
			Response("ServiceUnavailable", StatusServiceUnavailable)
		})
	})

	Method("create-project", func() {
		Description("Create a new project. slug, description, name and parent_uid are required; every other field is optional and an omitted field is stored as unset. " +
			"parent_uid may be an empty string for a project with no parent; otherwise it must be the UID of an existing project. " +
			"formation_committee_uid and formation_mailing_list_uid are ignored on create; set them with PUT /projects/{uid}/settings. " +
			"JSON null is treated the same as omitting the property. " +
			"Conditional rules on the resulting record (a 400 that names the rule): stage \"Archived\" requires entity_dissolution_date, and stages \"Formation - Engaged\", \"Active\" and \"Archived\" require legal-entity fields (see the legal_entity_* attribute descriptions). " +
			"While the temporary ARCHIVED_DISSOLUTION_DATE_REQUIRED_FROM waiver is active, create skips those stage-gated requirements to allow legacy imports; updates always enforce them.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			XSyncAttribute()
			VersionAttribute()
			ProjectSlugAttribute()
			ProjectDescriptionAttribute()
			ProjectNameWriteAttribute()
			ProjectPublicAttribute()
			ProjectIsFoundationAttribute()
			ProjectParentUIDAttribute()
			ProjectStageAttribute()
			ProjectCategoryAttribute()
			ProjectFundingAttribute()
			ProjectFundingModelAttribute()
			ProjectClassificationAttributes()
			ProjectCharterURLAttribute()
			ProjectLegalEntityTypeAttribute()
			ProjectLegalEntityNameAttribute()
			ProjectLegalParentUIDAttribute()
			ProjectEntityDissolutionDateAttribute()
			ProjectEntityFormationDocumentURLAttribute()
			ProjectAutojoinEnabledAttribute()
			ProjectFormationDateAttribute()
			ProjectLogoURLWriteAttribute()
			ProjectRepositoryURLAttribute()
			ProjectWebsiteURLAttribute()
			ProjectContactEmailAttribute()
			ProjectAnnouncementDateAttribute()
			ProjectMissionStatementAttribute()
			ProjectWritersAttribute()
			ProjectMeetingCoordinatorsAttribute()
			ProjectAuditorsAttribute()
			ProjectExecutiveDirectorAttribute()
			ProjectMentorshipProgramAdminsAttribute()
			ProjectProgramManagerAttribute()
			ProjectOpportunityOwnerAttribute()
			ProjectFormationLeadAttribute()

			// TODO: figure out what the required attributes are for projects
			// Same requirements apply to PUT endpoints.
			Required("slug", "description", "name", "parent_uid")
		})

		Result(ProjectFull)

		Error("BadRequest", BadRequestError, "Bad request")
		Error("Conflict", ConflictError, "Conflict")
		Error("InternalServerError", InternalServerError, "Internal server error")
		Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")

		HTTP(func() {
			POST("/projects")
			Param("version:v")
			Header("bearer_token:Authorization")
			Header("x_sync:X-Sync")
			Response(StatusCreated)
			Response("BadRequest", StatusBadRequest)
			Response("Conflict", StatusConflict)
			Response("InternalServerError", StatusInternalServerError)
			Response("ServiceUnavailable", StatusServiceUnavailable)
		})
	})

	Method("get-one-project-base", func() {
		Description("Get a single project's base information.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			VersionAttribute()
			ProjectUIDAttribute()
		})

		Result(func() {
			Attribute("project", ProjectBase)
			EtagAttribute()
			Required("project")
		})

		Error("NotFound", NotFoundError, "Resource not found")
		Error("InternalServerError", InternalServerError, "Internal server error")
		Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")

		HTTP(func() {
			GET("/projects/{uid}")
			Param("version:v")
			Param("uid")
			Header("bearer_token:Authorization")
			Response(StatusOK, func() {
				Body("project")
				Header("etag:ETag")
			})
			Response("NotFound", StatusNotFound)
			Response("InternalServerError", StatusInternalServerError)
			Response("ServiceUnavailable", StatusServiceUnavailable)
		})
	})

	Method("get-one-project-settings", func() {
		Description("Get a single project's settings.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			VersionAttribute()
			ProjectUIDAttribute()
		})

		Result(func() {
			Attribute("project_settings", ProjectSettings)
			EtagAttribute()
			Required("project_settings")
		})

		Error("NotFound", NotFoundError, "Resource not found")
		Error("InternalServerError", InternalServerError, "Internal server error")
		Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")

		HTTP(func() {
			GET("/projects/{uid}/settings")
			Param("version:v")
			Param("uid")
			Header("bearer_token:Authorization")
			Response(StatusOK, func() {
				Body("project_settings")
				Header("etag:ETag")
			})
			Response("NotFound", StatusNotFound)
			Response("InternalServerError", StatusInternalServerError)
			Response("ServiceUnavailable", StatusServiceUnavailable)
		})
	})

	Method("update-project-base", func() {
		Description("Update an existing project's base information. Update semantics: full replace (PUT), not a merge, with one exception family: industry, technology and technical_activity_type keep the stored value when omitted. Every other writable field that is omitted is cleared (stored as its zero value). created_at is kept from the stored record and updated_at is set by the server; neither is accepted as input. " +
			"JSON null is decoded exactly like an omitted property for every field: a null required field returns 400, a null clearable field clears, and a null preserved field preserves. " +
			"Field semantics on update:\n\n" +
			"| Class | Fields | What to send |\n" +
			"|---|---|---|\n" +
			"| Required | slug, description, name, parent_uid | Must be present, otherwise 400. description and parent_uid may be an empty string (parent_uid \"\" means no parent). name must not be blank, start with '{' or contain control characters. |\n" +
			"| Cleared when omitted; \"\" is rejected | category, funding, legal_entity_type, legal_parent_uid, charter_url, entity_formation_document_url, logo_url, website_url, repository_url, contact_email, formation_date, entity_dissolution_date | Omit (or null) to clear. An empty string is rejected with 400 because these carry an enum, UUID, URI, email or date format. formation_date and entity_dissolution_date also treat \"0001-01-01\" as a cleared date. |\n" +
			"| Cleared when omitted; \"\" accepted | legal_entity_name | Omit or send \"\" to clear. |\n" +
			"| Cleared when omitted (booleans) | public, is_foundation, autojoin_enabled | Omitted is stored as false (omitting public on a public project makes it private). Send the value you want. |\n" +
			"| Cleared when omitted (list) | funding_model | Omit or send [] to clear. |\n" +
			"| Preserved when omitted | industry, technology, technical_activity_type | Omit (or null) to keep the stored list; send [] to clear. |\n" +
			"| Conditionally required | entity_dissolution_date, legal_entity_type, legal_parent_uid, legal_entity_name, formation_date, parent_uid | Evaluated on the resulting record, so each is judged against the values you send, not the stored ones, together with the stored stage. See the per-field descriptions: Archived requires entity_dissolution_date; Formation - Engaged, Active and Archived require legal_entity_type and, by type, legal_parent_uid, parent_uid, legal_entity_name and formation_date; funding \"Supported by Parent Project\" requires a non-empty parent_uid. Violations return 400. |\n" +
			"| Read-only / server-managed | uid (path parameter), created_at, updated_at | Not part of the request body. |\n\n" +
			"stage is not an input of this endpoint: the stored stage is kept, and a stage property in the body is ignored. Change it with PUT /projects/{uid}/stage, which only the formation team may call. The stage-gated rules above are evaluated against the stored stage. " +
			"slug may change on update; a slug already used by another project returns 409. " +
			"Changing parent_uid when FGA is enabled requires writer_guard on both the old and the new parent. " +
			"Other fields keep the writer_guard rule. " +
			"Concurrency: send the ETag from the matching GET in If-Match; it is required (a missing or non-numeric value returns 400), and a stale value returns 409 (this service predates the 412/428 convention). If-Match is not enforced only when the service runs with SKIP_ETAG_VALIDATION=true, which is for local development.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			XSyncAttribute()
			IfMatchAttribute()
			VersionAttribute()
			ProjectUIDAttribute()
			ProjectSlugAttribute()
			ProjectDescriptionAttribute()
			ProjectNameWriteAttribute()
			ProjectPublicAttribute()
			ProjectIsFoundationAttribute()
			ProjectParentUIDAttribute()
			ProjectCategoryAttribute()
			ProjectFundingAttribute()
			ProjectFundingModelAttribute()
			ProjectClassificationUpdateAttributes()
			ProjectCharterURLAttribute()
			ProjectLegalEntityTypeAttribute()
			ProjectLegalEntityNameAttribute()
			ProjectLegalParentUIDAttribute()
			ProjectEntityDissolutionDateAttribute()
			ProjectEntityFormationDocumentURLAttribute()
			ProjectAutojoinEnabledAttribute()
			ProjectFormationDateAttribute()
			ProjectLogoURLWriteAttribute()
			ProjectRepositoryURLAttribute()
			ProjectWebsiteURLAttribute()
			ProjectContactEmailAttribute()
			Required("slug", "description", "name", "parent_uid")
		})

		Result(ProjectBase)

		Error("BadRequest", BadRequestError, "Bad request")
		Error("Forbidden", ForbiddenError, "Forbidden")
		Error("NotFound", NotFoundError, "Resource not found")
		Error("Conflict", ConflictError, "Conflict")
		Error("InternalServerError", InternalServerError, "Internal server error")
		Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")

		HTTP(func() {
			PUT("/projects/{uid}")
			Params(func() {
				Param("version:v")
				Param("uid")
			})
			Header("bearer_token:Authorization")
			Header("x_sync:X-Sync")
			Header("if_match:If-Match")
			Response(StatusOK)
			Response("BadRequest", StatusBadRequest)
			Response("Forbidden", StatusForbidden)
			Response("NotFound", StatusNotFound)
			Response("Conflict", StatusConflict)
			Response("InternalServerError", StatusInternalServerError)
			Response("ServiceUnavailable", StatusServiceUnavailable)
		})
	})

	Method("update-project-stage", func() {
		Description("Change a project's stage. Only members of the formation team may call this; the gateway rejects every other caller before the request reaches the service. " +
			"The new stage is evaluated against the stored record: stages Formation - Engaged, Active and Archived require the stored legal_entity_type (and, by type, the other legal-entity fields), and Archived requires the stored entity_dissolution_date. A violation returns 400 naming the rule. " +
			"Moving a project to or from Prospect withholds or restores the global writer, auditor and marketing-ops team grants and republishes the access message. " +
			"Concurrency: send the ETag from the matching GET of the project base in If-Match; it is required (a missing or non-numeric value returns 400), and a stale value returns 409. If-Match is not enforced only when the service runs with SKIP_ETAG_VALIDATION=true, which is for local development.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			XSyncAttribute()
			IfMatchAttribute()
			VersionAttribute()
			ProjectUIDAttribute()
			ProjectStageChangeAttribute()
			Required("stage")
		})

		Result(ProjectBase)

		Error("BadRequest", BadRequestError, "Bad request")
		Error("NotFound", NotFoundError, "Resource not found")
		Error("Conflict", ConflictError, "Conflict")
		Error("InternalServerError", InternalServerError, "Internal server error")
		Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")

		HTTP(func() {
			PUT("/projects/{uid}/stage")
			Params(func() {
				Param("version:v")
				Param("uid")
			})
			Header("bearer_token:Authorization")
			Header("x_sync:X-Sync")
			Header("if_match:If-Match")
			Response(StatusOK)
			Response("BadRequest", StatusBadRequest)
			Response("NotFound", StatusNotFound)
			Response("Conflict", StatusConflict)
			Response("InternalServerError", StatusInternalServerError)
			Response("ServiceUnavailable", StatusServiceUnavailable)
		})
	})

	Method("update-project-settings", func() {
		Description("Update an existing project's settings. Update semantics: full replace (PUT), not a merge, with one exception family: mentorship_program_admins, formation_lead, formation_committee_uid and formation_mailing_list_uid keep the stored value when omitted. Every other writable field that is omitted is cleared (stored as its zero value). created_at is kept from the stored record and updated_at is set by the server; neither is accepted as input. " +
			"JSON null is decoded exactly like an omitted property for every field: a null clearable field clears and a null preserved field preserves. " +
			"Field semantics on update (no field is required):\n\n" +
			"| Class | Fields | What to send |\n" +
			"|---|---|---|\n" +
			"| Cleared when omitted | mission_statement | Omit or send \"\" to clear. |\n" +
			"| Cleared when omitted; \"\" is rejected | announcement_date | Omit (or null) to clear. An empty string is rejected with 400 (date format). |\n" +
			"| Cleared when omitted (lists) | writers, auditors, meeting_coordinators | Omit or send [] to clear. Removing an entry removes that role's direct grant when the access update is published; the user may keep access through another role, an inherited grant or global team membership. |\n" +
			"| Cleared when omitted (single user) | executive_director, program_manager, opportunity_owner | Omit to clear. |\n" +
			"| Preserved when omitted | mentorship_program_admins | Omit (or null) to keep the stored list; send [] to clear. |\n" +
			"| Preserved when omitted | formation_lead | Omit (or null) to keep the stored value; send {} (or an object whose name, email and avatar are all empty) to clear. |\n" +
			"| Preserved when omitted | formation_committee_uid | Omit (or null) to keep the stored value; send \"\" to clear; otherwise a UUID. |\n" +
			"| Preserved when omitted | formation_mailing_list_uid | Omit (or null) to keep the stored value; send \"\" to clear; otherwise an id of ASCII letters, digits, `.`, `_` or `-`, up to 128 characters (a UUID, or the numeric id of a list synced from v1). |\n" +
			"| Read-only / server-managed | uid (path parameter), created_at, updated_at, and the invite object on a user entry | Not accepted as input; invite is ignored on write. |\n\n" +
			"Inside the role fields (writers, auditors, meeting_coordinators, mentorship_program_admins, executive_director, program_manager, opportunity_owner), an entry whose email matches a stored entry in the same role that has a stored username takes that entry's stored username, name and avatar, overriding any values sent, so omitting name or avatar for such an entry does not clear them. " +
			"Concurrency: send the ETag from the matching GET in If-Match; it is required (a missing or non-numeric value returns 400), and a stale value returns 409 (this service predates the 412/428 convention). If-Match is not enforced only when the service runs with SKIP_ETAG_VALIDATION=true, which is for local development.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			XSyncAttribute()
			IfMatchAttribute()
			VersionAttribute()
			ProjectUIDAttribute()
			ProjectMissionStatementAttribute()
			ProjectAnnouncementDateAttribute()
			ProjectWritersAttribute()
			ProjectMeetingCoordinatorsAttribute()
			ProjectAuditorsAttribute()
			ProjectExecutiveDirectorAttribute()
			ProjectMentorshipProgramAdminsUpdateAttribute()
			ProjectProgramManagerAttribute()
			ProjectOpportunityOwnerAttribute()
			ProjectFormationLeadAttribute()
			ProjectFormationCommitteeUIDAttribute()
			ProjectFormationMailingListUIDAttribute()
		})

		Result(ProjectSettings)

		Error("BadRequest", BadRequestError, "Bad request")
		Error("NotFound", NotFoundError, "Resource not found")
		Error("Conflict", ConflictError, "Revision mismatch")
		Error("InternalServerError", InternalServerError, "Internal server error")
		Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")

		HTTP(func() {
			PUT("/projects/{uid}/settings")
			Params(func() {
				Param("version:v")
				Param("uid")
			})
			Header("bearer_token:Authorization")
			Header("x_sync:X-Sync")
			Header("if_match:If-Match")
			Response(StatusOK)
			Response("BadRequest", StatusBadRequest)
			Response("NotFound", StatusNotFound)
			Response("Conflict", StatusConflict)
			Response("InternalServerError", StatusInternalServerError)
			Response("ServiceUnavailable", StatusServiceUnavailable)
		})
	})

	Method("delete-project", func() {
		Description("Delete an existing project.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			XSyncAttribute()
			IfMatchAttribute()
			VersionAttribute()
			ProjectUIDAttribute()
		})

		Error("NotFound", NotFoundError, "Resource not found")
		Error("BadRequest", BadRequestError, "Bad request")
		Error("Conflict", ConflictError, "Revision mismatch")
		Error("InternalServerError", InternalServerError, "Internal server error")
		Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")

		HTTP(func() {
			DELETE("/projects/{uid}")
			Params(func() {
				Param("version:v")
				Param("uid")
			})
			Header("bearer_token:Authorization")
			Header("x_sync:X-Sync")
			Header("if_match:If-Match")
			Response(StatusNoContent)
			Response("NotFound", StatusNotFound)
			Response("BadRequest", StatusBadRequest)
			Response("Conflict", StatusConflict)
			Response("InternalServerError", StatusInternalServerError)
			Response("ServiceUnavailable", StatusServiceUnavailable)
		})
	})

	Method("resolve-project-slug", func() {
		Description("Resolve a project slug to its UID.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			VersionAttribute()
			ProjectSlugAttribute()
			Required("slug")
		})

		Result(ResolveProjectSlugResult)

		Error("NotFound", NotFoundError, "Project not found")
		Error("BadRequest", BadRequestError, "Bad request")
		Error("InternalServerError", InternalServerError, "Internal server error")
		Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")

		HTTP(func() {
			GET("/projects/slug-to-uid/{slug}")
			Param("version:v")
			Param("slug")
			Header("bearer_token:Authorization")
			Response(StatusOK)
			Response("NotFound", StatusNotFound)
			Response("BadRequest", StatusBadRequest)
			Response("InternalServerError", StatusInternalServerError)
			Response("ServiceUnavailable", StatusServiceUnavailable)
		})
	})

	Method("readyz", func() {
		Description("Check if the service is able to take inbound requests.")
		Meta("swagger:generate", "false")
		Result(Bytes, func() {
			Example("OK")
		})
		Error("ServiceUnavailable", ServiceUnavailableError, "Service is unavailable")
		HTTP(func() {
			GET("/readyz")
			Response(StatusOK, func() {
				ContentType("text/plain")
			})
			Response("ServiceUnavailable", StatusServiceUnavailable)
		})
	})

	Method("livez", func() {
		Description("Check if the service is alive.")
		Meta("swagger:generate", "false")
		Result(Bytes, func() {
			Example("OK")
		})
		HTTP(func() {
			GET("/livez")
			Response(StatusOK, func() {
				ContentType("text/plain")
			})
		})
	})

	// Serve the file gen/http/openapi3.json for requests sent to /openapi.json.
	Files("/_projects/openapi.json", "gen/http/openapi.json", func() {
		Meta("swagger:generate", "false")
	})
	Files("/_projects/openapi.yaml", "gen/http/openapi.yaml", func() {
		Meta("swagger:generate", "false")
	})
	Files("/_projects/openapi3.json", "gen/http/openapi3.json", func() {
		Meta("swagger:generate", "false")
	})
	Files("/_projects/openapi3.yaml", "gen/http/openapi3.yaml", func() {
		Meta("swagger:generate", "false")
	})
})
