// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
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
	// Configuration get or set the host configuration. A value assigned before
	// Build completes becomes the configuration exposed by the final host.
	Configuration() core.Property[configuration.IConfiguration]
	// HostingEnvironment get or set the host environment. A replacement assigned
	// during configuration or service callbacks is synchronized to HostOptions
	// and dependency injection before the host is constructed.
	HostingEnvironment() core.Property[IHostEnvironment]
}
