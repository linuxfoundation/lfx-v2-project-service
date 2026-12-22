// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"reflect"
	"strings"
	"testing"

	projsvchttpserver "github.com/linuxfoundation/lfx-v2-project-service/api/project/v1/gen/http/project_service/server"
	projsvc "github.com/linuxfoundation/lfx-v2-project-service/api/project/v1/gen/project_service"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain/models"
	"github.com/linuxfoundation/lfx-v2-project-service/pkg/misc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	goahttp "goa.design/goa/v3/http"
)

// errReader is an io.Reader that always fails.
type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }

func TestProjectRequestDecoder(t *testing.T) {
	tests := []struct {
		name        string
		method      string
		path        string
		contentType string
		wantCustom  bool
	}{
		{name: "POST /projects with JSON content type uses the custom decoder", method: http.MethodPost, path: "/projects", contentType: "application/json", wantCustom: true},
		{name: "JSON content type parameters are ignored", method: http.MethodPost, path: "/projects", contentType: "application/json; charset=utf-8", wantCustom: true},
		{name: "missing content type is treated as JSON", method: http.MethodPost, path: "/projects", wantCustom: true},
		{name: "non-JSON content type falls through to the default decoder", method: http.MethodPost, path: "/projects", contentType: "text/plain"},
		{name: "vendor JSON content type falls through to the default decoder", method: http.MethodPost, path: "/projects", contentType: "application/vnd.api+json"},
		{name: "malformed content type falls through to the default decoder", method: http.MethodPost, path: "/projects", contentType: "///"},
		{name: "other methods fall through to the default decoder", method: http.MethodPut, path: "/projects", contentType: "application/json"},
		{name: "PUT formation with JSON content type uses the custom decoder", method: http.MethodPut, path: "/projects/abc/formation", contentType: "application/json", wantCustom: true},
		{name: "GET formation falls through to the default decoder", method: http.MethodGet, path: "/projects/abc/formation", contentType: "application/json"},
		{name: "PUT on another project sub-path falls through to the default decoder", method: http.MethodPut, path: "/projects/abc/settings", contentType: "application/json"},
		{name: "other paths fall through to the default decoder", method: http.MethodPost, path: "/projects/abc", contentType: "application/json"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, strings.NewReader(`{}`))
			if tt.contentType != "" {
				req.Header.Set("Content-Type", tt.contentType)
			}

			got := projectRequestDecoder(req)

			_, isCustom := got.(*projectJSONDecoder)
			assert.Equal(t, tt.wantCustom, isCustom)
		})
	}

	t.Run("valid body is decoded", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/projects", strings.NewReader(`{"slug":"test-project"}`))
		req.Header.Set("Content-Type", "application/json")

		var dst map[string]any
		require.NoError(t, projectRequestDecoder(req).Decode(&dst))
		assert.Equal(t, "test-project", dst["slug"])
	})

	t.Run("duplicate parent_uid keys fail on decode", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/projects", strings.NewReader(`{"parent_uid":"a","PARENT_UID":"b"}`))
		req.Header.Set("Content-Type", "application/json")

		var dst map[string]any
		err := projectRequestDecoder(req).Decode(&dst)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "multiple parent_uid keys")
		assert.Nil(t, dst)
	})

	t.Run("malformed JSON fails on decode", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/projects", strings.NewReader(`{"slug":`))
		req.Header.Set("Content-Type", "application/json")

		var dst map[string]any
		assert.Error(t, projectRequestDecoder(req).Decode(&dst))
	})

	t.Run("body read failure is surfaced on decode", func(t *testing.T) {
		readErr := errors.New("connection reset")
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/projects", errReader{err: readErr})
		req.Header.Set("Content-Type", "application/json")

		var dst map[string]any
		assert.ErrorIs(t, projectRequestDecoder(req).Decode(&dst), readErr)
	})

	t.Run("create-project handler validates the request body", func(t *testing.T) {
		const validProjectBody = `{"slug":"test-project","name":"Test Project","description":"Test description","parent_uid":""}`

		tests := []struct {
			name               string
			body               string
			contentType        string
			wantStatus         int
			wantEndpointCalled bool
		}{
			{
				name:               "single parent uid key is accepted",
				body:               validProjectBody,
				contentType:        "application/json",
				wantStatus:         http.StatusCreated,
				wantEndpointCalled: true,
			},
			{
				name:               "three case-insensitive parent uid keys are rejected",
				body:               `{"slug":"test-project","name":"Test Project","description":"Test description","parent_uid":"", "PARENT_UID":"", "Parent_Uid":""}`,
				contentType:        "application/json",
				wantStatus:         http.StatusBadRequest,
				wantEndpointCalled: false,
			},
			{
				name:               "nested parent uid keys are ignored",
				body:               `{"slug":"test-project","name":"Test Project","description":"Test description","parent_uid":"", "metadata":{"parent_uid":"nested", "PARENT_UID":"nested"}}`,
				contentType:        "application/json",
				wantStatus:         http.StatusCreated,
				wantEndpointCalled: true,
			},
			{
				name:               "duplicate parent uid keys are rejected without content type",
				body:               `{"slug":"test-project","name":"Test Project","description":"Test description","parent_uid":"", "PARENT_UID":""}`,
				wantStatus:         http.StatusBadRequest,
				wantEndpointCalled: false,
			},
			{
				name:               "slug starting with a digit is accepted",
				body:               `{"slug":"3mf-project","name":"Test Project","description":"Test description","parent_uid":""}`,
				contentType:        "application/json",
				wantStatus:         http.StatusCreated,
				wantEndpointCalled: true,
			},
			{
				name:               "slug starting with a hyphen is rejected",
				body:               `{"slug":"-test-project","name":"Test Project","description":"Test description","parent_uid":""}`,
				contentType:        "application/json",
				wantStatus:         http.StatusBadRequest,
				wantEndpointCalled: false,
			},
			{
				name:               "slug with uppercase letters is rejected",
				body:               `{"slug":"Test-project","name":"Test Project","description":"Test description","parent_uid":""}`,
				contentType:        "application/json",
				wantStatus:         http.StatusBadRequest,
				wantEndpointCalled: false,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				endpointCalled := false
				handler := projsvchttpserver.NewCreateProjectHandler(
					func(context.Context, any) (any, error) {
						endpointCalled = true
						return &projsvc.ProjectFull{}, nil
					},
					goahttp.NewMuxer(),
					projectRequestDecoder,
					goahttp.ResponseEncoder,
					nil,
					nil,
				)

				req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/projects", strings.NewReader(tt.body))
				if tt.contentType != "" {
					req.Header.Set("Content-Type", tt.contentType)
				}
				res := httptest.NewRecorder()
				handler.ServeHTTP(res, req)

				require.Equal(t, tt.wantStatus, res.Code)
				assert.Equal(t, tt.wantEndpointCalled, endpointCalled)
			})
		}
	})

	// A top-level null would decode into an empty payload and, with a matching If-Match, clear the
	// whole formation record. Null fields inside an object still clear that field.
	t.Run("formation rejects a body that is not a single object", func(t *testing.T) {
		decode := func(body string, v any) error {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/projects/x/formation", strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			return projectRequestDecoder(r).Decode(v)
		}

		for _, body := range []string{`null`, ` null `, "\nnull\n", `null {}`, `{} {}`, `{} null`, `{}x`, `[]`, `"x"`} {
			var b projsvchttpserver.UpdateProjectFormationRequestBody
			assert.Error(t, decode(body, &b), "body %q must be rejected", body)
		}

		var empty projsvchttpserver.UpdateProjectFormationRequestBody
		require.NoError(t, decode("{}\n", &empty), "an empty object, trailing whitespace included, is a valid full replace")

		var nulls projsvchttpserver.UpdateProjectFormationRequestBody
		require.NoError(t, decode(`{"software_license":null,"has_repositories":null}`, &nulls), "null fields inside an object are accepted")
		assert.Nil(t, nulls.HasRepositories)
	})

	// Other content types would be decoded without the object check and could clear the record.
	t.Run("formation rejects non-JSON content types", func(t *testing.T) {
		for _, contentType := range []string{"application/xml", "application/gob", "application/vnd.api+json", "text/plain", "///"} {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/projects/x/formation", strings.NewReader(`<a></a>`))
			r.Header.Set("Content-Type", contentType)
			var b projsvchttpserver.UpdateProjectFormationRequestBody
			assert.Error(t, projectRequestDecoder(r).Decode(&b), "content type %q must be rejected", contentType)
		}
	})

	// A misspelled key would clear the field on a full replace, while a fetched record sent back
	// with its server-managed keys must still be accepted.
	t.Run("formation rejects unknown keys", func(t *testing.T) {
		decode := func(body string) error {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/projects/x/formation", strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			var b projsvchttpserver.UpdateProjectFormationRequestBody
			return projectRequestDecoder(r).Decode(&b)
		}

		for _, body := range []string{`{"softwareLicense":"MIT"}`, `{"Software_License":"MIT"}`, `{"data_license":"CC0-1.0","extra":1}`} {
			assert.Error(t, decode(body), "body %q must be rejected", body)
		}

		require.NoError(t, decode(`{"uid":"x","created_at":"x","updated_at":"x","software_license":"MIT","specification_license":null,"documentation_license":null,"data_license":null,"contribution_agreement_needed":null,"contribution_agreement_url":null,"governance_document_url":null,"has_repositories":true}`))
	})
}

