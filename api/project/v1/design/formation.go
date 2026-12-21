// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package design

import (
	//nolint:staticcheck // ST1001: the recommended way of using the goa GSL package is with the . import
	. "goa.design/goa/v3/dsl"
)

// Allowed values for the project license and agreement fields. Each list holds
// the SPDX-style identifiers first, then the values the v1 platform already
// stores (and PCC offers), kept verbatim so a value synced from v1 is never
// rejected.
var (
	projectSoftwareLicenses = []any{
		"Apache-2.0", "MIT", "BSD-3-Clause", "BSD-2-Clause",
		"GPL-2.0-only", "GPL-2.0-or-later", "GPL-3.0-or-later", "LGPL-2.1-or-later",
		"MPL-2.0", "ISC", "EPL-2.0",
		// v1 values.
		"GPL-2.0", "GPL-3.0", "LGPL-2.1", "LGPL-3.0", "Community Specification License 1.0", "Other", "TBD / NA",
	}
	projectSpecificationLicenses = []any{
		"Community Specification License 1.0",
		"Joint Development Foundation Final Specification Agreement (FSA)",
		"OWFa 1.0 (Patent and Copyright Grants)", "OWFa 0.9 (Patent Only)",
		"CC-BY-4.0", "CC-BY-SA-4.0", "CC0-1.0", "Apache-2.0",
		// v1 values.
		"Community Specification License", "RAND-RF", "RAND", "International Mode", "W3C Mode",
		"Open Web Foundation Agreement 1.0 Mode", "No Patent License", "Not Applicable",
	}
	projectDocumentationLicenses = []any{"CC-BY-4.0", "CC-BY-SA-4.0", "CC0-1.0", "Apache-2.0", "MIT"}
	projectDataLicenses          = []any{
		"CDLA-Permissive-2.0", "CDLA-Permissive-1.0", "CDLA-Sharing-1.0", "OpenMDW-1.0", "ODbL-1.0", "CC-BY-4.0", "CC0-1.0",
	}
	projectContributionAgreementNeededValues = []any{"Yes", "No", "Not Defined"}
)

// ProjectFormation is the DSL type for a project's formation record.
var ProjectFormation = Type("ProjectFormation", func() {
	Description("A representation of a project's formation record: the license, contribution agreement and governance details the formation team maintains.")

	ProjectFormationAttributes()
})

// ProjectFormationAttributes is the DSL for every attribute of the formation record.
func ProjectFormationAttributes() {
	ProjectUIDAttribute()
	ProjectLicenseAndAgreementAttributes()
	ProjectCreatedAtAttribute()
	ProjectUpdatedAtAttribute()
}

// ProjectLicenseAndAgreementAttributes is the DSL for the project license, contribution
// agreement, governance document and repository fields. They are all optional, and on
// update every one that is omitted (or null) is cleared: the formation record is a full
// replace, so send the whole record back with the changes applied.
func ProjectLicenseAndAgreementAttributes() {
	Attribute("software_license", String, "The project's software license. On update: omit to clear (an empty string is rejected).", func() {
		Example("Apache-2.0")
		Enum(projectSoftwareLicenses...)
	})
	Attribute("specification_license", String, "The project's specification (patent) license. On update: omit to clear (an empty string is rejected).", func() {
		Example("Community Specification License 1.0")
		Enum(projectSpecificationLicenses...)
	})
	Attribute("documentation_license", String, "The project's documentation license. On update: omit to clear (an empty string is rejected).", func() {
		Example("CC-BY-4.0")
		Enum(projectDocumentationLicenses...)
	})
	Attribute("data_license", String, "The project's data license. On update: omit to clear (an empty string is rejected).", func() {
		Example("CDLA-Permissive-2.0")
		Enum(projectDataLicenses...)
	})
	Attribute("contribution_agreement_needed", String, "Whether contributors must sign a contribution agreement: Yes, No or Not Defined. On update: omit to clear (an empty string is rejected).", func() {
		Example("Yes")
		Enum(projectContributionAgreementNeededValues...)
	})
	Attribute("contribution_agreement_url", String, "The URL of the project's contribution agreement. On update: omit to clear (an empty string is rejected). When set it must be an http or https URL.", func() {
		Example("https://example.com/contribution-agreement.pdf")
		Format(FormatURI)
		MaxLength(2048)
	})
	Attribute("governance_document_url", String, "The URL of the project's governance document. The v1 platform and PCC call this the formation instruction. On update: omit to clear (an empty string is rejected). When set it must be an http or https URL.", func() {
		Example("https://example.com/governance.pdf")
		Format(FormatURI)
		MaxLength(2048)
	})
	Attribute("has_repositories", Boolean, "Whether the project has source repositories. Unset means true. A project marked false is exempt from requiring a source repository before Active. On update: omit to clear.", func() {
		Example(true)
	})
}

