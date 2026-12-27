// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package hosting

import (
	"strings"
	"time"

	absConfiguration "github.com/go-netcore/abs/configuration"
	"github.com/go-netcore/configuration"
	"github.com/go-netcore/core"
)

// hostConfigurationBuilder records source registration while configuration
// callbacks run. If a callback replaces the hosting environment, Build creates a
// new configuration builder so the default configuration file and base path are
// selected from the final environment.
type hostConfigurationBuilder struct {
	_builder configuration.IConfigurationBuilder
	_actions []configurationReplayAction
}

type configurationReplayAction func(configuration.IConfigurationBuilder, string)

func (t *hostConfigurationBuilder) Ctor_(builder configuration.IConfigurationBuilder) {
	if builder == nil {
		panic("configuration builder cannot be nil")
	}
	t._builder = builder
}

func (t *hostConfigurationBuilder) Properties() map[string]any {
	return t._builder.Properties()
}

func (t *hostConfigurationBuilder) SetProperty(key string, value any) {
	t._builder.SetProperty(key, value)
}

func (t *hostConfigurationBuilder) GetProperty(key string) (any, bool) {
	return t._builder.GetProperty(key)
}

func (t *hostConfigurationBuilder) Sources() []absConfiguration.IConfigurationSource {
	return t._builder.Sources()
}

func (t *hostConfigurationBuilder) Add(source absConfiguration.IConfigurationSource) absConfiguration.IConfigurationBuilder {
	if source == nil {
		panic("configuration source cannot be nil")
	}
	originalBasePath := source.BasePath().Get()
	t._builder.Add(source)
	t._actions = append(t._actions, func(builder configuration.IConfigurationBuilder, basePath string) {
		if originalBasePath == "" {
			source.BasePath().Set(basePath)
		}
		builder.Add(source)
	})
	return t
}

func (t *hostConfigurationBuilder) SetBasePath(path string) absConfiguration.IConfigurationBuilder {
	t._builder.SetBasePath(path)
	t._actions = append(t._actions, func(builder configuration.IConfigurationBuilder, _ string) {
		builder.SetBasePath(path)
	})
	return t
}

func (t *hostConfigurationBuilder) SetFileLoadExceptionHandler(handler core.A1[absConfiguration.IFileLoadExceptionContext]) {
	t._builder.SetFileLoadExceptionHandler(handler)
}

func (t *hostConfigurationBuilder) GetFileLoadExceptionHandler() core.A1[absConfiguration.IFileLoadExceptionContext] {
	return t._builder.GetFileLoadExceptionHandler()
}

func (t *hostConfigurationBuilder) ReloadDelay() core.Property[time.Duration] {
	return t._builder.ReloadDelay()
}

func (t *hostConfigurationBuilder) Build() absConfiguration.IConfigurationRoot {
	return t._builder.Build()
}

func (t *hostConfigurationBuilder) AddJsonFile(path string, optional, reloadOnChange bool) configuration.IConfigurationBuilder {
	t._builder.AddJsonFile(path, optional, reloadOnChange)
	t._actions = append(t._actions, func(builder configuration.IConfigurationBuilder, _ string) {
		builder.AddJsonFile(path, optional, reloadOnChange)
	})
	return t
}

func (t *hostConfigurationBuilder) AddJsonFileByFactory(action func(source absConfiguration.IConfigurationSource), optional, reloadOnChange bool) configuration.IConfigurationBuilder {
	t._builder.AddJsonFileByFactory(action, optional, reloadOnChange)
	t._actions = append(t._actions, func(builder configuration.IConfigurationBuilder, _ string) {
		builder.AddJsonFileByFactory(action, optional, reloadOnChange)
	})
	return t
}

func (t *hostConfigurationBuilder) replay(builder configuration.IConfigurationBuilder, basePath string) {
	for _, action := range t._actions {
		action(builder, basePath)
	}
}

type hostEnvironmentSnapshot struct {
	_name        string
	_contentRoot string
}

func snapshotHostEnvironment(environment IHostEnvironment) hostEnvironmentSnapshot {
	return hostEnvironmentSnapshot{
		_name:        environment.EnvironmentName().Get(),
		_contentRoot: environment.ContentRootPath().Get(),
	}
}

func (t hostEnvironmentSnapshot) changed(environment IHostEnvironment) bool {
	return !strings.EqualFold(t._name, environment.EnvironmentName().Get()) ||
		t._contentRoot != environment.ContentRootPath().Get()
}
