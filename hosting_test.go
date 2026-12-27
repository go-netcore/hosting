// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package hosting

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	absConfiguration "github.com/go-netcore/abs/configuration"
	absHosting "github.com/go-netcore/abs/hosting"
	"github.com/go-netcore/configuration"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/logging"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
)

const testTimeout = 5 * time.Second

type lifecycleState struct {
	locker  sync.Mutex
	events  []string
	started chan struct{}
	once    sync.Once
}

func newLifecycleState() *lifecycleState {
	return &lifecycleState{started: make(chan struct{})}
}

func (t *lifecycleState) record(event string) {
	t.locker.Lock()
	t.events = append(t.events, event)
	t.locker.Unlock()
	if strings.HasSuffix(event, "-start") {
		t.once.Do(func() { close(t.started) })
	}
}

func (t *lifecycleState) snapshot() []string {
	t.locker.Lock()
	defer t.locker.Unlock()
	return append([]string(nil), t.events...)
}

type firstHostedService struct {
	state *lifecycleState
}

func (t *firstHostedService) Ctor_(state *lifecycleState) { t.state = state }

func (t *firstHostedService) StartAsync(*threading.CancellationToken) threading.Task {
	t.state.record("first-start")
	return threading.CompletedTask()
}

func (t *firstHostedService) StopAsync(*threading.CancellationToken) threading.Task {
	t.state.record("first-stop")
	return threading.CompletedTask()
}

type secondHostedService struct {
	state *lifecycleState
}

func (t *secondHostedService) Ctor_(state *lifecycleState) { t.state = state }

func (t *secondHostedService) StartAsync(*threading.CancellationToken) threading.Task {
	t.state.record("second-start")
	return threading.CompletedTask()
}

func (t *secondHostedService) StopAsync(*threading.CancellationToken) threading.Task {
	t.state.record("second-stop")
	return threading.CompletedTask()
}

type nilTaskHostedService struct{}

func (*nilTaskHostedService) StartAsync(*threading.CancellationToken) threading.Task { return nil }
func (*nilTaskHostedService) StopAsync(*threading.CancellationToken) threading.Task  { return nil }

type panicHostedService struct{}

func (*panicHostedService) StartAsync(*threading.CancellationToken) threading.Task {
	panic("startup panic")
}
func (*panicHostedService) StopAsync(*threading.CancellationToken) threading.Task {
	return threading.CompletedTask()
}

func silenceLogging(builder IHostBuilder) IHostBuilder {
	return builder.ConfigureLogging(func(options *logging.Options) {
		options.SetWriter(io.Discard)
	})
}

func waitTask(t *testing.T, task threading.Task) {
	t.Helper()
	if task == nil {
		t.Fatal("task is nil")
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		task.Wait()
	}()
	select {
	case <-done:
	case <-time.After(testTimeout):
		t.Fatal("task did not complete before timeout")
	}
}

func waitSignal(t *testing.T, signal <-chan struct{}, name string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(testTimeout):
		t.Fatalf("timed out waiting for %s", name)
	}
}

func TestHostingBuilderBuildsWithoutOptionalAppFile(t *testing.T) {
	contentRoot := t.TempDir()
	builder := silenceLogging(CreateDefaultBuilder().UseContentRoot(contentRoot))
	host := builder.Build()
	provider := host.Services()

	env := ginject.GetRequiredService[IHostEnvironment](provider)
	if env.ContentRootPath().Get() != contentRoot {
		t.Fatalf("ContentRootPath() = %q, want %q", env.ContentRootPath().Get(), contentRoot)
	}
	if !env.IsDevelopment() {
		t.Fatal("default environment must be development")
	}
	hostConfiguration := ginject.GetRequiredService[configuration.IConfiguration](provider)
	if hostConfiguration == nil {
		t.Fatal("configuration was not registered")
	}
	if hostConfiguration.Provider("app.dev.json") != nil {
		t.Fatal("missing optional app.dev.json must not be registered as a configuration source")
	}
	if ginject.GetRequiredService[*HostOptions](provider) == nil {
		t.Fatal("host options were not registered")
	}
	if ginject.GetRequiredService[IHostBuilderContext](provider) == nil {
		t.Fatal("host builder context was not registered")
	}
	if ginject.GetRequiredService[IApplicationLifetime](provider) == nil {
		t.Fatal("application lifetime was not registered")
	}
	if ginject.GetRequiredService[absHosting.IHostLifetime](provider) == nil {
		t.Fatal("host lifetime was not registered")
	}
	if ginject.GetRequiredService[logging.ILogger](provider) == nil {
		t.Fatal("logger was not registered")
	}
}

