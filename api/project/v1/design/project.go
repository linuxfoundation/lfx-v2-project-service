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
		Description("Create a new project.")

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
		Description("Update an existing project's base information. Update semantics: full replace (PUT), not a merge. slug, description, name and parent_uid are required, and any other writable field that is omitted is cleared. The server keeps created_at from the stored record. API version: at version 1 (the default) it also keeps industry, technology and technical_activity_type from the stored record when they are omitted (send an empty list to clear them); at version 2 (v=2) those omitted fields are cleared like every other omitted writable field, so a GET body can be sent back with one caveat: GET omits an empty description and a root project's parent_uid, but both are required on PUT, so send them as empty strings." +
			" Concurrency: send the ETag from the matching GET in If-Match; it is required (a missing or non-numeric value returns 400), and a stale value returns 409 (this service predates the 412/428 convention). If-Match is not enforced only when the service runs with SKIP_ETAG_VALIDATION=true, which is for local development.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			XSyncAttribute()
			IfMatchAttribute()
			UpdateVersionAttribute()
			ProjectUIDAttribute()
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

	Method("update-project-settings", func() {
		Description("Update an existing project's settings. Update semantics: full replace (PUT), not a merge. API version: at version 1 (the default) there are two exceptions: omitting mentorship_program_admins keeps the stored list (send an empty list to clear it), and omitting formation_lead keeps the stored value (send an empty object to clear it). At version 2 (v=2) formation_lead has no exception, but omitting mentorship_program_admins still keeps the stored list, and a GET body can be sent back unchanged. Every other omitted top-level writable field is cleared at both versions. Inside the role fields (writers, auditors, meeting_coordinators, mentorship_program_admins, executive_director, program_manager, opportunity_owner), an entry whose email matches a stored entry in the same role that has a stored username takes that entry's stored username, name and avatar, overriding any values sent, so omitting name or avatar for such an entry does not clear them. The server keeps created_at from the stored record." +
			" Concurrency: send the ETag from the matching GET in If-Match; it is required (a missing or non-numeric value returns 400), and a stale value returns 409 (this service predates the 412/428 convention). If-Match is not enforced only when the service runs with SKIP_ETAG_VALIDATION=true, which is for local development.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			XSyncAttribute()
			IfMatchAttribute()
			UpdateVersionAttribute()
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