func TestRejectDuplicateParentUIDKeys(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{name: "empty object", body: `{}`},
		{name: "no parent_uid", body: `{"slug":"a","name":"b"}`},
		{name: "single parent_uid", body: `{"parent_uid":"a"}`},
		{name: "values containing braces and arrays are skipped", body: `{"a":{"b":[1,2,{"c":3}]},"parent_uid":"a"}`},
		{name: "nested duplicates are ignored", body: `{"parent_uid":"a","meta":{"parent_uid":"x","PARENT_UID":"y"}}`},
		{name: "exact duplicate", body: `{"parent_uid":"a","parent_uid":"b"}`, wantErr: "multiple parent_uid keys"},
		{name: "case-insensitive duplicate", body: `{"parent_uid":"a","Parent_UID":"b"}`, wantErr: "multiple parent_uid keys"},
		{name: "array body", body: `[]`, wantErr: "must be a JSON object"},
		{name: "string body", body: `"parent_uid"`, wantErr: "must be a JSON object"},
		{name: "empty body", body: ``, wantErr: "EOF"},
		{name: "truncated before value", body: `{"parent_uid":`, wantErr: "EOF"},
		{name: "truncated before closing brace", body: `{"parent_uid":"a"`, wantErr: "unexpected end of JSON input"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := rejectDuplicateParentUIDKeys(json.NewDecoder(strings.NewReader(tt.body)))

			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestUploadDocumentDecoder(t *testing.T) {
	const validFolderUID = "00000000-0000-0000-0000-0000000000f1"

	tests := []struct {
		name          string
		folderUID     string
		wantErr       bool
		wantFolderUID *string
	}{
		{name: "valid folder uid accepted", folderUID: validFolderUID, wantFolderUID: misc.StringPtr(validFolderUID)},
		{name: "empty folder uid treated as absent", folderUID: ""},
		{name: "reservation key rejected", folderUID: "lookup/project-folders/0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", wantErr: true},
		{name: "non-uuid rejected", folderUID: "folder-1", wantErr: true},
		{name: "urn form rejected", folderUID: "urn:uuid:" + validFolderUID, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := multipart.NewWriter(&buf)
			require.NoError(t, w.WriteField("folder_uid", tt.folderUID))
			require.NoError(t, w.Close())

			var payload *projsvc.UploadProjectDocumentPayload
			err := uploadDocumentDecoder(multipart.NewReader(&buf, w.Boundary()), &payload)

			if tt.wantErr {
				var badReq *projsvc.BadRequestError
				require.ErrorAs(t, err, &badReq)
				assert.Equal(t, "400", badReq.Code)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantFolderUID, payload.FolderUID)
		})
	}

	// decode runs the decoder over a multipart body built by build.
	decode := func(t *testing.T, build func(w *multipart.Writer)) (*projsvc.UploadProjectDocumentPayload, error) {
		t.Helper()
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		build(w)
		require.NoError(t, w.Close())

		var payload *projsvc.UploadProjectDocumentPayload
		err := uploadDocumentDecoder(multipart.NewReader(&buf, w.Boundary()), &payload)
		return payload, err
	}

	// filePart writes a file part with an explicit part Content-Type.
	filePart := func(t *testing.T, w *multipart.Writer, fileName, contentType string, data []byte) {
		t.Helper()
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, fileName))
		h.Set("Content-Type", contentType)
		part, err := w.CreatePart(h)
		require.NoError(t, err)
		_, err = part.Write(data)
		require.NoError(t, err)
	}

	t.Run("text fields and file are decoded", func(t *testing.T) {
		payload, err := decode(t, func(w *multipart.Writer) {
			require.NoError(t, w.WriteField("name", "Charter"))
			require.NoError(t, w.WriteField("description", "The charter"))
			require.NoError(t, w.WriteField("file_name", "charter.txt"))
			require.NoError(t, w.WriteField("content_type", "text/plain"))
			filePart(t, w, "ignored.bin", "application/octet-stream", []byte("hello"))
		})
		require.NoError(t, err)
		assert.Equal(t, "Charter", payload.Name)
		assert.Equal(t, misc.StringPtr("The charter"), payload.Description)
		assert.Equal(t, "charter.txt", payload.FileName)
		assert.Equal(t, "text/plain", payload.ContentType)
		assert.Equal(t, []byte("hello"), payload.File)
	})

	t.Run("content_type media type parameters are stripped", func(t *testing.T) {
		payload, err := decode(t, func(w *multipart.Writer) {
			require.NoError(t, w.WriteField("content_type", "text/plain; charset=utf-8"))
		})
		require.NoError(t, err)
		assert.Equal(t, "text/plain", payload.ContentType)
	})

	t.Run("unparseable content_type is kept as sent", func(t *testing.T) {
		payload, err := decode(t, func(w *multipart.Writer) {
			require.NoError(t, w.WriteField("content_type", "not a media type"))
		})
		require.NoError(t, err)
		assert.Equal(t, "not a media type", payload.ContentType)
	})

	t.Run("file part headers fill in file name and content type when fields are absent", func(t *testing.T) {
		payload, err := decode(t, func(w *multipart.Writer) {
			filePart(t, w, "notes.txt", "text/plain; charset=utf-8", []byte("hello"))
		})
		require.NoError(t, err)
		assert.Equal(t, "notes.txt", payload.FileName)
		assert.Equal(t, "text/plain", payload.ContentType)
	})

	t.Run("explicit fields take precedence over file part headers", func(t *testing.T) {
		payload, err := decode(t, func(w *multipart.Writer) {
			require.NoError(t, w.WriteField("file_name", "explicit.txt"))
			require.NoError(t, w.WriteField("content_type", "text/csv"))
			filePart(t, w, "from-part.txt", "text/plain", []byte("hello"))
		})
		require.NoError(t, err)
		assert.Equal(t, "explicit.txt", payload.FileName)
		assert.Equal(t, "text/csv", payload.ContentType)
	})

	t.Run("unknown parts are ignored", func(t *testing.T) {
		payload, err := decode(t, func(w *multipart.Writer) {
			require.NoError(t, w.WriteField("unexpected", "value"))
			require.NoError(t, w.WriteField("name", "Charter"))
		})
		require.NoError(t, err)
		assert.Equal(t, "Charter", payload.Name)
	})

	t.Run("existing payload is reused", func(t *testing.T) {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		require.NoError(t, w.WriteField("name", "Charter"))
		require.NoError(t, w.Close())

		payload := &projsvc.UploadProjectDocumentPayload{UID: "proj-1"}
		require.NoError(t, uploadDocumentDecoder(multipart.NewReader(&buf, w.Boundary()), &payload))
		assert.Equal(t, "proj-1", payload.UID)
		assert.Equal(t, "Charter", payload.Name)
	})

	for _, field := range []string{"name", "description", "folder_uid", "file_name", "content_type"} {
		t.Run("oversized "+field+" is rejected", func(t *testing.T) {
			_, err := decode(t, func(w *multipart.Writer) {
				require.NoError(t, w.WriteField(field, strings.Repeat("a", maxTextPartSize+1)))
			})
			var badReq *projsvc.BadRequestError
			require.ErrorAs(t, err, &badReq)
			assert.Equal(t, "400", badReq.Code)
		})
	}

	t.Run("text field at the size limit is accepted", func(t *testing.T) {
		payload, err := decode(t, func(w *multipart.Writer) {
			require.NoError(t, w.WriteField("name", strings.Repeat("a", maxTextPartSize)))
		})
		require.NoError(t, err)
		assert.Len(t, payload.Name, maxTextPartSize)
	})

	t.Run("file is capped one byte past the maximum so oversize can be detected", func(t *testing.T) {
		payload, err := decode(t, func(w *multipart.Writer) {
			filePart(t, w, "big.txt", "text/plain", bytes.Repeat([]byte("a"), models.MaxDocumentFileSize+100))
		})
		require.NoError(t, err)
		assert.Len(t, payload.File, models.MaxDocumentFileSize+1)
	})
}

