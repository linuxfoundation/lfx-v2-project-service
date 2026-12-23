// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package nats

import (
	"context"
	"errors"
	"testing"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain"
	"github.com/linuxfoundation/lfx-v2-project-service/internal/domain/models"
)

func TestNatsRepository_GetProjectFormation(t *testing.T) {
	t.Run("missing record returns the not found sentinel", func(t *testing.T) {
		mockKV := &MockKeyValue{}
		mockKV.On("Get", mock.Anything, "proj-1").Return(nil, jetstream.ErrKeyNotFound)
		repo := &NatsRepository{ProjectFormation: mockKV}

		got, rev, err := repo.GetProjectFormation(context.Background(), "proj-1")

		assert.Equal(t, domain.ErrProjectFormationNotFound, err)
		assert.Nil(t, got)
		assert.Zero(t, rev)
		mockKV.AssertExpectations(t)
	})

	t.Run("store failure is an internal error", func(t *testing.T) {
		mockKV := &MockKeyValue{}
		mockKV.On("Get", mock.Anything, "proj-1").Return(nil, errors.New("kv unavailable"))
		repo := &NatsRepository{ProjectFormation: mockKV}

		_, _, err := repo.GetProjectFormation(context.Background(), "proj-1")

		assert.Equal(t, domain.ErrInternal, err)
	})

	t.Run("corrupt record is an unmarshal error", func(t *testing.T) {
		mockKV := &MockKeyValue{}
		mockKV.On("Get", mock.Anything, "proj-1").Return(NewMockKeyValueEntry([]byte("{not json"), 4), nil)
		repo := &NatsRepository{ProjectFormation: mockKV}

		_, _, err := repo.GetProjectFormation(context.Background(), "proj-1")

		assert.Equal(t, domain.ErrUnmarshal, err)
	})

	t.Run("success returns the record with its revision", func(t *testing.T) {
		mockKV := &MockKeyValue{}
		mockKV.On("Get", mock.Anything, "proj-1").Return(NewMockKeyValueEntry(mustMarshal(t, &models.ProjectFormation{UID: "proj-1", SoftwareLicense: "MIT"}), 7), nil)
		repo := &NatsRepository{ProjectFormation: mockKV}

		got, rev, err := repo.GetProjectFormation(context.Background(), "proj-1")

		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, "MIT", got.SoftwareLicense)
		assert.Equal(t, uint64(7), rev)
	})
}

