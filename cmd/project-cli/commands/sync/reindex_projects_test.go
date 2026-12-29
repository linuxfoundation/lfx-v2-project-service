// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package sync

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	fgatypes "github.com/linuxfoundation/lfx-v2-fga-sync/pkg/types"
	indexerConstants "github.com/linuxfoundation/lfx-v2-indexer-service/pkg/constants"
	indexerTypes "github.com/linuxfoundation/lfx-v2-indexer-service/pkg/types"
	opensearchgo "github.com/opensearch-project/opensearch-go/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/linuxfoundation/lfx-v2-project-service/cmd/project-cli/commands"
	"github.com/linuxfoundation/lfx-v2-project-service/cmd/project-cli/internal/osdiff"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain"
	domainmocks "github.com/linuxfoundation/lfx-v2-project-service/internal/domain/mocks"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain/models"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/constants"
)

// projectEnvelopeMatcher asserts that a SendIndexerMessage call for the
// project subject carries the expected action and the project's own data.
func projectEnvelopeMatcher(action indexerConstants.MessageAction, base *models.ProjectBase) func(any) bool {
	return func(v any) bool {
		msg, ok := v.(indexerTypes.IndexerMessageEnvelope)
		if !ok {
			return false
		}
		return msg.Action == action &&
			reflect.DeepEqual(msg.Data, *base) &&
			reflect.DeepEqual(msg.IndexingConfig, base.IndexingConfig())
	}
}

// settingsEnvelopeMatcher asserts that a SendIndexerMessage call for the
// project_settings subject carries the expected action and settings data.
func settingsEnvelopeMatcher(action indexerConstants.MessageAction, base *models.ProjectBase, settings *models.ProjectSettings) func(any) bool {
	return func(v any) bool {
		msg, ok := v.(indexerTypes.IndexerMessageEnvelope)
		if !ok {
			return false
		}
		return msg.Action == action &&
			reflect.DeepEqual(msg.Data, *settings) &&
			reflect.DeepEqual(msg.IndexingConfig, settings.IndexingConfig(base.UID))
	}
}

// roundTripFunc lets a test stand up an *opensearchgo.Client backed by a
// canned HTTP response instead of a live OpenSearch cluster.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// newRecordingOpenSearchClient behaves like newFakeOpenSearchClient but also
// appends each request body to requests, so a test can assert exactly which
// project UIDs were (or were not) queried against the resources index.
func newRecordingOpenSearchClient(t *testing.T, hitIDs []string, requests *[]string) *opensearchgo.Client {
	t.Helper()

	body := `{"hits":{"hits":[`
	for i, id := range hitIDs {
		if i > 0 {
			body += ","
		}
		body += fmt.Sprintf(`{"_id":%q}`, id)
	}
	body += `]}}`

	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		raw, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		*requests = append(*requests, string(raw))
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(bytes.NewBufferString(body)),
			Header:     make(http.Header),
		}, nil
	})

	client, err := opensearchgo.NewClient(opensearchgo.Config{
		Addresses: []string{"http://opensearch.invalid"},
		Transport: transport,
	})
	require.NoError(t, err)
	return client
}

