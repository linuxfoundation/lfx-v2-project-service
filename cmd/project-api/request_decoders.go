// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"

	goahttp "goa.design/goa/v3/http"

	projsvc "github.com/linuxfoundation/lfx-v2-project-service/api/project/v1/gen/project_service"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain/models"
)

// projectJSONDecoder is the JSON request decoder for create-project. It reports
// a validation error, found while pre-reading the body, when Decode is called.
type projectJSONDecoder struct {
	decoder       *json.Decoder
	validationErr error
}

func (d *projectJSONDecoder) Decode(v any) error {
	if d.validationErr != nil {
		return d.validationErr
	}
	return d.decoder.Decode(v)
}

func projectRequestDecoder(r *http.Request) goahttp.Decoder {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	isJSON := r.Header.Get("Content-Type") == "" || err == nil && mediaType == "application/json"
	if isJSON && r.Method == http.MethodPost && r.URL.Path == "/projects" {
		body, readErr := io.ReadAll(r.Body)
		if readErr != nil {
			return &projectJSONDecoder{validationErr: readErr}
		}
		validationErr := rejectDuplicateParentUIDKeys(json.NewDecoder(bytes.NewReader(body)))
		return &projectJSONDecoder{decoder: json.NewDecoder(bytes.NewReader(body)), validationErr: validationErr}
	}
	if r.Method == http.MethodPut && isFormationPath(r.URL.Path) {
		// Goa would decode XML, gob and +json types with other decoders, which skip the check
		// below and can yield an empty full-replace payload.
		if !isJSON {
			return &projectJSONDecoder{validationErr: fmt.Errorf("formation payload must be application/json")}
		}
		body, readErr := io.ReadAll(r.Body)
		if readErr != nil {
			return &projectJSONDecoder{validationErr: readErr}
		}
		return &projectJSONDecoder{decoder: json.NewDecoder(bytes.NewReader(body)), validationErr: validateFormationBody(body)}
	}
	return goahttp.RequestDecoder(r)
}

// formationBodyKeys are the keys a formation PUT body may carry. The server-managed ones are
// accepted and ignored so that a client can send back the record it fetched.
var formationBodyKeys = map[string]bool{
	"software_license": true, "specification_license": true, "documentation_license": true,
	"data_license": true, "contribution_agreement_needed": true, "contribution_agreement_url": true,
	"governance_document_url": true, "has_repositories": true,
	"uid": true, "created_at": true, "updated_at": true,
}

// validateFormationBody checks the body is a single JSON object with only known keys. The PUT
// is a full replace, so a misspelled key would otherwise clear the field it was meant to set.
// An empty body returns io.EOF unchanged, which Goa reports as a missing payload.
func validateFormationBody(body []byte) error {
	if err := requireSingleJSONObject(body); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return err
	}
	for key := range fields {
		if !formationBodyKeys[key] {
			return fmt.Errorf("formation payload has an unknown field %q", key)
		}
	}
	return nil
}

// requireSingleJSONObject checks that body is one JSON object with nothing after it. Decode reads
// only the first value and accepts null, so without this a body such as `null` or `null {}` would
// become an empty full-replace payload and, with a matching If-Match, clear the whole record.
// An empty body returns io.EOF unchanged.
func requireSingleJSONObject(body []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	var value json.RawMessage
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	if len(value) == 0 || value[0] != '{' {
		return fmt.Errorf("formation payload must be a JSON object")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return fmt.Errorf("formation payload must contain a single JSON object")
	}
	return nil
}

// isFormationPath reports whether path is /projects/{uid}/formation.
func isFormationPath(path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	return len(parts) == 3 && parts[0] == "projects" && parts[1] != "" && parts[2] == "formation"
}

func rejectDuplicateParentUIDKeys(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return fmt.Errorf("create project payload must be a JSON object")
	}

	parentUIDCount := 0
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return err
		}
		key, ok := keyToken.(string)
		if !ok {
			return fmt.Errorf("create project payload contains a non-string key")
		}
		if strings.EqualFold(key, "parent_uid") {
			parentUIDCount++
			if parentUIDCount > 1 {
				return fmt.Errorf("create project payload contains multiple parent_uid keys")
			}
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
	}
	if _, err := decoder.Token(); err != nil {
		return err
	}
	return nil
}

