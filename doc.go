// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

// Package hosting implements a general-purpose application host for
// GO-NETCORE.
//
// A host owns a dependency-injection service provider, starts and stops
// registered IHostedService instances, publishes application lifecycle
// cancellation signals, and disposes the root provider during shutdown. This
// module does not listen on TCP, implement an HTTP server, or define a web
// hosting pipeline; protocol and web-host modules build on these contracts.
//
// CreateDefaultBuilder returns an IHostBuilder. Configure services,
// configuration, environment, and logging before calling Build. A builder can
// build exactly one host, and a host can run once.
//
// # Requirements
//
// Go 1.21 or later, github.com/go-netcore/abs v1.0.8 or a compatible version,
// github.com/go-netcore/core v1.0.8 or a compatible version,
// github.com/go-netcore/configuration v1.0.6 or a compatible version,
// github.com/go-netcore/ginject v1.0.8 or a compatible version, and
// github.com/go-netcore/options v1.0.9 or a compatible version are required.
//
// # Usage
//
//	type Worker struct{}
//
//	func (w *Worker) StartAsync(*threading.CancellationToken) threading.Task {
//		return threading.CompletedTask()
//	}
//
//	func (w *Worker) StopAsync(*threading.CancellationToken) threading.Task {
//		return threading.CompletedTask()
//	}
//
//	builder := hosting.CreateDefaultBuilder()
//	builder.ConfigureServices(func(_ hosting.IHostBuilderContext, services ginject.IServiceCollection) {
//		hosting.AddHostedService[*Worker](services)
//	})
//	host := builder.Build()
//	host.Run()
//
// CreateDefaultBuilder initializes the environment name to development, the
// content root to the current working directory, and the application name to
// the base name of that directory. Build attempts to load app.dev.json for
// non-production environments or app.json when the environment is production;
// either file may be absent. Additional configuration is supplied through
// ConfigureAppConfiguration.
//
// IHostBuilderContext is authoritative while Build runs. Replacing its
// Configuration before Build completes makes that instance the final host
// configuration, and the replacement controls its own sources and base paths.
// Otherwise, replacing HostingEnvironment during a configuration callback
// reselects the default configuration file and base path from the replacement
// environment. Changes made by either callback stage are synchronized to
// HostOptions and dependency injection before the host is constructed.
//
// # Lifecycle
//
// Run and RunAsync start hosted services sequentially in registration order and
// wait for each StartAsync task to complete successfully. The host then marks
// ApplicationStarted, waits for StopApplication, an external cancellation, or
// an operating-system signal, and stops successfully started services in
// reverse order. It then marks ApplicationStopped while the root provider and
// configuration are still available, writes the termination log while the host
// logger is still available, and finally closes the root provider and disposes
// the final configuration when it implements core.IDisposable.
//
// Run blocks and discards the final task error. Use RunAsync when the caller
// needs the error. StopAsync is idempotent and may be called before Run; it
// requests application shutdown and waits for the current shutdown attempt
// unless the caller cancels that wait. ShutdownTimeout defaults to five seconds
// and bounds how long shutdown waits for startup finalization and hosted-service
// stop work. When the wait times out, an error is recorded and the wait returns,
// while cleanup still waits for unfinished work to finish before provider
// disposal.
//
// Hosted services must return non-nil tasks. A nil task, panic, failed task, or
// canceled task is reported as a lifecycle error. Failed tasks wrap their
// original error with %w so callers can inspect it with errors.Is and errors.As.
// Services not started successfully are not stopped. During shutdown every
// successfully started service is offered StopAsync even if an earlier service
// fails to stop.
//
// BackgroundService is an optional base type. Override ExecuteAsync to return a
// long-running task. If that task completes or fails before host shutdown, the
// host records the failure and starts the stopping sequence. StopAsync cancels
// the base type's token and waits for ExecuteAsync to finish; the implementation
// must observe that token to shut down promptly. An error returned while
// stopping is propagated as the stop task error and recorded as a shutdown
// failure by the host. A directly added configuration source without an
// explicit BasePath follows the final ContentRoot when Build creates the
// configuration from the callback builder and a callback replaces the
// environment or ContentRoot. If the callback replaces the configuration through
// IHostBuilderContext.Configuration().Set(), the replacement owns its sources
// and base paths.
//
// # Concurrency and ownership
//
// Configure the builder before serving or starting the host. Build and Run are
// one-shot operations. Host lifecycle transitions and provider disposal are
// synchronized and idempotent. Hosted-service ordering is serial, but individual
// services may create their own goroutines. The host closes the root service
// provider and releases resources owned by the container. The final host
// configuration is registered as an instance; when it implements
// core.IDisposable, the host disposes it after closing the root provider.
// Configurations replaced during Build are owned by the builder and disposed
// when Build commits. If Build panics, the builder rolls back the created
// provider and configurations in reverse ownership order while isolating
// cleanup failures so the original panic is preserved. Configuration
// implementations should use stable pointer identity, and other externally
// owned instances remain the caller's responsibility.
//
// # Current limitations
//
// The module provides no network listener, HTTP pipeline, command-line parser,
// environment-variable provider, configuration validation, or automatic
// process restart. Run does not expose its final error. A custom IHostLifetime
// must satisfy the contracts in github.com/go-netcore/abs/hosting.
//
// # Core Objects
//
//	IHostBuilder
//	HostBuilder
//	Host
//	HostedServiceExecutor
//	BackgroundService
//	IHostEnvironment
package hosting
