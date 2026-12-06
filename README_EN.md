# GO-NETCORE Application Host

[![Go Reference](https://pkg.go.dev/badge/github.com/go-netcore/hosting.svg)](https://pkg.go.dev/github.com/go-netcore/hosting)
[![Go 1.21+](https://img.shields.io/badge/Go-1.21%2B-00ADD8?logo=go&style=flat-square)](https://go.dev/dl/)
[![Apache-2.0 License](https://img.shields.io/badge/license-Apache--2.0-blue.svg?style=flat-square)](LICENSE)
[![Latest Tag](https://img.shields.io/github/v/tag/go-netcore/hosting.svg?style=flat-square)](https://github.com/go-netcore/hosting/tags)

<div align="left">

[中文](README.md) | English

</div>

`hosting` provides a general-purpose application host for GO-NETCORE. It builds the dependency-injection container, starts `IHostedService` instances in registration order, publishes started/stopping/stopped lifecycle signals, responds to caller cancellation and operating-system signals, and finally stops services in reverse order and disposes the root service provider.

The module does not listen on TCP, implement an HTTP server or web request pipeline, or provide command-line parsing, environment-variable configuration sources, configuration validation, or automatic process restart. Host and protocol modules such as `ghost` and `banality` extend these contracts with concrete server capabilities.

## Requirements

- Go 1.21 or later.
- `github.com/go-netcore/abs v1.0.2` or a compatible version.
- `github.com/go-netcore/core v1.0.2` or a compatible version.
- `github.com/go-netcore/configuration v1.0.1` or a compatible version.
- `github.com/go-netcore/ginject v1.0.1` or a compatible version.
- `github.com/go-netcore/options v1.0.1` or a compatible version.

## Installation

```bash
go get github.com/go-netcore/hosting@latest
```

## Quick Start

The program below registers a hosted service, starts the host asynchronously, immediately requests shutdown, and waits for startup, shutdown, and root-container disposal to finish:

```go
package main

import (
	"fmt"

	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/hosting"
)

type Worker struct{}

func (*Worker) StartAsync(*threading.CancellationToken) threading.Task {
	return threading.CompletedTask()
}

func (*Worker) StopAsync(*threading.CancellationToken) threading.Task {
	return threading.CompletedTask()
}

func main() {
	builder := hosting.CreateDefaultBuilder()
	builder.ConfigureServices(func(_ hosting.IHostBuilderContext, services ginject.IServiceCollection) {
		hosting.AddHostedService[*Worker](services)
	})

	host := builder.Build()
	runTask := host.RunAsync(nil)
	host.StopAsync(nil).Wait()
	runTask.Wait()

	fmt.Println("host stopped")
}
```

`RunAsync` returns the host run task. Inspect that task when the final error is needed instead of using the blocking `Run`, which discards it.

## Capabilities

- `CreateDefaultBuilder` creates the default environment and configuration: environment `development`, content root set to the current working directory, and application name taken from that directory.
- Non-production environments attempt to load optional `app.dev.json`; the `production` environment attempts to load optional `app.json`.
- `ConfigureAppConfiguration` adds configuration sources, `ConfigureServices` registers application dependencies, and `ConfigureLogging` configures host logging.
- `UseEnvironment` and `UseContentRoot` select the environment and configuration base directory; environment comparison is case-insensitive.
- `AddHostedService` registers an `IHostedService` implementation as a singleton.
- Hosted services start serially in registration order. A startup failure prevents later services from starting and begins host shutdown.
- Successfully started services stop in reverse order. A stop failure does not prevent other services from receiving their stop call.
- `IApplicationLifetime` exposes independent started, stopping, and stopped cancellation tokens.
- `RunAsync` responds to caller cancellation, explicit `StopAsync`, background-service failure, and operating-system stop signals.
- Shutdown phases are bounded by `HostOptions.ShutdownTimeout`, which defaults to five seconds.

## Lifecycle and Concurrency

`RunAsync` waits for every `StartAsync` task to complete successfully before publishing the started signal. Only successfully started services are stopped. Shutdown cancels the stopping token, calls and waits for `StopAsync` in reverse order, closes the root service provider, and finally publishes the stopped signal.

`IHostedService.StartAsync` and `StopAsync` must return non-nil tasks. A nil task, panic, failed task, or unexpected cancellation is recorded as a lifecycle error. `BackgroundService.ExecuteAsync` should return a long-running task; `StopAsync` cancels its dedicated token and waits for that task, so implementations must observe the token.

`StopAsync` is idempotent and may be called before `RunAsync`. It waits for the current shutdown attempt. If work does not finish within `ShutdownTimeout`, the timeout is recorded and the wait is canceled, but the root container is disposed only after outstanding stop work actually returns, preventing premature resource closure.

A builder can build exactly one host, and a host can run once. Lifecycle transitions and container disposal are synchronized. Hosted-service start and stop calls are serial, although individual services may create their own goroutines. Complete service, configuration, and environment registration before building and starting.

## Current Limitations

- No network listener, HTTP pipeline, command-line parser, environment-variable provider, configuration validation, or process restart is provided.
- `Run` blocks but discards the final error; use `RunAsync` when the result is required.
- A custom `IHostLifetime` must satisfy the contracts in `github.com/go-netcore/abs/hosting`.
- A shutdown timeout does not forcibly terminate a hosted service that ignores its token and does not dispose the root container early.
- The service provider disposes resources owned by the container; externally created instances injected by the caller remain the caller's responsibility.

## Documentation

- [API reference](https://pkg.go.dev/github.com/go-netcore/hosting)
- [Guide](https://doc.go-netcore.net/en/hosting)
- [Source repository](https://github.com/go-netcore/hosting)

## License

This project is licensed under the [Apache License 2.0](LICENSE).
