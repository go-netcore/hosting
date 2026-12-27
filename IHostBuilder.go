// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package hosting

//***************************************************************************
//* Host builder
//*
//* Create by 18lii 2023-1-13
//*
//***************************************************************************

import (
	"github.com/go-netcore/abs/hosting"
	"github.com/go-netcore/configuration"
	"github.com/go-netcore/core/logging"
	"github.com/go-netcore/ginject"
)

// IHostBuilder provides the builder to configure the host.
type IHostBuilder interface {
	// Properties returns the mutable property map associated with the builder.
	Properties() map[any]any
	// ConfigureEnvironment configures the host environment.
	ConfigureEnvironment(f func(env IHostEnvironment)) IHostBuilder
	// ConfigureAppConfiguration appends a callback that configures application
	// configuration.
	ConfigureAppConfiguration(configure func(ctx IHostBuilderContext, configuration configuration.IConfigurationBuilder)) IHostBuilder
	// ConfigureServices appends a callback that configures dependency-injection
	// services for the host.
	ConfigureServices(configure func(ctx IHostBuilderContext, services ginject.IServiceCollection)) IHostBuilder
	// UseEnvironment sets the environment name, for example development or
	// production.
	UseEnvironment(environment string) IHostBuilder
	// UseContentRoot sets the content root used to resolve configuration files.
	UseContentRoot(path string) IHostBuilder
	// ConfigureLogging configures logging options for the host.
	ConfigureLogging(configure func(options *logging.Options)) IHostBuilder
	// Build creates the host. A builder can build only one host.
	Build() hosting.IHost
}