var _ = Service("project-service", func() {
	Method("get-project-formation", func() {
		Description("Get a single project's formation record. A project that has no formation record yet returns an empty record (only uid set) with ETag 0; send that ETag in If-Match to create it.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			VersionAttribute()
			ProjectUIDAttribute()
			Required("uid")
		})

		Result(func() {
			Attribute("project_formation", ProjectFormation)
			EtagAttribute()
			Required("project_formation")
		})

		Error("NotFound", NotFoundError, "Resource not found")
		Error("InternalServerError", InternalServerError, "Internal server error")
		Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")

		HTTP(func() {
			GET("/projects/{uid}/formation")
			Params(func() {
				Param("version:v")
				Param("uid")
			})
			Header("bearer_token:Authorization")
			Response(StatusOK, func() {
				Body("project_formation")
				Header("etag:ETag")
			})
			Response("NotFound", StatusNotFound)
			Response("InternalServerError", StatusInternalServerError)
			Response("ServiceUnavailable", StatusServiceUnavailable)
		})
	})

	Method("update-project-formation", func() {
		Description("Update a project's formation record. Update semantics: full replace (PUT), not a merge: every writable field that is omitted is cleared (a null value is also accepted and clears the field, but a body that is entirely null is rejected). created_at is kept from the stored record and updated_at is set by the server; neither is accepted as input. " +
			"For fields with an enum or URI format an empty string is rejected with 400, so omitting is the only way to clear them. " +
			"Field semantics on update (no field is required):\n\n" +
			"| Class | Fields | What to send |\n" +
			"|---|---|---|\n" +
			"| Cleared when omitted; \"\" is rejected | software_license, specification_license, documentation_license, data_license, contribution_agreement_needed | Omit to clear (the server also accepts null); otherwise one of the listed values. |\n" +
			"| Cleared when omitted; \"\" is rejected | contribution_agreement_url, governance_document_url | Omit to clear (the server also accepts null); otherwise an http or https URL. |\n" +
			"| Cleared when omitted | has_repositories | Omit (or null) to clear (unset means true); otherwise true or false. |\n" +
			"| Read-only / server-managed | uid (path parameter), created_at, updated_at | Not accepted as input. |\n\n" +
			"Concurrency: send the ETag from the matching GET in If-Match; it is required: a missing value returns 428, a stale value returns 412 (including a write that loses a race), and a non-numeric value returns 400. A project with no formation record yet has ETag 0: send If-Match: 0 to create the record, and a second create returns 412. If-Match is not enforced only when the service runs with SKIP_ETAG_VALIDATION=true, which is for local development.")

		Security(JWTAuth)

		Payload(func() {
			BearerTokenAttribute()
			XSyncAttribute()
			IfMatchAttribute()
			VersionAttribute()
			ProjectUIDAttribute()
			ProjectLicenseAndAgreementAttributes()
			Required("uid")
		})

		Result(ProjectFormation)

		Error("BadRequest", BadRequestError, "Bad request")
		Error("NotFound", NotFoundError, "Resource not found")
		Error("PreconditionFailed", PreconditionFailedError, "If-Match does not match the current revision")
		Error("PreconditionRequired", PreconditionRequiredError, "If-Match header is required")
		Error("InternalServerError", InternalServerError, "Internal server error")
		Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")

		HTTP(func() {
			PUT("/projects/{uid}/formation")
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
			Response("PreconditionFailed", StatusPreconditionFailed)
			Response("PreconditionRequired", StatusPreconditionRequired)
			Response("InternalServerError", StatusInternalServerError)
			Response("ServiceUnavailable", StatusServiceUnavailable)
		})
	})
})
