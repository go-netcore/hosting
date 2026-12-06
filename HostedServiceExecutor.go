// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package hosting

import (
	"github.com/go-netcore/abs/hosting"
	"github.com/go-netcore/core/threading"
)

type HostedServiceExecutor struct {
	_services	[]hosting.IHostedService
	_executed	bool
}

func (t *HostedServiceExecutor) Ctor() {}

func (t *HostedServiceExecutor) Ctor_(services []hosting.IHostedService) {
	t.Ctor()
	t._services = services
}

func (t *HostedServiceExecutor) StartAsync(cancellationToken *threading.CancellationToken) threading.Task {
	return t.ExecuteAsync(func(service hosting.IHostedService) threading.Task {
		return service.StartAsync(threading.CreateLinkedTokenSource(cancellationToken).Token())
	}, cancellationToken)
}

func (t *HostedServiceExecutor) StopAsync(cancellationToken *threading.CancellationToken) threading.Task {
	return t.ExecuteAsync(func(service hosting.IHostedService) threading.Task {
		return service.StopAsync(cancellationToken)
	}, cancellationToken)
}

func (t *HostedServiceExecutor) ExecuteAsync(cb func(hosting.IHostedService) threading.Task, cancellationToken *threading.CancellationToken) threading.Task {
	errors := make([]any, 0)
	return threading.RunTaskA1(func(c func(hosting.IHostedService) threading.Task) {
		tss := make([]threading.Task, 0)
		for _, service := range t._services {
			ts := threading.RunTaskA2(func(s hosting.IHostedService, callback func(hosting.IHostedService) threading.Task) {
				defer func() {
					if err := recover(); err != nil {
						errors = append(errors, err)
					}
				}()
				callback(s).Wait()
			}, nil, service, c)
			tss = append(tss, ts)
		}

		threading.WhenAllTask(tss...)
		if len(errors) > 0 {
			panic(errors)
		}
	}, cancellationToken, cb)
}
