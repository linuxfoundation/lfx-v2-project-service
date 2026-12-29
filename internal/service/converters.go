// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"strings"
	"time"

	fgaconstants "github.com/linuxfoundation/lfx-v2-fga-sync/pkg/constants"
	fgatypes "github.com/linuxfoundation/lfx-v2-fga-sync/pkg/types"
	projsvc "github.com/linuxfoundation/lfx-v2-project-service/api/project/v1/gen/project_service"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain/models"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/events"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/misc"
)

// ConvertToProjectFull merges ProjectBase and ProjectSettings into ProjectFull
func ConvertToProjectFull(base *models.ProjectBase, settings *models.ProjectSettings) *projsvc.ProjectFull {
	if base == nil {
		return nil
	}

	// Start with required fields
	full := &projsvc.ProjectFull{
		UID:  &base.UID,
		Slug: &base.Slug,
		// Public, IsFoundation and AutojoinEnabled are always included as they're booleans with meaningful zero values
		Public:          &base.Public,
		IsFoundation:    &base.IsFoundation,
		AutojoinEnabled: &base.AutojoinEnabled,
	}

	// Only set string fields if they're not empty
	if base.Name != "" {
		full.Name = &base.Name
	}
	if base.Description != "" {
		full.Description = &base.Description
	}
	if base.ParentUID != "" {
		full.ParentUID = &base.ParentUID
	}
	if base.Stage != "" {
		full.Stage = &base.Stage
	}
	if base.Category != "" {
		full.Category = &base.Category
	}
	if base.LegalEntityType != "" {
		full.LegalEntityType = &base.LegalEntityType
	}
	if base.LegalEntityName != "" {
		full.LegalEntityName = &base.LegalEntityName
	}
	if base.LegalParentUID != "" {
		full.LegalParentUID = &base.LegalParentUID
	}
	if base.Funding != "" {
		full.Funding = &base.Funding
	}
	if base.CharterURL != "" {
		full.CharterURL = &base.CharterURL
	}
	if base.LogoURL != "" {
		full.LogoURL = &base.LogoURL
	}
	if base.WebsiteURL != "" {
		full.WebsiteURL = &base.WebsiteURL
	}
	if base.RepositoryURL != "" {
		full.RepositoryURL = &base.RepositoryURL
	}
	if base.ContactEmail != "" {
		full.ContactEmail = &base.ContactEmail
	}
	if base.EntityFormationDocumentURL != "" {
		full.EntityFormationDocumentURL = &base.EntityFormationDocumentURL
	}

	// Only set array fields if they're not empty
	if len(base.FundingModel) > 0 {
		full.FundingModel = base.FundingModel
	}
	// Retain nil vs empty slices for the classification fields on read.
	full.Industry = base.Industry
	full.Technology = base.Technology
	full.TechnicalActivityType = base.TechnicalActivityType
	// Handle base fields that are pointers
	if base.CreatedAt != nil {
		full.CreatedAt = misc.StringPtr(base.CreatedAt.Format(time.RFC3339))
	}
	if base.UpdatedAt != nil {
		full.UpdatedAt = misc.StringPtr(base.UpdatedAt.Format(time.RFC3339))
	}
	if base.EntityDissolutionDate != nil {
		full.EntityDissolutionDate = misc.StringPtr(base.EntityDissolutionDate.Format(time.DateOnly))
	}
	if base.FormationDate != nil {
		full.FormationDate = misc.StringPtr(base.FormationDate.Format(time.DateOnly))
	}

	// Add settings fields if available
	if settings != nil {
		// Only set string fields if they're not empty
		if settings.MissionStatement != "" {
			full.MissionStatement = &settings.MissionStatement
		}

		// Only set array fields if they're not empty
		if len(settings.Writers) > 0 {
			full.Writers = convertUsersToAPI(settings.Writers)
		}
		if len(settings.Auditors) > 0 {
			full.Auditors = convertUsersToAPI(settings.Auditors)
		}
		if len(settings.MeetingCoordinators) > 0 {
			full.MeetingCoordinators = convertUsersToAPI(settings.MeetingCoordinators)
		}
		if settings.ExecutiveDirector != nil {
			full.ExecutiveDirector = convertUserToAPI(settings.ExecutiveDirector)
		}
		if len(settings.MentorshipProgramAdmins) > 0 {
			full.MentorshipProgramAdmins = convertUsersToAPI(settings.MentorshipProgramAdmins)
		}
		if settings.ProgramManager != nil {
			full.ProgramManager = convertUserToAPI(settings.ProgramManager)
		}
		if settings.OpportunityOwner != nil {
			full.OpportunityOwner = convertUserToAPI(settings.OpportunityOwner)
		}
		full.FormationLead = formationLeadToAPI(settings.FormationLead)
		full.FormationCommitteeUID = settings.FormationCommitteeUID
		full.FormationMailingListUID = settings.FormationMailingListUID

		// Handle settings fields that are pointers
		if settings.AnnouncementDate != nil {
			full.AnnouncementDate = misc.StringPtr(settings.AnnouncementDate.Format(time.DateOnly))
		}
	}

	return full
}

