// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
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
	f(t._context._environment)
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
	t._environment.EnvironmentName().Set(strings.TrimSpace(env))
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
	t._environment.ContentRootPath().Set(absolute)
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

	confBuilder := core.New[*configuration.Builder]()
	confBuilder.SetBasePath(t._environment.ContentRootPath().Get())
	filename := "app.dev.json"
	if t._environment.IsProduction() {
		filename = "app.json"
	}
	confBuilder.AddJsonFile(filename, true, false)
	t._configureAppConfigurationBuilder.Invoke(t._context, confBuilder)

	t._configuration = confBuilder.Build()
	t._context.Configuration().Set(t._configuration)
	t._options.Environment = t._environment.EnvironmentName().Get()
	t._options.ContentRootPath = t._environment.ContentRootPath().Get()
	if t._options.ShutdownTimeout <= 0 {
		t._options.ShutdownTimeout = time.Second * 5
	}

	hostServices := t.buildServices()
	provider := hostServices.BuildServiceProvider(nil)
	logger := ginject.GetRequiredService[logging.ILogger](provider)
	if !t._options.SuppressStatusMessages {
		logger.Information("initialize application dependency services - ok")
	}
	return core.New[*Host](provider, t._configuration, t._options, logger)
}

func (t *HostBuilder) buildServices() ginject.IServiceCollection {
	services := core.New[*ginject.ServiceCollection]()
	lifetime := core.New[*internal.ApplicationLifetime]()

	services.AddsSingletonByInstance(core.TypeOf[configuration.IConfiguration](), t._configuration)
	services.AddsSingletonByInstance(core.TypeOf[IHostEnvironment](), t._environment)
	services.AddsSingletonByInstance(core.TypeOf[IHostBuilderContext](), t._context)
	services.AddsSingletonByInstance(core.TypeOf[*HostOptions](), t._options)
	services.AddsSingletonByInstance(core.TypeOf[*internal.ApplicationLifetime](), lifetime)
	services.AddsSingletonByInstance(core.TypeOf[IApplicationLifetime](), lifetime)
	ginject.AddTransient[ginject.IServiceProviderFactory, *ginject.DefaultServiceProviderFactory](services)

	options.Configure(func(*logging.Options) {}, services)
	t._configureServices.Invoke(t._context, services)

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