// TestProjectRequestDecoderUpdateNullIsOmitted pins the update contract documented in the Goa design:
// JSON null decodes exactly like an omitted property, so a preserve-when-omitted field keeps the stored
// value and a clearable field is cleared. A null required field is rejected, an empty string is rejected
// for the formatted fields that cannot be cleared that way, and an explicit empty list or object stays
// distinguishable from an omitted one so it can clear.
func TestProjectRequestDecoderUpdateNullIsOmitted(t *testing.T) {
	decode := func(t *testing.T, path, body string, v any) {
		t.Helper()
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPut, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		require.NoError(t, projectRequestDecoder(r).Decode(v))
	}

	t.Run("base", func(t *testing.T) {
		const required = `"slug":"my-project","description":"d","name":"Example","parent_uid":""`
		var nulls, omitted projsvchttpserver.UpdateProjectBaseRequestBody
		decode(t, "/projects/x", `{`+required+`,"stage":null,"category":null,"public":null,"is_foundation":null,"autojoin_enabled":null,"funding_model":null,"industry":null,"technology":null,"technical_activity_type":null,"legal_entity_name":null,"formation_date":null,"created_at":"x"}`, &nulls)
		decode(t, "/projects/x", `{`+required+`}`, &omitted)
		require.NoError(t, projsvchttpserver.ValidateUpdateProjectBaseRequestBody(&nulls), "null optional fields and read-only keys must validate")

		pn := projsvchttpserver.NewUpdateProjectBasePayload(&nulls, "u", nil, nil, nil, nil)
		po := projsvchttpserver.NewUpdateProjectBasePayload(&omitted, "u", nil, nil, nil, nil)
		assert.True(t, reflect.DeepEqual(pn, po), "null payload differs from omitted payload:\n null=%+v\n omit=%+v", pn, po)
		assert.Nil(t, pn.Stage, "null stage must decode as nil (cleared)")
		assert.Nil(t, pn.Industry, "null industry must decode as nil (preserved)")

		for _, field := range []string{"slug", "description", "name", "parent_uid"} {
			t.Run("null required "+field, func(t *testing.T) {
				fields := map[string]any{"slug": "my-project", "description": "d", "name": "Example", "parent_uid": ""}
				fields[field] = nil
				body, err := json.Marshal(fields)
				require.NoError(t, err)
				var b projsvchttpserver.UpdateProjectBaseRequestBody
				decode(t, "/projects/x", string(body), &b)
				assert.Error(t, projsvchttpserver.ValidateUpdateProjectBaseRequestBody(&b), "null %s must be rejected as missing", field)
			})
		}

		for _, field := range []string{`"stage":""`, `"category":""`, `"funding":""`, `"legal_entity_type":""`, `"legal_parent_uid":""`, `"formation_date":""`, `"entity_dissolution_date":""`, `"website_url":""`, `"contact_email":""`} {
			t.Run("empty string rejected "+field, func(t *testing.T) {
				var b projsvchttpserver.UpdateProjectBaseRequestBody
				decode(t, "/projects/x", `{`+required+`,`+field+`}`, &b)
				assert.Error(t, projsvchttpserver.ValidateUpdateProjectBaseRequestBody(&b), "%s must be rejected", field)
			})
		}

		var empty projsvchttpserver.UpdateProjectBaseRequestBody
		decode(t, "/projects/x", `{`+required+`,"industry":[],"technology":[],"technical_activity_type":[]}`, &empty)
		pe := projsvchttpserver.NewUpdateProjectBasePayload(&empty, "u", nil, nil, nil, nil)
		assert.NotNil(t, pe.Industry, "an explicit empty list must stay distinguishable from omitted so it can clear")
		assert.NotNil(t, pe.Technology)
		assert.NotNil(t, pe.TechnicalActivityType)
	})

	t.Run("settings", func(t *testing.T) {
		var nulls, omitted projsvchttpserver.UpdateProjectSettingsRequestBody
		decode(t, "/projects/x/settings", `{"mission_statement":null,"announcement_date":null,"writers":null,"auditors":null,"meeting_coordinators":null,"mentorship_program_admins":null,"formation_lead":null,"formation_committee_uid":null,"formation_mailing_list_uid":null,"created_at":"x"}`, &nulls)
		decode(t, "/projects/x/settings", `{}`, &omitted)
		require.NoError(t, projsvchttpserver.ValidateUpdateProjectSettingsRequestBody(&nulls), "null optional fields and read-only keys must validate")

		pn := projsvchttpserver.NewUpdateProjectSettingsPayload(&nulls, "u", nil, nil, nil, nil)
		po := projsvchttpserver.NewUpdateProjectSettingsPayload(&omitted, "u", nil, nil, nil, nil)
		assert.True(t, reflect.DeepEqual(pn, po), "null payload differs from omitted payload:\n null=%+v\n omit=%+v", pn, po)
		assert.Nil(t, pn.MentorshipProgramAdmins, "null must preserve the stored list")
		assert.Nil(t, pn.FormationLead, "null must preserve the stored value")
		assert.Nil(t, pn.FormationCommitteeUID, "null must preserve the stored value")

		var empty projsvchttpserver.UpdateProjectSettingsRequestBody
		decode(t, "/projects/x/settings", `{"mentorship_program_admins":[],"formation_lead":{},"formation_committee_uid":"","formation_mailing_list_uid":""}`, &empty)
		pe := projsvchttpserver.NewUpdateProjectSettingsPayload(&empty, "u", nil, nil, nil, nil)
		assert.NotNil(t, pe.MentorshipProgramAdmins, "an explicit empty list must stay distinguishable from omitted so it can clear")
		assert.NotNil(t, pe.FormationLead, "an explicit empty object must stay distinguishable from omitted so it can clear")
		require.NotNil(t, pe.FormationCommitteeUID)
		assert.Equal(t, "", *pe.FormationCommitteeUID)

		var badDate projsvchttpserver.UpdateProjectSettingsRequestBody
		decode(t, "/projects/x/settings", `{"announcement_date":""}`, &badDate)
		assert.Error(t, projsvchttpserver.ValidateUpdateProjectSettingsRequestBody(&badDate), "an empty announcement_date must be rejected")
	})
}