// ConvertToDBProjectBase converts a project service project to a project database representation.
func ConvertToDBProjectBase(project *projsvc.ProjectBase) (*models.ProjectBase, error) {
	if project == nil {
		return new(models.ProjectBase), nil
	}

	currentTime := time.Now().UTC()

	p := new(models.ProjectBase)
	if project.UID != nil {
		p.UID = *project.UID
	}
	if project.Slug != nil {
		p.Slug = *project.Slug
	}
	if project.Name != nil {
		p.Name = *project.Name
	}
	if project.Description != nil {
		p.Description = *project.Description
	}
	if project.Public != nil {
		p.Public = *project.Public
	}
	if project.IsFoundation != nil {
		p.IsFoundation = *project.IsFoundation
	}
	if project.ParentUID != nil {
		p.ParentUID = *project.ParentUID
	}
	if project.Stage != nil {
		p.Stage = *project.Stage
	}
	if project.Category != nil {
		p.Category = *project.Category
	}
	if project.LegalEntityType != nil {
		p.LegalEntityType = *project.LegalEntityType
	}
	if project.LegalEntityName != nil {
		p.LegalEntityName = *project.LegalEntityName
	}
	if project.LegalParentUID != nil {
		p.LegalParentUID = *project.LegalParentUID
	}
	if project.Funding != nil {
		p.Funding = *project.Funding
	}
	if project.FundingModel != nil {
		p.FundingModel = project.FundingModel
	}
	p.Industry = project.Industry
	p.Technology = project.Technology
	p.TechnicalActivityType = project.TechnicalActivityType
	if project.EntityDissolutionDate != nil {
		entityDissolutionDate, err := time.Parse(time.DateOnly, *project.EntityDissolutionDate)
		if err != nil {
			return nil, err
		}
		p.EntityDissolutionDate = &entityDissolutionDate
	}
	if project.EntityFormationDocumentURL != nil {
		p.EntityFormationDocumentURL = *project.EntityFormationDocumentURL
	}
	if project.FormationDate != nil {
		formationDate, err := time.Parse(time.DateOnly, *project.FormationDate)
		if err != nil {
			return nil, err
		}
		p.FormationDate = &formationDate
	}
	if project.AutojoinEnabled != nil {
		p.AutojoinEnabled = *project.AutojoinEnabled
	}
	if project.CharterURL != nil {
		p.CharterURL = *project.CharterURL
	}
	if project.LogoURL != nil {
		p.LogoURL = *project.LogoURL
	}
	if project.WebsiteURL != nil {
		p.WebsiteURL = *project.WebsiteURL
	}
	if project.RepositoryURL != nil {
		p.RepositoryURL = *project.RepositoryURL
	}
	if project.ContactEmail != nil {
		p.ContactEmail = *project.ContactEmail
	}
	if project.CreatedAt != nil {
		createdAt, err := time.Parse(time.RFC3339, *project.CreatedAt)
		if err != nil {
			return nil, err
		}
		p.CreatedAt = &createdAt
	} else {
		p.CreatedAt = &currentTime
	}
	if project.UpdatedAt != nil {
		updatedAt, err := time.Parse(time.RFC3339, *project.UpdatedAt)
		if err != nil {
			return nil, err
		}
		p.UpdatedAt = &updatedAt
	} else {
		p.UpdatedAt = &currentTime
	}

	return p, nil
}

// ConvertToServiceProjectBase converts a project database representation to a project service project.
func ConvertToServiceProjectBase(p *models.ProjectBase) *projsvc.ProjectBase {
	project := &projsvc.ProjectBase{
		UID:             &p.UID,
		Slug:            &p.Slug,
		Public:          &p.Public,
		IsFoundation:    &p.IsFoundation,
		AutojoinEnabled: &p.AutojoinEnabled,
	}

	// Only set string fields if they're not empty
	if p.Name != "" {
		project.Name = &p.Name
	}
	if p.Description != "" {
		project.Description = &p.Description
	}
	if p.ParentUID != "" {
		project.ParentUID = &p.ParentUID
	}
	if p.Stage != "" {
		project.Stage = &p.Stage
	}
	if p.Category != "" {
		project.Category = &p.Category
	}
	if p.LegalEntityType != "" {
		project.LegalEntityType = &p.LegalEntityType
	}
	if p.LegalEntityName != "" {
		project.LegalEntityName = &p.LegalEntityName
	}
	if p.LegalParentUID != "" {
		project.LegalParentUID = &p.LegalParentUID
	}
	if p.Funding != "" {
		project.Funding = &p.Funding
	}
	if p.EntityFormationDocumentURL != "" {
		project.EntityFormationDocumentURL = &p.EntityFormationDocumentURL
	}
	if p.CharterURL != "" {
		project.CharterURL = &p.CharterURL
	}
	if p.LogoURL != "" {
		project.LogoURL = &p.LogoURL
	}
	if p.WebsiteURL != "" {
		project.WebsiteURL = &p.WebsiteURL
	}
	if p.RepositoryURL != "" {
		project.RepositoryURL = &p.RepositoryURL
	}
	if p.ContactEmail != "" {
		project.ContactEmail = &p.ContactEmail
	}

	// Only set array fields if they're not empty
	if len(p.FundingModel) > 0 {
		project.FundingModel = p.FundingModel
	}
	// Retain nil vs empty slices for the classification fields on read.
	project.Industry = p.Industry
	project.Technology = p.Technology
	project.TechnicalActivityType = p.TechnicalActivityType

	// Handle date fields that are pointers
	if p.EntityDissolutionDate != nil {
		project.EntityDissolutionDate = misc.StringPtr(p.EntityDissolutionDate.Format(time.DateOnly))
	}
	if p.FormationDate != nil {
		project.FormationDate = misc.StringPtr(p.FormationDate.Format(time.DateOnly))
	}
	if p.CreatedAt != nil {
		project.CreatedAt = misc.StringPtr(p.CreatedAt.Format(time.RFC3339))
	}
	if p.UpdatedAt != nil {
		project.UpdatedAt = misc.StringPtr(p.UpdatedAt.Format(time.RFC3339))
	}

	return project
}

