// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"sync"

	"github.com/go-netcore/abs/hosting"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
)

type ApplicationLifetime struct {
	_startedSource  *threading.CancellationTokenSource
	_stoppingSource *threading.CancellationTokenSource
	_stoppedSource  *threading.CancellationTokenSource
	_startedOnce    sync.Once
	_stoppedOnce    sync.Once
}

var _ hosting.IApplicationLifetime = (*ApplicationLifetime)(nil)

func (t *ApplicationLifetime) Ctor() {
	t._startedSource = core.New[*threading.CancellationTokenSource]()
	t._stoppingSource = core.New[*threading.CancellationTokenSource]()
	t._stoppedSource = core.New[*threading.CancellationTokenSource]()
}

func (t *ApplicationLifetime) StopApplication() {
	if t._stoppingSource != nil {
		t._stoppingSource.Cancel()
	}
}

func (t *ApplicationLifetime) NotifyStarted() {
	t._startedOnce.Do(func() {
		t._startedSource.Cancel()
	})
}

func (t *ApplicationLifetime) NotifyStopped() {
	t._stoppedOnce.Do(func() {
		t._stoppedSource.Cancel()
	})
}

func (t *ApplicationLifetime) ApplicationStarted() *threading.CancellationToken {
	return t._startedSource.Token()
}
func (t *ApplicationLifetime) ApplicationStopping() *threading.CancellationToken {
	return t._stoppingSource.Token()
}
func (t *ApplicationLifetime) ApplicationStopped() *threading.CancellationToken {
	return t._stoppedSource.Token()
}
