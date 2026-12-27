// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package hosting

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	absHosting "github.com/go-netcore/abs/hosting"
	"github.com/go-netcore/configuration"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/IO"
	"github.com/go-netcore/core/logging"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/hosting/internal"
)

type Host struct {
	_appLifeTime   *internal.ApplicationLifetime
	_hostLifetime  absHosting.IHostLifetime
	_executor      *HostedServiceExecutor
	_configuration configuration.IConfiguration
	_options       *HostOptions
	_provider      core.IServiceProvider
	_logger        logging.ILogger
	_shutdownOnce  sync.Once
	_finalizeOnce  sync.Once
	_stopped       chan struct{}
	_attemptDone   chan struct{}
	_shutdownMu    sync.Mutex
	_shutdownErr   error
	_lifecycleMu   sync.Mutex
	_stopping      bool
	_runStarted    bool
	_startupDone   chan struct{}
}

func (t *Host) Ctor() {
	t._stopped = make(chan struct{})
	t._attemptDone = make(chan struct{})
}

func (t *Host) Ctor_(p core.IServiceProvider, c configuration.IConfiguration, o *HostOptions, l logging.ILogger) {
	t.Ctor()
	if p == nil {
		panic("service provider cannot be nil")
	}
	t._provider = p
	t._appLifeTime = ginject.GetRequiredService[*internal.ApplicationLifetime](p)
	t._hostLifetime = ginject.GetRequiredService[absHosting.IHostLifetime](p)
	t._executor = ginject.GetRequiredService[*HostedServiceExecutor](p)

	t._configuration = c
	if t._configuration == nil {
		t._configuration = ginject.GetRequiredService[configuration.IConfiguration](p)
	}
	t._options = o
	if t._options == nil {
		t._options = ginject.GetRequiredService[*HostOptions](p)
	}
	t._logger = l
	if t._logger == nil {
		t._logger = ginject.GetRequiredService[logging.ILogger](p)
	}
	t._executor.setBackgroundFailureHandler(func(err error) {
		if err == nil {
			return
		}
		t.recordShutdownError(err)
		if t._logger != nil {
			t._logger.Error("background hosted service failed: %v", err)
		}
		if t._appLifeTime != nil {
			t._appLifeTime.StopApplication()
		}
	})
}

func (t *Host) Services() core.IServiceProvider {
	return t._provider
}

func (t *Host) startAsync(cancellationToken *threading.CancellationToken, startupDone chan struct{}) threading.Task {
	var startupOnce sync.Once
	finishStartup := func() {
		startupOnce.Do(func() {
			close(startupDone)
		})
	}

	task := threading.RunTaskWithError(func(...any) (err error) {
		defer func() {
			finishStartup()
			if recovered := recover(); recovered != nil {
				err = fmt.Errorf("host startup panicked: %v", recovered)
				t.recordShutdownError(err)
				t.reportError(err)
				t.stopApplication()
				t.beginShutdown()
				<-t._attemptDone
			}
		}()

		env := ginject.GetRequiredService[IHostEnvironment](t._provider)
		if t._logger != nil {
			t._logger.Information("hosting environment: %s", env.EnvironmentName().Get())
		}

		if t.isStopping() {
			finishStartup()
			t.beginShutdown()
			<-t._attemptDone
			return t.shutdownError()
		}

		startTask := t._hostLifetime.WaitForStartAsync(cancellationToken)
		if startTask == nil {
			return t.failStartup(fmt.Errorf("hosted service startup returned a nil task"), finishStartup)
		}
		startTask.Wait()
		if startTask.IsCanceled() {
			startupErr := taskFailureError(startTask)
			if startupErr == nil {
				startupErr = t._executor.LastError()
			}
			if startupErr == nil {
				startupErr = fmt.Errorf("hosted service startup was canceled")
			}
			return t.failStartup(startupErr, finishStartup)
		}

		if t.isStopping() || t._appLifeTime.ApplicationStopping().IsCancel() {
			finishStartup()
			t.beginShutdown()
			<-t._attemptDone
			return t.shutdownError()
		}

		t._appLifeTime.NotifyStarted()
		finishStartup()
		if t._logger != nil {
			t._logger.Information("host started")
		}
		t.waitForShutdown(cancellationToken)
		return t.shutdownError()
	}, nil)

	if task.IsCanceled() {
		select {
		case <-startupDone:
		default:
			finishStartup()
			err := taskFailureError(task)
			if err == nil {
				err = fmt.Errorf("host startup task could not run")
			}
			t.recordShutdownError(err)
			t.reportError(err)
			t.stopApplication()
			t.beginShutdown()
		}
	}
	return task
}

func (t *Host) StopAsync(cancellationToken *threading.CancellationToken) threading.Task {
	t.stopApplication()
	t.beginShutdown()
	return threading.RunTaskWithError(func(...any) error {
		return t.waitForShutdownAttempt(cancellationToken)
	}, cancellationToken)
}

func (t *Host) Run() {
	t.RunAsync(nil).Wait()
}

