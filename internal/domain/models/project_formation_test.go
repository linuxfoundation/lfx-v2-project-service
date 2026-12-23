// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestProjectFormation_Tags(t *testing.T) {
	tests := []struct {
		name string
		in   *ProjectFormation
		want []string
	}{
		{name: "nil record has no tags", in: nil, want: nil},
		{name: "empty record has no tags", in: &ProjectFormation{}, want: nil},
		{name: "uid is the only tag", in: &ProjectFormation{UID: "proj-1", SoftwareLicense: "MIT"}, want: []string{"proj-1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.in.Tags())
		})
	}
}

func TestProjectFormation_ParentRefs(t *testing.T) {
	tests := []struct {
		name string
		in   *ProjectFormation
		want []string
	}{
		{name: "nil record has no parent refs", in: nil, want: nil},
		{name: "record without a uid has no parent refs", in: &ProjectFormation{}, want: nil},
		{name: "the parent is the project itself", in: &ProjectFormation{UID: "proj-1"}, want: []string{"project:proj-1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.in.ParentRefs())
		})
	}
}

func TestProjectFormation_IndexingConfig(t *testing.T) {
	t.Run("nil record has no config", func(t *testing.T) {
		var p *ProjectFormation
		assert.Nil(t, p.IndexingConfig("proj-1"))
	})

	t.Run("access is checked on the project with auditor_guard and history needs owner", func(t *testing.T) {
		p := &ProjectFormation{UID: "proj-1"}

		cfg := p.IndexingConfig("proj-1")

		if assert.NotNil(t, cfg) {
			assert.Equal(t, "proj-1", cfg.ObjectID)
			assert.Equal(t, "project:proj-1", cfg.AccessCheckObject)
			assert.Equal(t, "auditor_guard", cfg.AccessCheckRelation)
			assert.Equal(t, "project:proj-1", cfg.HistoryCheckObject)
			assert.Equal(t, "owner", cfg.HistoryCheckRelation)
			assert.Equal(t, []string{"project:proj-1"}, cfg.ParentRefs)
			assert.Equal(t, []string{"proj-1"}, cfg.Tags)
		}
	})
}

func TestProjectFormation_Indexed(t *testing.T) {
	yes, no := true, false

	t.Run("unset has_repositories is indexed as true and the record is left alone", func(t *testing.T) {
		p := &ProjectFormation{UID: "proj-1"}

		indexed := p.Indexed()

		assert.Equal(t, &yes, indexed.HasRepositories)
		assert.Equal(t, "proj-1", indexed.UID)
		assert.Nil(t, p.HasRepositories)
	})

	t.Run("a stored false is kept", func(t *testing.T) {
		p := &ProjectFormation{UID: "proj-1", HasRepositories: &no}

		assert.Equal(t, &no, p.Indexed().HasRepositories)
	})

	t.Run("nil record gives an empty copy", func(t *testing.T) {
		var p *ProjectFormation

		assert.Equal(t, ProjectFormation{}, p.Indexed())
	})
}
