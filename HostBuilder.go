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
	"time"
)
import (
	"github.com/go-netcore/configuration"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/logging"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/options"
)

var appEvent core.A2[IHostBuilderContext, configuration.IConfigurationBuilder]
var serviceEvent core.A2[IHostBuilderContext, ginject.IServiceCollection]

type HostBuilder struct {
	_configureAppConfigurationBuilder 	core.EVENT_A2[IHostBuilderContext, configuration.IConfigurationBuilder]
	_configureServices                	core.EVENT_A2[IHostBuilderContext, ginject.IServiceCollection]
	_configuration					  	configuration.IConfiguration
	_environment						IHostEnvironment
	_services    						core.IServiceProvider
	_properties  						map[any]any
	_context                          	*hostBuilderContext
	_options 							*HostOptions
	_logger  							logging.ILogger
	_hostBuilt                        	bool
}

func (t *HostBuilder) Ctor() {
	t._environment = core.New[*HostEnvironment]()
	t._properties = make(map[any]any)
	t._configureServices = serviceEvent
	t._configureAppConfigurationBuilder = appEvent
	t._context = &hostBuilderContext{ _properties: t._properties, _environment: t._environment }
	t._logger = core.New[*logging.Logger]()
}

func (t *HostBuilder) Properties() map[any]any {
	return t._properties
}

func (t *HostBuilder)  ConfigureEnvironment(f func(env IHostEnvironment)) IHostBuilder {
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
	t._environment.EnvironmentName().Set(env)
	return t
}
func (t *HostBuilder) UseContentRoot(path string) IHostBuilder {
	t._environment.ContentRootPath().Set(path)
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
	t._hostBuilt = true
	hostServices := t.buildServices()
	provider := hostServices.BuildServiceProvider(nil)
	t._options.Environment =  t._context.HostingEnvironment().Get().EnvironmentName().Get()
	t._options.ContentRootPath = t._context.HostingEnvironment().Get().ContentRootPath().Get()
	t._options.ShutdownTimeout = time.Second * 5
	t._options.SuppressStatusMessages = false
	__logf("%c[1;40;32m%s - %s%c[0m", 0x1b, "initialize application dependency services", 0x1b, "ok")
	time.Sleep(time.Millisecond * 10)
	h := core.New[*Host](provider, t._configuration, t._options, t._logger)
	return h
}

func (t *HostBuilder) buildServices() ginject.IServiceCollection {
	services := core.New[*ginject.ServiceCollection]()
	//ginject.AddSingletonByFactory(func(core.IServiceProvider) HostOptions {
	//	return &t._options
	//}, services)
	//ginject.AddSingletonByFactory(func(core.IServiceProvider) IHostEnvironment {
	//	return t._environment
	//}, services)
	//ginject.AddSingletonByFactory(func(core.IServiceProvider) hostBuilderContext {
	//	return t._context
	//}, services)
	confBuilder := core.New[*configuration.Builder]()
	var filename string
	if ok := t._context.HostingEnvironment().Get().IsProduction(); ok {
		filename = "app.json"
	} else {
		filename = "app.dev.json"
	}
	confBuilder.AddJsonFile(filename, false, false)
	t._context._configuration = confBuilder.Build()
	t._configureAppConfigurationBuilder.Invoke(t._context, confBuilder)
	t._configuration = confBuilder.Build()
	ginject.AddSingletonByFactory(func(core.IServiceProvider) configuration.IConfiguration {
		return t._configuration
	}, services)
	services.AddTransient(core.TypeOf[logging.ILogger](), core.TypeOf[*logging.Logger]())
	ginject.AddTransient[ginject.IServiceProviderFactory, *ginject.DefaultServiceProviderFactory](services)
	t._configureServices.Invoke(t._context, services)
	return services
}

