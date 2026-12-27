// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package hosting

import (
	"fmt"
	"sync"

	"github.com/go-netcore/core/threading"
)

// BackgroundService is an optional base type for hosted services.
//
// Embed it and override ExecuteAsync, then register the service through
// AddHostedService. The host invokes StartAsync according to hosted-service
// registration order. ExecuteAsync must return a long-running task without
// blocking before returning it; the returned task may continue running after
// StartAsync completes. If that task completes or fails while the host is not
// stopping, the failure is reported to the host and the application stopping
// sequence is triggered.
type BackgroundService struct {
	_locker    sync.Mutex
	_task      threading.Task
	_stopToken *threading.CancellationTokenSource
	_runner    backgroundServiceRunner
	_failure   func(error)
	_started   bool
}

type backgroundServiceRunner interface {
	ExecuteAsync(*threading.CancellationToken) threading.Task
}

// bindBackgroundService lets the host bind the outer service instance before
// startup. Struct embedding does not provide virtual dispatch in Go, so this
// step is required for an outer override of ExecuteAsync to be invoked.
func (t *BackgroundService) bindBackgroundService(runner backgroundServiceRunner) {
	if runner == nil {
		panic("background service runner cannot be nil")
	}
	t._locker.Lock()
	t._runner = runner
	t._locker.Unlock()
}

func (t *BackgroundService) bindBackgroundFailureHandler(handler func(error)) {
	t._locker.Lock()
	t._failure = handler
	t._locker.Unlock()
}

// ExecuteAsync executes custom behavior.
//
// # This method has not been implemented, must override this method!
func (t *BackgroundService) ExecuteAsync(cancellationToken *threading.CancellationToken) threading.Task {
	panic("not implement")
}

// StartAsync start service, overridable, automatically invoked by the framework.
func (t *BackgroundService) StartAsync(cancellationToken *threading.CancellationToken) threading.Task {
	t._locker.Lock()
	defer t._locker.Unlock()
	if t._started {
		return threading.CompletedTask()
	}
	runner := t._runner
	if runner == nil {
		runner = t
	}

	stopToken := threading.NewCancellationTokenSource()
	task := runner.ExecuteAsync(stopToken.Token())
	if task == nil {
		panic("background service ExecuteAsync returned a nil task")
	}
	t._stopToken = stopToken
	t._task = task
	t._started = true
	threading.RunTask(func(...any) {
		t.observeTask(task, stopToken)
	}, nil)
	return threading.CompletedTask()
}

// StopAsync stops the service and waits for ExecuteAsync to complete. An error
// returned by ExecuteAsync while stopping is propagated to the caller.
func (t *BackgroundService) StopAsync(cancellationToken *threading.CancellationToken) threading.Task {
	t._locker.Lock()
	if !t._started || t._stopToken == nil || t._task == nil {
		t._locker.Unlock()
		return threading.CompletedTask()
	}
	stopToken := t._stopToken
	task := t._task
	t._stopToken = nil
	t._task = nil
	t._started = false
	t._locker.Unlock()

	stopToken.Cancel()
	return threading.RunTaskWithError(func(...any) error {
		task.Wait()
		if err := taskFailureError(task); err != nil {
			return fmt.Errorf("background service stop failed: %w", err)
		}
		return nil
	}, nil)
}

func (t *BackgroundService) observeTask(task threading.Task, stopToken *threading.CancellationTokenSource) {
	task.Wait()
	if stopToken.Token().IsCancel() {
		return
	}

	err := taskFailureError(task)
	if err == nil {
		if task.IsCanceled() {
			err = fmt.Errorf("background task was canceled without a host stop request")
		} else {
			err = fmt.Errorf("background task completed unexpectedly")
		}
	}
	stopToken.Cancel()

	t._locker.Lock()
	handler := t._failure
	t._locker.Unlock()
	if handler != nil {
		handler(err)
	}
}
