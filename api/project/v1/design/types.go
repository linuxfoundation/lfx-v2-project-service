// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package design

import (
	//nolint:staticcheck // ST1001: the recommended way of using the goa GSL package is with the . import
	. "goa.design/goa/v3/dsl"
)

// BearerTokenAttribute is a reusable token attribute for JWT authentication.
func BearerTokenAttribute() {
	Token("bearer_token", String, func() {
		Description("JWT token issued by Heimdall")
		Example("eyJhbGci...")
	})
}

// EtagAttribute is a reusable ETag header attribute (for responses).
func EtagAttribute() {
	Attribute("etag", String, "ETag header value", func() {
		Example("123")
	})
}

// XSyncAttribute is a reusable X-Sync header attribute.
// Deprecated: this header is accepted for backward compatibility but has no effect.
func XSyncAttribute() {
	Attribute("x_sync", Boolean, "Deprecated: accepted for backward compatibility but has no effect.", func() {
		Example(true)
	})
}

// IfMatchAttribute is a reusable If-Match header attribute (for conditional requests).
func IfMatchAttribute() {
	Attribute("if_match", String, "If-Match header value for conditional requests", func() {
		Example("123")
	})
}

// VersionAttribute is a reusable version attribute.
func VersionAttribute() {
	Attribute("version", String, "Version of the API", func() {
		Enum("1")
		Example("1")
	})
}

// ProjectFull is the DSL type for a project full.
var ProjectFull = Type("ProjectFull", func() {
	Description("A full representation of LF Projects with sub-objects populated.")

	ProjectBaseAttributes()
	ProjectSettingsAttributes()
})

// ProjectBase is the DSL type for a project base.
var ProjectBase = Type("ProjectBase", func() {
	Description("A base representation of LF Projects without sub-objects.")

	ProjectBaseAttributes()
})

// ProjectBaseAttributes is the DSL attributes for a project base.
func ProjectBaseAttributes() {
	ProjectUIDAttribute()
	ProjectSlugAttribute()
	ProjectDescriptionAttribute()
	ProjectNameAttribute()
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
	ProjectLicenseAndAgreementAttributes()
	ProjectAutojoinEnabledAttribute()
	ProjectFormationDateAttribute()
	ProjectLogoURLAttribute()
	ProjectRepositoryURLAttribute()
	ProjectWebsiteURLAttribute()
	ProjectContactEmailAttribute()
	ProjectCreatedAtAttribute()
	ProjectUpdatedAtAttribute()
}

// ProjectClassificationAttributes describes the v1 multi-value project classifications.
func ProjectClassificationAttributes() {
	Attribute("industry", ArrayOf(String), "Industry sectors to which the project applies. On update: omit (or null) to preserve the stored list, send [] to clear.")
	Attribute("technology", ArrayOf(String), "Technology sectors to which the project applies. On update: omit (or null) to preserve the stored list, send [] to clear.")
	Attribute("technical_activity_type", ArrayOf(String), "Technical activity types of the project. On update: omit (or null) to preserve the stored list, send [] to clear.")
}

// ProjectClassificationUpdateAttributes preserves explicit empty arrays in generated clients.
func ProjectClassificationUpdateAttributes() {
	for _, field := range []struct{ name, description string }{
		{"industry", "Industry sectors to which the project applies"},
		{"technology", "Technology sectors to which the project applies"},
		{"technical_activity_type", "Technical activity types of the project"},
	} {
		Attribute(field.name, ArrayOf(String), field.description+". On update: omit (or null) to preserve the stored list, send [] to clear.", func() {
			Meta("struct:tag:form", field.name)
			Meta("struct:tag:json", field.name)
			Meta("struct:tag:xml", field.name)
		})
	}
}

// ProjectSettings is the DSL type for a project settings.
var ProjectSettings = Type("ProjectSettings", func() {
	Description("A representation of LF Project settings.")

	ProjectSettingsAttributes()
})

// ProjectSettingsAttributes is the DSL attributes for a project settings.
func ProjectSettingsAttributes() {
	ProjectUIDAttribute()
	ProjectMissionStatementAttribute()
	ProjectAnnouncementDateAttribute()
	ProjectWritersAttribute()
	ProjectMeetingCoordinatorsAttribute()
	ProjectAuditorsAttribute()
	ProjectExecutiveDirectorAttribute()
	ProjectMentorshipProgramAdminsAttribute()
	ProjectProgramManagerAttribute()
	ProjectOpportunityOwnerAttribute()
	ProjectFormationLeadAttribute()
	ProjectFormationCommitteeUIDAttribute()
	ProjectFormationMailingListUIDAttribute()
	ProjectCreatedAtAttribute()
	ProjectUpdatedAtAttribute()
}