// ConvertToDBProjectSettings converts a project settings service representation to a database representation.
// existing, when non-nil, is used to seed read-only fields (e.g. Invite) that the HTTP layer cannot set.
// Pass nil on create; pass the current stored record on update.
func ConvertToDBProjectSettings(settings *projsvc.ProjectSettings, existing *models.ProjectSettings) (*models.ProjectSettings, error) {
	if settings == nil {
		return new(models.ProjectSettings), nil
	}

	currentTime := time.Now().UTC()

	var existingWriters, existingAuditors, existingMCs []models.UserInfo
	var existingMentorshipProgramAdmins []models.UserInfo
	var existingED, existingPM, existingOO *models.UserInfo
	if existing != nil {
		existingWriters = existing.Writers
		existingAuditors = existing.Auditors
		existingMCs = existing.MeetingCoordinators
		existingED = existing.ExecutiveDirector
		existingMentorshipProgramAdmins = existing.MentorshipProgramAdmins
		existingPM = existing.ProgramManager
		existingOO = existing.OpportunityOwner
	}

	s := new(models.ProjectSettings)
	if settings.UID != nil {
		s.UID = *settings.UID
	}
	if settings.MissionStatement != nil {
		s.MissionStatement = *settings.MissionStatement
	}
	if settings.AnnouncementDate != nil {
		announcementDate, err := time.Parse(time.DateOnly, *settings.AnnouncementDate)
		if err != nil {
			return nil, err
		}
		s.AnnouncementDate = &announcementDate
	}
	if settings.Writers != nil {
		s.Writers = convertUsersFromAPI(settings.Writers, existingWriters)
	}
	if settings.Auditors != nil {
		s.Auditors = convertUsersFromAPI(settings.Auditors, existingAuditors)
	}
	if settings.MeetingCoordinators != nil {
		s.MeetingCoordinators = convertUsersFromAPI(settings.MeetingCoordinators, existingMCs)
	}
	if settings.ExecutiveDirector != nil {
		s.ExecutiveDirector = convertUserFromAPI(settings.ExecutiveDirector, existingED)
	}
	if settings.MentorshipProgramAdmins != nil {
		s.MentorshipProgramAdmins = convertUsersFromAPI(settings.MentorshipProgramAdmins, existingMentorshipProgramAdmins)
	}
	if settings.ProgramManager != nil {
		s.ProgramManager = convertUserFromAPI(settings.ProgramManager, existingPM)
	}
	if settings.OpportunityOwner != nil {
		s.OpportunityOwner = convertUserFromAPI(settings.OpportunityOwner, existingOO)
	}
	if settings.FormationLead != nil {
		name, email, avatar := settings.FormationLead.Name, settings.FormationLead.Email, settings.FormationLead.Avatar
		if (name != nil && *name != "") || (email != nil && *email != "") || (avatar != nil && *avatar != "") {
			s.FormationLead = &models.FormationLead{
				Name: misc.ValueOrZero(name), Email: misc.ValueOrZero(email), Avatar: misc.ValueOrZero(avatar),
			}
		}
	}
	if settings.FormationCommitteeUID != nil && *settings.FormationCommitteeUID != "" {
		s.FormationCommitteeUID = misc.StringPtr(*settings.FormationCommitteeUID)
	}
	if settings.FormationMailingListUID != nil && *settings.FormationMailingListUID != "" {
		s.FormationMailingListUID = misc.StringPtr(*settings.FormationMailingListUID)
	}
	if settings.CreatedAt != nil {
		createdAt, err := time.Parse(time.RFC3339, *settings.CreatedAt)
		if err != nil {
			return nil, err
		}
		s.CreatedAt = &createdAt
	} else {
		s.CreatedAt = &currentTime
	}
	if settings.UpdatedAt != nil {
		updatedAt, err := time.Parse(time.RFC3339, *settings.UpdatedAt)
		if err != nil {
			return nil, err
		}
		s.UpdatedAt = &updatedAt
	} else {
		s.UpdatedAt = &currentTime
	}

	return s, nil
}