// maxTextPartSize caps the bytes read for text multipart fields (name, description, folder_uid,
// file_name, content_type).
const maxTextPartSize = 4096

// uploadDocumentDecoder is the multipart decoder for the upload-project-document endpoint.
// It reads each multipart part, filling in the payload fields for name, description,
// folder_uid, and the binary file content. File parts are capped at MaxDocumentFileSize+1
// to detect oversized uploads at read time. Text fields are capped at maxTextPartSize.
func uploadDocumentDecoder(mr *multipart.Reader, p **projsvc.UploadProjectDocumentPayload) error {
	payload := *p
	if payload == nil {
		payload = &projsvc.UploadProjectDocumentPayload{}
		*p = payload
	}

	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		fieldName := part.FormName()
		switch fieldName {
		case "name":
			data, err := io.ReadAll(io.LimitReader(part, maxTextPartSize+1))
			if err != nil {
				return err
			}
			if int64(len(data)) > maxTextPartSize {
				slog.Warn("multipart field exceeds max size", "field", "name", "max_bytes", maxTextPartSize)
				return createResponse(http.StatusBadRequest, domain.ErrValidationFailed)
			}
			payload.Name = string(data)

		case "description":
			data, err := io.ReadAll(io.LimitReader(part, maxTextPartSize+1))
			if err != nil {
				return err
			}
			if int64(len(data)) > maxTextPartSize {
				slog.Warn("multipart field exceeds max size", "field", "description", "max_bytes", maxTextPartSize)
				return createResponse(http.StatusBadRequest, domain.ErrValidationFailed)
			}
			s := string(data)
			payload.Description = &s

		case "folder_uid":
			data, err := io.ReadAll(io.LimitReader(part, maxTextPartSize+1))
			if err != nil {
				return err
			}
			if int64(len(data)) > maxTextPartSize {
				slog.Warn("multipart field exceeds max size", "field", "folder_uid", "max_bytes", maxTextPartSize)
				return createResponse(http.StatusBadRequest, domain.ErrValidationFailed)
			}
			if s := string(data); s != "" {
				// The generated body validator is not run on this hand-written
				// path, so enforce the design's UUID format here.
				if !domain.IsValidUID(s) {
					slog.Warn("multipart field is not a valid UUID", "field", "folder_uid")
					return createResponse(http.StatusBadRequest, domain.ErrValidationFailed)
				}
				payload.FolderUID = &s
			}

		case "file_name":
			data, err := io.ReadAll(io.LimitReader(part, maxTextPartSize+1))
			if err != nil {
				return err
			}
			if int64(len(data)) > maxTextPartSize {
				slog.Warn("multipart field exceeds max size", "field", "file_name", "max_bytes", maxTextPartSize)
				return createResponse(http.StatusBadRequest, domain.ErrValidationFailed)
			}
			payload.FileName = string(data)

		case "content_type":
			data, err := io.ReadAll(io.LimitReader(part, maxTextPartSize+1))
			if err != nil {
				return err
			}
			if int64(len(data)) > maxTextPartSize {
				slog.Warn("multipart field exceeds max size", "field", "content_type", "max_bytes", maxTextPartSize)
				return createResponse(http.StatusBadRequest, domain.ErrValidationFailed)
			}
			if ct, _, err := mime.ParseMediaType(string(data)); err == nil {
				payload.ContentType = ct
			} else {
				payload.ContentType = string(data)
			}

		case "file":
			// FileName and ContentType from explicit form fields take precedence; only
			// fall back to the file part's headers if they haven't been set already.
			if payload.FileName == "" {
				payload.FileName = part.FileName()
			}
			if payload.ContentType == "" {
				contentType := part.Header.Get("Content-Type")
				if ct, _, err := mime.ParseMediaType(contentType); err == nil {
					contentType = ct
				}
				payload.ContentType = contentType
			}

			// Limit reads to MaxDocumentFileSize+1 so the service can detect oversized files.
			data, err := io.ReadAll(io.LimitReader(part, models.MaxDocumentFileSize+1))
			if err != nil {
				return err
			}
			payload.File = data
		}

		_ = part.Close()
	}

	return nil
}
