// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package hosting

//***************************************************************************
//* HostBuilder
//*
//* Create by 18lii 2023-1-19
//*
//* Default implementation of IHostBuilder.
//***************************************************************************

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	absHosting "github.com/go-netcore/abs/hosting"
	"github.com/go-netcore/configuration"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/logging"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/hosting/internal"
	"github.com/go-netcore/options"
)

var appEvent core.A2[IHostBuilderContext, configuration.IConfigurationBuilder]
var serviceEvent core.A2[IHostBuilderContext, ginject.IServiceCollection]

type HostBuilder struct {
	_configureAppConfigurationBuilder core.EVENT_A2[IHostBuilderContext, configuration.IConfigurationBuilder]
	_configureServices                core.EVENT_A2[IHostBuilderContext, ginject.IServiceCollection]
	_configuration                    configuration.IConfiguration
	_environment                      IHostEnvironment
	_properties                       map[any]any
	_context                          *hostBuilderContext
	_options                          *HostOptions
	_hostBuilt                        bool
	_buildLocker                      sync.Mutex
}

func (t *HostBuilder) Ctor() {
	contentRoot, err := os.Getwd()
	if err != nil {
		contentRoot = "."
	}

	t._environment = core.New[*HostEnvironment]()
	t._environment.ContentRootPath().Set(contentRoot)
	if applicationName := filepath.Base(contentRoot); applicationName != "" {
		t._environment.ApplicationName().Set(applicationName)
	}
	t._properties = make(map[any]any)
	t._configureServices = serviceEvent
	t._configureAppConfigurationBuilder = appEvent
	t._context = &hostBuilderContext{
		_properties:  t._properties,
		_environment: t._environment,
	}
	t._options = core.New[*HostOptions]()
}

func (t *HostBuilder) Properties() map[any]any {
	return t._properties
}

func (t *HostBuilder) ConfigureEnvironment(f func(env IHostEnvironment)) IHostBuilder {
	if f == nil {
		panic("configure function cannot be nil")
	}
	f(t.hostingEnvironment())
	return t
}

func (t *HostBuilder) ConfigureAppConfiguration(f func(IHostBuilderContext, configuration.IConfigurationBuilder)) IHostBuilder {
	if f == nil {
		panic("argument cannot be nil")
	}
	t._configureAppConfigurationBuilder = t._configureAppConfigurationBuilder.Add(f)
	return t
}

func (t *HostBuilder) ConfigureServices(f func(IHostBuilderContext, ginject.IServiceCollection)) IHostBuilder {
	if f == nil {
		panic("argument cannot be nil")
	}
	t._configureServices = t._configureServices.Add(f)
	return t
}

func (t *HostBuilder) UseEnvironment(env string) IHostBuilder {
	if strings.TrimSpace(env) == "" {
		panic("environment name cannot be empty")
	}
	t.hostingEnvironment().EnvironmentName().Set(strings.TrimSpace(env))
	return t
}

func (t *HostBuilder) UseContentRoot(path string) IHostBuilder {
	if strings.TrimSpace(path) == "" {
		panic("content root path cannot be empty")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		panic("cannot resolve content root path: " + err.Error())
	}
	t.hostingEnvironment().ContentRootPath().Set(absolute)
	return t
}

func (t *HostBuilder) ConfigureLogging(configure func(options *logging.Options)) IHostBuilder {
	if configure == nil {
		panic("argument cannot be nil")
	}
	t.ConfigureServices(func(_ IHostBuilderContext, services ginject.IServiceCollection) {
		options.Configure(configure, services)
	})
	return t
}

func (t *HostBuilder) Build() IHost {
	t._buildLocker.Lock()
	defer t._buildLocker.Unlock()
	if t._hostBuilt {
		panic("host builder can only build one host")
	}
	t._hostBuilt = true

	ownership := newConfigurationOwnership()
	t._context.attachConfigurationOwnership(ownership)
	if current := t._context.currentConfiguration(); current != nil {
		ownership.activate(current)
	}

	committed := false
	var provider core.IServiceProvider
	defer func() {
		ownership.stopTracking()
		t._context.detachConfigurationOwnership()
		if committed {
			return
		}
		disposeServiceProviderSafely(provider)
		ownership.disposeAllSafely()
	}()

	t._configuration = t.buildApplicationConfiguration()
	t.synchronizeHostState(t._configuration)
	if t._options.ShutdownTimeout <= 0 {
		t._options.ShutdownTimeout = time.Second * 5
	}

	hostServices := t.buildServices()
	provider = hostServices.BuildServiceProvider()
	logger := ginject.GetRequiredService[logging.ILogger](provider)
	if !t._options.SuppressStatusMessages {
		logger.Information("initialize application dependency services - ok")
	}
	host := core.New[*Host](provider, t._configuration, t._options, logger)
	ownership.stopTracking()
	t._context.detachConfigurationOwnership()
	ownership.disposeRetired()
	committed = true
	return host
}

