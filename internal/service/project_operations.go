// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	fgaconstants "github.com/linuxfoundation/lfx-v2-fga-sync/pkg/constants"
	fgatypes "github.com/linuxfoundation/lfx-v2-fga-sync/pkg/types"
	indexerConstants "github.com/linuxfoundation/lfx-v2-indexer-service/pkg/constants"
	indexerTypes "github.com/linuxfoundation/lfx-v2-indexer-service/pkg/types"
	projsvc "github.com/linuxfoundation/lfx-v2-project-service/api/project/v1/gen/project_service"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain/models"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/infrastructure/log"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/constants"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/events"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/misc"
	"golang.org/x/sync/errgroup"
)

// resolveRevision returns the write revision for a mutating operation.
// It centralises the SkipEtagValidation branching shared by UpdateProjectBase,
// UpdateProjectSettings, and DeleteProject:
//   - SkipEtagValidation=false: validates and parses the If-Match header.
//   - SkipEtagValidation=true:  calls fetchFn; the closure is responsible for
//     the repository call and may populate caller-owned state as a side effect
//     (e.g. capturing a fetched model for later use).
//
// Returns ErrValidationFailed when the If-Match header is missing or unparseable.
// All other errors originate from fetchFn.
func (s *ProjectsService) resolveRevision(ctx context.Context, ifMatch *string, fetchFn func() (uint64, error)) (uint64, error) {
	if !s.Config.SkipEtagValidation {
		if ifMatch == nil {
			slog.WarnContext(ctx, "If-Match header is missing")
			return 0, domain.ErrValidationFailed
		}
		revision, err := strconv.ParseUint(*ifMatch, 10, 64)
		if err != nil {
			slog.ErrorContext(ctx, "error parsing If-Match header", constants.ErrKey, err)
			return 0, domain.ErrValidationFailed
		}
		return revision, nil
	}
	return fetchFn()
}

// requireParentWriter checks that the calling user holds the writer_guard
// relation on the given parent project via fga-sync. writer_guard covers both
// direct writers and the global writer team. Create is checked on bare writer
// instead, because a new child gets no global grant; a re-parented project
// keeps its own grants, so writer_guard is safe here. role is a human-readable
// label for log context ("current" or "new"). It returns ErrForbidden on
// denial and ErrInternal on a fga-sync or NATS failure.
func (s *ProjectsService) requireParentWriter(ctx context.Context, user, parentUID, role string) error {
	allowed, err := s.FGAChecker.Check(ctx, user, "writer_guard", fgaconstants.ObjectTypeProject+parentUID)
	if err != nil {
		slog.ErrorContext(ctx, "fga writer_guard check on parent failed",
			constants.ErrKey, err,
			"parent_uid", parentUID,
			"parent_role", role,
		)
		return domain.ErrInternal
	}
	if !allowed {
		slog.WarnContext(ctx, "caller lacks writer_guard on parent project",
			slog.String("parent_uid", parentUID),
			slog.String("parent_role", role),
		)
		return domain.ErrForbidden
	}
	return nil
}

// GetProjects fetches all projects
func (s *ProjectsService) GetProjects(ctx context.Context) ([]*projsvc.ProjectFull, error) {
	if !s.ServiceReady() {
		slog.ErrorContext(ctx, "NATS connection or store not initialized")
		return nil, domain.ErrServiceUnavailable
	}

	// Get all projects from the store
	projectsBase, projectsSettings, err := s.ProjectRepository.ListAllProjects(ctx)
	if err != nil {
		return nil, err
	}

	// Create maps for easy lookup
	projectsBaseMap := make(map[string]*models.ProjectBase)
	for _, proj := range projectsBase {
		projectsBaseMap[proj.UID] = proj
	}

	projectsSettingsMap := make(map[string]*models.ProjectSettings)
	for _, settings := range projectsSettings {
		projectsSettingsMap[settings.UID] = settings
	}

	// Combine base and settings to get the full project data
	anonymous := isAnonymous(ctx)
	projectsFull := []*projsvc.ProjectFull{}
	for uid, projectBase := range projectsBaseMap {
		projectSettings := projectsSettingsMap[uid] // May be nil if settings don't exist
		projectFull := ConvertToProjectFull(projectBase, projectSettings)
		if projectFull != nil {
			if anonymous {
				redactProjectFullForAnonymous(projectFull)
			}
			projectsFull = append(projectsFull, projectFull)
		}
	}

	slog.DebugContext(ctx, "returning projects", "projects", projectsFull)

	return projectsFull, nil
}