// captureSlog redirects the package-level slog default to a buffer for the
// duration of the test, restoring the prior default on cleanup.
func captureSlog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestReindexProjectsRunner_reindexProject(t *testing.T) {
	base := &models.ProjectBase{UID: "00000000-0000-0000-0000-000000000010", Public: true}
	settings := &models.ProjectSettings{UID: "00000000-0000-0000-0000-000000000010"}

	tests := []struct {
		name          string
		missing       osdiff.Missing
		formation     *models.ProjectFormation
		formationErr  error
		all           bool
		force         bool
		includeAccess bool
		keepDirect    bool
		setupMock     func(*domainmocks.MockMessageBuilder)
		getSettings   bool
		settingsErr   error
		wantErr       bool
	}{
		{
			name:    "missing project only",
			missing: osdiff.Missing{Project: true},
			setupMock: func(m *domainmocks.MockMessageBuilder) {
				m.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSubject,
					mock.MatchedBy(projectEnvelopeMatcher(indexerConstants.ActionCreated, base))).
					Return(nil).Once()
			},
		},
		{
			name:        "missing settings only",
			missing:     osdiff.Missing{Settings: true},
			getSettings: true,
			setupMock: func(m *domainmocks.MockMessageBuilder) {
				m.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSettingsSubject,
					mock.MatchedBy(settingsEnvelopeMatcher(indexerConstants.ActionCreated, base, settings))).
					Return(nil).Once()
			},
		},
		{
			name:      "missing formation only publishes the indexed copy",
			missing:   osdiff.Missing{Formation: true},
			formation: &models.ProjectFormation{UID: base.UID},
			setupMock: func(m *domainmocks.MockMessageBuilder) {
				record := &models.ProjectFormation{UID: base.UID}
				m.On("SendIndexerMessage", mock.Anything, constants.IndexProjectFormationSubject,
					indexerTypes.IndexerMessageEnvelope{
						Action:         indexerConstants.ActionCreated,
						Data:           record.Indexed(),
						IndexingConfig: record.IndexingConfig(base.UID),
					}).Return(nil).Once()
			},
		},
		{
			name:      "a formation record deleted since the scan is not republished",
			missing:   osdiff.Missing{Formation: true},
			setupMock: func(*domainmocks.MockMessageBuilder) {},
		},
		{
			name:         "a formation read failure fails the project",
			missing:      osdiff.Missing{Formation: true},
			formationErr: domain.ErrInternal,
			setupMock:    func(*domainmocks.MockMessageBuilder) {},
			wantErr:      true,
		},
		{
			name:          "missing both plus access",
			missing:       osdiff.Missing{Project: true, Settings: true},
			includeAccess: true,
			getSettings:   true,
			setupMock: func(m *domainmocks.MockMessageBuilder) {
				m.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSubject,
					mock.MatchedBy(projectEnvelopeMatcher(indexerConstants.ActionCreated, base))).
					Return(nil).Once()
				m.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSettingsSubject,
					mock.MatchedBy(settingsEnvelopeMatcher(indexerConstants.ActionCreated, base, settings))).
					Return(nil).Once()
				m.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).
					Return(nil).Once()
			},
		},
		{
			name:        "all mode uses ActionUpdated",
			missing:     osdiff.Missing{Project: true, Settings: true},
			all:         true,
			getSettings: true,
			setupMock: func(m *domainmocks.MockMessageBuilder) {
				m.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSubject,
					mock.MatchedBy(projectEnvelopeMatcher(indexerConstants.ActionUpdated, base))).
					Return(nil).Once()
				m.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSettingsSubject,
					mock.MatchedBy(settingsEnvelopeMatcher(indexerConstants.ActionUpdated, base, settings))).
					Return(nil).Once()
			},
		},
		{
			name:        "force mode uses ActionUpdated",
			missing:     osdiff.Missing{Project: true, Settings: true},
			force:       true,
			getSettings: true,
			setupMock: func(m *domainmocks.MockMessageBuilder) {
				m.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSubject,
					mock.MatchedBy(projectEnvelopeMatcher(indexerConstants.ActionUpdated, base))).
					Return(nil).Once()
				m.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSettingsSubject,
					mock.MatchedBy(settingsEnvelopeMatcher(indexerConstants.ActionUpdated, base, settings))).
					Return(nil).Once()
			},
		},
		{
			name:          "force mode with include-access publishes FGA message",
			missing:       osdiff.Missing{Project: true, Settings: true},
			force:         true,
			includeAccess: true,
			getSettings:   true,
			setupMock: func(m *domainmocks.MockMessageBuilder) {
				m.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSubject,
					mock.MatchedBy(projectEnvelopeMatcher(indexerConstants.ActionUpdated, base))).
					Return(nil).Once()
				m.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSettingsSubject,
					mock.MatchedBy(settingsEnvelopeMatcher(indexerConstants.ActionUpdated, base, settings))).
					Return(nil).Once()
				m.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).
					Return(nil).Once()
			},
		},
		{
			name:          "keep-direct-users publishes the access message with the user-relation exclusions",
			missing:       osdiff.Missing{Project: true, Settings: true},
			force:         true,
			includeAccess: true,
			keepDirect:    true,
			getSettings:   true,
			setupMock: func(m *domainmocks.MockMessageBuilder) {
				m.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				m.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.MatchedBy(hasAllUserRelationExclusions)).
					Return(nil).Once()
			},
		},
		{
			name:        "settings read failure still publishes an independently missing project doc",
			missing:     osdiff.Missing{Project: true, Settings: true},
			getSettings: true,
			settingsErr: fmt.Errorf("settings kv record not found"),
			setupMock: func(m *domainmocks.MockMessageBuilder) {
				m.On("SendIndexerMessage", mock.Anything, constants.IndexProjectSubject,
					mock.MatchedBy(projectEnvelopeMatcher(indexerConstants.ActionCreated, base))).
					Return(nil).Once()
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			publisher := &domainmocks.MockMessageBuilder{}
			tt.setupMock(publisher)

			r := &reindexProjectsRunner{
				repo: &fakeProjectRecordRepo{
					settingsByUID: map[string]*models.ProjectSettings{base.UID: settings},
					settingsErr:   tt.settingsErr,
					formations:    formationsByUID(tt.formation),
					formationErr:  tt.formationErr,
				},
				publisher:       publisher,
				all:             tt.all,
				force:           tt.force,
				includeAccess:   tt.includeAccess,
				keepDirectUsers: tt.keepDirect,
			}
			err := r.reindexProject(context.Background(), base, tt.missing)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			publisher.AssertExpectations(t)
		})
	}
}