// ConvertToServiceProjectSettings converts a project settings database representation to a service representation.
func ConvertToServiceProjectSettings(s *models.ProjectSettings) *projsvc.ProjectSettings {
	settings := &projsvc.ProjectSettings{
		UID: &s.UID,
	}

	// Only set string fields if they're not empty
	if s.MissionStatement != "" {
		settings.MissionStatement = &s.MissionStatement
	}

	// Only set array fields if they're not empty
	if len(s.Writers) > 0 {
		settings.Writers = convertUsersToAPI(s.Writers)
	}
	if len(s.Auditors) > 0 {
		settings.Auditors = convertUsersToAPI(s.Auditors)
	}
	if len(s.MeetingCoordinators) > 0 {
		settings.MeetingCoordinators = convertUsersToAPI(s.MeetingCoordinators)
	}
	if s.ExecutiveDirector != nil {
		settings.ExecutiveDirector = convertUserToAPI(s.ExecutiveDirector)
	}
	if len(s.MentorshipProgramAdmins) > 0 {
		settings.MentorshipProgramAdmins = convertUsersToAPI(s.MentorshipProgramAdmins)
	}
	if s.ProgramManager != nil {
		settings.ProgramManager = convertUserToAPI(s.ProgramManager)
	}
	if s.OpportunityOwner != nil {
		settings.OpportunityOwner = convertUserToAPI(s.OpportunityOwner)
	}
	settings.FormationLead = formationLeadToAPI(s.FormationLead)
	settings.FormationCommitteeUID = s.FormationCommitteeUID
	settings.FormationMailingListUID = s.FormationMailingListUID

	// Handle settings fields that are pointers
	if s.AnnouncementDate != nil {
		settings.AnnouncementDate = misc.StringPtr(s.AnnouncementDate.Format(time.DateOnly))
	}
	if s.CreatedAt != nil {
		settings.CreatedAt = misc.StringPtr(s.CreatedAt.Format(time.RFC3339))
	}
	if s.UpdatedAt != nil {
		settings.UpdatedAt = misc.StringPtr(s.UpdatedAt.Format(time.RFC3339))
	}

	return settings
}

func formationLeadToAPI(lead *models.FormationLead) *projsvc.FormationLead {
	if lead == nil {
		return nil
	}
	return &projsvc.FormationLead{Name: &lead.Name, Email: &lead.Email, Avatar: &lead.Avatar}
}

// convertUsersToAPI converts domain UserInfo slice to API UserInfo slice
func convertUsersToAPI(users []models.UserInfo) []*projsvc.UserInfo {
	if len(users) == 0 {
		return nil
	}

	apiUsers := make([]*projsvc.UserInfo, len(users))
	for i := range users {
		apiUsers[i] = convertUserToAPI(&users[i])
	}
	return apiUsers
}

// convertUsersFromAPI converts API UserInfo slice to domain UserInfo slice.
// existing, when provided, seeds each user with the stored record matched by email so
// that read-only fields (e.g. Invite) survive a PUT request without special-casing.
// Incoming API fields are overlaid on top of the existing values, except an empty
// username: enrichAllRoleFields clears that on a lookup miss, and overlaying it would
// wipe a stored LFID and omit the writer key from update_access (GH-2301).
func convertUsersFromAPI(apiUsers []*projsvc.UserInfo, existing []models.UserInfo) []models.UserInfo {
	if len(apiUsers) == 0 {
		return nil
	}

	existingByEmail := make(map[string]models.UserInfo, len(existing))
	for _, u := range existing {
		if u.Email != "" {
			existingByEmail[strings.ToLower(strings.TrimSpace(u.Email))] = u
		}
	}

	users := make([]models.UserInfo, len(apiUsers))
	for i, apiUser := range apiUsers {
		if apiUser != nil {
			// Seed from the existing stored record so read-only fields are preserved.
			var user models.UserInfo
			if apiUser.Email != nil {
				user = existingByEmail[strings.ToLower(strings.TrimSpace(*apiUser.Email))]
			}
			// Overlay fields the API is allowed to set.
			if apiUser.Name != nil {
				user.Name = *apiUser.Name
			}
			if apiUser.Email != nil {
				user.Email = *apiUser.Email
			}
			// Non-empty username is the auth-verified value from enrichAllRoleFields.
			// Empty means a lookup miss (or a pending invitee): keep the stored LFID.
			if apiUser.Username != nil && strings.TrimSpace(*apiUser.Username) != "" {
				user.Username = *apiUser.Username
			}
			if apiUser.Avatar != nil {
				user.Avatar = *apiUser.Avatar
			}
			users[i] = user
		}
	}
	return users
}

