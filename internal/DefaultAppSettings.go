// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

type DefaultAppSettings struct {
	Logging LoggingOptions `json:"logging"`
}

func (t *DefaultAppSettings) Ctor() {
	t.Logging.Information = true
	t.Logging.Warning = true
	t.Logging.Debug = true
	t.Logging.Error = true
}

type LoggingOptions struct {
	Information bool `json:"information"`
	Warning     bool `json:"warning"`
	Debug       bool `json:"debug"`
	Error       bool `json:"error"`
}
