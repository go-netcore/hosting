// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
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
	// Properties for builder.
	Properties() map[any]any
	// ConfigureEnvironment configure the environment variables of
	// the host.
	ConfigureEnvironment(f func(env IHostEnvironment)) IHostBuilder
	// ConfigureAppConfiguration configure host configuration by delegate.
	ConfigureAppConfiguration(configure func(ctx IHostBuilderContext, configuration configuration.IConfigurationBuilder)) IHostBuilder
	// ConfigureServices configure IoC services for the host.
	ConfigureServices(configure func(ctx IHostBuilderContext, services ginject.IServiceCollection)) IHostBuilder
	// UseEnvironment configure environment for the host, eg: production, debug, development...
	UseEnvironment(environment string) IHostBuilder
	// UseContentRoot configure the host root directory.
	UseContentRoot(path string) IHostBuilder
	// ConfigureLogging configure logger options for the host.
	ConfigureLogging(configure func(options *logging.Options)) IHostBuilder
	// Build the host instance.
	Build() hosting.IHost
}
