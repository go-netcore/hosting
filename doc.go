// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

// Package hosting implements a host for hosting local services.
//
// The package implements the host and related components, get
// instance of IHostBuilder by CreateDefaultBuilder to building
// the host for hosting services, the host service must be
// implementation of the IHostedService, for example:
//
//		// declare a local service
//		type ExampleHostService struct {}
//
//		func (t *ExampleHostService) Ctor() {}
//
//		func (t *ExampleHostService) StartAsync(*task.CancellationToken) task.Task {
//		    return nil
//		}
//
//		func (t *ExampleHostService) StopAsync(*task.CancellationToken) task.Task {
//		    return nil
//		}
//
//		// create and run Host
//		builder := hosting.CreateDefaultBuilder()
//		// configure DI, configuration and logger
//		builder.ConfigureServices(func(ctx hosting.IHostBuilderContext, services ginject.IServiceCollection) {
//		    // register Host services, must be implementation of IHostService
//		    hosting.AddHostedService[*ExampleHostService](services)
//		}).ConfigureAppConfiguration(func(ctx hosting.IHostBuilderContext, cfg configuration.IConfigurationBuilder) {
//		    // add your configuration file
//		    cfg.AddYamlFile("setting.yaml", false, false)
//		}).ConfigureLogging(func(options *logging.Options) {
//		    options.SetLevel(logging.Information, true)
//		    options.SetLevel(logging.Warning, true)
//		    options.SetLevel(logging.Debug, false)
//		})
//		// build the Host
//		h := builder.Build()
//		// run and blocking thread
//		h.Run()
//
// # Core Object
//
// IHostBuilder,
// HostBuilder,
// Host,
// IHostBuilderContext,
// IHostEnvironment
package hosting
// @ Create by 18lii 2023-1-19

import _ "unsafe"

//go:nosplit
//go:linkname __logf github.com/go-netcore/core/logging.__log_framework
func __logf(format string, args ...any)