// ConvertAuditUserToAPI converts a domain UserInfo to a display-only AuditUserInfo for
// viewer-readable responses. Email is intentionally omitted to avoid exposing PII to
// anonymous callers on public projects.
func ConvertAuditUserToAPI(user *models.UserInfo) *projsvc.AuditUserInfo {
	if user == nil {
		return nil
	}
	return &projsvc.AuditUserInfo{
		Name:     misc.StringPtr(user.Name),
		Username: misc.StringPtr(user.Username),
		Avatar:   misc.StringPtr(user.Avatar),
	}
}

// convertUserToAPI converts a single domain UserInfo pointer to an API UserInfo pointer.
func convertUserToAPI(user *models.UserInfo) *projsvc.UserInfo {
	if user == nil {
		return nil
	}
	apiUser := &projsvc.UserInfo{
		Name:     misc.StringPtr(user.Name),
		Email:    misc.StringPtr(user.Email),
		Username: misc.StringPtr(user.Username),
		Avatar:   misc.StringPtr(user.Avatar),
	}
	if user.Invite != nil {
		inv := &projsvc.InviteInfo{
			UID:   misc.StringPtr(user.Invite.UID),
			Email: misc.StringPtr(user.Invite.Email),
		}
		if user.Invite.ExpiresAt != nil {
			s := user.Invite.ExpiresAt.UTC().Format(time.RFC3339)
			inv.ExpiresAt = &s
		}
		apiUser.Invite = inv
	}
	return apiUser
}

// convertUserFromAPI converts a single API UserInfo pointer to a domain UserInfo pointer.
// existing, when provided and matched by normalized email, seeds the stored record so a
// lookup miss (empty API username) keeps the stored LFID instead of clearing it.
func convertUserFromAPI(apiUser *projsvc.UserInfo, existing *models.UserInfo) *models.UserInfo {
	if apiUser == nil {
		return nil
	}
	user := models.UserInfo{}
	if existing != nil && apiUser.Email != nil {
		apiEmail := strings.ToLower(strings.TrimSpace(*apiUser.Email))
		if apiEmail != "" && strings.ToLower(strings.TrimSpace(existing.Email)) == apiEmail {
			user = *existing
		}
	}
	if apiUser.Name != nil {
		user.Name = *apiUser.Name
	}
	if apiUser.Email != nil {
		user.Email = *apiUser.Email
	}
	if apiUser.Username != nil && strings.TrimSpace(*apiUser.Username) != "" {
		user.Username = *apiUser.Username
	}
	if apiUser.Avatar != nil {
		user.Avatar = *apiUser.Avatar
	}
	// invite is server-managed — never accepted from API requests.
	return &user
}

// extractUsername extracts the username from a single UserInfo pointer. Returns empty string if nil.
func extractUsername(user *models.UserInfo) string {
	if user == nil {
		return ""
	}
	return user.Username
}

// extractUsernames extracts non-empty usernames from UserInfo slice for access control.
// Empty usernames (pending invite / unregistered email) are excluded to prevent invalid FGA tuples.
// When every username in a non-empty slice is empty, the caller omits the relation key — that
// is safe only because convertUsersFromAPI keeps a stored LFID after a lookup miss.
func extractUsernames(users []models.UserInfo) []string {
	if len(users) == 0 {
		return nil
	}

	usernames := make([]string, 0, len(users))
	for _, user := range users {
		if user.Username != "" {
			usernames = append(usernames, user.Username)
		}
	}
	if len(usernames) == 0 {
		return nil
	}
	return usernames
}

// buildFGAUpdateAccessMessage builds a GenericFGAMessage for update_access operations.
// It constructs the relations map from project settings, and the references map from the
// project's parent and the global team grants its stage allows. The public grant is sent
// only when the project is publicly visible; leaving it out makes fga-sync remove it.
func buildFGAUpdateAccessMessage(projectDB *models.ProjectBase, projectSettingsDB *models.ProjectSettings, excludeRelations ...string) fgatypes.GenericFGAMessage {
	// Build relations map for FGA sync
	relations := make(map[string][]string)
	if writers := extractUsernames(projectSettingsDB.Writers); len(writers) > 0 {
		relations[fgaconstants.RelationWriter] = writers
	}
	if auditors := extractUsernames(projectSettingsDB.Auditors); len(auditors) > 0 {
		relations[fgaconstants.RelationAuditor] = auditors
	}
	if coordinators := extractUsernames(projectSettingsDB.MeetingCoordinators); len(coordinators) > 0 {
		relations[fgaconstants.RelationMeetingCoordinator] = coordinators
	}
	if ed := extractUsername(projectSettingsDB.ExecutiveDirector); ed != "" {
		relations["executive_director"] = []string{ed}
	}
	if admins := extractUsernames(projectSettingsDB.MentorshipProgramAdmins); len(admins) > 0 {
		relations["mentorship_program_admin"] = admins
	}

	// Build references map for the global team grants and the parent relationship
	references := globalTeamGrants(projectDB.Stage)
	if projectDB.ParentUID != "" {
		references[fgaconstants.RelationParent] = []string{fgaconstants.ObjectTypeProject + projectDB.ParentUID}
	}

	return fgatypes.GenericFGAMessage{
		ObjectType: "project",
		Operation:  "update_access",
		Data: fgatypes.GenericAccessData{
			UID:        projectDB.UID,
			Public:     projectDB.PubliclyVisible(),
			Relations:  relations,
			References: references,
			// nil unless the caller asks, so ordinary publishes keep the full sync.
			ExcludeRelations: excludeRelations,
		},
	}
}

