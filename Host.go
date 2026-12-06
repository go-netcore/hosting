// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package hosting

import (
	"fmt"
	"os"
	"syscall"
	"time"
)
import (
	"github.com/go-netcore/abs/hosting"
	"github.com/go-netcore/configuration"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/IO"
	"github.com/go-netcore/core/logging"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/hosting/internal"
)

type Host struct {
	_appLifeTime    	*internal.ApplicationLifetime
	_hostLifetime   	hosting.IHostLifetime
	_configuration  	configuration.IConfiguration
	_options        	*HostOptions
	_settings			internal.DefaultAppSettings
	_provider			core.IServiceProvider
	_logger				logging.ILogger
}

func (t *Host) Ctor() {
	t._appLifeTime = core.New[*internal.ApplicationLifetime]()
}

func (t *Host) Ctor_(p core.IServiceProvider, c configuration.IConfiguration, o *HostOptions, l logging.ILogger) {
	t.Ctor()
	t._hostLifetime = core.New[*HostLifetime](core.New[*HostedServiceExecutor](ginject.GetServices[hosting.IHostedService](p)), t._appLifeTime)
	t._configuration = c
	t._provider = p
	t._options = o
	t._logger = l
}

func (t *Host) initialize() {
	t._settings = ginject.GetRequiredService[internal.DefaultAppSettings](t._provider)
}

func (t *Host) Services() core.IServiceProvider {
	return t._provider
}

func (t *Host) startAsync(cancellationToken *threading.CancellationToken) threading.Task {
	token := threading.CreateLinkedTokenSource(cancellationToken, t._appLifeTime.ApplicationStarted()).Token()
	t1 := t._hostLifetime.WaitForStartAsync(token).ContinueWith(func(states ...any) {
		t._appLifeTime.NotifyStarted()
		time.Sleep(time.Millisecond * 10)
	}).ContinueWith(func(states ...any) {
		__logf("%c[1;40;32m%s%c[0m", 0x1b, "now started", 0x1b)
	})

	return threading.WhenAllTask(t1, t.WaitForShutdownAsync(threading.CreateLinkedTokenSource(cancellationToken).Token()))
}

func (t *Host) StopAsync(cancellationToken *threading.CancellationToken) threading.Task {
	return threading.RunTask(func(states ...any) {
		t._appLifeTime.StopApplication()
	}, cancellationToken)
}

func (t *Host) Run() {
	t.RunAsync(core.New[*threading.CancellationTokenSource]().Token()).Wait()
}

func (t *Host) RunAsync(cancellationToken *threading.CancellationToken) threading.Task {
	env := ginject.GetRequiredService[IHostEnvironment](t._provider)
	__logf("%c[1;40;32m%s%c[0m %s", 0x1b, "hosting environment:", 0x1b, env.EnvironmentName().Get())
	return t.startAsync(cancellationToken)
}

func (t *Host) WaitForShutdownAsync(cancellationToken *threading.CancellationToken) threading.Task {
	return threading.RunTask(func(states ...any) {
		t._appLifeTime.ApplicationStopping().Register(func(states []any) {
			t._appLifeTime.NotifyStopped()
			t._hostLifetime.StopAsync(t._appLifeTime.ApplicationStopped())
		}, t._appLifeTime)
		t._appLifeTime.ApplicationStopped().Register(func(states []any) {
			__logf("%c[1;40;31m%s%c[0m", 0x1b, "hosting terminated", 0x1b)
		})
		IO.SignalMonitor(func(signal os.Signal, h *Host) {
			switch signal {
			case syscall.SIGHUP, syscall.SIGINT, syscall.SIGKILL, syscall.SIGTERM, syscall.SIGQUIT:
				fmt.Println()
				__logf("waiting for shutdown...")
				h.StopAsync(nil)
			}
		}, cancellationToken, time.Second * 5, t)
	}, cancellationToken)
}