func TestHostingBuilderLoadsOptionalAppFile(t *testing.T) {
	contentRoot := t.TempDir()
	path := filepath.Join(contentRoot, "app.dev.json")
	if err := os.WriteFile(path, []byte(`{"value":"loaded"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(contentRoot)).Build()
	hostConfiguration := ginject.GetRequiredService[configuration.IConfiguration](host.Services())
	if hostConfiguration.Provider("app.dev.json") == nil {
		t.Fatal("existing optional app.dev.json was not registered")
	}
	if got := hostConfiguration.Get("value"); got != "loaded" {
		t.Fatalf("configuration value = %v, want loaded", got)
	}
}

func TestHostingBuilderUsesContextEnvironmentAsFinalInput(t *testing.T) {
	developmentRoot := t.TempDir()
	productionRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(developmentRoot, "app.dev.json"), []byte(`{"value":"development"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(productionRoot, "app.json"), []byte(`{"value":"production"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	builder := silenceLogging(CreateDefaultBuilder().UseContentRoot(developmentRoot)).(*HostBuilder)
	environment := core.New[*HostEnvironment]()
	environment.EnvironmentName().Set("production")
	environment.ContentRootPath().Set(productionRoot)
	environment.ApplicationName().Set("context-application")
	builder._context.HostingEnvironment().Set(environment)

	host := builder.Build()
	hostConfiguration := ginject.GetRequiredService[configuration.IConfiguration](host.Services())
	if got := hostConfiguration.Get("value"); got != "production" {
		t.Fatalf("configuration value = %v, want production", got)
	}
	if hostConfiguration.Provider("app.json") == nil {
		t.Fatal("context production environment did not select app.json")
	}
	if hostConfiguration.Provider("app.dev.json") != nil {
		t.Fatal("context production environment must not load app.dev.json")
	}

	resolvedEnvironment := ginject.GetRequiredService[IHostEnvironment](host.Services())
	if resolvedEnvironment.EnvironmentName().Get() != "production" {
		t.Fatalf("resolved environment = %q, want production", resolvedEnvironment.EnvironmentName().Get())
	}
	if resolvedEnvironment.ContentRootPath().Get() != productionRoot {
		t.Fatalf("resolved content root = %q, want %q", resolvedEnvironment.ContentRootPath().Get(), productionRoot)
	}
	if resolvedEnvironment.ApplicationName().Get() != "context-application" {
		t.Fatalf("resolved application name = %q, want context-application", resolvedEnvironment.ApplicationName().Get())
	}
	hostOptions := ginject.GetRequiredService[*HostOptions](host.Services())
	if hostOptions.Environment != "production" || hostOptions.ContentRootPath != productionRoot {
		t.Fatalf("host options = %#v, want production environment and context content root", hostOptions)
	}
}

func TestHostingBuilderUsesContextConfigurationAsFinalInput(t *testing.T) {
	contentRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(contentRoot, "app.dev.json"), []byte(`{invalid`), 0o600); err != nil {
		t.Fatal(err)
	}
	customBuilder := core.New[*configuration.Builder]()
	customBuilder.SetProperty("value", "context-configuration")
	customConfiguration := customBuilder.Build()

	builder := silenceLogging(CreateDefaultBuilder().UseContentRoot(contentRoot)).(*HostBuilder)
	builder._context.Configuration().Set(customConfiguration)

	host := builder.Build()
	hostConfiguration := ginject.GetRequiredService[configuration.IConfiguration](host.Services())
	if got := hostConfiguration.Get("value"); got != "context-configuration" {
		t.Fatalf("configuration value = %v, want context-configuration", got)
	}
	context := ginject.GetRequiredService[IHostBuilderContext](host.Services())
	if context.Configuration().Get() != customConfiguration {
		t.Fatal("final host did not retain the context configuration instance")
	}
}

func TestHostingBuilderUsesEnvironmentChangedByConfigurationCallback(t *testing.T) {
	developmentRoot := t.TempDir()
	productionRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(developmentRoot, "app.dev.json"), []byte(`{"value":"development"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(productionRoot, "app.json"), []byte(`{"value":"production"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(productionRoot, "override.json"), []byte(`{"value":"override"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	builder := silenceLogging(CreateDefaultBuilder().UseContentRoot(developmentRoot)).ConfigureAppConfiguration(func(ctx IHostBuilderContext, confBuilder configuration.IConfigurationBuilder) {
		environment := core.New[*HostEnvironment]()
		environment.EnvironmentName().Set("production")
		environment.ContentRootPath().Set(productionRoot)
		environment.ApplicationName().Set("callback-application")
		ctx.HostingEnvironment().Set(environment)
		confBuilder.AddJsonFile("override.json", false, false)
	})
	host := builder.Build()

	hostConfiguration := ginject.GetRequiredService[configuration.IConfiguration](host.Services())
	if got := hostConfiguration.Get("value"); got != "override" {
		t.Fatalf("configuration value = %v, want override", got)
	}
	if hostConfiguration.Provider("app.json") == nil || hostConfiguration.Provider("app.dev.json") != nil {
		t.Fatal("default configuration source was not rebuilt from the callback environment")
	}
	hostOptions := ginject.GetRequiredService[*HostOptions](host.Services())
	if hostOptions.Environment != "production" || hostOptions.ContentRootPath != productionRoot {
		t.Fatalf("host options = %#v, want callback environment values", hostOptions)
	}
}

type directConfigurationSource struct {
	absConfiguration.FileSource
}

func (t *directConfigurationSource) Ctor() {
	t.Path().Set("direct.json")
}

func (*directConfigurationSource) Build(absConfiguration.IConfigurationBuilder) absConfiguration.IConfigurationProvider {
	return &directConfigurationProvider{}
}

type directConfigurationProvider struct{}

func (*directConfigurationProvider) Name() string              { return "direct" }
func (*directConfigurationProvider) Type() string              { return "direct" }
func (*directConfigurationProvider) TryGet(string) (any, bool) { return nil, false }
func (*directConfigurationProvider) Set(string, string)        {}
func (*directConfigurationProvider) Data() core.Property[map[string]any] {
	return core.PropertyFactory(func() map[string]any { return nil }, func(map[string]any) {})
}
func (*directConfigurationProvider) GetSection(string) absConfiguration.IConfigurationSection {
	return nil
}
func (*directConfigurationProvider) Load()    {}
func (*directConfigurationProvider) Bind(any) {}

func TestHostingBuilderRebindsDirectSourceAfterEnvironmentReplacement(t *testing.T) {
	t.Run("unset base path follows final content root", func(t *testing.T) {
		initialRoot := t.TempDir()
		finalRoot := t.TempDir()
		source := core.New[*directConfigurationSource]()

		host := silenceLogging(CreateDefaultBuilder().UseContentRoot(initialRoot)).ConfigureAppConfiguration(func(ctx IHostBuilderContext, confBuilder configuration.IConfigurationBuilder) {
			environment := core.New[*HostEnvironment]()
			environment.EnvironmentName().Set("development")
			environment.ContentRootPath().Set(finalRoot)
			ctx.HostingEnvironment().Set(environment)
			confBuilder.Add(source)
		}).Build()
		defer host.StopAsync(nil).Wait()

		if got := source.BasePath().Get(); got != finalRoot {
			t.Fatalf("direct source base path = %q, want final content root %q", got, finalRoot)
		}
	})

	t.Run("explicit base path is preserved", func(t *testing.T) {
		initialRoot := t.TempDir()
		finalRoot := t.TempDir()
		explicitRoot := t.TempDir()
		source := core.New[*directConfigurationSource]()
		source.BasePath().Set(explicitRoot)

		host := silenceLogging(CreateDefaultBuilder().UseContentRoot(initialRoot)).ConfigureAppConfiguration(func(ctx IHostBuilderContext, confBuilder configuration.IConfigurationBuilder) {
			environment := core.New[*HostEnvironment]()
			environment.EnvironmentName().Set("development")
			environment.ContentRootPath().Set(finalRoot)
			ctx.HostingEnvironment().Set(environment)
			confBuilder.Add(source)
		}).Build()
		defer host.StopAsync(nil).Wait()

		if got := source.BasePath().Get(); got != explicitRoot {
			t.Fatalf("direct source explicit base path = %q, want %q", got, explicitRoot)
		}
	})
}

func TestHostingBuilderSynchronizesContextChangedByServiceCallback(t *testing.T) {
	contentRoot := t.TempDir()
	lateEnvironment := core.New[*HostEnvironment]()
	lateEnvironment.EnvironmentName().Set("staging")
	lateEnvironment.ContentRootPath().Set(contentRoot)
	lateEnvironment.ApplicationName().Set("service-application")
	lateConfigurationBuilder := core.New[*configuration.Builder]()
	lateConfigurationBuilder.SetProperty("value", "service-configuration")
	lateConfiguration := lateConfigurationBuilder.Build()

	builder := silenceLogging(CreateDefaultBuilder().UseContentRoot(contentRoot)).ConfigureServices(func(ctx IHostBuilderContext, _ ginject.IServiceCollection) {
		ctx.HostingEnvironment().Set(lateEnvironment)
		ctx.Configuration().Set(lateConfiguration)
	})
	host := builder.Build()

	resolvedEnvironment := ginject.GetRequiredService[IHostEnvironment](host.Services())
	if resolvedEnvironment.EnvironmentName().Get() != "staging" || resolvedEnvironment.ApplicationName().Get() != "service-application" {
		t.Fatalf("resolved environment = %q/%q, want staging/service-application", resolvedEnvironment.EnvironmentName().Get(), resolvedEnvironment.ApplicationName().Get())
	}
	hostConfiguration := ginject.GetRequiredService[configuration.IConfiguration](host.Services())
	if got := hostConfiguration.Get("value"); got != "service-configuration" {
		t.Fatalf("configuration value = %v, want service-configuration", got)
	}
	hostOptions := ginject.GetRequiredService[*HostOptions](host.Services())
	if hostOptions.Environment != "staging" || hostOptions.ContentRootPath != contentRoot {
		t.Fatalf("host options = %#v, want service callback environment values", hostOptions)
	}
}

func TestHostingBuilderRejectsSecondBuild(t *testing.T) {
	builder := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir()))
	builder.Build()
	defer func() {
		if recover() == nil {
			t.Fatal("second Build() did not panic")
		}
	}()
	builder.Build()
}

func TestHostingConfiguredLoggerReceivesLogs(t *testing.T) {
	var output bytes.Buffer
	builder := CreateDefaultBuilder().UseContentRoot(t.TempDir()).ConfigureLogging(func(options *logging.Options) {
		options.SetColor(false)
		options.SetLevel(logging.DEBUG)
		options.SetWriter(&output)
	})
	host := builder.Build()
	logger := ginject.GetRequiredService[logging.ILogger](host.Services())
	logger.Information("configured logger marker")
	if !strings.Contains(output.String(), "configured logger marker") {
		t.Fatalf("configured writer did not receive the log: %q", output.String())
	}
}

func TestHostingEnvironmentComparisonIsCaseInsensitive(t *testing.T) {
	env := core.New[*HostEnvironment]()
	env.EnvironmentName().Set("Development")
	if !env.IsDevelopment() {
		t.Fatal("IsDevelopment must compare environment names case-insensitively")
	}
	if !env.IsEnvironment("DEVELOPMENT") {
		t.Fatal("IsEnvironment must compare environment names case-insensitively")
	}
}

func TestHostingExecutorStartsInOrderAndStopsInReverse(t *testing.T) {
	state := newLifecycleState()
	executor := core.New[*HostedServiceExecutor]([]absHosting.IHostedService{
		&firstHostedService{state: state},
		&secondHostedService{state: state},
	})

	waitTask(t, executor.StartAsync(nil))
	waitTask(t, executor.StopAsync(nil))

	got := strings.Join(state.snapshot(), ",")
	want := "first-start,second-start,second-stop,first-stop"
	if got != want {
		t.Fatalf("lifecycle order = %q, want %q", got, want)
	}
}

func TestHostingExecutorReportsNilTaskAndPanic(t *testing.T) {
	t.Run("nil task", func(t *testing.T) {
		executor := core.New[*HostedServiceExecutor]([]absHosting.IHostedService{&nilTaskHostedService{}})
		task := executor.StartAsync(nil)
		waitTask(t, task)
		if !task.IsCanceled() {
			t.Fatal("startup with a nil task must cancel the executor task")
		}
		if executor.LastError() == nil || !strings.Contains(executor.LastError().Error(), "nil task") {
			t.Fatalf("unexpected last error: %v", executor.LastError())
		}
	})

	t.Run("panic", func(t *testing.T) {
		executor := core.New[*HostedServiceExecutor]([]absHosting.IHostedService{&panicHostedService{}})
		task := executor.StartAsync(nil)
		waitTask(t, task)
		if !task.IsCanceled() {
			t.Fatal("startup panic must cancel the executor task")
		}
		if executor.LastError() == nil || !strings.Contains(executor.LastError().Error(), "startup panic") {
			t.Fatalf("unexpected last error: %v", executor.LastError())
		}
	})

	t.Run("failed start is not stopped", func(t *testing.T) {
		service := &failedStartHostedService{}
		executor := core.New[*HostedServiceExecutor]([]absHosting.IHostedService{service})
		startTask := executor.StartAsync(nil)
		waitTask(t, startTask)
		if !startTask.IsCanceled() {
			t.Fatal("failed startup must cancel the executor task")
		}
		waitTask(t, executor.StopAsync(nil))
		if got := service.stopped.Load(); got != 0 {
			t.Fatalf("StopAsync calls = %d, want 0", got)
		}
	})
}

type rootErrorHostedService struct {
	startErr error
	stopErr  error
}

func (t *rootErrorHostedService) StartAsync(*threading.CancellationToken) threading.Task {
	if t.startErr == nil {
		return threading.CompletedTask()
	}
	return threading.RunTaskWithError(func(...any) error {
		return t.startErr
	}, nil)
}

func (t *rootErrorHostedService) StopAsync(*threading.CancellationToken) threading.Task {
	if t.stopErr == nil {
		return threading.CompletedTask()
	}
	return threading.RunTaskWithError(func(...any) error {
		return t.stopErr
	}, nil)
}

func TestHostingExecutorPreservesHostedServiceErrorRootCause(t *testing.T) {
	startErr := errors.New("hosted startup root cause")
	startExecutor := core.New[*HostedServiceExecutor]([]absHosting.IHostedService{
		&rootErrorHostedService{startErr: startErr},
	})
	startTask := startExecutor.StartAsync(nil)
	waitTask(t, startTask)
	if err := taskFailureError(startTask); !errors.Is(err, startErr) {
		t.Fatalf("startup error = %v, want wrapped root cause", err)
	}
	if err := startExecutor.LastError(); !errors.Is(err, startErr) {
		t.Fatalf("startup LastError = %v, want wrapped root cause", err)
	}

	stopErr := errors.New("hosted shutdown root cause")
	stopExecutor := core.New[*HostedServiceExecutor]([]absHosting.IHostedService{
		&rootErrorHostedService{stopErr: stopErr},
	})
	waitTask(t, stopExecutor.StartAsync(nil))
	stopTask := stopExecutor.StopAsync(nil)
	waitTask(t, stopTask)
	if err := taskFailureError(stopTask); !errors.Is(err, stopErr) {
		t.Fatalf("shutdown error = %v, want wrapped root cause", err)
	}
	if err := stopExecutor.LastError(); !errors.Is(err, stopErr) {
		t.Fatalf("shutdown LastError = %v, want wrapped root cause", err)
	}
}

type canceledStartHostedService struct {
	token *threading.CancellationToken
}

func (t *canceledStartHostedService) StartAsync(*threading.CancellationToken) threading.Task {
	return threading.RunTask(func(...any) {}, t.token)
}

func (*canceledStartHostedService) StopAsync(*threading.CancellationToken) threading.Task {
	return threading.CompletedTask()
}

func TestHostingExecutorReportsCancellationWithoutError(t *testing.T) {
	source := threading.NewCancellationTokenSource()
	defer source.Dispose()
	source.Cancel()

	executor := core.New[*HostedServiceExecutor]([]absHosting.IHostedService{
		&canceledStartHostedService{token: source.Token()},
	})
	task := executor.StartAsync(source.Token())
	waitTask(t, task)
	if err := taskFailureError(task); err == nil || !strings.Contains(err.Error(), "was canceled") {
		t.Fatalf("executor task error = %v, want cancellation classification", err)
	}
	if err := executor.LastError(); err == nil || !strings.Contains(err.Error(), "was canceled") {
		t.Fatalf("canceled task error = %v, want cancellation classification", err)
	}
}

type failedStartHostedService struct {
	stopped atomic.Int32
}

func (*failedStartHostedService) StartAsync(*threading.CancellationToken) threading.Task {
	return threading.RunTaskWithError(func(...any) error {
		return errors.New("start failed")
	}, nil)
}

func (t *failedStartHostedService) StopAsync(*threading.CancellationToken) threading.Task {
	t.stopped.Add(1)
	return threading.CompletedTask()
}

type testBackgroundService struct {
	BackgroundService
	started chan struct{}
	stopped chan struct{}
}

func (t *testBackgroundService) ExecuteAsync(cancellationToken *threading.CancellationToken) threading.Task {
	close(t.started)
	return threading.RunTask(func(...any) {
		<-cancellationToken.Done()
		close(t.stopped)
	}, nil)
}

func TestHostingBackgroundServiceStartsWithoutBlocking(t *testing.T) {
	service := &testBackgroundService{
		started: make(chan struct{}),
		stopped: make(chan struct{}),
	}
	executor := core.New[*HostedServiceExecutor]([]absHosting.IHostedService{service})
	waitTask(t, executor.StartAsync(nil))
	waitSignal(t, service.started, "background service start")
	waitTask(t, executor.StopAsync(nil))
	waitSignal(t, service.stopped, "background service stop")
	waitTask(t, executor.StopAsync(nil))
}

type shutdownEventRecorder struct {
	locker sync.Mutex
	events []string
}

func (t *shutdownEventRecorder) record(event string) {
	t.locker.Lock()
	t.events = append(t.events, event)
	t.locker.Unlock()
}

func (t *shutdownEventRecorder) snapshot() []string {
	t.locker.Lock()
	defer t.locker.Unlock()
	return append([]string(nil), t.events...)
}

type shutdownLifecycleLogger struct {
	recorder           *shutdownEventRecorder
	disposed           atomic.Bool
	loggedAfterDispose atomic.Bool
}

func (*shutdownLifecycleLogger) IsEnabled(logging.LogLevel) bool { return true }
func (*shutdownLifecycleLogger) Log(logging.LogLevel, string, ...any) {
}
func (t *shutdownLifecycleLogger) Information(format string, _ ...any) {
	if format != "hosting terminated" {
		return
	}
	if t.disposed.Load() {
		t.loggedAfterDispose.Store(true)
		return
	}
	t.recorder.record("terminated")
}
func (*shutdownLifecycleLogger) Warning(string, ...any) {}
func (*shutdownLifecycleLogger) Debug(string, ...any)   {}
func (*shutdownLifecycleLogger) Error(string, ...any)   {}
func (*shutdownLifecycleLogger) LogCore(core.Type, logging.LogLevel, string, ...any) {
}
func (t *shutdownLifecycleLogger) Dispose() {
	if t.disposed.Swap(true) {
		return
	}
	t.recorder.record("logger-disposed")
}

func hostingEventIndex(events []string, target string) int {
	for index, event := range events {
		if event == target {
			return index
		}
	}
	return -1
}

func TestHostingShutdownPublishesStoppedBeforeDisposal(t *testing.T) {
	recorder := &shutdownEventRecorder{}
	logger := &shutdownLifecycleLogger{recorder: recorder}
	configured := &disposableConfiguration{onDispose: func() {
		recorder.record("configuration-disposed")
	}}
	var resource *disposableTestResource
	host := CreateDefaultBuilder().UseContentRoot(t.TempDir()).
		ConfigureAppConfiguration(func(ctx IHostBuilderContext, _ configuration.IConfigurationBuilder) {
			ctx.Configuration().Set(configured)
		}).
		ConfigureServices(func(_ IHostBuilderContext, services ginject.IServiceCollection) {
			services.AddSingletonByFactory(core.TypeOf[*disposableTestResource](), func(core.IServiceProvider) any {
				resource = &disposableTestResource{onClose: func() {
					recorder.record("provider-disposed")
				}}
				return resource
			})
			services.AddSingletonByFactory(core.TypeOf[logging.ILogger](), func(core.IServiceProvider) any {
				return logger
			})
		}).Build()
	if ginject.GetRequiredService[*disposableTestResource](host.Services()) == nil {
		t.Fatal("provider resource was not resolved")
	}

	lifetime := ginject.GetRequiredService[IApplicationLifetime](host.Services())
	lifetime.ApplicationStopped().Register(func([]any) {
		if resource.closed.Load() != 0 || configured.disposed.Load() != 0 {
			recorder.record("stopped-after-disposal")
			return
		}
		recorder.record("stopped")
	})
	waitTask(t, host.StopAsync(nil))

	if logger.loggedAfterDispose.Load() {
		t.Fatal("termination log was written after the logger was disposed")
	}
	events := recorder.snapshot()
	order := []string{"stopped", "terminated", "provider-disposed", "configuration-disposed"}
	previous := -1
	for _, event := range order {
		index := hostingEventIndex(events, event)
		if index < 0 {
			t.Fatalf("shutdown events = %v, missing %q", events, event)
		}
		if index <= previous {
			t.Fatalf("shutdown events = %v, %q is out of order", events, event)
		}
		previous = index
	}
	if got := resource.closed.Load(); got != 1 {
		t.Fatalf("provider resource Dispose() count = %d, want 1", got)
	}
	if got := configured.disposed.Load(); got != 1 {
		t.Fatalf("configuration Dispose() count = %d, want 1", got)
	}
}

func TestHostingRunAndStopManageServicesAndLifetime(t *testing.T) {
	state := newLifecycleState()
	builder := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).ConfigureServices(func(_ IHostBuilderContext, services ginject.IServiceCollection) {
		services.AddsSingletonByInstance(core.TypeOf[*lifecycleState](), state)
		AddHostedService[*firstHostedService](services)
		AddHostedService[*secondHostedService](services)
	})
	host := builder.Build()
	lifetime := ginject.GetRequiredService[IApplicationLifetime](host.Services())

	runTask := host.RunAsync(nil)
	waitSignal(t, state.started, "hosted services start")
	waitSignal(t, lifetime.ApplicationStarted().Done(), "application started notification")

	waitTask(t, host.StopAsync(nil))
	waitTask(t, runTask)

	if !lifetime.ApplicationStarted().IsCancel() {
		t.Fatal("application started token was not canceled")
	}
	if !lifetime.ApplicationStopping().IsCancel() {
		t.Fatal("application stopping token was not canceled")
	}
	if !lifetime.ApplicationStopped().IsCancel() {
		t.Fatal("application stopped token was not canceled")
	}
	got := strings.Join(state.snapshot(), ",")
	want := "first-start,second-start,second-stop,first-stop"
	if got != want {
		t.Fatalf("host lifecycle order = %q, want %q", got, want)
	}
}

func TestHostingRunHonorsExternalCancellation(t *testing.T) {
	state := newLifecycleState()
	builder := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).ConfigureServices(func(_ IHostBuilderContext, services ginject.IServiceCollection) {
		services.AddsSingletonByInstance(core.TypeOf[*lifecycleState](), state)
		AddHostedService[*firstHostedService](services)
	})
	host := builder.Build()
	lifetime := ginject.GetRequiredService[IApplicationLifetime](host.Services())
	shutdown := threading.NewCancellationTokenSource()

	runTask := host.RunAsync(shutdown.Token())
	waitSignal(t, state.started, "hosted services start")
	waitSignal(t, lifetime.ApplicationStarted().Done(), "application started notification")

	shutdown.Cancel()
	waitTask(t, runTask)

	if !lifetime.ApplicationStopping().IsCancel() || !lifetime.ApplicationStopped().IsCancel() {
		t.Fatal("external cancellation must cancel both stopping and stopped tokens")
	}
	got := strings.Join(state.snapshot(), ",")
	want := "first-start,first-stop"
	if got != want {
		t.Fatalf("host lifecycle order = %q, want %q", got, want)
	}
}

func TestHostingWaitsForStartedNotificationBeforeStopping(t *testing.T) {
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).Build()
	lifetime := ginject.GetRequiredService[IApplicationLifetime](host.Services())
	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseStarted := func() {
		releaseOnce.Do(func() { close(release) })
	}
	defer releaseStarted()
	lifetime.ApplicationStarted().Register(func([]any) {
		close(entered)
		<-release
	})

	runTask := host.RunAsync(nil)
	waitSignal(t, entered, "application started callback")
	stopTask := host.StopAsync(nil)
	select {
	case <-lifetime.ApplicationStopped().Done():
		t.Fatal("application stopped before the started callback completed")
	case <-time.After(100 * time.Millisecond):
	}

	releaseStarted()
	waitTask(t, stopTask)
	waitTask(t, runTask)
	if !lifetime.ApplicationStarted().IsCancel() || !lifetime.ApplicationStopping().IsCancel() || !lifetime.ApplicationStopped().IsCancel() {
		t.Fatal("host did not complete the full application lifecycle")
	}
}

func TestHostingStopBeforeRunCompletes(t *testing.T) {
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).Build()
	waitTask(t, host.StopAsync(nil))
	waitTask(t, host.RunAsync(nil))
}

type disposableTestResource struct {
	closed  atomic.Int32
	onClose func()
}

func (t *disposableTestResource) Dispose() {
	t.closed.Add(1)
	if t.onClose != nil {
		t.onClose()
	}
}

type disposableConfiguration struct {
	disposed  atomic.Int32
	onDispose func()
}

func (*disposableConfiguration) Get(string) any  { return nil }
func (*disposableConfiguration) Set(string, any) {}
func (*disposableConfiguration) Provider(string) absConfiguration.IConfigurationProvider {
	return nil
}
func (*disposableConfiguration) Providers() map[string]absConfiguration.IConfigurationProvider {
	return nil
}
func (*disposableConfiguration) ConnectionString() string { return "" }
func (t *disposableConfiguration) Dispose() {
	t.disposed.Add(1)
	if t.onDispose != nil {
		t.onDispose()
	}
}

type panicDisposeConfiguration struct {
	disposableConfiguration
}

func (*panicDisposeConfiguration) Dispose() {
	panic("configuration dispose panic")
}

func captureHostingPanic(action func()) (recovered any) {
	defer func() {
		recovered = recover()
	}()
	action()
	return nil
}

type configurationConsumer struct {
	Configuration configuration.IConfiguration
}

func TestHostingDisposesConfigurationExactlyOnce(t *testing.T) {
	configured := &disposableConfiguration{}
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).
		ConfigureAppConfiguration(func(ctx IHostBuilderContext, _ configuration.IConfigurationBuilder) {
			ctx.Configuration().Set(configured)
		}).
		ConfigureServices(func(_ IHostBuilderContext, services ginject.IServiceCollection) {
			services.AddSingletonByFactory(core.TypeOf[*configurationConsumer](), func(provider core.IServiceProvider) any {
				return &configurationConsumer{Configuration: ginject.GetRequiredService[configuration.IConfiguration](provider)}
			})
		}).Build()

	if ginject.GetRequiredService[*configurationConsumer](host.Services()) == nil {
		t.Fatal("configuration consumer was not resolved")
	}
	waitTask(t, host.StopAsync(nil))
	waitTask(t, host.StopAsync(nil))
	if got := configured.disposed.Load(); got != 1 {
		t.Fatalf("configuration Dispose() count = %d, want 1", got)
	}
}

func TestHostingBuildDisposesSupersededConfiguration(t *testing.T) {
	initial := &disposableConfiguration{}
	replacement := &disposableConfiguration{}
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).
		ConfigureAppConfiguration(func(ctx IHostBuilderContext, _ configuration.IConfigurationBuilder) {
			ctx.Configuration().Set(initial)
		}).
		ConfigureServices(func(ctx IHostBuilderContext, _ ginject.IServiceCollection) {
			ctx.Configuration().Set(replacement)
		}).Build()

	if got := initial.disposed.Load(); got != 1 {
		t.Fatalf("superseded configuration Dispose() count = %d, want 1", got)
	}
	if got := replacement.disposed.Load(); got != 0 {
		t.Fatalf("active configuration disposed before shutdown: %d", got)
	}
	waitTask(t, host.StopAsync(nil))
	if got := replacement.disposed.Load(); got != 1 {
		t.Fatalf("active configuration Dispose() count = %d, want 1", got)
	}
}

