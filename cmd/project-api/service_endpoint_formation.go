// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package main

import (
	"context"

	projsvc "github.com/linuxfoundation/lfx-v2-project-service/api/project/v1/gen/project_service"
)

// GetProjectFormation gets a single project's formation record.
func (s *ProjectsAPI) GetProjectFormation(ctx context.Context, payload *projsvc.GetProjectFormationPayload) (*projsvc.GetProjectFormationResult, error) {
	result, err := s.service.GetProjectFormation(ctx, payload)
	if err != nil {
		return nil, handleError(ctx, err)
	}
	return result, nil
}

// UpdateProjectFormation replaces a project's formation record.
func (s *ProjectsAPI) UpdateProjectFormation(ctx context.Context, payload *projsvc.UpdateProjectFormationPayload) (*projsvc.ProjectFormation, error) {
	updated, err := s.service.UpdateProjectFormation(ctx, payload)
	if err != nil {
		return nil, handleError(ctx, err)
	}
	return updated, nil
}