// ResolveProjectSlugResult is the DSL type for a project slug resolution result.
var ResolveProjectSlugResult = Type("ResolveProjectSlugResult", func() {
	Description("Result of resolving a project slug to its UID.")

	ProjectUIDAttribute()

	Required("uid")
})

//
// Project attributes
//

// ProjectUIDAttribute is the DSL attribute for a project UID.
func ProjectUIDAttribute() {
	Attribute("uid", String, "Project UID -- v2 uid, not related to v1 id directly", func() {
		// Read-only attribute
		Example("7cad5a8d-19d0-41a4-81a6-043453daf9ee")
		Format(FormatUUID)
	})
}

// ProjectSlugAttribute is the DSL attribute for a project slug.
func ProjectSlugAttribute() {
	Attribute("slug", String, "Project slug, a short slugified name of the project", func() {
		Example("project-slug")
		Format(FormatRegexp)
		Pattern(`^[a-z0-9][a-z0-9_\-]*[a-z0-9]$`)
	})
}

// ProjectNameAttribute is the DSL attribute for a project name.
// This attribute is used on response (read) types; it carries no Pattern or
// MinLength constraint so that legacy records whose names pre-date the
// write-side validation are not rejected by generated response validators.
func ProjectNameAttribute() {
	Attribute("name", String, "The pretty name of the project", func() {
		Example("Foo Foundation")
	})
}

// ProjectNameWriteAttribute is the DSL attribute for a project name on write
// (create / update) payloads.  It enforces MinLength(1) so that names cannot
// be empty on writes.
//
// No Pattern is used here: Go/Goa RE2 `\s` is ASCII-only while the server-side
// guard uses strings.TrimSpace (Unicode-aware), so any API-level pattern would
// either be inconsistent with the handler or require an OpenAPI-incompatible
// RE2 character class.  The server-side handleProjectGetAttribute function
// already rejects stored values whose TrimSpace'd form begins with '{'
// (returning an error instead of sending an ambiguous success payload), which
// is the real defence-in-depth.
func ProjectNameWriteAttribute() {
	Attribute("name", String, "The pretty name of the project. Required on create and update; must not be blank, start with '{' or contain control characters.", func() {
		MinLength(1)
		Example("Foo Foundation")
	})
}

// ProjectDescriptionAttribute is the DSL attribute for a project description.
func ProjectDescriptionAttribute() {
	Attribute("description", String, "A description of the project. Required on create and update (an empty string is accepted).", func() {
		Example("project foo is a project about bar")
	})
}

// ProjectStageAttribute is the DSL attribute for a project stage.
func ProjectStageAttribute() {
	Attribute("stage", String, "The stage of the project. On update: omit to clear it (an empty string is rejected). Omitting it skips the stage-gated legal-entity and dissolution-date rules for that write and, for a project stored as Prospect, restores the global writer, auditor and marketing-ops team grants withheld for Prospect. Send the current stage to keep it. Stages Formation - Engaged, Active and Archived require legal_entity_type; Archived requires entity_dissolution_date.", func() {
		Example("Formation - Exploratory")
		Enum(
			"Formation - Exploratory",
			"Formation - Engaged",
			"Active",
			"Archived",
			"Formation - On Hold",
			"Formation - Disengaged",
			"Prospect",
		)
	})
}

// ProjectCategoryAttribute is the DSL attribute for a project category.
func ProjectCategoryAttribute() {
	Attribute("category", String, "The category of the project. On update: omit to clear (an empty string is rejected).", func() {
		Example("Active")
		Enum(
			"Active",
			"Adopted",
			"Archived",
			"At-Large",
			"Early Adoption",
			"Emeritus",
			"Graduated",
			"Growth",
			"Idle",
			"Impact",
			"Incubating",
			"Kanister",
			"Mature",
			"Pre-LFESS",
			"Sandbox",
			"SIG",
			"Standards",
			"TAC",
			"Working Group",
			"TAG",
			"NONE",
		)
	})
}

// ProjectPublicAttribute is the DSL attribute for a project public flag.
func ProjectPublicAttribute() {
	Attribute("public", Boolean, "Whether the project is public. On update: omitting it stores false (the project becomes private); send the value you want.", func() {
		Example(true)
	})
}