func (t *HostBuilder) buildApplicationConfiguration() configuration.IConfiguration {
	environment := t.hostingEnvironment()
	snapshot := snapshotHostEnvironment(environment)
	confBuilder := core.New[*configuration.Builder]()
	confBuilder.SetBasePath(environment.ContentRootPath().Get())
	t.addDefaultConfigFile(confBuilder, environment)
	recorder := core.New[*hostConfigurationBuilder](confBuilder)
	t._configureAppConfigurationBuilder.Invoke(t._context, recorder)
	environment = t.hostingEnvironment()
	if configured := t._context.Configuration().Get(); configured != nil {
		return configured
	}
	if snapshot.changed(environment) {
		confBuilder = t.rebuildConfiguration(recorder, environment)
	}
	configured := confBuilder.Build()
	t._context.adoptConfiguration(configured)
	return configured
}

func (t *HostBuilder) rebuildConfiguration(recorder *hostConfigurationBuilder, environment IHostEnvironment) *configuration.Builder {
	confBuilder := core.New[*configuration.Builder]()
	confBuilder.SetBasePath(environment.ContentRootPath().Get())
	for key, value := range recorder.Properties() {
		confBuilder.SetProperty(key, value)
	}
	confBuilder.ReloadDelay().Set(recorder.ReloadDelay().Get())
	if handler := recorder.GetFileLoadExceptionHandler(); handler != nil {
		confBuilder.SetFileLoadExceptionHandler(handler)
	}
	t.addDefaultConfigFile(confBuilder, environment)
	recorder.replay(confBuilder, environment.ContentRootPath().Get())
	return confBuilder
}

func (t *HostBuilder) addDefaultConfigFile(confBuilder configuration.IConfigurationBuilder, environment IHostEnvironment) {
	filename := defaultConfigurationFile(environment)
	path := filepath.Join(environment.ContentRootPath().Get(), filename)
	if _, err := os.Stat(path); err != nil && os.IsNotExist(err) {
		return
	}
	confBuilder.AddJsonFile(filename, true, false)
}

func defaultConfigurationFile(environment IHostEnvironment) string {
	if environment.IsProduction() {
		return "app.json"
	}
	return "app.dev.json"
}

func (t *HostBuilder) hostingEnvironment() IHostEnvironment {
	environment := t._context.HostingEnvironment().Get()
	if environment == nil {
		panic("hosting environment cannot be nil")
	}
	return environment
}

func (t *HostBuilder) synchronizeHostState(fallback configuration.IConfiguration) {
	environment := t.hostingEnvironment()
	hostConfiguration := t._context.Configuration().Get()
	if hostConfiguration == nil {
		hostConfiguration = fallback
	}
	if hostConfiguration == nil {
		panic("host configuration cannot be nil")
	}

	t._environment = environment
	t._configuration = hostConfiguration
	t._context.adoptConfiguration(hostConfiguration)
	t._options.Environment = environment.EnvironmentName().Get()
	t._options.ContentRootPath = environment.ContentRootPath().Get()
}

func (t *HostBuilder) buildServices() ginject.IServiceCollection {
	services := core.New[*ginject.ServiceCollection]()
	lifetime := core.New[*internal.ApplicationLifetime]()

	services.AddSingletonByFactory(core.TypeOf[IHostEnvironment](), func(core.IServiceProvider) any {
		return t._environment
	})
	services.AddsSingletonByInstance(core.TypeOf[IHostBuilderContext](), t._context)
	services.AddsSingletonByInstance(core.TypeOf[*HostOptions](), t._options)
	services.AddsSingletonByInstance(core.TypeOf[*internal.ApplicationLifetime](), lifetime)
	services.AddsSingletonByInstance(core.TypeOf[IApplicationLifetime](), lifetime)
	ginject.AddTransient[ginject.IServiceProviderFactory, *ginject.DefaultServiceProviderFactory](services)

	options.Configure(func(*logging.Options) {}, services)
	t._configureServices.Invoke(t._context, services)
	t.synchronizeHostState(t._configuration)
	services.AddsSingletonByInstance(core.TypeOf[configuration.IConfiguration](), t._configuration)

	services.TryAddByFactory(core.TypeOf[logging.ILogger](), func(provider core.IServiceProvider) any {
		logOptions := ginject.GetRequiredService[options.IOptions[*logging.Options]](provider)
		logger := core.New[*logging.Logger](*logOptions.Value())
		return logger
	}, ginject.Singleton)
	services.TryAddByFactory(core.TypeOf[*HostedServiceExecutor](), func(provider core.IServiceProvider) any {
		return core.New[*HostedServiceExecutor](ginject.GetServices[absHosting.IHostedService](provider))
	}, ginject.Singleton)
	services.TryAddByFactory(core.TypeOf[*HostLifetime](), func(provider core.IServiceProvider) any {
		return core.New[*HostLifetime](
			ginject.GetRequiredService[*HostedServiceExecutor](provider),
			ginject.GetRequiredService[*internal.ApplicationLifetime](provider),
		)
	}, ginject.Singleton)
	services.TryAddByFactory(core.TypeOf[absHosting.IHostLifetime](), func(provider core.IServiceProvider) any {
		return ginject.GetRequiredService[*HostLifetime](provider)
	}, ginject.Singleton)
	return services
}
