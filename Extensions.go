// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package hosting

import (
	"github.com/go-netcore/abs/hosting"
	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
)

// AddHostedService register the Host requires running background
// services into the dependency injection container.
func AddHostedService[TService hosting.IHostedService](services ginject.IServiceCollection) {
	if services == nil {
		panic("the service collection cannot be nil")
	}
	ginject.AddSingleton[hosting.IHostedService, TService](services)
}

// CreateDefaultBuilder return an instance of IHostBuilder.
func CreateDefaultBuilder() IHostBuilder {
	return core.New[*HostBuilder]()
}
