// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"testing"
	"time"

	"github.com/go-netcore/core"
)

func TestApplicationLifetimeTokensAreIndependentAndIdempotent(t *testing.T) {
	lifetime := core.New[*ApplicationLifetime]()

	lifetime.NotifyStarted()
	if !lifetime.ApplicationStarted().IsCancel() {
		t.Fatal("started token was not canceled")
	}
	if lifetime.ApplicationStopping().IsCancel() || lifetime.ApplicationStopped().IsCancel() {
		t.Fatal("notifying started must not cancel stopping or stopped tokens")
	}
	lifetime.NotifyStarted()

	start := time.Now()
	lifetime.StopApplication()
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("StopApplication took %s, want immediate cancellation", elapsed)
	}
	if !lifetime.ApplicationStopping().IsCancel() {
		t.Fatal("stopping token was not canceled")
	}
	if lifetime.ApplicationStopped().IsCancel() {
		t.Fatal("stopping must not cancel the stopped token")
	}
	lifetime.StopApplication()

	lifetime.NotifyStopped()
	if !lifetime.ApplicationStopped().IsCancel() {
		t.Fatal("stopped token was not canceled")
	}
	if !lifetime.ApplicationStarted().IsCancel() {
		t.Fatal("started token must remain canceled")
	}
	lifetime.NotifyStopped()
}
