// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package design

import (
	//nolint:staticcheck // ST1001: the recommended way of using the goa GSL package is with the . import
	. "goa.design/goa/v3/dsl"
)

var _ = Service("project-service", func() {
	Method("create-project-link", func() {
		Description("Create a new link for a project.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			XSyncAttribute()
			VersionAttribute()
			ProjectUIDAttribute()
			Attribute("name", String, "Link display name", func() {
				MinLength(1)
				MaxLength(255)
				Example("My Resource")
			})
			Attribute("url", String, "The URL of the link", func() {
				Format(FormatURI)
				MaxLength(2048)
				Example("https://example.com")
			})
			Attribute("description", String, "A description of the link", func() {
				MaxLength(4096)
				Example("A description of the resource")
			})
			ResourceUIDAttribute("folder_uid", "Folder UID to place the link in (optional)")
			Required("uid", "name", "url")
		})

		Result(ProjectLink)

		Error("BadRequest", BadRequestError, "Bad request")
		Error("NotFound", NotFoundError, "Project not found")
		Error("InternalServerError", InternalServerError, "Internal server error")
		Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")

		HTTP(func() {
			POST("/projects/{uid}/links")
			Params(func() {
				Param("version:v")
				Param("uid")
			})
			Header("bearer_token:Authorization")
			Header("x_sync:X-Sync")
			Response(StatusCreated)
			Response("BadRequest", StatusBadRequest)
			Response("NotFound", StatusNotFound)
			Response("InternalServerError", StatusInternalServerError)
			Response("ServiceUnavailable", StatusServiceUnavailable)
		})
	})

	Method("get-project-link", func() {
		Description("Get a single project link.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			VersionAttribute()
			ProjectUIDAttribute()
			ResourceUIDAttribute("link_uid", "Link UID")
			Required("uid", "link_uid")
		})

		Result(func() {
			Attribute("link", ProjectLink)
			EtagAttribute()
			Required("link")
		})

		Error("NotFound", NotFoundError, "Resource not found")
		Error("InternalServerError", InternalServerError, "Internal server error")
		Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")

		HTTP(func() {
			GET("/projects/{uid}/links/{link_uid}")
			Params(func() {
				Param("version:v")
				Param("uid")
				Param("link_uid")
			})
			Header("bearer_token:Authorization")
			Response(StatusOK, func() {
				Body("link")
				Header("etag:ETag")
			})
			Response("NotFound", StatusNotFound)
			Response("InternalServerError", StatusInternalServerError)
			Response("ServiceUnavailable", StatusServiceUnavailable)
		})
	})

	Method("update-project-link", func() {
		Description("Update a project link. Full replace: omitting description clears it, and omitting folder_uid moves the link to the project root. Update semantics: full replace (PUT), not a merge. name and url are required. The server keeps the creation audit fields from the stored record." +
			" Concurrency: send the ETag from the matching GET in If-Match; it is required (a missing or non-numeric value returns 400), and a stale value returns 409 (this service predates the 412/428 convention). If-Match is not enforced only when the service runs with SKIP_ETAG_VALIDATION=true, which is for local development.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			XSyncAttribute()
			IfMatchAttribute()
			VersionAttribute()
			ProjectUIDAttribute()
			ResourceUIDAttribute("link_uid", "Link UID")
			Attribute("name", String, "Link display name", func() {
				MinLength(1)
				MaxLength(255)
				Example("My Resource")
			})
			Attribute("url", String, "The URL of the link", func() {
				Format(FormatURI)
				MaxLength(2048)
				Example("https://example.com")
			})
			Attribute("description", String, "A description of the link", func() {
				MaxLength(4096)
				Example("A description of the resource")
			})
			ResourceUIDAttribute("folder_uid", "Folder UID to place the link in (omit for the project root)")
			Required("uid", "link_uid", "name", "url")
		})

		Result(ProjectLink)

		Error("BadRequest", BadRequestError, "Bad request")
		Error("NotFound", NotFoundError, "Link or folder not found")
		Error("Conflict", ConflictError, "Revision mismatch")
		Error("InternalServerError", InternalServerError, "Internal server error")
		Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")

		HTTP(func() {
			PUT("/projects/{uid}/links/{link_uid}")
			Params(func() {
				Param("version:v")
				Param("uid")
				Param("link_uid")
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

	Method("delete-project-link", func() {
		Description("Delete a project link.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			XSyncAttribute()
			IfMatchAttribute()
			VersionAttribute()
			ProjectUIDAttribute()
			ResourceUIDAttribute("link_uid", "Link UID")
			Required("uid", "link_uid")
		})

		Error("BadRequest", BadRequestError, "Bad request")
		Error("NotFound", NotFoundError, "Resource not found")
		Error("Conflict", ConflictError, "Revision mismatch")
		Error("InternalServerError", InternalServerError, "Internal server error")
		Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")

		HTTP(func() {
			DELETE("/projects/{uid}/links/{link_uid}")
			Params(func() {
				Param("version:v")
				Param("uid")
				Param("link_uid")
			})
			Header("bearer_token:Authorization")
			Header("x_sync:X-Sync")
			Header("if_match:If-Match")
			Response(StatusNoContent)
			Response("BadRequest", StatusBadRequest)
			Response("NotFound", StatusNotFound)
			Response("Conflict", StatusConflict)
			Response("InternalServerError", StatusInternalServerError)
			Response("ServiceUnavailable", StatusServiceUnavailable)
		})
	})
})
