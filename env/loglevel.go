// Copyright © 2026 Ingka Holding B.V. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// You may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// 	  http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package env

import (
	"fmt"
	"os"
	"slices"
)

const (
	// LogLevel is the environment variable name for the log level.
	LogLevel = "LOG_LEVEL"

	DebugLogLevel = "debug"
	InfoLogLevel  = "info"
	WarnLogLevel  = "warn"
	ErrorLogLevel = "error"
)

var logLevels = []string{DebugLogLevel, InfoLogLevel, WarnLogLevel, ErrorLogLevel}

// NewLogLevelVar returns a fresh *Var for LOG_LEVEL so Maps do not alias it.
func NewLogLevelVar() *Var {
	return &Var{
		DefaultValue: InfoLogLevel,
		OneOf:        slices.Clone(logLevels),
	}
}

// GetLogLevel returns LOG_LEVEL, falling back to info (with a warning) if invalid.
func GetLogLevel() string {
	level := os.Getenv(LogLevel)
	if slices.Contains(logLevels, level) {
		return level
	}
	if level != "" {
		fmt.Printf("no valid %s set (%q), falling back to %s\n", LogLevel, level, InfoLogLevel)
	}
	return InfoLogLevel
}
