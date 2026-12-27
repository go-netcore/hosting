// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package hosting

import (
	"fmt"
	"sync"

	"github.com/go-netcore/abs/hosting"
	"github.com/go-netcore/core/threading"
)

// HostedServiceExecutor starts registered hosted services in registration
// order, and stops them in reverse order. A service is considered started only
// after its StartAsync task has completed successfully.
type HostedServiceExecutor struct {
	_services        []hosting.IHostedService
	_startedServices []hosting.IHostedService
	_lifecycleLocker sync.Mutex
	_errorLocker     sync.RWMutex
	_failureLocker   sync.RWMutex
	_failureHandler  func(error)
	_started         bool
	_lastError       error
}

func (t *HostedServiceExecutor) Ctor() {
	t._services = make([]hosting.IHostedService, 0)
	t._startedServices = make([]hosting.IHostedService, 0)
}

func (t *HostedServiceExecutor) Ctor_(services []hosting.IHostedService) {
	t.Ctor()
	t._services = append(t._services, services...)
}

// LastError returns the first lifecycle error observed by the executor.
func (t *HostedServiceExecutor) LastError() error {
	t._errorLocker.RLock()
	defer t._errorLocker.RUnlock()
	return t._lastError
}

func (t *HostedServiceExecutor) setError(err error) {
	if err == nil {
		return
	}
	t._errorLocker.Lock()
	if t._lastError == nil {
		t._lastError = err
	}
	t._errorLocker.Unlock()
}

func (t *HostedServiceExecutor) setBackgroundFailureHandler(handler func(error)) {
	t._failureLocker.Lock()
	t._failureHandler = handler
	t._failureLocker.Unlock()
}

func (t *HostedServiceExecutor) reportBackgroundFailure(service hosting.IHostedService, err error) {
	backgroundErr := fmt.Errorf("background hosted service %T failed: %w", service, err)
	t.setError(backgroundErr)

	t._failureLocker.RLock()
	handler := t._failureHandler
	t._failureLocker.RUnlock()
	if handler == nil {
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			t.setError(fmt.Errorf("background failure handler panicked: %v", recovered))
		}
	}()
	handler(backgroundErr)
}

// StartAsync starts all hosted services sequentially. If a service fails, the
// remaining services are not started and the returned task is canceled.
func (t *HostedServiceExecutor) StartAsync(cancellationToken *threading.CancellationToken) threading.Task {
	return threading.RunTaskWithError(func(...any) error {
		t._lifecycleLocker.Lock()
		defer t._lifecycleLocker.Unlock()

		if t._started {
			return nil
		}

		t._errorLocker.Lock()
		t._lastError = nil
		t._errorLocker.Unlock()
		t._startedServices = t._startedServices[:0]

		var firstErr error
		for _, service := range t._services {
			if service == nil {
				firstErr = fmt.Errorf("hosted service is nil")
				break
			}

			if binder, ok := service.(interface {
				bindBackgroundService(backgroundServiceRunner)
			}); ok {
				if runner, ok := service.(backgroundServiceRunner); ok {
					binder.bindBackgroundService(runner)
				}
			}
			current := service
			if binder, ok := service.(interface {
				bindBackgroundFailureHandler(func(error))
			}); ok {
				binder.bindBackgroundFailureHandler(func(err error) {
					t.reportBackgroundFailure(current, err)
				})
			}
			if err := t.executeOne(service, cancellationToken, func(s hosting.IHostedService) threading.Task {
				return s.StartAsync(cancellationToken)
			}); err != nil {
				firstErr = err
				break
			}
			t._startedServices = append(t._startedServices, service)
		}

		t._started = firstErr == nil && len(t._startedServices) == len(t._services)
		if firstErr != nil {
			t.setError(firstErr)
			return firstErr
		}
		return nil
	}, nil)
}

// StopAsync stops successfully started services in reverse registration order.
// Every service receives an opportunity to stop even if an earlier service
// returns an error.
func (t *HostedServiceExecutor) StopAsync(cancellationToken *threading.CancellationToken) threading.Task {
	return threading.RunTaskWithError(func(...any) error {
		t._lifecycleLocker.Lock()
		defer t._lifecycleLocker.Unlock()

		if len(t._startedServices) == 0 {
			t._started = false
			return nil
		}

		var firstErr error
		for index := len(t._startedServices) - 1; index >= 0; index-- {
			service := t._startedServices[index]
			if err := t.executeOne(service, cancellationToken, func(s hosting.IHostedService) threading.Task {
				return s.StopAsync(cancellationToken)
			}); err != nil {
				t.setError(err)
				if firstErr == nil {
					firstErr = err
				}
			}
		}

		t._startedServices = t._startedServices[:0]
		t._started = false
		return firstErr
	}, nil)
}

// ExecuteAsync invokes cb for registered services in registration order and
// stops at the first failure. It is retained for callers that need custom
// service traversal.
func (t *HostedServiceExecutor) ExecuteAsync(cb func(hosting.IHostedService) threading.Task, cancellationToken *threading.CancellationToken) threading.Task {
	return threading.RunTaskWithError(func(...any) error {
		if cb == nil {
			return fmt.Errorf("hosted service callback cannot be nil")
		}
		for _, service := range t._services {
			if err := t.executeOne(service, cancellationToken, cb); err != nil {
				t.setError(err)
				return err
			}
		}
		return nil
	}, nil)
}

func (t *HostedServiceExecutor) executeOne(
	service hosting.IHostedService,
	cancellationToken *threading.CancellationToken,
	callback func(hosting.IHostedService) threading.Task,
) (err error) {
	if service == nil {
		return fmt.Errorf("hosted service is nil")
	}
	if callback == nil {
		return fmt.Errorf("hosted service callback is nil")
	}

	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("hosted service %T panicked: %v", service, recovered)
		}
	}()

	task := callback(service)
	if task == nil {
		return fmt.Errorf("hosted service %T returned a nil task", service)
	}
	task.Wait()
	if taskErr := taskFailureError(task); taskErr != nil {
		return fmt.Errorf("hosted service %T failed: %w", service, taskErr)
	}
	if task.IsCanceled() {
		if cancellationToken != nil && cancellationToken.IsCancel() {
			return fmt.Errorf("hosted service %T was canceled", service)
		}
		return fmt.Errorf("hosted service %T task failed", service)
	}
	return nil
}