// fakeProjectRecordRepo implements projectRecordRepo over an in-memory map,
// so reindexProject's envelope construction can be tested without a live
// NATS KV connection.
type fakeProjectRecordRepo struct {
	bases         []*models.ProjectBase
	baseByUID     map[string]*models.ProjectBase
	settingsByUID map[string]*models.ProjectSettings
	listErr       error
	baseErr       error
	settingsErr   error
	formations    map[string]*models.ProjectFormation
	formationErr  error
}

func (f *fakeProjectRecordRepo) GetProjectFormation(_ context.Context, projectUID string) (*models.ProjectFormation, uint64, error) {
	if f.formationErr != nil {
		return nil, 0, f.formationErr
	}
	record, ok := f.formations[projectUID]
	if !ok {
		return nil, 0, domain.ErrProjectFormationNotFound
	}
	return record, 1, nil
}

func (f *fakeProjectRecordRepo) ListAllProjectFormations(context.Context) ([]*models.ProjectFormation, error) {
	if f.formationErr != nil {
		return nil, f.formationErr
	}
	records := []*models.ProjectFormation{}
	for _, record := range f.formations {
		records = append(records, record)
	}
	return records, nil
}

func (f *fakeProjectRecordRepo) GetProjectBase(_ context.Context, projectUID string) (*models.ProjectBase, error) {
	if f.baseErr != nil {
		return nil, f.baseErr
	}
	base, ok := f.baseByUID[projectUID]
	if !ok {
		return nil, fmt.Errorf("project base %q not found", projectUID)
	}
	return base, nil
}

func (f *fakeProjectRecordRepo) ListAllProjectsBase(context.Context) ([]*models.ProjectBase, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.bases, nil
}

func (f *fakeProjectRecordRepo) GetProjectSettings(_ context.Context, projectUID string) (*models.ProjectSettings, error) {
	if f.settingsErr != nil {
		return nil, f.settingsErr
	}
	return f.settingsByUID[projectUID], nil
}

// formationsByUID keys the record by its project, or returns none for a nil record.
func formationsByUID(record *models.ProjectFormation) map[string]*models.ProjectFormation {
	if record == nil {
		return nil
	}
	return map[string]*models.ProjectFormation{record.UID: record}
}

// publishedFormationActions returns the action of each formation publish by project UID.
func publishedFormationActions(t *testing.T, publisher *domainmocks.MockMessageBuilder) map[string]indexerConstants.MessageAction {
	t.Helper()
	actions := map[string]indexerConstants.MessageAction{}
	for _, call := range publisher.Calls {
		if call.Method != "SendIndexerMessage" || call.Arguments.String(1) != constants.IndexProjectFormationSubject {
			continue
		}
		msg, ok := call.Arguments.Get(2).(indexerTypes.IndexerMessageEnvelope)
		require.True(t, ok)
		record, ok := msg.Data.(models.ProjectFormation)
		require.True(t, ok)
		actions[record.UID] = msg.Action
	}
	return actions
}

// publishedProjectUIDs extracts the project UIDs the publisher was called
// with for constants.IndexProjectSubject or constants.IndexProjectSettingsSubject,
// so tests can assert exactly which projects were reindexed rather than just
// how many, and a settings-only publish for an excluded project isn't missed.
func publishedProjectUIDs(t *testing.T, publisher *domainmocks.MockMessageBuilder) map[string]bool {
	t.Helper()
	uids := map[string]bool{}
	for _, call := range publisher.Calls {
		if call.Method != "SendIndexerMessage" {
			continue
		}
		subject := call.Arguments.String(1)
		msg, ok := call.Arguments.Get(2).(indexerTypes.IndexerMessageEnvelope)
		require.True(t, ok)
		switch subject {
		case constants.IndexProjectSubject:
			base, ok := msg.Data.(models.ProjectBase)
			require.True(t, ok)
			uids[base.UID] = true
		case constants.IndexProjectSettingsSubject:
			settings, ok := msg.Data.(models.ProjectSettings)
			require.True(t, ok)
			uids[settings.UID] = true
		}
	}
	return uids
}