func TestHostingBuildStopsSupersededConfigurationWatcher(t *testing.T) {
	root := t.TempDir()
	reloadPath := filepath.Join(root, "reload.json")
	if err := os.WriteFile(reloadPath, []byte(`{"value":"initial"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var reloadErrors atomic.Int32
	replacement := &disposableConfiguration{}
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(root)).
		ConfigureAppConfiguration(func(_ IHostBuilderContext, builder configuration.IConfigurationBuilder) {
			builder.ReloadDelay().Set(10 * time.Millisecond)
			builder.SetFileLoadExceptionHandler(func(absConfiguration.IFileLoadExceptionContext) {
				reloadErrors.Add(1)
			})
			builder.AddJsonFile("reload.json", false, true)
		}).
		ConfigureServices(func(ctx IHostBuilderContext, _ ginject.IServiceCollection) {
			ctx.Configuration().Set(replacement)
		}).Build()

	if err := os.WriteFile(reloadPath, []byte(`{"value":}`), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if got := reloadErrors.Load(); got != 0 {
		t.Fatalf("superseded configuration received %d reload callback(s) after Build", got)
	}
	waitTask(t, host.StopAsync(nil))
}

func TestHostingBuildReactivatesReinstalledConfiguration(t *testing.T) {
	initial := &disposableConfiguration{}
	transient := &disposableConfiguration{}
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).
		ConfigureAppConfiguration(func(ctx IHostBuilderContext, _ configuration.IConfigurationBuilder) {
			ctx.Configuration().Set(initial)
		}).
		ConfigureServices(func(ctx IHostBuilderContext, _ ginject.IServiceCollection) {
			ctx.Configuration().Set(transient)
			ctx.Configuration().Set(initial)
		}).Build()

	if got := transient.disposed.Load(); got != 1 {
		t.Fatalf("transient configuration Dispose() count = %d, want 1", got)
	}
	if got := initial.disposed.Load(); got != 0 {
		t.Fatalf("reinstalled active configuration disposed during Build: %d", got)
	}
	waitTask(t, host.StopAsync(nil))
	if got := initial.disposed.Load(); got != 1 {
		t.Fatalf("reinstalled configuration Dispose() count = %d, want 1", got)
	}
}

func TestHostingBuildFailureDisposesInstalledConfigurations(t *testing.T) {
	initial := &disposableConfiguration{}
	replacement := &disposableConfiguration{}
	builder := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).
		ConfigureAppConfiguration(func(ctx IHostBuilderContext, _ configuration.IConfigurationBuilder) {
			ctx.Configuration().Set(initial)
		}).
		ConfigureServices(func(ctx IHostBuilderContext, _ ginject.IServiceCollection) {
			ctx.Configuration().Set(replacement)
			panic("service configuration failure")
		})

	if recovered := captureHostingPanic(func() { builder.Build() }); recovered != "service configuration failure" {
		t.Fatalf("Build panic = %v, want service configuration failure", recovered)
	}
	if got := initial.disposed.Load(); got != 1 {
		t.Fatalf("initial configuration Dispose() count = %d, want 1", got)
	}
	if got := replacement.disposed.Load(); got != 1 {
		t.Fatalf("replacement configuration Dispose() count = %d, want 1", got)
	}
}

func TestHostingBuildFailurePreservesOriginalPanic(t *testing.T) {
	configured := &panicDisposeConfiguration{}
	builder := CreateDefaultBuilder().UseContentRoot(t.TempDir()).
		ConfigureAppConfiguration(func(ctx IHostBuilderContext, _ configuration.IConfigurationBuilder) {
			ctx.Configuration().Set(configured)
		}).
		ConfigureServices(func(IHostBuilderContext, ginject.IServiceCollection) {
			panic("original build failure")
		})

	if recovered := captureHostingPanic(func() { builder.Build() }); recovered != "original build failure" {
		t.Fatalf("Build panic = %v, want original build failure", recovered)
	}
}

func TestHostingBuildFailureDisposesCreatedProviderResources(t *testing.T) {
	configured := &disposableConfiguration{}
	var resource *disposableTestResource
	builder := CreateDefaultBuilder().UseContentRoot(t.TempDir()).
		ConfigureAppConfiguration(func(ctx IHostBuilderContext, _ configuration.IConfigurationBuilder) {
			ctx.Configuration().Set(configured)
		}).
		ConfigureServices(func(_ IHostBuilderContext, services ginject.IServiceCollection) {
			services.AddSingletonByFactory(core.TypeOf[*disposableTestResource](), func(core.IServiceProvider) any {
				resource = &disposableTestResource{}
				return resource
			})
			services.AddSingletonByFactory(core.TypeOf[logging.ILogger](), func(provider core.IServiceProvider) any {
				_ = ginject.GetRequiredService[*disposableTestResource](provider)
				panic("logger resolution failure")
			})
		})

	if recovered := captureHostingPanic(func() { builder.Build() }); recovered != "logger resolution failure" {
		t.Fatalf("Build panic = %v, want logger resolution failure", recovered)
	}
	if resource == nil {
		t.Fatal("provider resource was not created before Build failure")
	}
	if got := resource.closed.Load(); got != 1 {
		t.Fatalf("provider resource Dispose() count = %d, want 1", got)
	}
	if got := configured.disposed.Load(); got != 1 {
		t.Fatalf("configuration Dispose() count = %d, want 1", got)
	}
}

func TestHostingConfigurationOwnershipStopsAfterBuild(t *testing.T) {
	initial := &disposableConfiguration{}
	late := &disposableConfiguration{}
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).
		ConfigureAppConfiguration(func(ctx IHostBuilderContext, _ configuration.IConfigurationBuilder) {
			ctx.Configuration().Set(initial)
		}).Build()

	context := ginject.GetRequiredService[IHostBuilderContext](host.Services())
	context.Configuration().Set(late)
	if got := initial.disposed.Load(); got != 0 {
		t.Fatalf("runtime configuration replacement disposed host configuration early: %d", got)
	}
	if got := late.disposed.Load(); got != 0 {
		t.Fatalf("runtime configuration replacement was tracked after Build: %d", got)
	}
	waitTask(t, host.StopAsync(nil))
	if got := initial.disposed.Load(); got != 1 {
		t.Fatalf("host configuration Dispose() count = %d, want 1", got)
	}
	if got := late.disposed.Load(); got != 0 {
		t.Fatalf("runtime configuration replacement Dispose() count = %d, want 0", got)
	}
}

func TestHostingClosesProviderResourcesExactlyOnce(t *testing.T) {
	var resource *disposableTestResource
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).ConfigureServices(func(_ IHostBuilderContext, services ginject.IServiceCollection) {
		services.AddSingletonByFactory(core.TypeOf[*disposableTestResource](), func(core.IServiceProvider) any {
			resource = &disposableTestResource{}
			return resource
		})
	}).Build()

	if ginject.GetRequiredService[*disposableTestResource](host.Services()) == nil {
		t.Fatal("disposable resource was not resolved")
	}
	waitTask(t, host.StopAsync(nil))
	waitTask(t, host.StopAsync(nil))
	if got := resource.closed.Load(); got != 1 {
		t.Fatalf("resource Dispose() count = %d, want 1", got)
	}
}

type blockingStartHostLifetime struct {
	entered chan struct{}
	release chan struct{}
	once    sync.Once
	started atomic.Int32
	stopped atomic.Int32
}

func (t *blockingStartHostLifetime) WaitForStartAsync(*threading.CancellationToken) threading.Task {
	t.once.Do(func() { close(t.entered) })
	<-t.release
	t.started.Add(1)
	return threading.CompletedTask()
}

func (t *blockingStartHostLifetime) StopAsync(*threading.CancellationToken) threading.Task {
	t.stopped.Add(1)
	return threading.CompletedTask()
}

func TestHostingStopDuringStartupWaitsForStartAndStopsOnce(t *testing.T) {
	lifetime := &blockingStartHostLifetime{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).ConfigureServices(func(_ IHostBuilderContext, services ginject.IServiceCollection) {
		services.ReplaceByFactory(core.TypeOf[absHosting.IHostLifetime](), func(core.IServiceProvider) any {
			return lifetime
		}, ginject.Singleton)
	}).Build()

	runTask := host.RunAsync(nil)
	waitSignal(t, lifetime.entered, "hosted service startup to block")
	stopTask := host.StopAsync(nil)
	stopDone := make(chan struct{})
	go func() {
		stopTask.Wait()
		close(stopDone)
	}()
	select {
	case <-stopDone:
		t.Fatal("StopAsync completed while startup was still blocked")
	case <-time.After(50 * time.Millisecond):
	}

	close(lifetime.release)
	waitSignal(t, stopDone, "host stop after startup release")
	waitTask(t, runTask)
	if stopTask.IsCanceled() {
		t.Fatal("normal stop after startup must not be canceled")
	}
	if got := lifetime.started.Load(); got != 1 {
		t.Fatalf("startup count = %d, want 1", got)
	}
	if got := lifetime.stopped.Load(); got != 1 {
		t.Fatalf("stop count = %d, want 1", got)
	}
}

func TestHostingShutdownTimeoutDuringStartupDefersStopAndDisposal(t *testing.T) {
	lifetime := &blockingStartHostLifetime{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	var resource *disposableTestResource
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).ConfigureServices(func(_ IHostBuilderContext, services ginject.IServiceCollection) {
		services.ReplaceByFactory(core.TypeOf[absHosting.IHostLifetime](), func(core.IServiceProvider) any {
			return lifetime
		}, ginject.Singleton)
		services.AddSingletonByFactory(core.TypeOf[*disposableTestResource](), func(core.IServiceProvider) any {
			resource = &disposableTestResource{}
			return resource
		})
	}).Build()
	host.(*Host)._options.ShutdownTimeout = 50 * time.Millisecond
	appLifetime := ginject.GetRequiredService[IApplicationLifetime](host.Services())
	if ginject.GetRequiredService[*disposableTestResource](host.Services()) == nil {
		t.Fatal("disposable resource was not resolved")
	}

	runTask := host.RunAsync(nil)
	waitSignal(t, lifetime.entered, "hosted service startup to block")
	stopTask := host.StopAsync(nil)
	waitTask(t, stopTask)
	if !stopTask.IsCanceled() {
		t.Fatal("startup timeout must cancel StopAsync")
	}
	if got := resource.closed.Load(); got != 0 {
		t.Fatalf("provider disposed during blocked startup: %d", got)
	}
	if appLifetime.ApplicationStopped().IsCancel() {
		t.Fatal("application stopped while startup was still blocked")
	}

	close(lifetime.release)
	waitUntil(t, func() bool { return resource.closed.Load() == 1 }, "provider disposal after startup release")
	waitUntil(t, func() bool { return appLifetime.ApplicationStopped().IsCancel() }, "application stopped after startup release")
	if got := lifetime.started.Load(); got != 1 {
		t.Fatalf("startup count = %d, want 1", got)
	}
	if got := lifetime.stopped.Load(); got != 1 {
		t.Fatalf("stop count = %d, want 1", got)
	}
	waitTask(t, runTask)
}

func TestHostingShutdownTimeoutDuringStartupStopsServiceAfterRelease(t *testing.T) {
	service := &blockingStartHostedService{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	var resource *disposableTestResource
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).ConfigureServices(func(_ IHostBuilderContext, services ginject.IServiceCollection) {
		services.AddsSingletonByInstance(core.TypeOf[*blockingStartHostedService](), service)
		services.AddsSingletonByInstance(core.TypeOf[IHostedService](), service)
		services.AddSingletonByFactory(core.TypeOf[*disposableTestResource](), func(core.IServiceProvider) any {
			resource = &disposableTestResource{}
			return resource
		})
	}).Build()
	host.(*Host)._options.ShutdownTimeout = 50 * time.Millisecond
	if ginject.GetRequiredService[*disposableTestResource](host.Services()) == nil {
		t.Fatal("disposable resource was not resolved")
	}

	runTask := host.RunAsync(nil)
	waitSignal(t, service.started, "hosted service startup to block")
	stopTask := host.StopAsync(nil)
	waitTask(t, stopTask)
	if !stopTask.IsCanceled() {
		t.Fatal("startup timeout must cancel StopAsync")
	}
	if got := service.stopped.Load(); got != 0 {
		t.Fatalf("service stopped before startup released: %d", got)
	}
	if got := resource.closed.Load(); got != 0 {
		t.Fatalf("provider disposed during blocked startup: %d", got)
	}

	close(service.release)
	waitUntil(t, func() bool { return service.stopped.Load() == 1 }, "hosted service stop after startup release")
	waitUntil(t, func() bool { return resource.closed.Load() == 1 }, "provider disposal after service stop")
	waitTask(t, runTask)
	if got := service.stopped.Load(); got != 1 {
		t.Fatalf("StopAsync calls = %d, want 1", got)
	}
}

func TestHostingStartupFailureCancelsRunAndClosesProvider(t *testing.T) {
	var resource *disposableTestResource
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).ConfigureServices(func(_ IHostBuilderContext, services ginject.IServiceCollection) {
		services.AddSingletonByFactory(core.TypeOf[*disposableTestResource](), func(core.IServiceProvider) any {
			resource = &disposableTestResource{}
			return resource
		})
		AddHostedService[*nilTaskHostedService](services)
	}).Build()
	lifetime := ginject.GetRequiredService[IApplicationLifetime](host.Services())
	if ginject.GetRequiredService[*disposableTestResource](host.Services()) == nil {
		t.Fatal("disposable resource was not resolved")
	}

	runTask := host.RunAsync(nil)
	waitTask(t, runTask)
	if !runTask.IsCanceled() {
		t.Fatal("startup failure must cancel the RunAsync task")
	}
	if got := resource.closed.Load(); got != 1 {
		t.Fatalf("resource Dispose() count = %d, want 1", got)
	}
	if !lifetime.ApplicationStopped().IsCancel() {
		t.Fatal("startup failure must complete application shutdown")
	}
}

func TestHostingStartupFailurePreservesHostedServiceError(t *testing.T) {
	rootCause := errors.New("hosted startup root cause")
	service := &rootErrorHostedService{startErr: rootCause}
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).ConfigureServices(func(_ IHostBuilderContext, services ginject.IServiceCollection) {
		services.AddsSingletonByInstance(core.TypeOf[absHosting.IHostedService](), service)
	}).Build()

	runTask := host.RunAsync(nil)
	waitTask(t, runTask)
	if err := taskFailureError(runTask); !errors.Is(err, rootCause) {
		t.Fatalf("RunAsync error = %v, want wrapped hosted service root cause", err)
	}
}

type failingBackgroundHostedService struct {
	BackgroundService
}

func (*failingBackgroundHostedService) ExecuteAsync(*threading.CancellationToken) threading.Task {
	return threading.RunTaskWithError(func(...any) error {
		return errors.New("background worker failed")
	}, nil)
}

func TestHostingBackgroundServiceFailureStopsHost(t *testing.T) {
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).ConfigureServices(func(_ IHostBuilderContext, services ginject.IServiceCollection) {
		AddHostedService[*failingBackgroundHostedService](services)
	}).Build()
	lifetime := ginject.GetRequiredService[IApplicationLifetime](host.Services())
	executor := ginject.GetRequiredService[*HostedServiceExecutor](host.Services())

	runTask := host.RunAsync(nil)
	waitSignal(t, lifetime.ApplicationStopping().Done(), "background failure to stop the host")
	waitTask(t, runTask)
	if !runTask.IsCanceled() {
		t.Fatal("background failure must cancel the RunAsync task")
	}
	if err := executor.LastError(); err == nil || !strings.Contains(err.Error(), "background worker failed") {
		t.Fatalf("unexpected last error: %v", err)
	}
	if !lifetime.ApplicationStopped().IsCancel() {
		t.Fatal("background failure must complete application shutdown")
	}
}

type stopFailingBackgroundService struct {
	BackgroundService
	started chan struct{}
}

func (t *stopFailingBackgroundService) ExecuteAsync(cancellationToken *threading.CancellationToken) threading.Task {
	close(t.started)
	return threading.RunTaskWithError(func(...any) error {
		<-cancellationToken.Done()
		return errors.New("background stop failure")
	}, nil)
}

func TestHostingBackgroundServiceStopErrorIsPropagated(t *testing.T) {
	service := &stopFailingBackgroundService{started: make(chan struct{})}
	executor := core.New[*HostedServiceExecutor]([]absHosting.IHostedService{service})
	waitTask(t, executor.StartAsync(nil))
	waitSignal(t, service.started, "background service start")

	stopTask := service.StopAsync(nil)
	waitTask(t, stopTask)
	if err := taskFailureError(stopTask); err == nil || !strings.Contains(err.Error(), "background stop failure") {
		t.Fatalf("background service stop error = %v, want root cause", err)
	}
}

func TestHostingBackgroundServiceStopErrorFailsHostShutdown(t *testing.T) {
	service := &stopFailingBackgroundService{started: make(chan struct{})}
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).ConfigureServices(func(_ IHostBuilderContext, services ginject.IServiceCollection) {
		services.AddsSingletonByInstance(core.TypeOf[*stopFailingBackgroundService](), service)
		services.AddsSingletonByInstance(core.TypeOf[absHosting.IHostedService](), service)
	}).Build()
	executor := ginject.GetRequiredService[*HostedServiceExecutor](host.Services())

	runTask := host.RunAsync(nil)
	waitSignal(t, service.started, "background service start")
	waitTask(t, host.StopAsync(nil))
	waitTask(t, runTask)
	if executor.LastError() == nil {
		t.Fatal("background service stop failure was not recorded by the host executor")
	}
}

type blockingStopHostedService struct {
	started     chan struct{}
	stopEntered chan struct{}
	block       chan struct{}
	startOnce   sync.Once
	stopOnce    sync.Once
}

func (t *blockingStopHostedService) Ctor() {}

func (t *blockingStopHostedService) StartAsync(*threading.CancellationToken) threading.Task {
	t.startOnce.Do(func() { close(t.started) })
	return threading.CompletedTask()
}

func (t *blockingStopHostedService) StopAsync(*threading.CancellationToken) threading.Task {
	t.stopOnce.Do(func() { close(t.stopEntered) })
	return threading.RunTask(func(...any) {
		<-t.block
	}, nil)
}

type blockingStartHostedService struct {
	started chan struct{}
	release chan struct{}
	stopped atomic.Int32
}

func (t *blockingStartHostedService) StartAsync(*threading.CancellationToken) threading.Task {
	close(t.started)
	<-t.release
	return threading.CompletedTask()
}

func (t *blockingStartHostedService) StopAsync(*threading.CancellationToken) threading.Task {
	t.stopped.Add(1)
	return threading.CompletedTask()
}

func waitUntil(t *testing.T, condition func() bool, description string) {
	t.Helper()
	deadline := time.Now().Add(testTimeout)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", description)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestHostingShutdownTimeoutDefersProviderDisposal(t *testing.T) {
	service := &blockingStopHostedService{
		started:     make(chan struct{}),
		stopEntered: make(chan struct{}),
		block:       make(chan struct{}),
	}
	var resource *disposableTestResource
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).ConfigureServices(func(_ IHostBuilderContext, services ginject.IServiceCollection) {
		services.AddsSingletonByInstance(core.TypeOf[*blockingStopHostedService](), service)
		services.AddsSingletonByInstance(core.TypeOf[IHostedService](), service)
		services.AddSingletonByFactory(core.TypeOf[*disposableTestResource](), func(core.IServiceProvider) any {
			resource = &disposableTestResource{}
			return resource
		})
	}).Build()
	host.(*Host)._options.ShutdownTimeout = 50 * time.Millisecond
	lifetime := ginject.GetRequiredService[IApplicationLifetime](host.Services())
	if ginject.GetRequiredService[*disposableTestResource](host.Services()) == nil {
		t.Fatal("disposable resource was not resolved")
	}

	runTask := host.RunAsync(nil)
	waitSignal(t, service.started, "blocking stop service start")
	stopTask := host.StopAsync(nil)
	waitTask(t, stopTask)
	waitSignal(t, service.stopEntered, "hosted service stop")
	if !stopTask.IsCanceled() {
		t.Fatal("shutdown timeout must cancel the StopAsync task")
	}
	if got := resource.closed.Load(); got != 0 {
		t.Fatalf("provider disposed before stop completed: %d", got)
	}
	if lifetime.ApplicationStopped().IsCancel() {
		t.Fatal("application stopped before hosted service stop completed")
	}

	close(service.block)
	waitUntil(t, func() bool { return resource.closed.Load() == 1 }, "provider disposal")
	waitUntil(t, func() bool { return lifetime.ApplicationStopped().IsCancel() }, "application stopped notification")
	waitTask(t, runTask)
}

func TestHostingStopWaitHonorsCallerCancellation(t *testing.T) {
	service := &blockingStopHostedService{
		started:     make(chan struct{}),
		stopEntered: make(chan struct{}),
		block:       make(chan struct{}),
	}
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).ConfigureServices(func(_ IHostBuilderContext, services ginject.IServiceCollection) {
		services.AddsSingletonByInstance(core.TypeOf[*blockingStopHostedService](), service)
		services.AddsSingletonByInstance(core.TypeOf[IHostedService](), service)
	}).Build()

	runTask := host.RunAsync(nil)
	waitSignal(t, service.started, "blocking stop service start")
	stopSource := threading.NewCancellationTokenSource()
	stopTask := host.StopAsync(stopSource.Token())
	waitSignal(t, service.stopEntered, "hosted service stop")
	stopSource.Cancel()
	waitTask(t, stopTask)
	if !stopTask.IsCanceled() {
		t.Fatal("StopAsync must honor caller cancellation")
	}

	close(service.block)
	waitTask(t, runTask)
}
