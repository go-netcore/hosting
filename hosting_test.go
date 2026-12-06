package hosting

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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
	if ginject.GetRequiredService[configuration.IConfiguration](provider) == nil {
		t.Fatal("configuration was not registered")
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

func TestHostingStopBeforeRunCompletes(t *testing.T) {
	host := silenceLogging(CreateDefaultBuilder().UseContentRoot(t.TempDir())).Build()
	waitTask(t, host.StopAsync(nil))
	waitTask(t, host.RunAsync(nil))
}

type disposableTestResource struct {
	closed atomic.Int32
}

func (t *disposableTestResource) Close() error {
	t.closed.Add(1)
	return nil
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
		t.Fatalf("resource Close() count = %d, want 1", got)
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
		t.Fatalf("resource Close() count = %d, want 1", got)
	}
	if !lifetime.ApplicationStopped().IsCancel() {
		t.Fatal("startup failure must complete application shutdown")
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
