# GO-NETCORE 通用应用主机

[![Go Reference](https://pkg.go.dev/badge/github.com/go-netcore/hosting.svg)](https://pkg.go.dev/github.com/go-netcore/hosting)
[![Go 1.21+](https://img.shields.io/badge/Go-1.21%2B-00ADD8?logo=go&style=flat-square)](https://go.dev/dl/)
[![Apache-2.0 License](https://img.shields.io/badge/license-Apache--2.0-blue.svg?style=flat-square)](LICENSE)
[![Latest Tag](https://img.shields.io/github/v/tag/go-netcore/hosting.svg?style=flat-square)](https://github.com/go-netcore/hosting/tags)

<div align="left">

中文 | [English](README_EN.md)

</div>

`hosting` 为 GO-NETCORE 提供通用应用主机。它负责构建依赖注入容器、按注册顺序启动 `IHostedService`、发布 started/stopping/stopped 生命周期信号、响应外部取消与操作系统信号，并在停止时逆序关闭服务、释放根服务提供器。

本模块不监听 TCP、不实现 HTTP 服务器或 Web 请求管线，也不提供命令行解析、环境变量配置源、配置验证和进程自动重启。`ghost`、`banality` 等宿主和协议模块在这些契约之上扩展具体服务器能力。

## 使用要求

- Go 1.21 或更高版本。
- `github.com/go-netcore/abs v1.0.8` 或兼容版本。
- `github.com/go-netcore/core v1.0.8` 或兼容版本。
- `github.com/go-netcore/configuration v1.0.6` 或兼容版本。
- `github.com/go-netcore/ginject v1.0.8` 或兼容版本。
- `github.com/go-netcore/options v1.0.9` 或兼容版本。

## 安装

```bash
go get github.com/go-netcore/hosting@latest
```

## 快速开始

下面的程序注册一个托管服务，异步启动主机后立即请求停止，并等待启动、停止和根容器释放全部完成：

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

`RunAsync` 返回主机运行任务；需要最终错误时应检查该任务，而不是使用会丢弃错误的阻塞式 `Run`。

## 主要能力

- `CreateDefaultBuilder` 创建默认环境和配置：环境名 `development`、内容根为当前工作目录、应用名取自目录名。
- 非生产环境尝试加载可选的 `app.dev.json`；`production` 环境尝试加载可选的 `app.json`。文件不存在时静默跳过，不注册配置源，也不产生错误日志。
- `ConfigureAppConfiguration` 可追加配置源，`ConfigureServices` 注册应用依赖，`ConfigureLogging` 配置主机日志。
- `Build` 以 `IHostBuilderContext` 中的配置和环境为准：若回调通过 `IHostBuilderContext.Configuration().Set()` 替换配置，替换实例会成为最终 Host 配置并同步到 `HostOptions` 与依赖注入；否则，配置回调替换环境后，会按最终环境重选默认配置文件和基准目录。
- `UseEnvironment` 和 `UseContentRoot` 设置环境与配置基准目录；环境比较不区分大小写。
- `AddHostedService` 将 `IHostedService` 实现注册为单例。
- 托管服务按注册顺序串行启动，任一启动失败会阻止后续服务启动并触发主机关停。
- 已成功启动的服务按逆序停止；单个服务停止失败不会阻止其他服务获得停止机会。
- `IApplicationLifetime` 提供独立的 started、stopping、stopped 取消 token。
- `RunAsync` 可响应调用方取消、显式 `StopAsync`、后台服务失败和操作系统停止信号。
- `HostOptions.ShutdownTimeout` 默认 5 秒，限制关闭流程等待启动收尾和托管服务停止的时间；超时后只记录错误并结束本次等待，实际清理仍会等待未完成任务结束。

## 生命周期与并发

`RunAsync` 依次等待每个 `StartAsync` 任务成功完成，然后发出 started 信号。只有成功启动的服务才会被停止。关闭过程将 stopping token 置为取消，按逆序调用并等待 `StopAsync`，随后先发出 stopped 信号并在宿主 logger 仍有效时输出 `hosting terminated`，最后关闭根服务提供器；若最终配置实现 `core.IDisposable`，宿主再调用其 `Dispose()`。stopped 订阅者在发出信号时仍可访问宿主服务与配置。

最终配置以实例方式注册到容器，避免服务容器在释放时重复调用其 `Dispose()`；若最终配置实现 `core.IDisposable`，宿主负责在根服务提供器释放后调用其 `Dispose()`，以停止配置 watcher 和重载 worker。构建期间被替换的配置由构建器保留到 Build 提交后再释放；若 Build 因 panic 失败，构建器会按根服务提供器、配置的逆序释放已创建资源，并隔离清理异常以保留原始 panic。配置实现应使用身份稳定的指针类型，且不应再由调用方重复释放。

`IHostedService.StartAsync` 和 `StopAsync` 必须返回非 nil 任务。`nil` 任务、panic、失败任务或意外取消都会记录为生命周期错误；失败任务会使用 `%w` 保留原始错误链，可通过 `errors.Is`/`errors.As` 检查。`BackgroundService` 的 `ExecuteAsync` 应返回长期运行任务；`StopAsync` 会取消它传入的专属 token 并等待任务结束，因此实现必须观察该 token。若 `ExecuteAsync` 在停止过程中返回错误，该错误会作为停止任务错误传播，并由宿主记录为关闭失败。

配置回调直接通过 `Add` 注册且未显式设置 `BasePath` 的配置源，在回调更换环境或 ContentRoot 且 Build 使用回调构建器生成配置时，会绑定到最终 ContentRoot；显式设置的 `BasePath` 不会被覆盖。若回调通过 `IHostBuilderContext.Configuration().Set()` 替换最终配置，则替换实例自行负责其配置源和基准路径。

`StopAsync` 是幂等的，也可在 `RunAsync` 之前调用。它等待当前关闭流程；调用方取消 token 或在 `ShutdownTimeout` 内流程未结束时，本次等待会提前返回。超时会记录错误，但未完成的启动收尾与停止任务仍会继续，根容器只会在未完成的停止任务真正返回后释放，以避免资源被提前关闭。

构建器只能构建一次，主机只能运行一次。生命周期转换和容器释放有同步保护；托管服务启停顺序是串行的，但单个服务可以自行创建 goroutine。构建和启动前应完成服务、配置和环境注册。

## 当前限制

- 不提供网络监听、HTTP 管线、命令行解析、环境变量配置源、配置验证或进程重启。
- `Run` 阻塞但丢弃最终错误；需要错误结果时使用 `RunAsync`。
- 自定义 `IHostLifetime` 必须遵守 `github.com/go-netcore/abs/hosting` 的契约。
- 关闭超时不会强制终止不响应 token 的托管服务，也不会提前释放根容器。
- 服务提供器只释放容器拥有的资源；通过 `AddsSingletonByInstance` 注入的外部服务仍由调用方管理。最终宿主配置及构建期间被替换的配置由构建器/宿主管理，若实现 `core.IDisposable`，其 `Dispose()` 会在构建回滚或关闭阶段调用；构建完成后的 `HostBuilderContext.Configuration().Set()` 不参与该生命周期管理。

## 文档

- [API 参考](https://pkg.go.dev/github.com/go-netcore/hosting)
- [指南](https://doc.go-netcore.net/cn/hosting)
- [源码仓库](https://github.com/go-netcore/hosting)

## 许可证

本项目使用 [Apache License 2.0](LICENSE)。
