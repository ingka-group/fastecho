// Copyright © 2026 Ingka Holding B.V. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// You may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package banner prints the startup banner sections, so every section of the
// boot output shares one format and column width.
package banner

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"golang.org/x/term"
)

var (
	out      io.Writer = os.Stdout
	terminal           = term.IsTerminal(int(os.Stdout.Fd()))
	now                = time.Now

	nonKeyChars = regexp.MustCompile(`[^a-z0-9]+`)
)

// PrintBoot prints the boot banner line in a terminal, or one JSON line with
// the fastecho version outside a terminal.
func PrintBoot(ver string) {
	if terminal {
		fmt.Fprintf(out, "\n⚡ fastecho %s: booting\n", ver)
		return
	}
	writeJSON(map[string]any{
		"level":            "info",
		"ts":               now().UTC().Format(time.RFC3339),
		"msg":              "startup",
		"fastecho_version": ver,
	})
}

// PrintToTerminal prints to stdout only when stdout is a terminal.
func PrintToTerminal(format string, args ...any) {
	if terminal {
		fmt.Fprintf(out, format, args...)
	}
}

// PrintList prints a titled list on stdout. In a terminal it prints every
// item; otherwise it prints one JSON line with the items as an array under key.
func PrintList(title, key string, items []string) {
	if terminal {
		fmt.Fprintf(out, "\n%s\n", title)
		for _, item := range items {
			fmt.Fprintf(out, "  %s\n", item)
		}
		fmt.Fprintln(out)
		return
	}

	if items == nil {
		items = []string{}
	}
	line := newStartupLine(title)
	line[safeKey(line, key)] = items
	writeJSON(line)
}

// PrintSection prints a titled key/value block on stdout. kvs alternate key, value.
// In a terminal it prints aligned text; otherwise it prints one JSON line.
func PrintSection(title string, kvs ...string) {
	if terminal {
		fmt.Fprintf(out, "\n%s\n", title)
		for i := 0; i+1 < len(kvs); i += 2 {
			fmt.Fprintf(out, "  %-22s : %s\n", kvs[i], kvs[i+1])
		}
		return
	}

	line := newStartupLine(title)
	for i := 0; i+1 < len(kvs); i += 2 {
		line[safeKey(line, kvs[i])] = kvs[i+1]
	}
	writeJSON(line)
}

func writeJSON(line map[string]any) {
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(line)
}

func newStartupLine(title string) map[string]any {
	return map[string]any{
		"level":   "info",
		"ts":      now().UTC().Format(time.RFC3339),
		"msg":     "startup",
		"section": title,
	}
}

func safeKey(line map[string]any, raw string) string {
	key := strings.Trim(nonKeyChars.ReplaceAllString(strings.ToLower(raw), "_"), "_")
	if _, taken := line[key]; taken {
		return "field_" + key
	}
	return key
}