// hasAllUserRelationExclusions reports whether an access message excludes exactly the five
// settings-derived user relations from fga-sync's delete pass, by name and regardless of order.
func hasAllUserRelationExclusions(m fgatypes.GenericFGAMessage) bool {
	data, ok := m.Data.(fgatypes.GenericAccessData)
	if !ok {
		return false
	}
	got, want := slices.Clone(data.ExcludeRelations), slices.Clone(directUserRelationNames)
	slices.Sort(got)
	slices.Sort(want)
	return slices.Equal(got, want)
}

// publishedExclusionUIDs extracts the project UIDs whose published access message carries the
// full set of user-relation exclusions.
func publishedExclusionUIDs(t *testing.T, publisher *domainmocks.MockMessageBuilder) map[string]bool {
	t.Helper()
	uids := map[string]bool{}
	for _, call := range publisher.Calls {
		if call.Method != "PublishAccessMessage" {
			continue
		}
		msg, ok := call.Arguments.Get(2).(fgatypes.GenericFGAMessage)
		require.True(t, ok)
		if hasAllUserRelationExclusions(msg) {
			uids[msg.Data.(fgatypes.GenericAccessData).UID] = true
		}
	}
	return uids
}

// publishedFGAUIDs extracts the project UIDs the publisher's
// PublishAccessMessage was called with, so tests can assert exactly which
// projects had their FGA access republished.
func publishedFGAUIDs(t *testing.T, publisher *domainmocks.MockMessageBuilder) map[string]bool {
	t.Helper()
	uids := map[string]bool{}
	for _, call := range publisher.Calls {
		if call.Method != "PublishAccessMessage" {
			continue
		}
		msg, ok := call.Arguments.Get(2).(fgatypes.GenericFGAMessage)
		require.True(t, ok)
		data, ok := msg.Data.(fgatypes.GenericAccessData)
		require.True(t, ok)
		uids[data.UID] = true
	}
	return uids
}