// A committee uid is a v2 UUID, but a mailing list uid is not always one: lists synced from v1 carry the numeric Groups.io id.
func TestUpdateProjectSettingsFormationUIDValidation(t *testing.T) {
	const uuid = "00000000-0000-0000-0000-000000000001"
	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{"numeric mailing list id", `{"formation_mailing_list_uid":"157996"}`, false},
		{"uuid mailing list id", `{"formation_mailing_list_uid":"` + uuid + `"}`, false},
		{"empty mailing list id clears", `{"formation_mailing_list_uid":""}`, false},
		{"mailing list id with a space", `{"formation_mailing_list_uid":"157 996"}`, true},
		{"mailing list id with a slash", `{"formation_mailing_list_uid":"a/b"}`, true},
		{"mailing list id over 128 characters", `{"formation_mailing_list_uid":"` + strings.Repeat("a", 129) + `"}`, true},
		{"uuid committee id", `{"formation_committee_uid":"` + uuid + `"}`, false},
		{"empty committee id clears", `{"formation_committee_uid":""}`, false},
		{"numeric committee id is still rejected", `{"formation_committee_uid":"157996"}`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/projects/x/settings", strings.NewReader(tt.body))
			r.Header.Set("Content-Type", "application/json")
			var body projsvchttpserver.UpdateProjectSettingsRequestBody
			require.NoError(t, projectRequestDecoder(r).Decode(&body))
			err := projsvchttpserver.ValidateUpdateProjectSettingsRequestBody(&body)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