// DomainSettingsToEvent converts an internal ProjectSettings domain model to
// its event wire type for publishing on NATS.
func DomainSettingsToEvent(s *models.ProjectSettings) events.ProjectSettings {
	if s == nil {
		return events.ProjectSettings{}
	}
	return events.ProjectSettings{
		UID:                     s.UID,
		MissionStatement:        s.MissionStatement,
		AnnouncementDate:        s.AnnouncementDate,
		Auditors:                domainUsersToEvent(s.Auditors),
		Writers:                 domainUsersToEvent(s.Writers),
		MeetingCoordinators:     domainUsersToEvent(s.MeetingCoordinators),
		ExecutiveDirector:       domainUserPtrToEvent(s.ExecutiveDirector),
		MentorshipProgramAdmins: domainUsersToEvent(s.MentorshipProgramAdmins),
		ProgramManager:          domainUserPtrToEvent(s.ProgramManager),
		OpportunityOwner:        domainUserPtrToEvent(s.OpportunityOwner),
		FormationLead:           formationLeadToEvent(s.FormationLead),
		FormationCommitteeUID:   s.FormationCommitteeUID,
		FormationMailingListUID: s.FormationMailingListUID,
		CreatedAt:               s.CreatedAt,
		UpdatedAt:               s.UpdatedAt,
	}
}

func formationLeadToEvent(lead *models.FormationLead) *events.FormationLead {
	if lead == nil {
		return nil
	}
	return &events.FormationLead{Name: lead.Name, Email: lead.Email, Avatar: lead.Avatar}
}

// DomainSettingsToSummary converts an internal ProjectSettings domain model to
// the reply of the get_settings lookup, which carries the grant roster and the
// announcement date only.
//
// The two rosters are emptied rather than left nil, so that a project with none
// configured replies with [] instead of null. That is the same guarantee
// HandleProjectGetWriters already makes, and callers of both should not have to
// decode them differently.
func DomainSettingsToSummary(s *models.ProjectSettings) events.ProjectSettingsSummary {
	if s == nil {
		return events.ProjectSettingsSummary{
			Writers:  []events.UserInfo{},
			Auditors: []events.UserInfo{},
		}
	}

	summary := events.ProjectSettingsSummary{
		UID:              s.UID,
		AnnouncementDate: s.AnnouncementDate,
		Writers:          domainUsersToEvent(s.Writers),
		Auditors:         domainUsersToEvent(s.Auditors),
	}
	if summary.Writers == nil {
		summary.Writers = []events.UserInfo{}
	}
	if summary.Auditors == nil {
		summary.Auditors = []events.UserInfo{}
	}
	return summary
}

// DomainProjectToRef converts an internal ProjectBase domain model to one entry
// of the list_projects reply.
func DomainProjectToRef(p *models.ProjectBase) events.ProjectRef {
	if p == nil {
		return events.ProjectRef{}
	}
	return events.ProjectRef{
		UID:          p.UID,
		Slug:         p.Slug,
		IsFoundation: p.IsFoundation,
		ParentUID:    p.ParentUID,
		Stage:        p.Stage,
	}
}

func domainUsersToEvent(users []models.UserInfo) []events.UserInfo {
	if users == nil {
		return nil
	}
	result := make([]events.UserInfo, len(users))
	for i, u := range users {
		result[i] = domainUserToEvent(u)
	}
	return result
}

func domainUserToEvent(u models.UserInfo) events.UserInfo {
	ev := events.UserInfo{
		Name:     u.Name,
		Email:    u.Email,
		Username: u.Username,
		Avatar:   u.Avatar,
	}
	if u.Invite != nil {
		ev.Invite = &events.InviteInfo{
			UID:       u.Invite.UID,
			Email:     u.Invite.Email,
			ExpiresAt: u.Invite.ExpiresAt,
		}
	}
	return ev
}

func domainUserPtrToEvent(u *models.UserInfo) *events.UserInfo {
	if u == nil {
		return nil
	}
	ev := domainUserToEvent(*u)
	return &ev
}

// createTestUserInfo creates a UserInfo for testing purposes
func createTestUserInfo(username, name, email, avatar string) models.UserInfo {
	return models.UserInfo{
		Name:     name,
		Email:    email,
		Username: username,
		Avatar:   avatar,
	}
}

