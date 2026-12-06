// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package hosting

import (
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/IO"
)

// IHostEnvironment provides host environment variable.
type IHostEnvironment interface {
	// ApplicationName get or set the application name.
	ApplicationName() core.Property[string]
	// EnvironmentName get or set the environment name.
	EnvironmentName() core.Property[string]
	// ContentRootPath get or set the content root path.
	ContentRootPath() core.Property[string]
	// ContentRootFileProvider get or set the file provider for content root.
	ContentRootFileProvider() core.Property[IO.IFileProvider]
	IsDevelopment() bool
	IsProduction() bool
	IsEnvironment(string) bool
}
