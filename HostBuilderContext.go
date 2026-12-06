// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package hosting

//***************************************************************************
//* Context of Host builder
//*
//* Create by 18lii 2023-1-13
//*
//***************************************************************************

import (
	"github.com/go-netcore/abs/configuration"
	"github.com/go-netcore/core"
)

type hostBuilderContext struct {
	_properties    map[any]any
	_configuration configuration.IConfiguration
	_environment   IHostEnvironment
}

func (t *hostBuilderContext) Properties() map[any]any {
	return t._properties
}

func (t *hostBuilderContext) Configuration() core.Property[configuration.IConfiguration] {
	return core.PropertyFactory(func() configuration.IConfiguration {
		return t._configuration
	}, func(c configuration.IConfiguration) {
		t._configuration = c
	})
}

func (t *hostBuilderContext) HostingEnvironment() core.Property[IHostEnvironment] {
	return core.PropertyFactory(func() IHostEnvironment {
		return t._environment
	}, func(c IHostEnvironment) {
		t._environment = c
	})
}

func (t *hostBuilderContext) Ctor(properties map[any]any) {
	if properties == nil {
		panic("argument properties is nil in hosting builder context")
	}
	t._properties = properties
}