// createTestAPIUserInfo creates an API UserInfo for testing purposes
func createTestAPIUserInfo(username, name, email, avatar string) *projsvc.UserInfo {
	return &projsvc.UserInfo{
		Name:     &name,
		Email:    &email,
		Username: &username,
		Avatar:   &avatar,
	}
}

// ProjectProjection wraps a fully-loaded project's domain models and provides
// typed conversion methods to the Goa, event, and FGA type universes. Callers
// that need multiple output shapes from the same (base, settings) pair build one
// projection and call the relevant methods, rather than forwarding the pair to
// each standalone converter independently.
type ProjectProjection struct {
	Base     *models.ProjectBase
	Settings *models.ProjectSettings
}

// NewProjectProjection wraps base and settings into a projection. For most
// methods both fields should be non-nil; nil-safety matches the behaviour of
// the underlying converter helpers (ToFull and ToEventSettings are nil-safe;
// ToServiceBase, ToServiceSettings, and ToFGAMessage require non-nil fields).
func NewProjectProjection(base *models.ProjectBase, settings *models.ProjectSettings) ProjectProjection {
	return ProjectProjection{Base: base, Settings: settings}
}

// ToFull converts to a Goa ProjectFull wire type (combines base and settings).
func (p ProjectProjection) ToFull() *projsvc.ProjectFull {
	return ConvertToProjectFull(p.Base, p.Settings)
}

// ToServiceBase converts the base model to a Goa ProjectBase wire type.
func (p ProjectProjection) ToServiceBase() *projsvc.ProjectBase {
	return ConvertToServiceProjectBase(p.Base)
}

// ToServiceSettings converts the settings model to a Goa ProjectSettings wire type.
func (p ProjectProjection) ToServiceSettings() *projsvc.ProjectSettings {
	return ConvertToServiceProjectSettings(p.Settings)
}

// ToEventSettings converts the settings model to a NATS event wire type.
func (p ProjectProjection) ToEventSettings() events.ProjectSettings {
	return DomainSettingsToEvent(p.Settings)
}

// ToFGAMessage builds the FGA update-access message for this project.
func (p ProjectProjection) ToFGAMessage() fgatypes.GenericFGAMessage {
	return buildFGAUpdateAccessMessage(p.Base, p.Settings)
}

// directUserRelations are the relations the access message fills from project settings.
var directUserRelations = []string{
	fgaconstants.RelationWriter,
	fgaconstants.RelationAuditor,
	fgaconstants.RelationMeetingCoordinator,
	"executive_director",
	"mentorship_program_admin",
}

// ToFGAMessageKeepingDirectUsers builds the same message as ToFGAMessage but marks the
// settings-derived user relations as excluded. fga-sync still writes every tuple the message
// carries, but no longer deletes a direct user tuple that settings do not list. It is for
// backfills and for re-sending a withheld project's access on a base update: ordinary edits keep the full sync, so removing a user in settings still
// removes the tuple.
func (p ProjectProjection) ToFGAMessageKeepingDirectUsers() fgatypes.GenericFGAMessage {
	return buildFGAUpdateAccessMessage(p.Base, p.Settings, directUserRelations...)
}

// DomainDocumentToEvent converts an internal ProjectDocument to the NATS wire type.
func DomainDocumentToEvent(doc *models.ProjectDocument) events.ProjectDocumentCreatedMessage {
	folderUID := ""
	if doc.FolderUID != nil {
		folderUID = *doc.FolderUID
	}
	return events.ProjectDocumentCreatedMessage{
		ProjectUID:  doc.ProjectUID,
		DocumentUID: doc.UID,
		Name:        doc.Name,
		FileName:    doc.FileName,
		FolderUID:   folderUID,
		CreatedBy:   models.AuditCreatorUsername(doc.CreatedBy),
	}
}

// DomainLinkToEvent converts an internal ProjectLink to the NATS wire type.
func DomainLinkToEvent(link *models.ProjectLink) events.ProjectLinkCreatedMessage {
	folderUID := ""
	if link.FolderUID != nil {
		folderUID = *link.FolderUID
	}
	return events.ProjectLinkCreatedMessage{
		ProjectUID: link.ProjectUID,
		LinkUID:    link.UID,
		Name:       link.Name,
		URL:        link.URL,
		FolderUID:  folderUID,
		CreatedBy:  models.AuditCreatorUsername(link.CreatedBy),
	}
}

// ConvertToServiceDocument converts an internal ProjectDocument to the Goa API type.
func ConvertToServiceDocument(d *models.ProjectDocument) *projsvc.ProjectDocument {
	if d == nil {
		return nil
	}
	doc := &projsvc.ProjectDocument{
		UID:        &d.UID,
		ProjectUID: &d.ProjectUID,
		FolderUID:  d.FolderUID,
		Name:       &d.Name,
		FileName:   &d.FileName,
		FileSize:   &d.FileSize,
		CreatedBy:  ConvertAuditUserToAPI(d.CreatedBy),
		UpdatedBy:  ConvertAuditUserToAPI(d.UpdatedBy),
		CreatedAt:  misc.StringPtr(d.CreatedAt.Format(time.RFC3339)),
		UpdatedAt:  misc.StringPtr(d.UpdatedAt.Format(time.RFC3339)),
	}
	if d.Description != "" {
		doc.Description = &d.Description
	}
	if d.ContentType != "" {
		doc.ContentType = &d.ContentType
	}
	return doc
}

