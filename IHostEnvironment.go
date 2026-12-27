// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package hosting

import (
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/IO"
)

// IHostEnvironment exposes the host's application name, environment name,
// content root path, and content-root file provider.
type IHostEnvironment interface {
	// ApplicationName gets or sets the application name.
	ApplicationName() core.Property[string]
	// EnvironmentName gets or sets the environment name.
	EnvironmentName() core.Property[string]
	// ContentRootPath gets or sets the content root path.
	ContentRootPath() core.Property[string]
	// ContentRootFileProvider gets or sets the file provider for the content
	// root.
	ContentRootFileProvider() core.Property[IO.IFileProvider]
	IsDevelopment() bool
	IsProduction() bool
	IsEnvironment(string) bool
}
