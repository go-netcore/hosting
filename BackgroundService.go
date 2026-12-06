// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package hosting

import "github.com/go-netcore/core/threading"

// BackgroundService is abstraction of local service.
//
// Inherit and implement this class, and register this service in the
// DI service. The application will automatically obtain and run this
// service in multi-thread manner at startup.
type BackgroundService struct {
	_task      threading.Task
	_stopToken threading.CancellationTokenSource
}
// ExecuteAsync executes custom behavior.
//
// # This method has not been implemented, must override this method!
func (t *BackgroundService) ExecuteAsync(cancellationToken *threading.CancellationToken) threading.Task {
	panic("not implement")
}
// StartAsync start service, overridable, automatically invoked by the framework.
func (t *BackgroundService) StartAsync(cancellationToken *threading.CancellationToken) threading.Task {
	return t.ExecuteAsync(cancellationToken)
}
// StopAsync stop service.
func (t *BackgroundService) StopAsync(cancellationToken *threading.CancellationToken) threading.Task {
	if t._task == nil {
		return threading.CompletedTask()
	}
	t._stopToken.Cancel()
	defer func(execTask threading.Task, cancellationToken *threading.CancellationToken) {

	}(t._task, cancellationToken)
	return nil
}
