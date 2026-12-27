// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package hosting

import (
	"reflect"

	"github.com/go-netcore/abs/configuration"
	"github.com/go-netcore/core"
)

type configurationOwnershipState uint8

const (
	configurationOwned configurationOwnershipState = iota
	configurationRetired
	configurationDisposed
)

type configurationOwnershipEntry struct {
	_configuration configuration.IConfiguration
	_state         configurationOwnershipState
}

// configurationOwnership 跟踪一次 HostBuilder.Build 期间安装的配置。
// 被替换的配置先进入退役集合，构建成功后再由构建器释放；构建失败时全部释放。
type configurationOwnership struct {
	_entries  []*configurationOwnershipEntry
	_tracking bool
}

func newConfigurationOwnership() *configurationOwnership {
	return &configurationOwnership{_tracking: true}
}

func (t *configurationOwnership) activate(configuration configuration.IConfiguration) {
	if !t._tracking || configuration == nil {
		return
	}
	if entry := t.find(configuration); entry != nil {
		if entry._state != configurationDisposed {
			entry._state = configurationOwned
		}
		return
	}
	t._entries = append(t._entries, &configurationOwnershipEntry{
		_configuration: configuration,
		_state:         configurationOwned,
	})
}

func (t *configurationOwnership) replace(previous configuration.IConfiguration, current configuration.IConfiguration) {
	if !t._tracking {
		return
	}
	if sameConfiguration(previous, current) {
		t.activate(current)
		return
	}
	if previous != nil {
		if entry := t.find(previous); entry != nil {
			if entry._state == configurationOwned {
				entry._state = configurationRetired
			}
		} else {
			t._entries = append(t._entries, &configurationOwnershipEntry{
				_configuration: previous,
				_state:         configurationRetired,
			})
		}
	}
	t.activate(current)
}

func (t *configurationOwnership) stopTracking() {
	t._tracking = false
}

// disposeRetired 释放已被最终配置取代的资源；调用方需要让异常继续传播，
// 由 Build 的失败回滚处理其余资源。
func (t *configurationOwnership) disposeRetired() {
	for index := len(t._entries) - 1; index >= 0; index-- {
		entry := t._entries[index]
		if entry._state != configurationRetired {
			continue
		}
		entry._state = configurationDisposed
		disposeConfiguration(entry._configuration)
	}
}

// disposeAllSafely 在 Build 失败时释放所有尚未释放的配置，并隔离释放异常，
// 避免清理 panic 覆盖构建阶段的原始 panic。
func (t *configurationOwnership) disposeAllSafely() {
	t._tracking = false
	for index := len(t._entries) - 1; index >= 0; index-- {
		entry := t._entries[index]
		if entry._state == configurationDisposed {
			continue
		}
		entry._state = configurationDisposed
		disposeConfigurationSafely(entry._configuration)
	}
}

func (t *configurationOwnership) find(configuration configuration.IConfiguration) *configurationOwnershipEntry {
	for _, entry := range t._entries {
		if sameConfiguration(entry._configuration, configuration) {
			return entry
		}
	}
	return nil
}

func sameConfiguration(left configuration.IConfiguration, right configuration.IConfiguration) bool {
	leftType := reflect.TypeOf(left)
	if leftType == nil || leftType != reflect.TypeOf(right) || !leftType.Comparable() {
		return false
	}
	return left == right
}

func disposeConfiguration(configuration configuration.IConfiguration) {
	if disposer, ok := configuration.(core.IDisposable); ok {
		disposer.Dispose()
	}
}

func disposeConfigurationSafely(configuration configuration.IConfiguration) {
	defer func() {
		_ = recover()
	}()
	disposeConfiguration(configuration)
}

func disposeServiceProviderSafely(provider core.IServiceProvider) {
	if provider == nil {
		return
	}
	defer func() {
		_ = recover()
	}()
	if disposer, ok := provider.(core.IDisposable); ok {
		disposer.Dispose()
	}
}