func TestReindexProjectsRunner_run(t *testing.T) {
	newBase := func(uid, slug string) *models.ProjectBase {
		return &models.ProjectBase{UID: uid, Slug: slug, Name: slug}
	}
	newSettings := func(uid string) *models.ProjectSettings {
		return &models.ProjectSettings{UID: uid}
	}

	const (
		alphaUID = "00000000-0000-0000-0000-000000000001"
		betaUID  = "00000000-0000-0000-0000-000000000002"
		rootUID  = "00000000-0000-0000-0000-000000000003"
	)

	tests := []struct {
		name             string
		projectUID       string
		bases            []*models.ProjectBase
		baseByUID        map[string]*models.ProjectBase
		listErr          error
		baseErr          error
		settingsErr      error
		all              bool
		force            bool
		dryRun           bool
		includeAccess    bool
		keepDirectUsers  bool
		openSearchHitIDs []string
		wantErr          string
		wantUIDs         map[string]bool
		wantTotal        int
		wantUpdated      int
		wantFailed       int
		wantFGAUIDs      map[string]bool
		wantExcludedUIDs map[string]bool
		wantQueriedHas   []string
		wantQueriedNot   []string
		formations       map[string]*models.ProjectFormation
		formationErr     error
		wantFormations   map[string]indexerConstants.MessageAction
	}{
		{
			name: "full scan excludes ROOT",
			all:  true,
			bases: []*models.ProjectBase{
				newBase(alphaUID, "alpha-project"),
				newBase(betaUID, "beta-project"),
				newBase(rootUID, rootProjectSlug),
			},
			wantUIDs:    map[string]bool{alphaUID: true, betaUID: true},
			wantTotal:   2,
			wantUpdated: 2,
		},
		{
			// Mirrors the only reachable explicit-UID state: reindex_projects.go
			// rejects --all combined with --project-uid, so the supported path
			// always goes through the OpenSearch diff below (all: false).
			name:       "explicit project-uid on the ROOT record still reindexes",
			projectUID: rootUID,
			baseByUID: map[string]*models.ProjectBase{
				rootUID: newBase(rootUID, rootProjectSlug),
			},
			wantUIDs:       map[string]bool{rootUID: true},
			wantTotal:      1,
			wantUpdated:    1,
			wantQueriedHas: []string{"project:" + rootUID},
		},
		{
			name: "lowercase root is not excluded",
			all:  true,
			bases: []*models.ProjectBase{
				newBase(alphaUID, "root"),
			},
			wantUIDs:    map[string]bool{alphaUID: true},
			wantTotal:   1,
			wantUpdated: 1,
		},
		{
			name: "no ROOT record present",
			all:  true,
			bases: []*models.ProjectBase{
				newBase(alphaUID, "alpha-project"),
				newBase(betaUID, "beta-project"),
			},
			wantUIDs:    map[string]bool{alphaUID: true, betaUID: true},
			wantTotal:   2,
			wantUpdated: 2,
		},
		{
			name:          "default diff scan with include-access never repairs ROOT FGA",
			all:           false,
			includeAccess: true,
			bases: []*models.ProjectBase{
				newBase(alphaUID, "alpha-project"),
				newBase(betaUID, "beta-project"),
				newBase(rootUID, rootProjectSlug),
			},
			wantUIDs:    map[string]bool{alphaUID: true, betaUID: true},
			wantTotal:   2,
			wantUpdated: 2,
			wantFGAUIDs: map[string]bool{alphaUID: true, betaUID: true},
		},
		{
			name: "default diff scan never queries ROOT against OpenSearch",
			all:  false,
			bases: []*models.ProjectBase{
				newBase(alphaUID, "alpha-project"),
				newBase(betaUID, "beta-project"),
				newBase(rootUID, rootProjectSlug),
			},
			wantUIDs:       map[string]bool{alphaUID: true, betaUID: true},
			wantTotal:      2,
			wantUpdated:    2,
			wantQueriedHas: []string{"project:" + alphaUID, "project:" + betaUID},
			wantQueriedNot: []string{rootUID},
		},
		{
			name:          "all scan with include-access repairs ROOT FGA without indexing it",
			all:           true,
			includeAccess: true,
			bases: []*models.ProjectBase{
				newBase(alphaUID, "alpha-project"),
				newBase(rootUID, rootProjectSlug),
			},
			wantUIDs:    map[string]bool{alphaUID: true},
			wantTotal:   2,
			wantUpdated: 2,
			wantFGAUIDs: map[string]bool{alphaUID: true, rootUID: true},
			// Without the flag no message carries exclusions, so the full sync is kept.
			wantExcludedUIDs: map[string]bool{},
		},
		{
			// reindexRootAccess builds its own message; a change back to ToFGAMessage() there
			// would delete unlisted direct ROOT users during a backfill.
			name:            "all scan with include-access and keep-direct-users excludes the user relations on ROOT too",
			all:             true,
			includeAccess:   true,
			keepDirectUsers: true,
			bases: []*models.ProjectBase{
				newBase(alphaUID, "alpha-project"),
				newBase(rootUID, rootProjectSlug),
			},
			wantUIDs:         map[string]bool{alphaUID: true},
			wantTotal:        2,
			wantUpdated:      2,
			wantFGAUIDs:      map[string]bool{alphaUID: true, rootUID: true},
			wantExcludedUIDs: map[string]bool{alphaUID: true, rootUID: true},
		},
		{
			name:          "failed ROOT access repair is recorded, not returned",
			all:           true,
			includeAccess: true,
			settingsErr:   fmt.Errorf("settings kv record not found"),
			bases: []*models.ProjectBase{
				newBase(rootUID, rootProjectSlug),
			},
			wantUIDs:   map[string]bool{},
			wantTotal:  1,
			wantFailed: 1,
		},
		{
			// reindexRootAccess's dry-run branch returns before calling
			// GetProjectSettings, so a settingsErr here would surface as
			// stats.Failed if the dry-run guard regressed and let a real
			// settings lookup or FGA publish slip through during a preview.
			name:          "all --include-access dry-run skips ROOT settings lookup and FGA publish",
			all:           true,
			includeAccess: true,
			dryRun:        true,
			settingsErr:   fmt.Errorf("settings kv record not found"),
			bases: []*models.ProjectBase{
				newBase(rootUID, rootProjectSlug),
			},
			wantUIDs:    map[string]bool{},
			wantTotal:   1,
			wantUpdated: 1,
			wantFGAUIDs: map[string]bool{},
		},
		{
			name:       "force skips diff for the named project and uses ActionUpdated",
			projectUID: alphaUID,
			force:      true,
			baseByUID: map[string]*models.ProjectBase{
				alphaUID: newBase(alphaUID, "alpha-project"),
			},
			// No OpenSearch client is constructed for this case (see run()'s
			// skipDiff handling), so a diff attempt would nil-dereference; force
			// must bypass diffOpenSearch entirely rather than merely tolerate it.
			wantUIDs:    map[string]bool{alphaUID: true},
			wantTotal:   1,
			wantUpdated: 1,
		},
		{
			name:           "all scan republishes only the formation records that exist",
			all:            true,
			bases:          []*models.ProjectBase{newBase(alphaUID, "alpha-project"), newBase(betaUID, "beta-project")},
			formations:     formationsByUID(&models.ProjectFormation{UID: alphaUID}),
			wantUIDs:       map[string]bool{alphaUID: true, betaUID: true},
			wantTotal:      2,
			wantUpdated:    2,
			wantFormations: map[string]indexerConstants.MessageAction{alphaUID: indexerConstants.ActionUpdated},
		},
		{
			name:       "force republishes the formation record of the named project",
			projectUID: alphaUID,
			force:      true,
			baseByUID:  map[string]*models.ProjectBase{alphaUID: newBase(alphaUID, "alpha-project")},
			formations: formationsByUID(&models.ProjectFormation{UID: alphaUID}),
			wantUIDs:   map[string]bool{alphaUID: true},
			wantTotal:  1, wantUpdated: 1,
			wantFormations: map[string]indexerConstants.MessageAction{alphaUID: indexerConstants.ActionUpdated},
		},
		{
			name:             "diff scan republishes a missing formation document on its own",
			bases:            []*models.ProjectBase{newBase(alphaUID, "alpha-project")},
			formations:       formationsByUID(&models.ProjectFormation{UID: alphaUID}),
			openSearchHitIDs: []string{"project:" + alphaUID, "project_settings:" + alphaUID},
			wantUIDs:         map[string]bool{},
			wantTotal:        1,
			wantUpdated:      1,
			wantFormations:   map[string]indexerConstants.MessageAction{alphaUID: indexerConstants.ActionCreated},
			wantQueriedHas:   []string{"project_formation:" + alphaUID},
		},
		{
			name:         "formation listing error propagates",
			all:          true,
			formationErr: domain.ErrInternal,
			wantErr:      "list project formations",
		},
		{
			name:    "ListAllProjectsBase error propagates",
			all:     true,
			listErr: fmt.Errorf("kv unavailable"),
			wantErr: "list project bases",
		},
		{
			name:       "GetProjectBase error propagates",
			projectUID: alphaUID,
			all:        true,
			baseErr:    fmt.Errorf("kv unavailable"),
			wantErr:    "get project base",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settingsByUID := map[string]*models.ProjectSettings{
				alphaUID: newSettings(alphaUID),
				betaUID:  newSettings(betaUID),
				rootUID:  newSettings(rootUID),
			}
			repo := &fakeProjectRecordRepo{
				bases:         tt.bases,
				baseByUID:     tt.baseByUID,
				settingsByUID: settingsByUID,
				listErr:       tt.listErr,
				baseErr:       tt.baseErr,
				settingsErr:   tt.settingsErr,
				formations:    tt.formations,
				formationErr:  tt.formationErr,
			}
			publisher := &domainmocks.MockMessageBuilder{}
			publisher.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			publisher.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)

			var requests []string
			var osClient *opensearchgo.Client
			if !tt.all && !tt.force {
				osClient = newRecordingOpenSearchClient(t, tt.openSearchHitIDs, &requests)
			}

			r := &reindexProjectsRunner{
				repo:            repo,
				openSearch:      osClient,
				publisher:       publisher,
				all:             tt.all,
				force:           tt.force,
				dryRun:          tt.dryRun,
				includeAccess:   tt.includeAccess,
				keepDirectUsers: tt.keepDirectUsers,
				concurrency:     1,
				stats:           commands.NewStats(),
			}

			err := r.run(context.Background(), tt.projectUID)

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantUIDs, publishedProjectUIDs(t, publisher))
			if tt.wantFormations != nil {
				assert.Equal(t, tt.wantFormations, publishedFormationActions(t, publisher))
			}
			assert.Equal(t, tt.wantTotal, r.stats.Total)
			assert.Equal(t, tt.wantUpdated, r.stats.Updated)
			assert.Equal(t, tt.wantFailed, r.stats.Failed)
			if tt.wantFGAUIDs != nil {
				assert.Equal(t, tt.wantFGAUIDs, publishedFGAUIDs(t, publisher))
			}
			if tt.wantExcludedUIDs != nil {
				assert.Equal(t, tt.wantExcludedUIDs, publishedExclusionUIDs(t, publisher))
			}
			combined := strings.Join(requests, "\n")
			for _, id := range tt.wantQueriedHas {
				assert.Contains(t, combined, id)
			}
			for _, id := range tt.wantQueriedNot {
				assert.NotContains(t, combined, id)
			}
		})
	}

	// The 1000-unit progress boundary can't be crossed by the ROOT-repair and
	// skip paths in the same run: ROOT-repair only fires under --all, but
	// --all marks every base missing (bypassing the OpenSearch diff), so the
	// skip branch can never trigger at the same time. These two cases instead
	// cross the boundary once via each path independently.
	t.Run("progress boundary logs processed and total at 1000", func(t *testing.T) {
		t.Run("via ROOT access repair under --all --include-access", func(t *testing.T) {
			settingsByUID := map[string]*models.ProjectSettings{rootUID: newSettings(rootUID)}
			bases := make([]*models.ProjectBase, 0, 999)
			for i := 0; i < 999; i++ {
				uid := fmt.Sprintf("00000000-0000-0000-0001-%012d", i+1)
				bases = append(bases, newBase(uid, fmt.Sprintf("project-%d", i)))
				settingsByUID[uid] = newSettings(uid)
			}
			bases = append(bases, newBase(rootUID, rootProjectSlug))

			repo := &fakeProjectRecordRepo{bases: bases, settingsByUID: settingsByUID}
			publisher := &domainmocks.MockMessageBuilder{}
			publisher.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			publisher.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)

			r := &reindexProjectsRunner{
				repo:          repo,
				publisher:     publisher,
				all:           true,
				includeAccess: true,
				concurrency:   1,
				stats:         commands.NewStats(),
			}

			logs := captureSlog(t)
			require.NoError(t, r.run(context.Background(), ""))
			assert.Equal(t, 1000, r.stats.Total)

			out := logs.String()
			assert.Contains(t, out, `"msg":"reindex-projects progress"`)
			assert.Contains(t, out, `"processed":1000`)
			assert.Contains(t, out, `"total":1000`)
		})

		t.Run("via a skipped already-indexed project on a default diff scan", func(t *testing.T) {
			settingsByUID := make(map[string]*models.ProjectSettings, 1000)
			bases := make([]*models.ProjectBase, 0, 1000)
			hitIDs := make([]string, 0, 2000)
			for i := 0; i < 1000; i++ {
				uid := fmt.Sprintf("00000000-0000-0000-0002-%012d", i+1)
				bases = append(bases, newBase(uid, fmt.Sprintf("project-%d", i)))
				settingsByUID[uid] = newSettings(uid)
				hitIDs = append(hitIDs, "project:"+uid, "project_settings:"+uid)
			}

			repo := &fakeProjectRecordRepo{bases: bases, settingsByUID: settingsByUID}
			publisher := &domainmocks.MockMessageBuilder{}
			publisher.On("SendIndexerMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			publisher.On("PublishAccessMessage", mock.Anything, mock.Anything, mock.Anything).Return(nil)

			var requests []string
			osClient := newRecordingOpenSearchClient(t, hitIDs, &requests)

			r := &reindexProjectsRunner{
				repo:        repo,
				openSearch:  osClient,
				publisher:   publisher,
				concurrency: 1,
				stats:       commands.NewStats(),
			}

			logs := captureSlog(t)
			require.NoError(t, r.run(context.Background(), ""))
			assert.Equal(t, 1000, r.stats.Total)
			assert.Equal(t, 1000, r.stats.Skipped)

			out := logs.String()
			assert.Contains(t, out, `"msg":"reindex-projects progress"`)
			assert.Contains(t, out, `"processed":1000`)
			assert.Contains(t, out, `"total":1000`)
		})
	})
}