func TestNatsRepository_PutProjectFormation(t *testing.T) {
	formation := &models.ProjectFormation{UID: "proj-1", SoftwareLicense: "MIT"}

	t.Run("revision zero creates the record", func(t *testing.T) {
		mockKV := &MockKeyValue{}
		mockKV.On("Create", mock.Anything, "proj-1", mustMarshal(t, formation)).Return(uint64(1), nil)
		repo := &NatsRepository{ProjectFormation: mockKV}

		err := repo.PutProjectFormation(context.Background(), formation, 0)

		require.NoError(t, err)
		mockKV.AssertExpectations(t)
		mockKV.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("creating over an existing record is a revision mismatch", func(t *testing.T) {
		mockKV := &MockKeyValue{}
		mockKV.On("Create", mock.Anything, "proj-1", mock.Anything).Return(uint64(0), jetstream.ErrKeyExists)
		repo := &NatsRepository{ProjectFormation: mockKV}

		err := repo.PutProjectFormation(context.Background(), formation, 0)

		assert.Equal(t, domain.ErrRevisionMismatch, err)
	})

	t.Run("a create failure is an internal error", func(t *testing.T) {
		mockKV := &MockKeyValue{}
		mockKV.On("Create", mock.Anything, "proj-1", mock.Anything).Return(uint64(0), errors.New("kv unavailable"))
		repo := &NatsRepository{ProjectFormation: mockKV}

		err := repo.PutProjectFormation(context.Background(), formation, 0)

		assert.Equal(t, domain.ErrInternal, err)
	})

	t.Run("a non-zero revision replaces the record at that revision", func(t *testing.T) {
		mockKV := &MockKeyValue{}
		mockKV.On("Update", mock.Anything, "proj-1", mustMarshal(t, formation), uint64(5)).Return(uint64(6), nil)
		repo := &NatsRepository{ProjectFormation: mockKV}

		err := repo.PutProjectFormation(context.Background(), formation, 5)

		require.NoError(t, err)
		mockKV.AssertExpectations(t)
		mockKV.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("a stale revision is a revision mismatch", func(t *testing.T) {
		mockKV := &MockKeyValue{}
		mockKV.On("Update", mock.Anything, "proj-1", mock.Anything, uint64(5)).Return(uint64(0), errors.New("wrong last sequence: 6"))
		repo := &NatsRepository{ProjectFormation: mockKV}

		err := repo.PutProjectFormation(context.Background(), formation, 5)

		assert.Equal(t, domain.ErrRevisionMismatch, err)
	})
}

func TestNatsRepository_DeleteProjectFormation(t *testing.T) {
	t.Run("a project with no record reports nothing deleted", func(t *testing.T) {
		mockKV := &MockKeyValue{}
		mockKV.On("Get", mock.Anything, "proj-1").Return(nil, jetstream.ErrKeyNotFound)
		repo := &NatsRepository{ProjectFormation: mockKV}

		deleted, err := repo.DeleteProjectFormation(context.Background(), "proj-1")

		require.NoError(t, err)
		assert.False(t, deleted)
		mockKV.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
	})

	t.Run("a read failure is an internal error", func(t *testing.T) {
		mockKV := &MockKeyValue{}
		mockKV.On("Get", mock.Anything, "proj-1").Return(nil, errors.New("kv unavailable"))
		repo := &NatsRepository{ProjectFormation: mockKV}

		deleted, err := repo.DeleteProjectFormation(context.Background(), "proj-1")

		assert.Equal(t, domain.ErrInternal, err)
		assert.False(t, deleted)
	})

	t.Run("an existing record is deleted", func(t *testing.T) {
		mockKV := &MockKeyValue{}
		mockKV.On("Get", mock.Anything, "proj-1").Return(NewMockKeyValueEntry(mustMarshal(t, &models.ProjectFormation{UID: "proj-1"}), 3), nil)
		mockKV.On("Delete", mock.Anything, "proj-1").Return(nil)
		repo := &NatsRepository{ProjectFormation: mockKV}

		deleted, err := repo.DeleteProjectFormation(context.Background(), "proj-1")

		require.NoError(t, err)
		assert.True(t, deleted)
		mockKV.AssertExpectations(t)
	})

	t.Run("a delete failure is an internal error", func(t *testing.T) {
		mockKV := &MockKeyValue{}
		mockKV.On("Get", mock.Anything, "proj-1").Return(NewMockKeyValueEntry(mustMarshal(t, &models.ProjectFormation{UID: "proj-1"}), 3), nil)
		mockKV.On("Delete", mock.Anything, "proj-1").Return(errors.New("kv unavailable"))
		repo := &NatsRepository{ProjectFormation: mockKV}

		deleted, err := repo.DeleteProjectFormation(context.Background(), "proj-1")

		assert.Equal(t, domain.ErrInternal, err)
		assert.False(t, deleted)
	})
}

func TestNatsRepository_MissingFormationBucket(t *testing.T) {
	formation := &models.ProjectFormation{UID: "proj-1"}
	lookupFailing := func(err error) *NatsRepository {
		return &NatsRepository{openProjectFormation: func(context.Context) (INatsKeyValue, error) { return nil, err }}
	}

	t.Run("reads and writes are unavailable and there is nothing to delete", func(t *testing.T) {
		repo := lookupFailing(jetstream.ErrBucketNotFound)

		_, _, err := repo.GetProjectFormation(context.Background(), "proj-1")
		assert.Equal(t, domain.ErrServiceUnavailable, err)

		assert.Equal(t, domain.ErrServiceUnavailable, repo.PutProjectFormation(context.Background(), formation, 0))
		assert.Equal(t, domain.ErrServiceUnavailable, repo.PutProjectFormation(context.Background(), formation, 5))

		deleted, err := repo.DeleteProjectFormation(context.Background(), "proj-1")
		require.NoError(t, err)
		assert.False(t, deleted)
	})

	t.Run("any other lookup failure is an internal error", func(t *testing.T) {
		repo := lookupFailing(errors.New("request timed out"))

		_, _, err := repo.GetProjectFormation(context.Background(), "proj-1")
		assert.Equal(t, domain.ErrInternal, err)

		deleted, err := repo.DeleteProjectFormation(context.Background(), "proj-1")
		assert.Equal(t, domain.ErrInternal, err)
		assert.False(t, deleted)
	})

	t.Run("a bucket created later is picked up and kept", func(t *testing.T) {
		mockKV := &MockKeyValue{}
		mockKV.On("Get", mock.Anything, "proj-1").Return(nil, jetstream.ErrKeyNotFound)
		lookups := 0
		repo := &NatsRepository{openProjectFormation: func(context.Context) (INatsKeyValue, error) {
			lookups++
			if lookups == 1 {
				return nil, jetstream.ErrBucketNotFound
			}
			return mockKV, nil
		}}

		_, _, err := repo.GetProjectFormation(context.Background(), "proj-1")
		assert.Equal(t, domain.ErrServiceUnavailable, err)

		for range 2 {
			_, _, err = repo.GetProjectFormation(context.Background(), "proj-1")
			assert.Equal(t, domain.ErrProjectFormationNotFound, err)
		}
		assert.Equal(t, 2, lookups)
	})
}

func TestNatsRepository_ListAllProjectFormations(t *testing.T) {
	t.Run("returns every record", func(t *testing.T) {
		mockKV := &MockKeyValue{}
		mockKV.On("ListKeys", mock.Anything).Return(NewMockKeyLister([]string{"proj-1"}), nil)
		mockKV.On("Get", mock.Anything, "proj-1").Return(NewMockKeyValueEntry(mustMarshal(t, &models.ProjectFormation{UID: "proj-1"}), 1), nil)
		repo := &NatsRepository{ProjectFormation: mockKV}

		got, err := repo.ListAllProjectFormations(context.Background())

		require.NoError(t, err)
		assert.Equal(t, []*models.ProjectFormation{{UID: "proj-1"}}, got)
	})

	open := func(err error) *NatsRepository {
		return &NatsRepository{openProjectFormation: func(context.Context) (INatsKeyValue, error) { return nil, err }}
	}

	t.Run("a missing bucket is an empty list", func(t *testing.T) {
		got, err := open(jetstream.ErrBucketNotFound).ListAllProjectFormations(context.Background())

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("another open failure is an error", func(t *testing.T) {
		_, err := open(errors.New("boom")).ListAllProjectFormations(context.Background())

		assert.Equal(t, domain.ErrInternal, err)
	})
}