func (t *Host) RunAsync(cancellationToken *threading.CancellationToken) threading.Task {
	t._lifecycleMu.Lock()
	if t._stopping {
		t._lifecycleMu.Unlock()
		return threading.CompletedTask()
	}
	if t._runStarted {
		t._lifecycleMu.Unlock()
		panic("host has already been started")
	}
	t._runStarted = true
	startupDone := make(chan struct{})
	t._startupDone = startupDone
	t._lifecycleMu.Unlock()

	return t.startAsync(cancellationToken, startupDone)
}

func (t *Host) WaitForShutdownAsync(cancellationToken *threading.CancellationToken) threading.Task {
	return threading.RunTaskWithError(func(...any) error {
		t.waitForShutdown(cancellationToken)
		return t.shutdownError()
	}, nil)
}

func (t *Host) waitForShutdown(cancellationToken *threading.CancellationToken) {
	stopping := t._appLifeTime.ApplicationStopping()
	if cancellationToken != nil {
		if cancellationToken.IsCancel() {
			t.stopApplication()
		} else {
			threading.RunTask(func(...any) {
				select {
				case <-cancellationToken.Done():
					t.stopApplication()
				case <-stopping.Done():
				}
			}, nil)
		}
	}

	if !stopping.IsCancel() {
		monitorSource := threading.NewCancellationTokenSource()
		defer monitorSource.Dispose()
		threading.RunTask(func(...any) {
			<-stopping.Done()
			monitorSource.Cancel()
		}, nil)
		threading.RunTask(func(...any) {
			if err := IO.SignalMonitor(func(os.Signal, *Host) {
				t.stopApplication()
			}, monitorSource.Token(), time.Second, t); err != nil && t._logger != nil {
				t._logger.Warning("host signal monitor unavailable: %v", err)
			}
		}, nil)
	}

	<-stopping.Done()
	t.beginShutdown()
	<-t._attemptDone
}

func (t *Host) beginShutdown() {
	t._shutdownOnce.Do(func() {
		t._lifecycleMu.Lock()
		t._stopping = true
		startupDone := t._startupDone
		t._lifecycleMu.Unlock()
		threading.RunTask(func(...any) {
			t.runShutdown(startupDone)
		}, nil)
	})
}

func (t *Host) runShutdown(startupDone <-chan struct{}) {
	defer close(t._attemptDone)

	timeout := time.Second * 5
	if t._options != nil && t._options.ShutdownTimeout > 0 {
		timeout = t._options.ShutdownTimeout
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	if startupDone != nil {
		select {
		case <-startupDone:
		case <-timer.C:
			err := fmt.Errorf("host shutdown timed out while startup was still running after %s", timeout)
			t.recordShutdownError(err)
			t.reportError(err)
			threading.RunTask(func(...any) {
				t.finishTimedOutStartup(startupDone)
			}, nil)
			return
		}
	}

	stopSource := threading.NewCancellationTokenSource()
	defer stopSource.Dispose()
	stopTask := t.stopHostedServices(stopSource.Token())
	if stopTask == nil {
		if t._logger != nil {
			t._logger.Error("hosted service shutdown returned a nil task")
		}
		stopSource.Cancel()
		t.finishShutdown()
		return
	}

	done := make(chan struct{})
	threading.RunTask(func(...any) {
		defer func() {
			if recovered := recover(); recovered != nil {
				t.recordShutdownError(fmt.Errorf("hosted service shutdown panicked: %v", recovered))
				t.reportError(fmt.Errorf("hosted service shutdown panicked: %v", recovered))
			}
			close(done)
		}()
		stopTask.Wait()
	}, nil)

	select {
	case <-done:
		stopSource.Cancel()
		if err := t._executor.LastError(); err != nil {
			if t.recordShutdownError(err) && t._logger != nil {
				t._logger.Error("hosted service shutdown failed: %v", err)
			}
		}
		t.finishShutdown()
	case <-timer.C:
		stopSource.Cancel()
		err := fmt.Errorf("hosted service shutdown timed out after %s", timeout)
		t.recordShutdownError(err)
		if t._logger != nil {
			t._logger.Warning("%v", err)
		}
		threading.RunTask(func(...any) {
			<-done
			if stopErr := t._executor.LastError(); stopErr != nil {
				if t.recordShutdownError(stopErr) && t._logger != nil {
					t._logger.Error("hosted service shutdown failed: %v", stopErr)
				}
			}
			t.finishShutdown()
		}, nil)
	}
}

func (t *Host) finishTimedOutStartup(startupDone <-chan struct{}) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err := fmt.Errorf("host shutdown after startup timeout panicked: %v", recovered)
			t.recordShutdownError(err)
			t.reportError(err)
		}
		t.finishShutdown()
	}()

	<-startupDone

	stopSource := threading.NewCancellationTokenSource()
	defer stopSource.Dispose()
	stopTask := t.stopHostedServices(stopSource.Token())
	if stopTask != nil {
		stopTask.Wait()
	}
	stopSource.Cancel()
	if stopErr := t._executor.LastError(); stopErr != nil {
		if t.recordShutdownError(stopErr) && t._logger != nil {
			t._logger.Error("hosted service shutdown failed: %v", stopErr)
		}
	}
}

