// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package hosting

import (
	"github.com/go-netcore/abs/configuration"
	"github.com/go-netcore/core"
)

// IHostBuilderContext provides relevant parameters during host construction.
type IHostBuilderContext interface {
	// Properties get or set properties of host.
	Properties() map[any]any
	// Configuration get or set the host configuration.
	Configuration() core.Property[configuration.IConfiguration]
	// HostingEnvironment get or set the host environment.
	HostingEnvironment() core.Property[IHostEnvironment]
}