// ConvertToServiceLink converts an internal ProjectLink to the Goa API type.
func ConvertToServiceLink(l *models.ProjectLink) *projsvc.ProjectLink {
	if l == nil {
		return nil
	}
	link := &projsvc.ProjectLink{
		UID:        &l.UID,
		ProjectUID: &l.ProjectUID,
		FolderUID:  l.FolderUID,
		Name:       &l.Name,
		URL:        &l.URL,
		CreatedBy:  ConvertAuditUserToAPI(l.CreatedBy),
		UpdatedBy:  ConvertAuditUserToAPI(l.UpdatedBy),
		CreatedAt:  misc.StringPtr(l.CreatedAt.Format(time.RFC3339)),
		UpdatedAt:  misc.StringPtr(l.UpdatedAt.Format(time.RFC3339)),
	}
	if l.Description != "" {
		link.Description = &l.Description
	}
	return link
}

// ConvertToServiceFolder converts an internal ProjectFolder to the Goa API type.
func ConvertToServiceFolder(f *models.ProjectFolder) *projsvc.ProjectFolder {
	if f == nil {
		return nil
	}
	return &projsvc.ProjectFolder{
		UID:        &f.UID,
		ProjectUID: &f.ProjectUID,
		Name:       &f.Name,
		CreatedBy:  ConvertAuditUserToAPI(f.CreatedBy),
		UpdatedBy:  ConvertAuditUserToAPI(f.UpdatedBy),
		CreatedAt:  misc.StringPtr(f.CreatedAt.Format(time.RFC3339)),
		UpdatedAt:  misc.StringPtr(f.UpdatedAt.Format(time.RFC3339)),
	}
}

// ConvertToServiceProjectFormation converts a stored formation record to the Goa API type.
// An empty string field is returned as an unset (nil) field.
func ConvertToServiceProjectFormation(f *models.ProjectFormation) *projsvc.ProjectFormation {
	if f == nil {
		return nil
	}

	formation := &projsvc.ProjectFormation{
		UID:                         &f.UID,
		SoftwareLicense:             stringPtrIfNotEmpty(f.SoftwareLicense),
		SpecificationLicense:        stringPtrIfNotEmpty(f.SpecificationLicense),
		DocumentationLicense:        stringPtrIfNotEmpty(f.DocumentationLicense),
		DataLicense:                 stringPtrIfNotEmpty(f.DataLicense),
		ContributionAgreementNeeded: stringPtrIfNotEmpty(f.ContributionAgreementNeeded),
		ContributionAgreementURL:    stringPtrIfNotEmpty(f.ContributionAgreementURL),
		GovernanceDocumentURL:       stringPtrIfNotEmpty(f.GovernanceDocumentURL),
		HasRepositories:             f.HasRepositories,
	}
	if f.CreatedAt != nil {
		formation.CreatedAt = misc.StringPtr(f.CreatedAt.Format(time.RFC3339))
	}
	if f.UpdatedAt != nil {
		formation.UpdatedAt = misc.StringPtr(f.UpdatedAt.Format(time.RFC3339))
	}

	return formation
}

// ConvertToDBProjectFormation builds the formation record a full-replace PUT stores: every
// writable field comes from the payload, so one that is omitted is cleared. The creation time
// is kept from the existing record (nil when the record is being created) and the update time
// is now.
func ConvertToDBProjectFormation(payload *projsvc.UpdateProjectFormationPayload, existing *models.ProjectFormation, now time.Time) *models.ProjectFormation {
	updatedAt := now
	formation := &models.ProjectFormation{
		UID:                         payload.UID,
		SoftwareLicense:             misc.ValueOrZero(payload.SoftwareLicense),
		SpecificationLicense:        misc.ValueOrZero(payload.SpecificationLicense),
		DocumentationLicense:        misc.ValueOrZero(payload.DocumentationLicense),
		DataLicense:                 misc.ValueOrZero(payload.DataLicense),
		ContributionAgreementNeeded: misc.ValueOrZero(payload.ContributionAgreementNeeded),
		ContributionAgreementURL:    misc.ValueOrZero(payload.ContributionAgreementURL),
		GovernanceDocumentURL:       misc.ValueOrZero(payload.GovernanceDocumentURL),
		HasRepositories:             payload.HasRepositories,
		UpdatedAt:                   &updatedAt,
	}
	if existing != nil && existing.CreatedAt != nil {
		formation.CreatedAt = existing.CreatedAt
	} else {
		createdAt := now
		formation.CreatedAt = &createdAt
	}

	return formation
}

func stringPtrIfNotEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
