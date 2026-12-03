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
	"strings"
)

const (
	// LogLevel is the environment variable name for the log level.
	LogLevel = "LOG_LEVEL"

	DebugLogLevel = "debug"
	InfoLogLevel  = "info"
	WarnLogLevel  = "warn"
	ErrorLogLevel = "error"

	// Deprecated: use DebugLogLevel/InfoLogLevel/WarnLogLevel.
	DevLogLevel = "dev"
	// Deprecated: use DebugLogLevel/InfoLogLevel/WarnLogLevel.
	TestLogLevel = "test"
	// Deprecated: use DebugLogLevel/InfoLogLevel/WarnLogLevel.
	ProdLogLevel = "prod"
)

var (
	logLevels           = []string{DebugLogLevel, InfoLogLevel, WarnLogLevel, ErrorLogLevel}
	deprecatedLogLevels = map[string]string{
		DevLogLevel:  DebugLogLevel,
		TestLogLevel: InfoLogLevel,
		ProdLogLevel: WarnLogLevel,
	}
)

// NewLogLevelVar returns the canonical LOG_LEVEL variable: defaults to info.
// Deliberately not constrained via OneOf: an unknown value must not fail
// startup — consumers normalize it through GetLogLevel (warn + info fallback),
// matching pre-OTel releases. Fresh *Var per call so Maps don't alias it.
func NewLogLevelVar() *Var {
	return &Var{
		DefaultValue: InfoLogLevel,
	}
}

// GetLogLevel reads LOG_LEVEL and returns one of debug, info, warn or error.
// It falls back to info when unset or unknown, and maps the deprecated
// dev, test and prod values. Unknown and deprecated values warn.
func GetLogLevel() string {
	raw := os.Getenv(LogLevel)
	level := strings.ToLower(strings.TrimSpace(raw))
	if slices.Contains(logLevels, level) {
		return level
	}
	if mapped, ok := deprecatedLogLevels[level]; ok {
		fmt.Printf("%s=%q is deprecated, use %q\n", LogLevel, raw, mapped)
		return mapped
	}
	if level != "" {
		fmt.Printf("no valid %s set (%q), falling back to %s\n", LogLevel, raw, InfoLogLevel)
	}
	return InfoLogLevel
}