// ProjectIsFoundationAttribute is the DSL attribute for a project is_foundation flag.
func ProjectIsFoundationAttribute() {
	Attribute("is_foundation", Boolean, "Whether the project is a foundation. On update: omitting it stores false; send the value you want.", func() {
		Example(false)
	})
}

// ProjectParentUIDAttribute is the DSL attribute for a project parent UID.
func ProjectParentUIDAttribute() {
	Attribute("parent_uid", String, "The UID of the parent project. Required on create and update (the property must be present). An empty string means no parent; otherwise it must be the UUID of an existing project other than this one. Changing it on update requires writer_guard on the old and the new parent when FGA is enabled.", func() {
		// Format(FormatUUID) is not included here so that the empty string (no parent) is accepted.
		// Server code validates a non-empty value is a valid UUID of an existing project.
		Example("7cad5a8d-19d0-41a4-81a6-043453daf9ee")
	})
}

// ProjectLogoURLAttribute is the DSL attribute for a project logo URL.
// Used on response types — no write-only constraints.
func ProjectLogoURLAttribute() {
	Attribute("logo_url", String, "The URL of the project logo", func() {
		Example("https://example.com/logo.svg")
		Format(FormatURI)
	})
}

// ProjectLogoURLWriteAttribute is the DSL attribute for a project logo URL on
// create/update payloads. The https pattern rejects non-https scheme URIs;
// full SSRF protection (IP blocklist, redirect policy) is applied by the logo
// conversion script at fetch time, not here.
func ProjectLogoURLWriteAttribute() {
	Attribute("logo_url", String, "The URL of the project logo. On update: omit to clear (an empty string is rejected).", func() {
		Example("https://example.com/logo.svg")
		Format(FormatURI)
		Pattern(`^https://`)
	})
}

// ProjectWebsiteURLAttribute is the DSL attribute for a project website URL.
func ProjectWebsiteURLAttribute() {
	Attribute("website_url", String, "The URL of the project website. On update: omit to clear (an empty string is rejected).", func() {
		Example("https://example.com")
		Format(FormatURI)
	})
}

// ProjectRepositoryURLAttribute is the DSL attribute for a project repository URL.
func ProjectRepositoryURLAttribute() {
	Attribute("repository_url", String, "The URL of the project repository. On update: omit to clear (an empty string is rejected).", func() {
		Example("https://example.com/project")
		Format(FormatURI)
	})
}

// ProjectContactEmailAttribute is the DSL attribute for a project's definitive contact email.
func ProjectContactEmailAttribute() {
	Attribute("contact_email", String, "The definitive contact email address for the project. On update: omit to clear (an empty string is rejected).", func() {
		Example("project-lead@example.com")
		Format(FormatEmail)
	})
}

// InviteInfo is the DSL type for pending invite metadata on a non-LFID user.
var InviteInfo = Type("InviteInfo", func() {
	Description("Pending invite details for a user who does not yet have an LFID.")
	Attribute("uid", String, "The UID of the invite", func() {
		Example("550e8400-e29b-41d4-a716-446655440000")
	})
	Attribute("email", String, "The email address the invite was sent to", func() {
		Example("john.doe@example.com")
	})
	Attribute("expires_at", String, "RFC3339 expiry timestamp of the invite", func() {
		Example("2026-06-18T00:00:00Z")
		Format(FormatDateTime)
	})
})

// AuditUserInfo is a display-only identity type for created_by/updated_by on viewer-readable
// resources. It intentionally omits email to avoid exposing PII to anonymous callers.
var AuditUserInfo = Type("AuditUserInfo", func() {
	Description("Display-only user identity for audit attribution on viewer-readable resources.")

	Attribute("name", String, "The full name of the user", func() {
		Example("John Doe")
	})
	Attribute("username", String, "The username/LFID of the user", func() {
		Example("johndoe123")
	})
	Attribute("avatar", String, "The avatar URL of the user", func() {
		Example("https://example.com/avatar.jpg")
		Pattern(`^$|^[a-zA-Z][a-zA-Z0-9+\-.]*:.+$`)
	})
})