func TestReindexProjectsSubcommand_Run(t *testing.T) {
	s := &reindexProjectsSubcommand{}
	assert.Equal(t, "reindex-projects", s.Name())
	assert.NotEmpty(t, s.Help())

	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{
			name: "help is not an error",
			args: []string{"-h"},
		},
		{
			name:    "a valid invocation proceeds to connect to NATS",
			args:    []string{"--all", "--include-access", "--keep-direct-users", "--concurrency=2"},
			wantErr: "failed to connect to NATS",
		},
		{
			name:    "all with project-uid is rejected",
			args:    []string{"--all", "--project-uid", "00000000-0000-0000-0000-000000000001"},
			wantErr: "--all and --project-uid are mutually exclusive",
		},
		{
			name:    "force without project-uid is rejected",
			args:    []string{"--force"},
			wantErr: "--force requires --project-uid",
		},
		{
			name:    "force with all and no project-uid is rejected",
			args:    []string{"--force", "--all"},
			wantErr: "--force requires --project-uid",
		},
		{
			name:    "keep-direct-users without include-access is rejected",
			args:    []string{"--keep-direct-users"},
			wantErr: "--keep-direct-users requires --include-access",
		},
		{
			name:    "unexpected positional argument is rejected",
			args:    []string{"unexpected"},
			wantErr: "unexpected arguments: unexpected",
		},
		{
			name:    "zero concurrency is rejected",
			args:    []string{"--concurrency", "0"},
			wantErr: "concurrency must be at least 1",
		},
		{
			name:    "negative concurrency is rejected",
			args:    []string{"--concurrency", "-1"},
			wantErr: "concurrency must be at least 1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := s.Run(context.Background(), commands.RunContext{Args: tt.args, NATSConfig: unreachableNATS()})
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

// directUserRelationNames are the five relations the access message fills from project settings.
var directUserRelationNames = []string{"writer", "auditor", "meeting_coordinator", "executive_director", "mentorship_program_admin"}

func TestReindexProjectsRunner_accessMessage(t *testing.T) {
	base := &models.ProjectBase{UID: "00000000-0000-0000-0000-000000000010", Stage: "Active"}
	settings := &models.ProjectSettings{
		UID:     base.UID,
		Writers: []models.UserInfo{{Username: "listed-writer"}},
	}
	wantExcluded := directUserRelationNames

	t.Run("default keeps the full sync", func(t *testing.T) {
		r := &reindexProjectsRunner{}
		data, ok := r.accessMessage(base, settings).Data.(fgatypes.GenericAccessData)
		require.True(t, ok)
		assert.Empty(t, data.ExcludeRelations)
	})

	t.Run("keep-direct-users excludes the settings-derived user relations", func(t *testing.T) {
		r := &reindexProjectsRunner{keepDirectUsers: true}
		data, ok := r.accessMessage(base, settings).Data.(fgatypes.GenericAccessData)
		require.True(t, ok)
		assert.ElementsMatch(t, wantExcluded, data.ExcludeRelations)
		assert.NotContains(t, data.ExcludeRelations, "global_writer", "global grants must stay removable")
		assert.Equal(t, []string{"listed-writer"}, data.Relations["writer"], "listed users are still written")
	})

	t.Run("keep-direct-users changes nothing else in the message", func(t *testing.T) {
		keep := (&reindexProjectsRunner{keepDirectUsers: true}).accessMessage(base, settings)
		plain := (&reindexProjectsRunner{}).accessMessage(base, settings)
		keepData, plainData := keep.Data.(fgatypes.GenericAccessData), plain.Data.(fgatypes.GenericAccessData)
		keepData.ExcludeRelations = nil
		assert.Equal(t, plainData, keepData)
	})

	t.Run("a public project in a withheld stage is not republished as public", func(t *testing.T) {
		for _, stage := range []string{"Prospect", "Formation - Confidential"} {
			withheld := &models.ProjectBase{UID: base.UID, Stage: stage, Public: true}
			for _, r := range []*reindexProjectsRunner{{}, {keepDirectUsers: true}} {
				data, ok := r.accessMessage(withheld, settings).Data.(fgatypes.GenericAccessData)
				require.True(t, ok)
				assert.False(t, data.Public, "stage %q", stage)
				assert.NotContains(t, data.ExcludeRelations, "viewer", "the public grant must stay removable")
			}
		}
	})
}

func TestReindexProjectsRunner_formationRecords(t *testing.T) {
	const uid = "00000000-0000-0000-0000-000000000001"
	record := &models.ProjectFormation{UID: uid}
	records := map[string]*models.ProjectFormation{uid: record}

	tests := []struct {
		name       string
		repo       *fakeProjectRecordRepo
		projectUID string
		want       map[string]*models.ProjectFormation
		wantErr    string
	}{
		{name: "full scan keys records by project", repo: &fakeProjectRecordRepo{formations: records}, want: records},
		{name: "single project with a record", repo: &fakeProjectRecordRepo{formations: records}, projectUID: uid, want: records},
		{name: "single project without a record", repo: &fakeProjectRecordRepo{}, projectUID: uid, want: map[string]*models.ProjectFormation{}},
		{name: "single project without a bucket", repo: &fakeProjectRecordRepo{formationErr: domain.ErrServiceUnavailable}, projectUID: uid, want: map[string]*models.ProjectFormation{}},
		{name: "single read failure", repo: &fakeProjectRecordRepo{formationErr: domain.ErrInternal}, projectUID: uid, wantErr: "get project formation"},
		{name: "list failure", repo: &fakeProjectRecordRepo{formationErr: domain.ErrInternal}, wantErr: "list project formations"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &reindexProjectsRunner{repo: tt.repo}

			got, err := r.formationRecords(context.Background(), tt.projectUID)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
