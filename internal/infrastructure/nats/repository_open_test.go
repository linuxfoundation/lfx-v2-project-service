// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package nats

import (
	"context"
	"errors"
	"testing"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/linuxfoundation/lfx-v2-project-service/pkg/constants"
)

// stubJetStream opens every store successfully except the formation bucket, which fails with
// formationErr when it is set. Other calls panic.
type stubJetStream struct {
	jetstream.JetStream
	formationErr error
}

func (s stubJetStream) KeyValue(_ context.Context, bucket string) (jetstream.KeyValue, error) {
	if bucket == constants.KVStoreNameProjectFormation && s.formationErr != nil {
		return nil, s.formationErr
	}
	// The opener only stores the handle, so an empty one is enough.
	return struct{ jetstream.KeyValue }{}, nil
}

func (s stubJetStream) ObjectStore(context.Context, string) (jetstream.ObjectStore, error) {
	return nil, nil
}

func TestOpenRepository(t *testing.T) {
	unavailable := errors.New("request timed out")
	tests := []struct {
		name          string
		formationErr  error
		opts          []OpenOption
		wantErr       error
		wantFormation bool
	}{
		{name: "opens the formation bucket", wantFormation: true},
		{name: "a missing formation bucket fails by default", formationErr: jetstream.ErrBucketNotFound, wantErr: jetstream.ErrBucketNotFound},
		{name: "a missing formation bucket is skipped when optional", formationErr: jetstream.ErrBucketNotFound, opts: []OpenOption{WithOptionalFormation()}},
		{name: "any other error fails even when optional", formationErr: unavailable, opts: []OpenOption{WithOptionalFormation()}, wantErr: unavailable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, err := OpenRepository(t.Context(), stubJetStream{formationErr: tt.formationErr}, tt.opts...)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantFormation, repo.ProjectFormation != nil)
			assert.NotNil(t, repo.Projects)
		})
	}
}
