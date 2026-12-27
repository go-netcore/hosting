// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package hosting

import "time"

type HostOptions struct {
	Environment            string
	StartupPackage         string
	ContentRootPath        string
	ShutdownTimeout        time.Duration
	PreventHostingStartup  bool
	SuppressStatusMessages bool
	DetailedErrors         bool
	CaptureStartupErrors   bool
}

func (t *HostOptions) Ctor() {
	t.ShutdownTimeout = time.Second * 5
}