// CreateProject creates a new project
func (s *ProjectsService) CreateProject(ctx context.Context, payload *projsvc.CreateProjectPayload) (*projsvc.ProjectFull, error) {
	if !s.ServiceReady() {
		slog.ErrorContext(ctx, "NATS connection or store not initialized")
		return nil, domain.ErrServiceUnavailable
	}

	payload.EntityDissolutionDate = clearLegacyEmptyDate(payload.EntityDissolutionDate)
	payload.FormationDate = clearLegacyEmptyDate(payload.FormationDate)

	// Checked before any DB calls so invalid payloads are rejected cheaply.
	// Create is the only path eligible for the temporary dissolution-date waiver
	// (legacy v1 archived imports); updates always enforce the rule.
	if err := s.validateProjectFields(ctx, payload.Slug, payload.Stage, payload.EntityDissolutionDate, payload.Name, true); err != nil {
		return nil, err
	}

	// Check if slug exists
	exists, err := s.ProjectRepository.ProjectSlugExists(ctx, payload.Slug)
	if err != nil {
		slog.ErrorContext(ctx, "error checking if slug exists", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}
	if exists {
		// Slug already exists
		return nil, domain.ErrProjectSlugExists
	}

	// Validate that the parent UID is a valid UUID and is an existing project UID.
	if payload.ParentUID != "" {
		if _, err := uuid.Parse(payload.ParentUID); err != nil {
			slog.ErrorContext(ctx, "invalid parent UID", constants.ErrKey, err)
			return nil, domain.ErrValidationFailed
		}
		exists, err := s.ProjectRepository.ProjectExists(ctx, payload.ParentUID)
		if err != nil {
			slog.ErrorContext(ctx, "error checking if parent project exists", constants.ErrKey, err)
			return nil, domain.ErrInternal
		}
		if !exists {
			slog.WarnContext(ctx, "parent project not found",
				slog.String("parent_uid", payload.ParentUID),
				slog.String("project_slug", payload.Slug),
			)
			return nil, domain.ErrInvalidParentProject
		}
	}

	if legalParentUID := misc.ValueOrZero(payload.LegalParentUID); legalParentUID != "" {
		if err := s.validateLegalParent(ctx, legalParentUID); err != nil {
			return nil, err
		}
	}

	if err := s.validateLegalRules(ctx, legalRuleInput{
		Stage:                misc.ValueOrZero(payload.Stage),
		EntityType:           misc.ValueOrZero(payload.LegalEntityType),
		EntityName:           misc.ValueOrZero(payload.LegalEntityName),
		LegalParentUID:       misc.ValueOrZero(payload.LegalParentUID),
		ParentUID:            payload.ParentUID,
		Funding:              misc.ValueOrZero(payload.Funding),
		FormationDate:        misc.ValueOrZero(payload.FormationDate),
		CharterURL:           misc.ValueOrZero(payload.CharterURL),
		FormationDocumentURL: misc.ValueOrZero(payload.EntityFormationDocumentURL),
		WaiveCompleteness:    dissolutionDateWaived(s.Config.ArchivedDissolutionDateRequiredFrom, s.currentTime()),
	}); err != nil {
		return nil, err
	}

	// Enrich usernames from the auth service before persisting; caller-supplied LFIDs are untrusted.
	if err := s.enrichAllRoleFields(ctx,
		[][]*projsvc.UserInfo{payload.Writers, payload.Auditors, payload.MeetingCoordinators, payload.MentorshipProgramAdmins},
		[]*projsvc.UserInfo{payload.ExecutiveDirector, payload.ProgramManager, payload.OpportunityOwner},
	); err != nil {
		slog.ErrorContext(ctx, "error enriching user role fields", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}

	// Create the project and settings structs
	id := uuid.NewString()
	project := &projsvc.ProjectBase{
		UID:                        &id,
		Slug:                       &payload.Slug,
		Description:                &payload.Description,
		Name:                       &payload.Name,
		Public:                     payload.Public,
		IsFoundation:               payload.IsFoundation,
		ParentUID:                  &payload.ParentUID,
		Stage:                      payload.Stage,
		Category:                   payload.Category,
		LegalEntityType:            payload.LegalEntityType,
		LegalEntityName:            payload.LegalEntityName,
		LegalParentUID:             payload.LegalParentUID,
		Funding:                    payload.Funding,
		FundingModel:               payload.FundingModel,
		Industry:                   payload.Industry,
		Technology:                 payload.Technology,
		TechnicalActivityType:      payload.TechnicalActivityType,
		EntityDissolutionDate:      payload.EntityDissolutionDate,
		EntityFormationDocumentURL: payload.EntityFormationDocumentURL,
		FormationDate:              payload.FormationDate,
		AutojoinEnabled:            payload.AutojoinEnabled,
		CharterURL:                 payload.CharterURL,
		LogoURL:                    payload.LogoURL,
		WebsiteURL:                 payload.WebsiteURL,
		RepositoryURL:              payload.RepositoryURL,
		ContactEmail:               payload.ContactEmail,
	}
	projectSettings := &projsvc.ProjectSettings{
		UID:                     &id,
		MissionStatement:        payload.MissionStatement,
		AnnouncementDate:        payload.AnnouncementDate,
		Writers:                 payload.Writers,
		Auditors:                payload.Auditors,
		MeetingCoordinators:     payload.MeetingCoordinators,
		ExecutiveDirector:       payload.ExecutiveDirector,
		MentorshipProgramAdmins: payload.MentorshipProgramAdmins,
		ProgramManager:          payload.ProgramManager,
		OpportunityOwner:        payload.OpportunityOwner,
		FormationLead:           payload.FormationLead,
	}

	projectDB, err := ConvertToDBProjectBase(project)
	if err != nil {
		slog.ErrorContext(ctx, "error converting project to DB project", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}

	projectSettingsDB, err := ConvertToDBProjectSettings(projectSettings, nil)
	if err != nil {
		slog.ErrorContext(ctx, "error converting project settings to DB project settings", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}

	// Create the project in the repository
	ctx = log.AppendCtx(ctx, slog.String("project_uid", projectDB.UID))
	ctx = log.AppendCtx(ctx, slog.String("project_slug", projectDB.Slug))
	err = s.ProjectRepository.CreateProject(ctx, projectDB, projectSettingsDB)
	if err != nil {
		if errors.Is(err, domain.ErrProjectSlugExists) {
			return nil, domain.ErrProjectSlugExists
		}
		return nil, domain.ErrInternal
	}

	g := new(errgroup.Group)
	g.Go(func() error {
		msg := indexerTypes.IndexerMessageEnvelope{
			Action:         indexerConstants.ActionCreated,
			Data:           *projectDB,
			IndexingConfig: projectDB.IndexingConfig(),
		}
		return s.Publisher.SendIndexerMessage(ctx, constants.IndexProjectSubject, msg)
	})

	g.Go(func() error {
		msg := indexerTypes.IndexerMessageEnvelope{
			Action:         indexerConstants.ActionCreated,
			Data:           *projectSettingsDB,
			IndexingConfig: projectSettingsDB.IndexingConfig(projectDB.UID),
		}
		return s.Publisher.SendIndexerMessage(ctx, constants.IndexProjectSettingsSubject, msg)
	})

	proj := NewProjectProjection(projectDB, projectSettingsDB)
	g.Go(func() error {
		return s.Publisher.PublishAccessMessage(ctx, fgaconstants.GenericUpdateAccessSubject, proj.ToFGAMessage())
	})

	g.Go(func() error {
		principal, _ := ctx.Value(constants.PrincipalContextID).(string)
		origin, _ := ctx.Value(constants.OriginContextID).(string)
		msg := events.ProjectSettingsUpdatedMessage{
			ProjectUID:        projectDB.UID,
			OldSettings:       events.ProjectSettings{},
			NewSettings:       proj.ToEventSettings(),
			Actor:             events.Actor{Username: principal},
			Origin:            origin,
			NotificationRoles: []string{roleMentorshipAdmin},
		}
		return s.Publisher.SendProjectEventMessage(ctx, constants.ProjectSettingsUpdatedSubject, msg)
	})

	if err := g.Wait(); err != nil {
		return nil, domain.ErrInternal
	}

	projectFull := proj.ToFull()

	slog.DebugContext(ctx, "returning created project", "project", projectFull)

	return projectFull, nil
}

func (s *ProjectsService) GetOneProjectBase(ctx context.Context, payload *projsvc.GetOneProjectBasePayload) (*projsvc.GetOneProjectBaseResult, error) {
	if !s.ServiceReady() {
		slog.ErrorContext(ctx, "NATS connection or store not initialized")
		return nil, domain.ErrServiceUnavailable
	}

	if payload == nil || payload.UID == nil {
		slog.WarnContext(ctx, "project UID is required")
		return nil, domain.ErrValidationFailed
	}

	ctx = log.AppendCtx(ctx, slog.String("project_uid", *payload.UID))

	// Get project with revision from store
	projectDB, revision, err := s.ProjectRepository.GetProjectBaseWithRevision(ctx, *payload.UID)
	if err != nil {
		if errors.Is(err, domain.ErrProjectNotFound) {
			slog.WarnContext(ctx, "project not found", constants.ErrKey, err)
			return nil, domain.ErrProjectNotFound
		}
		slog.ErrorContext(ctx, "error getting project from store", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}

	project := ConvertToServiceProjectBase(projectDB)
	if isAnonymous(ctx) {
		redactProjectBaseForAnonymous(project)
	}

	revisionStr := strconv.FormatUint(revision, 10)

	slog.DebugContext(ctx, "returning project", "project", project, "revision", revision)

	return &projsvc.GetOneProjectBaseResult{
		Project: project,
		Etag:    &revisionStr,
	}, nil
}

// Get a single project's settings information.
func (s *ProjectsService) GetOneProjectSettings(ctx context.Context, payload *projsvc.GetOneProjectSettingsPayload) (*projsvc.GetOneProjectSettingsResult, error) {
	if !s.ServiceReady() {
		slog.ErrorContext(ctx, "NATS connection or store not initialized")
		return nil, domain.ErrServiceUnavailable
	}

	if payload == nil || payload.UID == nil {
		slog.WarnContext(ctx, "project UID is required")
		return nil, domain.ErrValidationFailed
	}

	ctx = log.AppendCtx(ctx, slog.String("project_uid", *payload.UID))

	// Check if the project exists
	exists, err := s.ProjectRepository.ProjectExists(ctx, *payload.UID)
	if err != nil {
		slog.ErrorContext(ctx, "error checking if project exists", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}
	if !exists {
		slog.WarnContext(ctx, "project not found", constants.ErrKey, err)
		return nil, domain.ErrProjectNotFound
	}

	// Get project settings with revision from store
	projectSettingsDB, revision, err := s.ProjectRepository.GetProjectSettingsWithRevision(ctx, *payload.UID)
	if err != nil {
		if errors.Is(err, domain.ErrProjectNotFound) {
			slog.WarnContext(ctx, "project settings not found", constants.ErrKey, err)
			return nil, domain.ErrProjectNotFound
		}
		slog.ErrorContext(ctx, "error getting project settings from store", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}

	projectSettings := ConvertToServiceProjectSettings(projectSettingsDB)

	revisionStr := strconv.FormatUint(revision, 10)

	slog.DebugContext(ctx, "returning project settings", "project_settings", projectSettings, "revision", revision)

	return &projsvc.GetOneProjectSettingsResult{
		ProjectSettings: projectSettings,
		Etag:            &revisionStr,
	}, nil
}

// Update a project's base information.
func (s *ProjectsService) UpdateProjectBase(ctx context.Context, payload *projsvc.UpdateProjectBasePayload) (*projsvc.ProjectBase, error) {
	if !s.ServiceReady() {
		slog.ErrorContext(ctx, "NATS connection or store not initialized")
		return nil, domain.ErrServiceUnavailable
	}

	if payload == nil || payload.UID == nil {
		slog.WarnContext(ctx, "project UID is required")
		return nil, domain.ErrValidationFailed
	}

	payload.EntityDissolutionDate = clearLegacyEmptyDate(payload.EntityDissolutionDate)
	payload.FormationDate = clearLegacyEmptyDate(payload.FormationDate)

	// Validated before any repository access so invalid payloads are rejected cheaply,
	// including when SkipEtagValidation is true (which would otherwise trigger a DB read first).
	// The stage-gated dissolution-date rule needs the stored stage, so it runs after the read below.
	if err := s.validateProjectFields(ctx, payload.Slug, nil, nil, payload.Name, false); err != nil {
		return nil, err
	}

	revision, err := s.resolveRevision(ctx, payload.IfMatch, func() (uint64, error) {
		_, rev, fetchErr := s.ProjectRepository.GetProjectBaseWithRevision(ctx, *payload.UID)
		if fetchErr != nil {
			if errors.Is(fetchErr, domain.ErrProjectNotFound) {
				slog.WarnContext(ctx, "project not found", constants.ErrKey, fetchErr)
				return 0, domain.ErrProjectNotFound
			}
			slog.ErrorContext(ctx, "error getting project from store", constants.ErrKey, fetchErr)
			return 0, domain.ErrInternal
		}
		return rev, nil
	})
	if err != nil {
		return nil, err
	}

	ctx = log.AppendCtx(ctx, slog.String("project_uid", *payload.UID))
	ctx = log.AppendCtx(ctx, slog.String("etag", strconv.FormatUint(revision, 10)))

	// Check if the project exists and use some of the existing project data for the update.
	// The record is read with its revision, which must match the one the write replaces. The
	// stage-gated rules below are evaluated against this record's stage, so a stale or
	// concurrently changed read must fail here.
	existingProjectDB, existingRevision, err := s.ProjectRepository.GetProjectBaseWithRevision(ctx, *payload.UID)
	if err != nil {
		if errors.Is(err, domain.ErrProjectNotFound) {
			slog.WarnContext(ctx, "project not found", constants.ErrKey, err)
			return nil, domain.ErrProjectNotFound
		}
		slog.ErrorContext(ctx, "error checking if project exists", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}
	if existingRevision != revision {
		slog.WarnContext(ctx, "stored project revision differs from the revision being replaced",
			"stored_revision", existingRevision, "requested_revision", revision)
		return nil, domain.ErrRevisionMismatch
	}

	// The stage is not an input of this endpoint: the stored stage is kept and the stage-gated
	// rules are evaluated against it. PUT /projects/{uid}/stage is the only way to change it.
	var storedStage *string
	if existingProjectDB.Stage != "" {
		storedStage = &existingProjectDB.Stage
	}
	if err := validateArchivedRequiresDissolutionDate(storedStage, payload.EntityDissolutionDate); err != nil {
		slog.WarnContext(ctx, "archived project missing dissolution date", constants.ErrKey, err)
		return nil, err
	}

	// Check if the new slug is already taken
	if payload.Slug != existingProjectDB.Slug {
		newSlugExists, err := s.ProjectRepository.ProjectSlugExists(ctx, payload.Slug)
		if err != nil {
			slog.ErrorContext(ctx, "error checking if new slug exists", constants.ErrKey, err)
			return nil, domain.ErrInternal
		}
		if newSlugExists {
			// The slug is already taken
			return nil, domain.ErrProjectSlugExists
		}
	}

	// Reject direct self-parenting. Longer ancestor cycles are not detected here.
	if payload.ParentUID == *payload.UID {
		slog.WarnContext(ctx, "parent_uid must not equal the project's own UID")
		return nil, domain.ErrValidationFailed
	}

	// Validate parent_uid format before it is used in any authorization query.
	if payload.ParentUID != "" {
		if _, err := uuid.Parse(payload.ParentUID); err != nil {
			slog.ErrorContext(ctx, "invalid parent UID", constants.ErrKey, err)
			return nil, domain.ErrValidationFailed
		}
	}

	// When the parent is changing, require the caller to hold writer_guard on both
	// the old parent (detaching from its hierarchy) and the new parent (attaching
	// to a new one).
	// The check is skipped when FGAChecker is nil (FGA_ENABLED=false, local dev).
	// Authorization runs before ProjectExists so unauthorized requests are rejected
	// without incurring an extra KV read.
	storedParentUID := existingProjectDB.ParentUID
	if s.FGAChecker != nil && payload.ParentUID != storedParentUID {
		principal, _ := ctx.Value(constants.PrincipalContextID).(string)
		user := fgaconstants.ObjectTypeUser + principal

		if storedParentUID != "" {
			if err := s.requireParentWriter(ctx, user, storedParentUID, "current"); err != nil {
				return nil, err
			}
		}
		if payload.ParentUID != "" {
			if err := s.requireParentWriter(ctx, user, payload.ParentUID, "new"); err != nil {
				return nil, err
			}
		}
	}

	// Validate that the parent UID references an existing project.
	if payload.ParentUID != "" {
		exists, err := s.ProjectRepository.ProjectExists(ctx, payload.ParentUID)
		if err != nil {
			slog.ErrorContext(ctx, "error checking if parent project exists", constants.ErrKey, err)
			return nil, domain.ErrInternal
		}
		if !exists {
			slog.WarnContext(ctx, "parent project not found",
				slog.String("parent_uid", payload.ParentUID),
			)
			return nil, domain.ErrInvalidParentProject
		}
	}

	// A stale, unchanged legal parent should not prevent unrelated edits or repair.
	if legalParentUID := misc.ValueOrZero(payload.LegalParentUID); legalParentUID != "" && legalParentUID != existingProjectDB.LegalParentUID {
		if err := s.validateLegalParent(ctx, legalParentUID); err != nil {
			return nil, err
		}
	}

	if err := s.validateLegalRules(ctx, legalRuleInput{
		Stage:                existingProjectDB.Stage,
		EntityType:           misc.ValueOrZero(payload.LegalEntityType),
		EntityName:           misc.ValueOrZero(payload.LegalEntityName),
		LegalParentUID:       misc.ValueOrZero(payload.LegalParentUID),
		ParentUID:            payload.ParentUID,
		Funding:              misc.ValueOrZero(payload.Funding),
		FormationDate:        misc.ValueOrZero(payload.FormationDate),
		CharterURL:           misc.ValueOrZero(payload.CharterURL),
		FormationDocumentURL: misc.ValueOrZero(payload.EntityFormationDocumentURL),
	}); err != nil {
		return nil, err
	}

	// Prepare the updated project
	currentTime := time.Now().UTC()
	project := &projsvc.ProjectBase{
		UID:                        payload.UID,
		Slug:                       &payload.Slug,
		Description:                &payload.Description,
		Name:                       &payload.Name,
		Public:                     payload.Public,
		IsFoundation:               payload.IsFoundation,
		ParentUID:                  &payload.ParentUID,
		Stage:                      storedStage,
		Category:                   payload.Category,
		LegalEntityType:            payload.LegalEntityType,
		LegalEntityName:            payload.LegalEntityName,
		LegalParentUID:             payload.LegalParentUID,
		Funding:                    payload.Funding,
		FundingModel:               payload.FundingModel,
		Industry:                   payload.Industry,
		Technology:                 payload.Technology,
		TechnicalActivityType:      payload.TechnicalActivityType,
		EntityDissolutionDate:      payload.EntityDissolutionDate,
		EntityFormationDocumentURL: payload.EntityFormationDocumentURL,
		AutojoinEnabled:            payload.AutojoinEnabled,
		FormationDate:              payload.FormationDate,
		CharterURL:                 payload.CharterURL,
		LogoURL:                    payload.LogoURL,
		WebsiteURL:                 payload.WebsiteURL,
		RepositoryURL:              payload.RepositoryURL,
		ContactEmail:               payload.ContactEmail,
		UpdatedAt:                  misc.StringPtr(currentTime.Format(time.RFC3339)),
	}
	if existingProjectDB.CreatedAt != nil {
		project.CreatedAt = misc.StringPtr(existingProjectDB.CreatedAt.Format(time.RFC3339))
	}

	// These fields are newly introduced: legacy clients omit them on a full PUT.
	// A non-nil empty slice represents an explicit clear.
	if project.Industry == nil {
		project.Industry = existingProjectDB.Industry
	}
	if project.Technology == nil {
		project.Technology = existingProjectDB.Technology
	}
	if project.TechnicalActivityType == nil {
		project.TechnicalActivityType = existingProjectDB.TechnicalActivityType
	}

	projectDB, err := ConvertToDBProjectBase(project)
	if err != nil {
		slog.ErrorContext(ctx, "error converting project to DB project", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}

	// Update the project in the repository
	err = s.ProjectRepository.UpdateProjectBase(ctx, projectDB, revision)
	if err != nil {
		if errors.Is(err, domain.ErrRevisionMismatch) {
			slog.WarnContext(ctx, "etag header is invalid", constants.ErrKey, err)
			return nil, domain.ErrRevisionMismatch
		}
		slog.ErrorContext(ctx, "error updating project in store", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}

	// Only publish FGA update_access when the base fields that affect FGA state
	// (Public, ParentUID, or a Stage change that withholds or restores the
	// global team grants) actually changed. UpdateProjectSettings is the
	// authoritative publisher for relation changes; publishing here
	// unconditionally requires a cross-KV settings read whose snapshot may be
	// stale relative to a concurrent revocation, allowing a re-grant in OpenFGA
	// even after the settings write removed the user. See lfx-self-serve-ops#80.
	//
	// The settings read is done before starting any goroutines so that a read
	// failure exits cleanly without orphaning the indexer goroutine.
	//
	// projectDB.Public is used (not re-derived from payload) because
	// ConvertToDBProjectBase already applied the nil→false default; comparing
	// projectDB values keeps the gate consistent with what was actually written.
	var fgaProj *ProjectProjection
	if projectDB.Public != existingProjectDB.Public || projectDB.ParentUID != existingProjectDB.ParentUID ||
		withholdsGlobalGrants(projectDB.Stage) != withholdsGlobalGrants(existingProjectDB.Stage) {
		projectSettingsDB, err := s.ProjectRepository.GetProjectSettings(ctx, *payload.UID)
		if err != nil {
			slog.ErrorContext(ctx, "error getting project settings from store", constants.ErrKey, err)
			return nil, domain.ErrInternal
		}
		proj := NewProjectProjection(projectDB, projectSettingsDB)
		fgaProj = &proj
	}

	g := new(errgroup.Group)
	g.Go(func() error {
		msg := indexerTypes.IndexerMessageEnvelope{
			Action:         indexerConstants.ActionUpdated,
			Data:           *projectDB,
			IndexingConfig: projectDB.IndexingConfig(),
		}
		return s.Publisher.SendIndexerMessage(ctx, constants.IndexProjectSubject, msg)
	})
	if fgaProj != nil {
		g.Go(func() error {
			return s.Publisher.PublishAccessMessage(ctx, fgaconstants.GenericUpdateAccessSubject, fgaProj.ToFGAMessage())
		})
	}

	if err := g.Wait(); err != nil {
		// Return the first error from the goroutines.
		return nil, domain.ErrInternal
	}

	slog.DebugContext(ctx, "returning updated project", "project", project)

	return ConvertToServiceProjectBase(projectDB), nil
}

// UpdateProjectStage changes a project's stage. Who may call it is decided at the gateway
// (only formation team members reach this handler), so the service performs no caller check.
// The new stage is validated against the stored record, because the stage-gated legal-entity
// and dissolution-date rules depend on it, and the write is made against the revision the
// caller read.
func (s *ProjectsService) UpdateProjectStage(ctx context.Context, payload *projsvc.UpdateProjectStagePayload) (*projsvc.ProjectBase, error) {
	if !s.ServiceReady() {
		slog.ErrorContext(ctx, "NATS connection or store not initialized")
		return nil, domain.ErrServiceUnavailable
	}

	if payload == nil || payload.UID == nil || payload.Stage == "" {
		slog.WarnContext(ctx, "project UID and stage are required")
		return nil, domain.ErrValidationFailed
	}

	revision, err := s.resolveRevision(ctx, payload.IfMatch, func() (uint64, error) {
		_, rev, fetchErr := s.ProjectRepository.GetProjectBaseWithRevision(ctx, *payload.UID)
		if fetchErr != nil {
			if errors.Is(fetchErr, domain.ErrProjectNotFound) {
				slog.WarnContext(ctx, "project not found", constants.ErrKey, fetchErr)
				return 0, domain.ErrProjectNotFound
			}
			slog.ErrorContext(ctx, "error getting project from store", constants.ErrKey, fetchErr)
			return 0, domain.ErrInternal
		}
		return rev, nil
	})
	if err != nil {
		return nil, err
	}

	ctx = log.AppendCtx(ctx, slog.String("project_uid", *payload.UID))
	ctx = log.AppendCtx(ctx, slog.String("etag", strconv.FormatUint(revision, 10)))

	existingProjectDB, existingRevision, err := s.ProjectRepository.GetProjectBaseWithRevision(ctx, *payload.UID)
	if err != nil {
		if errors.Is(err, domain.ErrProjectNotFound) {
			slog.WarnContext(ctx, "project not found", constants.ErrKey, err)
			return nil, domain.ErrProjectNotFound
		}
		slog.ErrorContext(ctx, "error getting project from store", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}
	if existingRevision != revision {
		slog.WarnContext(ctx, "stored project revision differs from the revision being replaced",
			"stored_revision", existingRevision, "requested_revision", revision)
		return nil, domain.ErrRevisionMismatch
	}

	// The rules are evaluated on the resulting record: the stored fields with the new stage.
	existing := ConvertToServiceProjectBase(existingProjectDB)
	if err := validateArchivedRequiresDissolutionDate(&payload.Stage, existing.EntityDissolutionDate); err != nil {
		slog.WarnContext(ctx, "archived project missing dissolution date", constants.ErrKey, err)
		return nil, err
	}
	if err := s.validateLegalRules(ctx, legalRuleInput{
		Stage:                payload.Stage,
		EntityType:           misc.ValueOrZero(existing.LegalEntityType),
		EntityName:           misc.ValueOrZero(existing.LegalEntityName),
		LegalParentUID:       misc.ValueOrZero(existing.LegalParentUID),
		ParentUID:            misc.ValueOrZero(existing.ParentUID),
		Funding:              misc.ValueOrZero(existing.Funding),
		FormationDate:        misc.ValueOrZero(existing.FormationDate),
		CharterURL:           misc.ValueOrZero(existing.CharterURL),
		FormationDocumentURL: misc.ValueOrZero(existing.EntityFormationDocumentURL),
	}); err != nil {
		return nil, err
	}

	projectDB := *existingProjectDB
	projectDB.Stage = payload.Stage
	now := time.Now().UTC()
	projectDB.UpdatedAt = &now

	if err := s.ProjectRepository.UpdateProjectBase(ctx, &projectDB, revision); err != nil {
		if errors.Is(err, domain.ErrRevisionMismatch) {
			slog.WarnContext(ctx, "etag header is invalid", constants.ErrKey, err)
			return nil, domain.ErrRevisionMismatch
		}
		slog.ErrorContext(ctx, "error updating project in store", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}

	// Only a stage that moves a project into or out of the grant-withholding stages changes
	// FGA state; the settings read is done before the goroutines start so a failure cannot
	// orphan the indexer message.
	var fgaProj *ProjectProjection
	if withholdsGlobalGrants(projectDB.Stage) != withholdsGlobalGrants(existingProjectDB.Stage) {
		projectSettingsDB, err := s.ProjectRepository.GetProjectSettings(ctx, *payload.UID)
		if err != nil {
			slog.ErrorContext(ctx, "error getting project settings from store", constants.ErrKey, err)
			return nil, domain.ErrInternal
		}
		proj := NewProjectProjection(&projectDB, projectSettingsDB)
		fgaProj = &proj
	}

	g := new(errgroup.Group)
	g.Go(func() error {
		msg := indexerTypes.IndexerMessageEnvelope{
			Action:         indexerConstants.ActionUpdated,
			Data:           projectDB,
			IndexingConfig: projectDB.IndexingConfig(),
		}
		return s.Publisher.SendIndexerMessage(ctx, constants.IndexProjectSubject, msg)
	})
	if fgaProj != nil {
		g.Go(func() error {
			return s.Publisher.PublishAccessMessage(ctx, fgaconstants.GenericUpdateAccessSubject, fgaProj.ToFGAMessage())
		})
	}
	if err := g.Wait(); err != nil {
		return nil, domain.ErrInternal
	}

	return ConvertToServiceProjectBase(&projectDB), nil
}

// Update a project's settings.
func (s *ProjectsService) UpdateProjectSettings(ctx context.Context, payload *projsvc.UpdateProjectSettingsPayload) (*projsvc.ProjectSettings, error) {
	if !s.ServiceReady() {
		slog.ErrorContext(ctx, "NATS connection or store not initialized")
		return nil, domain.ErrServiceUnavailable
	}

	if payload == nil || payload.UID == nil {
		slog.WarnContext(ctx, "project UID is required")
		return nil, domain.ErrValidationFailed
	}

	// The stored settings and their revision are read together: the snapshot seeds identity
	// reuse and OldSettings, so it must be the exact record the CAS write replaces.
	var existingProjectSettingsDB *models.ProjectSettings
	var existingRevision uint64
	loadExistingSettings := func() error {
		settings, rev, fetchErr := s.ProjectRepository.GetProjectSettingsWithRevision(ctx, *payload.UID)
		if fetchErr != nil {
			if errors.Is(fetchErr, domain.ErrProjectNotFound) {
				slog.WarnContext(ctx, "project settings not found", constants.ErrKey, fetchErr)
				return domain.ErrProjectNotFound
			}
			slog.ErrorContext(ctx, "error getting project settings from store", constants.ErrKey, fetchErr)
			return domain.ErrInternal
		}
		existingProjectSettingsDB, existingRevision = settings, rev
		return nil
	}

	revision, err := s.resolveRevision(ctx, payload.IfMatch, func() (uint64, error) {
		if fetchErr := loadExistingSettings(); fetchErr != nil {
			return 0, fetchErr
		}
		return existingRevision, nil
	})
	if err != nil {
		return nil, err
	}

	ctx = log.AppendCtx(ctx, slog.String("project_uid", *payload.UID))
	ctx = log.AppendCtx(ctx, slog.String("etag", strconv.FormatUint(revision, 10)))

	// Check if the project exists
	exists, err := s.ProjectRepository.ProjectExists(ctx, *payload.UID)
	if err != nil {
		slog.ErrorContext(ctx, "error checking if project exists", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}
	if !exists {
		slog.WarnContext(ctx, "project not found", constants.ErrKey, err)
		return nil, domain.ErrProjectNotFound
	}

	// Get the existing project settings (already loaded when ETag validation is skipped).
	if existingProjectSettingsDB == nil {
		if err := loadExistingSettings(); err != nil {
			return nil, err
		}
		// A stale If-Match would fail the CAS write anyway; reject it before any auth lookups.
		if existingRevision != revision {
			slog.WarnContext(ctx, "etag header is invalid", "revision", existingRevision)
			return nil, domain.ErrRevisionMismatch
		}
	}

	// Resolve usernames before persisting; caller-supplied LFIDs, names and avatars are untrusted.
	if err := s.enrichUpdatedRoleFields(ctx, payload, existingProjectSettingsDB); err != nil {
		slog.ErrorContext(ctx, "error enriching user role fields", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}

	// Preserve mentorship admins when omitted from PUT payloads.
	mentorshipProgramAdmins := payload.MentorshipProgramAdmins
	if mentorshipProgramAdmins == nil {
		mentorshipProgramAdmins = convertUsersToAPI(existingProjectSettingsDB.MentorshipProgramAdmins)
	}
	// Unlike the other staff fields, the v1 formation contact is optional on
	// settings PUTs: unrelated settings writes must not erase it.
	formationLead := payload.FormationLead
	if formationLead == nil {
		formationLead = formationLeadToAPI(existingProjectSettingsDB.FormationLead)
	}

	// The formation committee and mailing list markers are likewise optional on
	// settings PUTs: omitted keeps the stored value, an empty string clears it.
	formationCommitteeUID := payload.FormationCommitteeUID
	if formationCommitteeUID == nil {
		formationCommitteeUID = existingProjectSettingsDB.FormationCommitteeUID
	}
	formationMailingListUID := payload.FormationMailingListUID
	if formationMailingListUID == nil {
		formationMailingListUID = existingProjectSettingsDB.FormationMailingListUID
	}

	// Prepare the updated project settings
	currentTime := time.Now().UTC()
	projectSettings := &projsvc.ProjectSettings{
		UID:                     payload.UID,
		MissionStatement:        payload.MissionStatement,
		AnnouncementDate:        payload.AnnouncementDate,
		Writers:                 payload.Writers,
		Auditors:                payload.Auditors,
		MeetingCoordinators:     payload.MeetingCoordinators,
		ExecutiveDirector:       payload.ExecutiveDirector,
		MentorshipProgramAdmins: mentorshipProgramAdmins,
		ProgramManager:          payload.ProgramManager,
		OpportunityOwner:        payload.OpportunityOwner,
		FormationLead:           formationLead,
		FormationCommitteeUID:   formationCommitteeUID,
		FormationMailingListUID: formationMailingListUID,
		UpdatedAt:               misc.StringPtr(currentTime.Format(time.RFC3339)),
	}
	if existingProjectSettingsDB.CreatedAt != nil {
		projectSettings.CreatedAt = misc.StringPtr(existingProjectSettingsDB.CreatedAt.Format(time.RFC3339))
	}

	projectSettingsDB, err := ConvertToDBProjectSettings(projectSettings, existingProjectSettingsDB)
	if err != nil {
		slog.ErrorContext(ctx, "error converting project settings to DB project settings", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}

	// Update the project settings using the store
	err = s.ProjectRepository.UpdateProjectSettings(ctx, projectSettingsDB, revision)
	if err != nil {
		if errors.Is(err, domain.ErrRevisionMismatch) {
			slog.WarnContext(ctx, "etag header is invalid", constants.ErrKey, err)
			return nil, domain.ErrRevisionMismatch
		}
		if errors.Is(err, domain.ErrInternal) {
			slog.ErrorContext(ctx, "error updating project settings in store", constants.ErrKey, err)
			return nil, domain.ErrInternal
		}
		return nil, domain.ErrInternal
	}

	projectDB, err := s.ProjectRepository.GetProjectBase(ctx, *payload.UID)
	if err != nil {
		slog.ErrorContext(ctx, "error getting project from store", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}

	g := new(errgroup.Group)
	g.Go(func() error {
		msg := indexerTypes.IndexerMessageEnvelope{
			Action:         indexerConstants.ActionUpdated,
			Data:           *projectSettingsDB,
			IndexingConfig: projectSettingsDB.IndexingConfig(projectDB.UID),
		}
		return s.Publisher.SendIndexerMessage(ctx, constants.IndexProjectSettingsSubject, msg)
	})

	proj := NewProjectProjection(projectDB, projectSettingsDB)
	g.Go(func() error {
		return s.Publisher.PublishAccessMessage(ctx, fgaconstants.GenericUpdateAccessSubject, proj.ToFGAMessage())
	})

	g.Go(func() error {
		principal, _ := ctx.Value(constants.PrincipalContextID).(string)
		origin, _ := ctx.Value(constants.OriginContextID).(string)
		msg := events.ProjectSettingsUpdatedMessage{
			ProjectUID:  *payload.UID,
			OldSettings: DomainSettingsToEvent(existingProjectSettingsDB),
			NewSettings: proj.ToEventSettings(),
			Actor:       events.Actor{Username: principal},
			Origin:      origin,
		}
		return s.Publisher.SendProjectEventMessage(ctx, constants.ProjectSettingsUpdatedSubject, msg)
	})

	if err := g.Wait(); err != nil {
		// Return the first error from the goroutines.
		return nil, domain.ErrInternal
	}

	slog.DebugContext(ctx, "returning updated project settings", "project_uid", projectSettingsDB.UID)

	return ConvertToServiceProjectSettings(projectSettingsDB), nil
}

// Delete a project.
func (s *ProjectsService) DeleteProject(ctx context.Context, payload *projsvc.DeleteProjectPayload) error {
	if !s.ServiceReady() {
		slog.ErrorContext(ctx, "NATS connection or store not initialized")
		return domain.ErrServiceUnavailable
	}

	if payload == nil || payload.UID == nil {
		slog.WarnContext(ctx, "project UID is required")
		return domain.ErrValidationFailed
	}

	// projectDB is captured by the skip-etag closure below; in the non-skip-etag path
	// it remains nil and is fetched separately after revision resolution.
	var projectDB *models.ProjectBase
	revision, err := s.resolveRevision(ctx, payload.IfMatch, func() (uint64, error) {
		// Skip-etag path: single RPC returns both the model and the revision.
		var rev uint64
		var fetchErr error
		projectDB, rev, fetchErr = s.ProjectRepository.GetProjectBaseWithRevision(ctx, *payload.UID)
		if fetchErr != nil {
			if errors.Is(fetchErr, domain.ErrProjectNotFound) {
				slog.WarnContext(ctx, "project not found", constants.ErrKey, fetchErr)
				return 0, domain.ErrProjectNotFound
			}
			slog.ErrorContext(ctx, "error getting project from store", constants.ErrKey, fetchErr)
			return 0, domain.ErrInternal
		}
		return rev, nil
	})
	if err != nil {
		return err
	}
	// Non-skip-etag path: projectDB was not pre-fetched; get it now for funding model validation.
	if projectDB == nil {
		var fetchErr error
		projectDB, fetchErr = s.ProjectRepository.GetProjectBase(ctx, *payload.UID)
		if fetchErr != nil {
			if errors.Is(fetchErr, domain.ErrProjectNotFound) {
				slog.WarnContext(ctx, "project not found", constants.ErrKey, fetchErr)
				return domain.ErrProjectNotFound
			}
			slog.ErrorContext(ctx, "error getting project from store", constants.ErrKey, fetchErr)
			return domain.ErrInternal
		}
	}

	ctx = log.AppendCtx(ctx, slog.String("project_uid", *payload.UID))
	ctx = log.AppendCtx(ctx, slog.String("etag", strconv.FormatUint(revision, 10)))

	// Validate funding model - only allow deletion if project funding model is EXACTLY ["Crowdfunding"]
	// This matches v1 behavior where Type/Model must equal "Crowdfunding" (exact match, not in combination with others)
	if !isCrowdfundingOnly(projectDB.FundingModel) {
		slog.WarnContext(ctx, "project cannot be deleted - funding model must be Crowdfunding only",
			"funding_model", projectDB.FundingModel)
		return domain.ErrCannotDeleteNonCrowdfundingProject
	}

	// Delete the project using the store
	err = s.ProjectRepository.DeleteProject(ctx, *payload.UID, revision)
	if err != nil {
		if errors.Is(err, domain.ErrRevisionMismatch) {
			slog.WarnContext(ctx, "etag header is invalid", constants.ErrKey, err)
			return domain.ErrRevisionMismatch
		}
		if errors.Is(err, domain.ErrProjectNotFound) {
			slog.WarnContext(ctx, "project not found", constants.ErrKey, err)
			return domain.ErrProjectNotFound
		}
		if errors.Is(err, domain.ErrInternal) {
			slog.ErrorContext(ctx, "error deleting project from store", constants.ErrKey, err)
			return domain.ErrInternal
		}
		return domain.ErrInternal
	}

	g := new(errgroup.Group)
	g.Go(func() error {
		return s.Publisher.SendIndexerMessage(ctx, constants.IndexProjectSubject, *payload.UID)
	})

	g.Go(func() error {
		return s.Publisher.SendIndexerMessage(ctx, constants.IndexProjectSettingsSubject, *payload.UID)
	})

	g.Go(func() error {
		msg := fgatypes.GenericFGAMessage{
			ObjectType: "project",
			Operation:  "delete_access",
			Data: fgatypes.GenericDeleteData{
				UID: *payload.UID,
			},
		}
		return s.Publisher.PublishAccessMessage(ctx, fgaconstants.GenericDeleteAccessSubject, msg)
	})

	if err := g.Wait(); err != nil {
		// Return the first error from the goroutines.
		return domain.ErrInternal
	}

	slog.DebugContext(ctx, "deleted project", "project_uid", *payload.UID)
	return nil
}

// ResolveProjectSlug resolves a project slug to its UID.
func (s *ProjectsService) ResolveProjectSlug(ctx context.Context, payload *projsvc.ResolveProjectSlugPayload) (*projsvc.ResolveProjectSlugResult, error) {
	if !s.ServiceReady() {
		slog.ErrorContext(ctx, "NATS connection or store not initialized")
		return nil, domain.ErrServiceUnavailable
	}

	if payload == nil || payload.Slug == "" {
		slog.WarnContext(ctx, "project slug is required")
		return nil, domain.ErrValidationFailed
	}

	ctx = log.AppendCtx(ctx, slog.String("project_slug", payload.Slug))

	uid, err := s.ProjectRepository.GetProjectUIDFromSlug(ctx, payload.Slug)
	if err != nil {
		if errors.Is(err, domain.ErrProjectNotFound) {
			slog.WarnContext(ctx, "project not found by slug", constants.ErrKey, err)
			return nil, domain.ErrProjectNotFound
		}
		slog.ErrorContext(ctx, "error resolving slug to UID", constants.ErrKey, err)
		return nil, domain.ErrInternal
	}

	slog.DebugContext(ctx, "resolved project slug to UID", "uid", uid)
	return &projsvc.ResolveProjectSlugResult{
		UID: uid,
	}, nil
}

// validateProjectFields applies the field rules shared by create and update: an
// Archived project must carry an entity dissolution date, and the name must be
// non-blank and must not start with '{'. A '{'-prefixed name is structurally
// indistinguishable from a JSON error envelope on the NATS wire and would make
// every get_name read permanently fail for all consumers using ParseRPCError /
// brace discrimination.
//
// When waiverEligible is true (create only, so legacy v1 archived projects can be
// imported), the Archived dissolution-date rule is skipped while the temporary
// waiver in ServiceConfig.ArchivedDissolutionDateRequiredFrom is active
// (LFXV2-1733). Updates pass false, so existing projects always keep the rule.
// The name rules always apply.
func (s *ProjectsService) validateProjectFields(ctx context.Context, slug string, stage, dissolutionDate *string, name string, waiverEligible bool) error {
	if err := validateArchivedRequiresDissolutionDate(stage, dissolutionDate); err != nil {
		requiredFrom := s.Config.ArchivedDissolutionDateRequiredFrom
		if !waiverEligible || !dissolutionDateWaived(requiredFrom, s.currentTime()) {
			slog.WarnContext(ctx, "archived project missing dissolution date", constants.ErrKey, err)
			return err
		}
		slog.WarnContext(ctx, "archived dissolution date requirement waived for project create (temporary waiver)",
			"project_slug", slug,
			"required_from", requiredFrom.Format(time.DateOnly),
		)
	}
	if err := validateProjectName(name); err != nil {
		slog.WarnContext(ctx, "invalid project name", constants.ErrKey, err)
		return err
	}
	return nil
}

func (s *ProjectsService) validateLegalParent(ctx context.Context, uid string) error {
	exists, err := s.ProjectRepository.ProjectExists(ctx, uid)
	if err != nil {
		slog.ErrorContext(ctx, "error checking if legal parent project exists", constants.ErrKey, err)
		return domain.ErrInternal
	}
	if !exists {
		return domain.ErrInvalidLegalParentProject
	}
	return nil
}

// dissolutionDateWaived reports whether the Archived dissolution-date rule is
// waived at now: true only when requiredFrom is set and now (UTC) is strictly
// before it. A zero requiredFrom means no waiver; on or after requiredFrom the
// rule is enforced again.
func dissolutionDateWaived(requiredFrom, now time.Time) bool {
	return !requiredFrom.IsZero() && now.UTC().Before(requiredFrom)
}

// isCrowdfundingOnly checks if the funding model is exactly ["Crowdfunding"] and nothing else.
// This matches v1's strict validation where Type must equal "Crowdfunding" (not in combination with other types).
func isCrowdfundingOnly(fundingModels []string) bool {
	return len(fundingModels) == 1 && fundingModels[0] == "Crowdfunding"
}

// projectStageArchived is the project lifecycle stage that requires an entity
// dissolution date.
const projectStageArchived = "Archived"

// validateArchivedRequiresDissolutionDate checks that a project whose
// stage is "Archived" must carry an entity dissolution date. The arguments are
// the Goa payload pointers (stage and entity_dissolution_date); a nil, empty, or
// whitespace-only dissolution date is treated as absent. The check only fires
// when the submitted stage is "Archived", so non-Archived writes and un-archiving
// are unaffected. Validation runs against the submitted payload (PUT replaces the
// stored record), so an Archived update must always include the dissolution date.
// CreateProject may skip this rule during the temporary LFXV2-1733 waiver; see
// ProjectsService.validateProjectFields. Updates always enforce it.
func validateArchivedRequiresDissolutionDate(stage, dissolutionDate *string) error {
	if stage == nil || *stage != projectStageArchived {
		return nil
	}
	if dissolutionDate == nil || strings.TrimSpace(*dissolutionDate) == "" {
		return domain.ErrArchivedRequiresDissolutionDate
	}
	return nil
}

// validateProjectName rejects project names that would be structurally
// indistinguishable from a JSON error envelope on the NATS wire.
//
// Two conditions are checked:
//  1. The trimmed name is empty (whitespace-only names are meaningless display
//     values and are rejected as blank).
//  2. The trimmed name starts with '{'.  A '{'-prefixed value causes
//     handleProjectGetAttribute to return RPCErrorInternal on every subsequent
//     get_name / get_slug read, making the project permanently unreadable over
//     NATS for all consumers using ParseRPCError / brace discrimination.
//
// The write-side Goa validator already enforces MinLength(1) on the raw string;
// this function adds the trim-aware and brace-prefix checks that the
// generated validator cannot express portably.
func validateProjectName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return domain.NewValidationError("project name must not be blank")
	}
	if trimmed[0] == '{' {
		return domain.NewValidationError("project name must not start with '{'")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7F {
			return domain.NewValidationError("project name must not contain control characters")
		}
	}
	return nil
}

// enrichUpdatedRoleFields resolves the role entries of a settings update. An entry whose
// normalized email matches a stored entry in the same role that carries a username takes the
// stored Username, Name and Avatar, so an unchanged roster saves without auth-service lookups.
// Reused entries ignore request-supplied username, name and avatar. Every other entry (new or
// changed email, stored entry without a username, conflicting stored duplicates, no email)
// goes through enrichAllRoleFields, retaining its display-field fallback.
// existing is read only; it stays the OldSettings snapshot of the
// settings-updated event.
func (s *ProjectsService) enrichUpdatedRoleFields(
	ctx context.Context,
	payload *projsvc.UpdateProjectSettingsPayload,
	existing *models.ProjectSettings,
) error {
	var stored models.ProjectSettings
	if existing != nil {
		stored = *existing
	}

	var pending []*projsvc.UserInfo
	reused := 0
	partition := func(users []*projsvc.UserInfo, storedUsers []models.UserInfo) {
		trusted := trustedRoleIdentities(storedUsers)
		for _, u := range users {
			if u == nil {
				continue
			}
			if reuseTrustedIdentity(u, trusted) {
				reused++
				continue
			}
			pending = append(pending, u)
		}
	}
	partition(payload.Writers, stored.Writers)
	partition(payload.Auditors, stored.Auditors)
	partition(payload.MeetingCoordinators, stored.MeetingCoordinators)
	partition(payload.MentorshipProgramAdmins, stored.MentorshipProgramAdmins)
	partition([]*projsvc.UserInfo{payload.ExecutiveDirector}, optionalUser(stored.ExecutiveDirector))
	partition([]*projsvc.UserInfo{payload.ProgramManager}, optionalUser(stored.ProgramManager))
	partition([]*projsvc.UserInfo{payload.OpportunityOwner}, optionalUser(stored.OpportunityOwner))

	slog.DebugContext(ctx, "resolving role identities for settings update",
		"reused_stored", reused,
		"pending_lookup", len(pending),
	)
	return s.enrichAllRoleFields(ctx, [][]*projsvc.UserInfo{pending}, nil)
}

// trustedRoleIdentities indexes one role's stored entries by normalized email, keeping only
// entries that can be reused without a lookup: a nonempty email and username, and no other
// stored entry for that email in the role with a different username, name or avatar.
func trustedRoleIdentities(stored []models.UserInfo) map[string]models.UserInfo {
	trusted := make(map[string]models.UserInfo, len(stored))
	conflicting := make(map[string]bool)
	for _, u := range stored {
		email := strings.ToLower(strings.TrimSpace(u.Email))
		if email == "" || conflicting[email] {
			continue
		}
		if prev, seen := trusted[email]; seen &&
			(prev.Username != u.Username || prev.Name != u.Name || prev.Avatar != u.Avatar) {
			delete(trusted, email)
			conflicting[email] = true
			continue
		}
		trusted[email] = u
	}
	for email, u := range trusted {
		if strings.TrimSpace(u.Username) == "" {
			delete(trusted, email)
		}
	}
	return trusted
}

// reuseTrustedIdentity overwrites u's Username, Name and Avatar with the trusted stored entry for
// its email, including empty display values, and reports whether one was found.
func reuseTrustedIdentity(u *projsvc.UserInfo, trusted map[string]models.UserInfo) bool {
	if u.Email == nil {
		return false
	}
	email := strings.ToLower(strings.TrimSpace(*u.Email))
	if email == "" {
		return false
	}
	match, ok := trusted[email]
	if !ok {
		return false
	}
	u.Username = misc.StringPtr(match.Username)
	u.Name = misc.StringPtr(match.Name)
	u.Avatar = misc.StringPtr(match.Avatar)
	return true
}

// optionalUser wraps a single stored role holder as a slice; nil yields an empty slice.
func optionalUser(u *models.UserInfo) []models.UserInfo {
	if u == nil {
		return nil
	}
	return []models.UserInfo{*u}
}

// enrichAllRoleFields overwrites Username, Name, and Avatar on every UserInfo across all supplied
// slices and singles with authoritative values from the auth service.
// Each unique email is looked up exactly once; lookups run concurrently with a bounded semaphore.
// Unknown email (ErrUserNotFound) clears the request username so a caller-supplied value cannot
// become an FGA principal. convertUsersFromAPI then keeps any already-stored LFID matched by
// email, so a lookup miss cannot drop the writer key from the FGA message. Account deletion still
// scrubs usernames via HandleUserDeleted. Missing/empty email skips the auth lookup; the username
// is cleared to "" only when none is already present — M2M client principals are left untouched.
// Username transport errors fail the request.
// Metadata (name/avatar) errors only log a warning; display fields do not block the write.
func (s *ProjectsService) enrichAllRoleFields(
	ctx context.Context,
	slices [][]*projsvc.UserInfo,
	singles []*projsvc.UserInfo,
) error {
	// Guard for incomplete wiring outside the normal ServiceReady path.
	if s.UserReader == nil {
		return domain.ErrInternal
	}

	// Gather all entries grouped by email; entries without an email skip the lookup — username is
	// cleared only when none is already set (see function comment for M2M client edge case).
	type group struct{ users []*projsvc.UserInfo }
	byEmail := make(map[string]*group)

	gather := func(u *projsvc.UserInfo) {
		if u == nil {
			return
		}
		// Treat nil, empty, or whitespace-only emails as missing.
		if u.Email == nil || strings.TrimSpace(*u.Email) == "" {
			// No email present — if a username is already set, keep it as-is.
			if u.Username == nil || strings.TrimSpace(*u.Username) == "" {
				u.Username = misc.StringPtr("")
			}
			return
		}
		normEmail := strings.ToLower(strings.TrimSpace(*u.Email))
		if normEmail == "" {
			u.Username = misc.StringPtr("")
			return
		}
		eg := byEmail[normEmail]
		if eg == nil {
			eg = &group{}
			byEmail[normEmail] = eg
		}
		eg.users = append(eg.users, u)
	}

	for _, slice := range slices {
		for _, u := range slice {
			gather(u)
		}
	}
	for _, u := range singles {
		gather(u)
	}

	if len(byEmail) == 0 {
		return nil
	}

	// enrichResult holds the resolved identity and profile for one email address.
	type enrichResult struct {
		username string
		metadata *domain.UserMetadata
	}

	// Look up each unique email concurrently.
	results := make(map[string]enrichResult, len(byEmail))
	var mu sync.Mutex
	const maxConcurrent = 8
	g, gCtx := errgroup.WithContext(ctx)
	sem := make(chan struct{}, maxConcurrent)

	for email := range byEmail {
		g.Go(func() error {
			sem <- struct{}{}
			defer func() { <-sem }()

			username, err := s.UserReader.UsernameByEmail(gCtx, email)
			if err != nil {
				if errors.Is(err, domain.ErrUserNotFound) {
					mu.Lock()
					results[email] = enrichResult{}
					mu.Unlock()
					return nil
				}
				return err
			}

			// Username resolved — now fetch authoritative profile data.
			// Metadata failures are non-fatal: display fields must not block the write.
			var meta *domain.UserMetadata
			if username != "" {
				m, metaErr := s.UserReader.UserMetadataByPrincipal(gCtx, username)
				if metaErr != nil {
					slog.WarnContext(gCtx, "user metadata lookup failed; name/avatar will not be enriched",
						constants.ErrKey, metaErr)
				} else {
					meta = m
				}
			}

			mu.Lock()
			results[email] = enrichResult{username: username, metadata: meta}
			mu.Unlock()
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return err
	}

	// Apply resolved username, name, and avatar to each UserInfo entry.
	// Only Name and Avatar are written back; other metadata fields (JobTitle, Organization, etc.)
	// are not surfaced in UserInfo and are discarded after this call.
	// On a lookup miss r.username is empty: that clears any caller-supplied username so
	// convertUsersFromAPI can fall back to the stored LFID instead of trusting the request.
	for email, eg := range byEmail {
		r := results[email]
		for _, u := range eg.users {
			u.Username = misc.StringPtr(r.username)
			if r.metadata != nil {
				// Only overwrite when the auth service returned a non-empty value so a partial
				// metadata response doesn't silently erase a previously stored display name/avatar.
				if r.metadata.Name != "" {
					u.Name = misc.StringPtr(r.metadata.Name)
				}
				if r.metadata.Picture != "" {
					u.Avatar = misc.StringPtr(r.metadata.Picture)
				}
			}
		}
	}
	return nil
}
