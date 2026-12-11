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

package fastechodb

import (
	"unicode/utf8"
)

// Tempo stores at most 2048 bytes per attribute, and a batch insert or update
// with inline values can be megabytes, so the SQL in logs and spans is cut.
const maxQueryBytes = 2048

func truncateSQL(q string) string {
	if len(q) <= maxQueryBytes {
		return q
	}

	end := maxQueryBytes
	for end > 0 && !utf8.RuneStart(q[end]) {
		end--
	}

	return q[:end]
}
