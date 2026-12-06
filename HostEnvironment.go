// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package hosting

import (
	"strings"
	"sync"

	"github.com/go-netcore/core"
	"github.com/go-netcore/core/IO"
	"github.com/go-netcore/hosting/internal"
)

type HostEnvironment struct {
	_mu                      sync.RWMutex
	_envName                 string
	_appName                 string
	_webRoot                 string
	_contentRoot             string
	_contentRootFileProvider IO.IFileProvider
	_webRootFileProvider     IO.IFileProvider
}

func (t *HostEnvironment) Ctor() {
	t._envName = internal.Development
}

func (t *HostEnvironment) ContentRootFileProvider() core.Property[IO.IFileProvider] {
	return core.PropertyFactory(func() IO.IFileProvider {
		t._mu.RLock()
		defer t._mu.RUnlock()
		return t._contentRootFileProvider
	}, func(f IO.IFileProvider) {
		t._mu.Lock()
		defer t._mu.Unlock()
		t._contentRootFileProvider = f
	})
}

func (t *HostEnvironment) WebRootFileProvider() core.Property[IO.IFileProvider] {
	return core.PropertyFactory(func() IO.IFileProvider {
		t._mu.RLock()
		defer t._mu.RUnlock()
		return t._webRootFileProvider
	}, func(f IO.IFileProvider) {
		t._mu.Lock()
		defer t._mu.Unlock()
		t._webRootFileProvider = f
	})
}

func (t *HostEnvironment) ApplicationName() core.Property[string] {
	return core.PropertyFactory(func() string {
		t._mu.RLock()
		defer t._mu.RUnlock()
		return t._appName
	}, func(s string) {
		t._mu.Lock()
		defer t._mu.Unlock()
		t._appName = s
	})
}
func (t *HostEnvironment) EnvironmentName() core.Property[string] {
	return core.PropertyFactory(func() string {
		t._mu.RLock()
		defer t._mu.RUnlock()
		return t._envName
	}, func(s string) {
		t._mu.Lock()
		defer t._mu.Unlock()
		t._envName = s
	})
}
func (t *HostEnvironment) WebRootPath() core.Property[string] {
	return core.PropertyFactory(func() string {
		t._mu.RLock()
		defer t._mu.RUnlock()
		return t._webRoot
	}, func(s string) {
		t._mu.Lock()
		defer t._mu.Unlock()
		t._webRoot = s
	})
}
func (t *HostEnvironment) ContentRootPath() core.Property[string] {
	return core.PropertyFactory(func() string {
		t._mu.RLock()
		defer t._mu.RUnlock()
		return t._contentRoot
	}, func(s string) {
		t._mu.Lock()
		defer t._mu.Unlock()
		t._contentRoot = s
	})
}

func (t *HostEnvironment) IsDevelopment() bool {
	return t.IsEnvironment(internal.Development)
}

func (t *HostEnvironment) IsProduction() bool {
	return t.IsEnvironment(internal.Production)
}

func (t *HostEnvironment) IsEnvironment(n string) bool {
	t._mu.RLock()
	defer t._mu.RUnlock()
	return strings.EqualFold(t._envName, n)
}
