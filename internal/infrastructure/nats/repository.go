// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package nats

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/nats-io/nats.go/jetstream"
)

// isJetStreamCASConflict reports whether err is a JetStream optimistic-concurrency
// failure: the supplied revision no longer matches the key's last sequence, or a
// conditional create found the key already present.
func isJetStreamCASConflict(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, jetstream.ErrKeyExists) {
		return true
	}
	return strings.Contains(err.Error(), "wrong last sequence")
}

type NatsRepository struct {
	Projects        INatsKeyValue
	ProjectSettings INatsKeyValue
	// ProjectFormation holds one formation record per project, keyed by project UID.
	// It is nil while the bucket is not provisioned, so read it through formationKV.
	ProjectFormation INatsKeyValue
	Links            INatsKeyValue
	Folders          INatsKeyValue
	Documents        INatsKeyValue
	DocumentFiles    INatsObjectStore

	// openProjectFormation looks the formation bucket up again until it is found.
	openProjectFormation func(context.Context) (INatsKeyValue, error)
	formationMu          sync.Mutex
}
