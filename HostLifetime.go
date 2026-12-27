// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package hosting

import (
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/hosting/internal"
)

type HostLifetime struct {
	_executor *HostedServiceExecutor
	_lifetime *internal.ApplicationLifetime
}

func (t *HostLifetime) Ctor() {}

func (t *HostLifetime) Ctor_(executor *HostedServiceExecutor, lifetime *internal.ApplicationLifetime) {
	if executor == nil {
		panic("hosted service executor cannot be nil")
	}
	if lifetime == nil {
		panic("application lifetime cannot be nil")
	}
	t._executor = executor
	t._lifetime = lifetime
}

func (t *HostLifetime) WaitForStartAsync(cancellationToken *threading.CancellationToken) threading.Task {
	return t._executor.StartAsync(cancellationToken)
}

func (t *HostLifetime) StopAsync(cancellationToken *threading.CancellationToken) threading.Task {
	return t._executor.StopAsync(cancellationToken)
}

func (t *HostLifetime) LastError() error {
	if t._executor == nil {
		return nil
	}
	return t._executor.LastError()
}