// UserInfo is the DSL type for user information.
var UserInfo = Type("UserInfo", func() {
	Description("User information including profile details.")

	Attribute("name", String, "The full name of the user", func() {
		Example("John Doe")
	})
	Attribute("email", String, "The email address of the user", func() {
		Example("john.doe@example.com")
		Pattern(`^$|^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	})
	Attribute("username", String, "The username/LFID of the user", func() {
		Example("johndoe123")
	})
	Attribute("avatar", String, "The avatar URL of the user", func() {
		Example("https://example.com/avatar.jpg")
		Pattern(`^$|^[a-zA-Z][a-zA-Z0-9+\-.]*:.+$`)
	})
	Attribute("invite", InviteInfo, "Pending invite details; present only for users without an LFID. Server-managed — ignored on write requests.")
})

// ProjectAuditorsAttribute is the DSL attribute for a project auditors.
func ProjectAuditorsAttribute() {
	Attribute("auditors", ArrayOf(UserInfo), "A list of project auditors with their profile information. On settings update: omit or send [] to clear.", func() {
		Example([]map[string]interface{}{
			{
				"name":     "John Doe",
				"email":    "john.doe@example.com",
				"username": "johndoe123",
				"avatar":   "https://example.com/avatar1.jpg",
			},
			{
				"name":     "Jane Smith",
				"email":    "jane.smith@example.com",
				"username": "janesmith456",
				"avatar":   "https://example.com/avatar2.jpg",
			},
		})
	})
}

// ProjectWritersAttribute is the DSL attribute for a project writers.
func ProjectWritersAttribute() {
	Attribute("writers", ArrayOf(UserInfo), "A list of project writers with their profile information. On settings update: omit or send [] to clear.", func() {
		Example([]map[string]interface{}{
			{
				"name":     "Alice Johnson",
				"email":    "alice.johnson@example.com",
				"username": "alicejohnson789",
				"avatar":   "https://example.com/avatar3.jpg",
			},
			{
				"name":     "Bob Wilson",
				"email":    "bob.wilson@example.com",
				"username": "bobwilson101",
				"avatar":   "https://example.com/avatar4.jpg",
			},
		})
	})
}

// FormationLead is the v1 project formation contact; unlike UserInfo it does not carry an LFID.
var FormationLead = Type("FormationLead", func() {
	Description("Formation Lead contact details from the v1 project record.")
	Attribute("name", String, "Formation Lead name")
	Attribute("email", String, "Formation Lead email", func() {
		Pattern(`^$|^[a-zA-Z0-9._%+'\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	})
	Attribute("avatar", String, "Optional Formation Lead avatar URL")
})

// ProjectFormationLeadAttribute adds the Formation Lead to project settings.
func ProjectFormationLeadAttribute() {
	Attribute("formation_lead", FormationLead, "Formation Lead. On settings update: omit (or null) to preserve the stored value, send {} (or an object with empty name, email and avatar) to clear.")
}

// formationUIDPattern accepts a canonical UUID or the empty string. The empty
// string is allowed so a settings GET can be sent back as a PUT unchanged.
const formationUIDPattern = `^$|^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`

// formationMailingListUIDPattern accepts the empty string or an id of ASCII letters, digits, dot,
// underscore and hyphen. A mailing list uid is not always a UUID: lists synced from v1 carry the
// numeric Groups.io id (for example "157996"), while lists created in v2 carry a UUID, so a UUID-only
// pattern would reject real lists. The empty string is allowed for the same reason as formationUIDPattern.
const formationMailingListUIDPattern = `^$|^[A-Za-z0-9._-]{1,128}$`

// ProjectFormationCommitteeUIDAttribute marks which committee of the project is the formation committee.
func ProjectFormationCommitteeUIDAttribute() {
	Attribute("formation_committee_uid", String, "UID of the project's formation committee; On settings update: omit (or null) to preserve the stored value, send \"\" to clear. Ignored on create.", func() {
		Pattern(formationUIDPattern)
		Example("7cad5a8d-19d0-41a4-81a6-043453daf9ee")
	})
}

// ProjectFormationMailingListUIDAttribute marks which mailing list of the project is the formation mailing list.
func ProjectFormationMailingListUIDAttribute() {
	Attribute("formation_mailing_list_uid", String, "UID of the project's formation mailing list; On settings update: omit (or null) to preserve the stored value, send \"\" to clear. Ignored on create.", func() {
		Pattern(formationMailingListUIDPattern)
		Example("157996")
	})
}

// ProjectExecutiveDirectorAttribute is the DSL attribute for a project executive director.
func ProjectExecutiveDirectorAttribute() {
	Attribute("executive_director", UserInfo, "The executive director of the project with their profile information. On settings update: omit to clear.", func() {
		Example(map[string]interface{}{
			"name":     "Jane Smith",
			"email":    "jane.smith@example.com",
			"username": "janesmith456",
			"avatar":   "https://example.com/avatar.jpg",
		})
	})
}

// ProjectMentorshipProgramAdminsAttribute is the DSL attribute for project mentorship program administrators.
func ProjectMentorshipProgramAdminsAttribute() {
	Attribute("mentorship_program_admins", ArrayOf(UserInfo), "A list of project mentorship program administrators with their profile information. On settings update: omit (or null) to preserve the stored list, send [] to clear. On create, omitted means none.", func() {
		Example([]map[string]interface{}{
			{
				"name":     "Jane Smith",
				"email":    "jane.smith@example.com",
				"username": "janesmith456",
				"avatar":   "https://example.com/avatar.jpg",
			},
		})
	})
}

// ProjectMentorshipProgramAdminsUpdateAttribute is the update-request DSL
// attribute for project mentorship program administrators.
func ProjectMentorshipProgramAdminsUpdateAttribute() {
	Attribute("mentorship_program_admins", ArrayOf(UserInfo), "A list of project mentorship program administrators with their profile information. On settings update: omit (or null) to preserve the stored list, send [] to clear. On create, omitted means none.", func() {
		Meta("struct:tag:form", "mentorship_program_admins")
		Meta("struct:tag:json", "mentorship_program_admins")
		Meta("struct:tag:xml", "mentorship_program_admins")
		Example([]map[string]interface{}{
			{
				"name":     "Jane Smith",
				"email":    "jane.smith@example.com",
				"username": "janesmith456",
				"avatar":   "https://example.com/avatar.jpg",
			},
		})
	})
}

// ProjectProgramManagerAttribute is the DSL attribute for a project program manager.
func ProjectProgramManagerAttribute() {
	Attribute("program_manager", UserInfo, "The program manager of the project with their profile information. On settings update: omit to clear.", func() {
		Example(map[string]interface{}{
			"name":     "Jane Smith",
			"email":    "jane.smith@example.com",
			"username": "janesmith456",
			"avatar":   "https://example.com/avatar.jpg",
		})
	})
}

// ProjectOpportunityOwnerAttribute is the DSL attribute for a project opportunity owner.
func ProjectOpportunityOwnerAttribute() {
	Attribute("opportunity_owner", UserInfo, "The opportunity owner of the project with their profile information. On settings update: omit to clear.", func() {
		Example(map[string]interface{}{
			"name":     "Jane Smith",
			"email":    "jane.smith@example.com",
			"username": "janesmith456",
			"avatar":   "https://example.com/avatar.jpg",
		})
	})
}

// ProjectMeetingCoordinatorsAttribute is the DSL attribute for a project meeting coordinators.
func ProjectMeetingCoordinatorsAttribute() {
	Attribute("meeting_coordinators", ArrayOf(UserInfo), "A list of project meeting coordinators with their profile information. On settings update: omit or send [] to clear.", func() {
		Example([]map[string]interface{}{
			{
				"name":     "John Doe",
				"email":    "john.doe@example.com",
				"username": "johndoe123",
				"avatar":   "https://example.com/avatar1.jpg",
			},
			{
				"name":     "Jane Smith",
				"email":    "jane.smith@example.com",
				"username": "janesmith456",
				"avatar":   "https://example.com/avatar2.jpg",
			},
		})
	})
}

// ProjectLegalEntityTypeAttribute is the DSL attribute for a project legal entity type.
func ProjectLegalEntityTypeAttribute() {
	Attribute("legal_entity_type", String, "The legal entity type of the project. On update: omit to clear (an empty string is rejected). \"None\" counts as undefined. Required when the stage is Formation - Engaged, Active or Archived (a 400 names the rule). The types Subproject and Series LLC then also require legal_parent_uid and parent_uid; Series LLC requires one of the designated legal parents (LF Projects, LLC or JDF Projects LLC).", func() {
		Example("Subproject")
		Enum(
			"Subproject",
			"Incorporated Entity",
			"Series LLC",
			"Unofficial Subproject",
			"Internal Allocation",
			"None",
		)
	})
}

// ProjectLegalEntityNameAttribute is the DSL attribute for a project legal entity name.
func ProjectLegalEntityNameAttribute() {
	Attribute("legal_entity_name", String, "The legal entity name of the project. On update: omit or send \"\" to clear. Required when the stage is Active or Archived for every type except Unofficial Subproject, Internal Allocation and Series LLC. When the legal parent is LF Projects, LLC it must end with \"a Series of LF Projects, LLC\"; for JDF Projects LLC it must start with \"Joint Development Foundation Projects, LLC,\".", func() {
		Example("Example Foundation LLC")
	})
}

// ProjectLegalParentUIDAttribute is the DSL attribute for a project legal parent UID.
func ProjectLegalParentUIDAttribute() {
	Attribute("legal_parent_uid", String, "The UID of the legal parent entity. On update: omit to clear (an empty string is rejected). Setting or changing this field requires a reference to an existing project. Required for types Subproject and Series LLC when the stage is Formation - Engaged, Active or Archived.", func() {
		Example("7cad5a8d-19d0-41a4-81a6-043453daf9ee")
		Format(FormatUUID)
	})
}

// ProjectFundingAttribute is the DSL attribute for a project funding status.
func ProjectFundingAttribute() {
	Attribute("funding", String, "The funding status of the project. On update: omit to clear (an empty string is rejected). \"Supported by Parent Project\" requires a non-empty parent_uid.", func() {
		Example("Funded")
		Enum(
			"Funded",
			"Unfunded",
			"Supported by Parent Project",
		)
	})
}

// ProjectFundingModelAttribute is the DSL attribute for a project funding model.
func ProjectFundingModelAttribute() {
	Attribute("funding_model", ArrayOf(String), "A list of funding models for the project. On update: omit or send [] to clear.", func() {
		Example([]string{"Crowdfunding"})
		// Each string element must be one of the enum values
		Elem(func() {
			Enum(
				"Crowdfunding",
				"Membership",
				"Alternate Funding",
			)
		})
	})
}

// ProjectCharterURLAttribute is the DSL attribute for a project charter URL.
func ProjectCharterURLAttribute() {
	Attribute("charter_url", String, "The URL of the project charter document. On update: omit to clear (an empty string is rejected). When set it must be an http or https URL.", func() {
		Example("https://example.com/charter.pdf")
		Format(FormatURI)
	})
}

// ProjectEntityDissolutionDateAttribute is the DSL attribute for a project entity dissolution date.
func ProjectEntityDissolutionDateAttribute() {
	Attribute("entity_dissolution_date", String, "The date the project entity was dissolved. Conditionally required: required when the resulting stage is \"Archived\" (updates always enforce it; create may skip it only while the temporary import waiver is active). Not required for any other stage. On update: omit to clear, or send \"0001-01-01\" (an empty string is rejected). Omitting it on a project that is being sent as Archived returns 400.", func() {
		Example("2021-12-31")
		Format(FormatDate)
	})
}

// ProjectEntityFormationDocumentURLAttribute is the DSL attribute for a project entity formation document URL.
func ProjectEntityFormationDocumentURLAttribute() {
	Attribute("entity_formation_document_url", String, "The URL of the project entity formation document. On update: omit to clear (an empty string is rejected). When set it must be an http or https URL.", func() {
		Example("https://example.com/formation.pdf")
		Format(FormatURI)
	})
}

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

// withClear returns the allowed values plus the empty string, which clears a field
// that is otherwise kept when omitted.
func withClear(values []any) []any {
	return append([]any{""}, values...)
}

// ProjectLicenseAndAgreementAttributes is the DSL for the project license, contribution
// agreement, governance document and repository fields. They are all optional.
// software_license, specification_license, contribution_agreement_needed,
// contribution_agreement_url and governance_document_url sync with v1 and are cleared
// when omitted on update. documentation_license, data_license and has_repositories
// exist only in v2 and are kept when omitted, so a v1 sync write does not erase them.
func ProjectLicenseAndAgreementAttributes() {
	Attribute("software_license", String, "The project's software license. On update: omit to clear (an empty string is rejected).", func() {
		Example("Apache-2.0")
		Enum(projectSoftwareLicenses...)
	})
	Attribute("specification_license", String, "The project's specification (patent) license. On update: omit to clear (an empty string is rejected).", func() {
		Example("Community Specification License 1.0")
		Enum(projectSpecificationLicenses...)
	})
	Attribute("documentation_license", String, "The project's documentation license. On update: omit (or null) to keep the stored value, send an empty string to clear.", func() {
		Example("CC-BY-4.0")
		Enum(withClear(projectDocumentationLicenses)...)
	})
	Attribute("data_license", String, "The project's data license. On update: omit (or null) to keep the stored value, send an empty string to clear.", func() {
		Example("CDLA-Permissive-2.0")
		Enum(withClear(projectDataLicenses)...)
	})
	Attribute("contribution_agreement_needed", String, "Whether contributors must sign a contribution agreement: Yes, No or Not Defined. On update: omit to clear (an empty string is rejected).", func() {
		Example("Yes")
		Enum(projectContributionAgreementNeededValues...)
	})
	Attribute("contribution_agreement_url", String, "The URL of the project's contribution agreement. On update: omit to clear (an empty string is rejected). When set it must be an http or https URL.", func() {
		Example("https://example.com/contribution-agreement.pdf")
		Format(FormatURI)
	})
	Attribute("governance_document_url", String, "The URL of the project's governance document. The v1 platform and PCC call this the formation instruction. On update: omit to clear (an empty string is rejected). When set it must be an http or https URL.", func() {
		Example("https://example.com/governance.pdf")
		Format(FormatURI)
	})
	Attribute("has_repositories", Boolean, "Whether the project has source repositories. Unset means true. A project marked false is exempt from requiring a source repository before Active. On update: omit (or null) to keep the stored value.", func() {
		Example(true)
	})
}

// ProjectAutojoinEnabledAttribute is the DSL attribute for a project autojoin enabled flag.
func ProjectAutojoinEnabledAttribute() {
	Attribute("autojoin_enabled", Boolean, "Whether autojoin is enabled for the project. On update: omitting it stores false; send the value you want.", func() {
		Example(false)
	})
}

// ProjectFormationDateAttribute is the DSL attribute for a project formation date.
func ProjectFormationDateAttribute() {
	Attribute("formation_date", String, "The date the project was formed. On update: omit to clear, or send \"0001-01-01\" (an empty string is rejected). Required when the stage is Active or Archived for every legal_entity_type except Unofficial Subproject, Internal Allocation and Series LLC.", func() {
		Example("2021-01-01")
		Format(FormatDate)
	})
}

// ProjectAnnouncementDateAttribute is the DSL attribute for a project announcement date.
func ProjectAnnouncementDateAttribute() {
	Attribute("announcement_date", String, "The date the project was announced. On settings update: omit to clear (an empty string is rejected).", func() {
		Example("2021-01-01")
		Format(FormatDate)
	})
}

// ProjectCreatedAtAttribute is the DSL attribute for a project created at timestamp.
func ProjectCreatedAtAttribute() {
	Attribute("created_at", String, "The date and time the project was created", func() {
		// Read-only attribute
		Example("2021-01-01T00:00:00Z")
		Format(FormatDateTime)
	})
}

// ProjectUpdatedAtAttribute is the DSL attribute for a project updated at timestamp.
func ProjectUpdatedAtAttribute() {
	Attribute("updated_at", String, "The date and time the project was last updated", func() {
		// Read-only attribute
		Example("2021-01-01T00:00:00Z")
		Format(FormatDateTime)
	})
}

// ProjectMissionStatementAttribute is the DSL attribute for a project mission statement.
func ProjectMissionStatementAttribute() {
	Attribute("mission_statement", String, "The mission statement of the project. On settings update: omit or send \"\" to clear.", func() {
		Example("The mission of the project is to build a sustainable ecosystem around open source projects to accelerate technology development and industry adoption.")
	})
}

//
// Error types
//

// BadRequestError is the DSL type for a bad request error.
var BadRequestError = Type("BadRequestError", func() {
	Attribute("code", String, "HTTP status code", func() {
		Example("400")
	})
	Attribute("message", String, "Error message", func() {
		Example("The request was invalid.")
	})
	Required("code", "message")
})

// NotFoundError is the DSL type for a not found error.
var NotFoundError = Type("NotFoundError", func() {
	Attribute("code", String, "HTTP status code", func() {
		Example("404")
	})
	Attribute("message", String, "Error message", func() {
		Example("The resource was not found.")
	})
	Required("code", "message")
})

// ForbiddenError is the DSL type for a forbidden error.
var ForbiddenError = Type("ForbiddenError", func() {
	Attribute("code", String, "HTTP status code", func() {
		Example("403")
	})
	Attribute("message", String, "Error message", func() {
		Example("The caller lacks the required permission.")
	})
	Required("code", "message")
})

// ConflictError is the DSL type for a conflict error.
var ConflictError = Type("ConflictError", func() {
	Attribute("code", String, "HTTP status code", func() {
		Example("409")
	})
	Attribute("message", String, "Error message", func() {
		Example("The resource already exists.")
	})
	Required("code", "message")
})

// InternalServerError is the DSL type for an internal server error.
var InternalServerError = Type("InternalServerError", func() {
	Attribute("code", String, "HTTP status code", func() {
		Example("500")
	})
	Attribute("message", String, "Error message", func() {
		Example("An internal server error occurred.")
	})
	Required("code", "message")
})

// ServiceUnavailableError is the DSL type for a service unavailable error.
var ServiceUnavailableError = Type("ServiceUnavailableError", func() {
	Attribute("code", String, "HTTP status code", func() {
		Example("503")
	})
	Attribute("message", String, "Error message", func() {
		Example("The service is unavailable.")
	})
	Required("code", "message")
})

//
// Shared sub-resource attributes
//

// ResourceUIDAttribute is the DSL attribute for a sub-resource UID path parameter.
func ResourceUIDAttribute(field, description string) {
	Attribute(field, String, description, func() {
		Format(FormatUUID)
		Example("7cad5a8d-19d0-41a4-81a6-043453daf9ee")
	})
}

// ResourceNameAttribute is the DSL attribute for a sub-resource name.
func ResourceNameAttribute(field, description string) {
	Attribute(field, String, description, func() {
		MinLength(1)
		Example("My Resource")
	})
}

// ResourceDescriptionAttribute is the DSL attribute for a sub-resource description.
func ResourceDescriptionAttribute(field, description string) {
	Attribute(field, String, description, func() {
		Example("A description of the resource")
	})
}

// ResourceAuditUserAttributes adds created_by and updated_by display-only identity objects.
// Uses AuditUserInfo (no email) so viewer-level callers, including anonymous principals on
// public projects, do not receive the writer's primary email address.
func ResourceAuditUserAttributes() {
	Attribute("created_by", AuditUserInfo, "User who created this resource", func() {
		Example(map[string]interface{}{
			"name":     "John Doe",
			"username": "johndoe",
			"avatar":   "https://example.com/avatar.jpg",
		})
	})
	Attribute("updated_by", AuditUserInfo, "User who last updated this resource", func() {
		Example(map[string]interface{}{
			"name":     "John Doe",
			"username": "johndoe",
			"avatar":   "https://example.com/avatar.jpg",
		})
	})
}

// ResourceCreatedByAttribute is the DSL attribute for the username who created a resource.
func ResourceCreatedByAttribute(field string) {
	Attribute(field, String, "Username of the principal who created this resource", func() {
		Example("johndoe")
	})
}

// ResourceTimestampAttribute is the DSL attribute for a created_at / updated_at timestamp.
func ResourceTimestampAttribute(field string) {
	Attribute(field, String, "RFC3339 timestamp", func() {
		Format(FormatDateTime)
		Example("2024-01-01T00:00:00Z")
	})
}

//
// ProjectLink types
//

// ProjectLink is the DSL type for a project link.
var ProjectLink = Type("ProjectLink", func() {
	Description("A URL bookmark associated with a project.")
	ResourceUIDAttribute("uid", "Link UID")
	ResourceUIDAttribute("project_uid", "Project UID this link belongs to")
	ResourceUIDAttribute("folder_uid", "Folder UID that this link belongs to (optional)")
	ResourceNameAttribute("name", "Link display name")
	Attribute("url", String, "The URL of the link", func() {
		Format(FormatURI)
		Example("https://example.com")
	})
	ResourceDescriptionAttribute("description", "A description of the link")
	ResourceAuditUserAttributes()
	ResourceTimestampAttribute("created_at")
	ResourceTimestampAttribute("updated_at")
})

//
// ProjectFolder types
//

// ProjectFolder is the DSL type for a project folder.
var ProjectFolder = Type("ProjectFolder", func() {
	Description("An organizational folder for project links and documents.")
	ResourceUIDAttribute("uid", "Folder UID")
	ResourceUIDAttribute("project_uid", "Project UID this folder belongs to")
	ResourceNameAttribute("name", "Folder display name")
	ResourceAuditUserAttributes()
	ResourceTimestampAttribute("created_at")
	ResourceTimestampAttribute("updated_at")
})

//
// ProjectDocument types
//

// ProjectDocument is the DSL type for a project document.
var ProjectDocument = Type("ProjectDocument", func() {
	Description("A file attachment associated with a project.")
	ResourceUIDAttribute("uid", "Document UID")
	ResourceUIDAttribute("project_uid", "Project UID this document belongs to")
	ResourceUIDAttribute("folder_uid", "Folder UID that this document belongs to (optional)")
	ResourceNameAttribute("name", "Document display name")
	ResourceDescriptionAttribute("description", "A description of the document")
	Attribute("file_name", String, "Original uploaded file name", func() {
		Example("report.pdf")
	})
	Attribute("file_size", Int64, "File size in bytes", func() {
		Example(int64(204800))
	})
	Attribute("content_type", String, "MIME type of the file", func() {
		Example("application/pdf")
	})
	ResourceAuditUserAttributes()
	ResourceTimestampAttribute("created_at")
	ResourceTimestampAttribute("updated_at")
})
