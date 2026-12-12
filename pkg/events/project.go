// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

// Package events contains the wire types for NATS events published by the
// project service. Any struct that appears in a NATS message payload lives
// here so other services can import the canonical definitions.
//
// Convention: if a type is used in a NATS message payload it belongs in
// pkg/events, not internal/. Internal domain types may differ from event
// types; explicit converters in internal/service map between them.
package events

import "time"

const (
	// OriginClaim is the optional signed Heimdall JWT claim used to identify a write's source.
	OriginClaim = "lfx_origin"
	// OriginV1SyncHelper identifies writes relayed from v1, independently of the human actor.
	OriginV1SyncHelper = "v1_sync_helper"
)

// InviteInfo holds the pending invite metadata for a user without an LFID.
type InviteInfo struct {
	UID       string     `json:"uid"`
	Email     string     `json:"email"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// UserInfo is the user representation used in project event payloads.
type UserInfo struct {
	Name     string      `json:"name"`
	Email    string      `json:"email"`
	Username string      `json:"username"`
	Avatar   string      `json:"avatar"`
	Invite   *InviteInfo `json:"invite,omitempty"`
}

// FormationLead is the v1 project formation contact (not an LFID role).
type FormationLead struct {
	Name   string `json:"name"`
	Email  string `json:"email"`
	Avatar string `json:"avatar"`
}

// ProjectSettings is the project-settings representation used in event payloads.
type ProjectSettings struct {
	UID                     string         `json:"uid"`
	MissionStatement        string         `json:"mission_statement"`
	AnnouncementDate        *time.Time     `json:"announcement_date"`
	Auditors                []UserInfo     `json:"auditors"`
	Writers                 []UserInfo     `json:"writers"`
	MeetingCoordinators     []UserInfo     `json:"meeting_coordinators"`
	ExecutiveDirector       *UserInfo      `json:"executive_director,omitempty"`
	MentorshipProgramAdmins []UserInfo     `json:"mentorship_program_admins"`
	ProgramManager          *UserInfo      `json:"program_manager,omitempty"`
	OpportunityOwner        *UserInfo      `json:"opportunity_owner,omitempty"`
	FormationLead           *FormationLead `json:"formation_lead,omitempty"`
	FormationCommitteeUID   *string        `json:"formation_committee_uid,omitempty"`
	FormationMailingListUID *string        `json:"formation_mailing_list_uid,omitempty"`
	CreatedAt               *time.Time     `json:"created_at"`
	UpdatedAt               *time.Time     `json:"updated_at"`
}

// Actor represents the user who triggered a settings change.
type Actor struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Email    string `json:"email"`
}

// ProjectSettingsUpdatedMessage is published on
// lfx.projects-api.project_settings.updated whenever project settings change.
// It carries both the before and after states so subscribers can diff them.
type ProjectSettingsUpdatedMessage struct {
	ProjectUID  string          `json:"project_uid"`
	OldSettings ProjectSettings `json:"old_settings"`
	NewSettings ProjectSettings `json:"new_settings"`
	Actor       Actor           `json:"actor"`
	// Origin comes only from the validated JWT claim, never from request headers or payloads.
	// Empty means legacy/unspecified origin and must not be inferred from Actor.
	Origin            string   `json:"origin,omitempty"`
	NotificationRoles []string `json:"notification_roles,omitempty"`
}

// ProjectDocumentCreatedMessage is published on lfx.projects-api.project_document.created
// when a file document is uploaded to a project.
type ProjectDocumentCreatedMessage struct {
	ProjectUID  string `json:"project_uid"`
	DocumentUID string `json:"document_uid"`
	Name        string `json:"name"`
	FileName    string `json:"file_name"`
	FolderUID   string `json:"folder_uid,omitempty"`
	CreatedBy   string `json:"created_by"`
}

// ProjectLinkCreatedMessage is published on lfx.projects-api.project_link.created
// when a link is added to a project.
type ProjectLinkCreatedMessage struct {
	ProjectUID string `json:"project_uid"`
	LinkUID    string `json:"link_uid"`
	Name       string `json:"name"`
	URL        string `json:"url"`
	FolderUID  string `json:"folder_uid,omitempty"`
	CreatedBy  string `json:"created_by"`
}

// InviteAccepted is the NATS event payload published by the LFX self-serve web app
// on lfx.invite.accepted when a user completes LFID account creation and accepts
// their invite. Resource services subscribe to this subject to promote the user from
// email-only to LFID and clean up pending invite state.
type InviteAccepted struct {
	InviteUID string `json:"invite_uid"`
	Username  string `json:"username"`
}

// V1UserDeletedEvent is the payload published by v1-sync-helper on
// lfx.v1-sync-helper.user.deleted when a merged user record is soft-deleted.
// Username is the normalized LFID; Email is the deleted account's primary email when
// available so scrubbers can distinguish LFID reuse.
type V1UserDeletedEvent struct {
	Username string `json:"username"`
	Email    string `json:"email,omitempty"`
}

// UserEmailVerifiedEvent is the payload published by the auth service on
// lfx.auth-service.user_email_verified when a user is first seen with a verified primary email.
// Username is the user's LFID and Email the verified address. The event travels over an
// unauthenticated bus, so subscribers re-resolve Email through the auth service before
// trusting Username.
type UserEmailVerifiedEvent struct {
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Timestamp time.Time `json:"timestamp"`
}