func (t *Host) stopHostedServices(token *threading.CancellationToken) (task threading.Task) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err := fmt.Errorf("hosted service shutdown panicked: %v", recovered)
			t.recordShutdownError(err)
			t.reportError(err)
			task = nil
		}
	}()
	return t._hostLifetime.StopAsync(token)
}

func (t *Host) finishShutdown() {
	t._finalizeOnce.Do(func() {
		defer close(t._stopped)
		defer func() {
			if recovered := recover(); recovered != nil {
				err := fmt.Errorf("host shutdown finalization panicked: %v", recovered)
				t.recordShutdownError(err)
				t.reportErrorSafely(err)
			}
		}()

		t.notifyStopped()
		t.logTermination()
		t.disposeServiceProvider()
		t.disposeConfiguration()
	})
}

// notifyStopped 在容器释放前发布 stopped 信号，使订阅者仍可访问宿主服务与配置。
func (t *Host) notifyStopped() {
	defer func() {
		if recovered := recover(); recovered != nil {
			err := fmt.Errorf("application stopped notification panicked: %v", recovered)
			t.recordShutdownError(err)
			t.reportErrorSafely(err)
		}
	}()
	if t._appLifeTime != nil {
		t._appLifeTime.NotifyStopped()
	}
}

// logTermination 必须在 Provider 释放前执行，避免自定义可释放 logger 已关闭后继续写入。
func (t *Host) logTermination() {
	if t._logger == nil {
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			t.recordShutdownError(fmt.Errorf("host termination log panicked: %v", recovered))
		}
	}()
	t._logger.Information("hosting terminated")
}

// disposeServiceProvider 隔离容器释放异常，确保最终配置仍会继续释放。
func (t *Host) disposeServiceProvider() {
	defer func() {
		if recovered := recover(); recovered != nil {
			err := fmt.Errorf("host service provider disposal panicked: %v", recovered)
			t.recordShutdownError(err)
			t.reportErrorSafely(err)
		}
	}()
	if disposer, ok := t._provider.(core.IDisposable); ok {
		disposer.Dispose()
	}
}

// disposeConfiguration 释放宿主持有的最终配置；仅在配置实现 core.IDisposable 时执行。
func (t *Host) disposeConfiguration() {
	defer func() {
		if recovered := recover(); recovered != nil {
			err := fmt.Errorf("host configuration disposal panicked: %v", recovered)
			t.recordShutdownError(err)
			t.reportErrorSafely(err)
		}
	}()
	if disposer, ok := t._configuration.(core.IDisposable); ok {
		disposer.Dispose()
	}
}

func (t *Host) failStartup(err error, finishStartup func()) error {
	if err == nil {
		err = fmt.Errorf("host startup failed")
	}
	t.recordShutdownError(err)
	t.reportError(err)
	t.stopApplication()
	finishStartup()
	t.beginShutdown()
	<-t._attemptDone
	shutdownErr := t.shutdownError()
	if shutdownErr == nil || shutdownErr.Error() == err.Error() {
		return err
	}
	return errors.Join(err, shutdownErr)
}

func (t *Host) stopApplication() {
	if t._appLifeTime != nil {
		t._appLifeTime.StopApplication()
	}
}

func (t *Host) isStopping() bool {
	t._lifecycleMu.Lock()
	defer t._lifecycleMu.Unlock()
	return t._stopping
}

func (t *Host) recordShutdownError(err error) bool {
	if err == nil {
		return false
	}
	t._shutdownMu.Lock()
	recorded := t._shutdownErr == nil
	if t._shutdownErr == nil {
		t._shutdownErr = err
	}
	t._shutdownMu.Unlock()
	return recorded
}

func (t *Host) shutdownError() error {
	t._shutdownMu.Lock()
	defer t._shutdownMu.Unlock()
	return t._shutdownErr
}

func (t *Host) waitForShutdownAttempt(cancellationToken *threading.CancellationToken) error {
	if cancellationToken == nil {
		<-t._attemptDone
		return t.shutdownError()
	}
	select {
	case <-t._attemptDone:
		return t.shutdownError()
	case <-cancellationToken.Done():
		return fmt.Errorf("host stop wait was canceled")
	}
}

func (t *Host) reportError(err error) {
	if err != nil && t._logger != nil {
		t._logger.Error("%v", err)
	}
}

// reportErrorSafely 用于 Provider 释放后的错误记录；logger 可能已经失效，日志失败不应中断清理。
func (t *Host) reportErrorSafely(err error) {
	if err == nil || t._logger == nil {
		return
	}
	defer func() {
		_ = recover()
	}()
	t._logger.Error("%v", err)
}

func taskFailureError(task threading.Task) error {
	if withError, ok := task.(interface{ Error() error }); ok {
		return withError.Error()
	}
	return nil
}
