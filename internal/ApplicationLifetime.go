// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import _ "unsafe"
import (
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/logging"
	"github.com/go-netcore/core/threading"
)

type ApplicationLifetime struct {
	_startedSource  *threading.CancellationTokenSource
	_stoppingSource *threading.CancellationTokenSource
	_stoppedSource *threading.CancellationTokenSource
	_logger        logging.ILogger
}

func (t *ApplicationLifetime) Ctor() {
	t._startedSource = core.New[*threading.CancellationTokenSource]()
	t._stoppingSource = core.New[*threading.CancellationTokenSource]()
	t._stoppedSource = core.New[*threading.CancellationTokenSource]()
}

func (t *ApplicationLifetime) StopApplication() {
	t._stoppingSource.CancelAfter(3000)

}
func (t *ApplicationLifetime) NotifyStarted() {
	__ready()
}
func (t *ApplicationLifetime) NotifyStopped() {
	t._stoppedSource.Cancel()
	t._startedSource.Cancel()
}

func (t *ApplicationLifetime) ApplicationStarted() *threading.CancellationToken {
	return t._startedSource.Token()
}
func (t *ApplicationLifetime) ApplicationStopping() *threading.CancellationToken {
	return t._stoppingSource.Token()
}
func (t *ApplicationLifetime) ApplicationStopped() *threading.CancellationToken {
	return t._startedSource.Token()
}


//go:linkname __ready github.com/go-netcore/abs/logging.__logo
func __ready()