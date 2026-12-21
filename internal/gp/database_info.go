// Licensed to the Apache Software Foundation (ASF) under one or more
// contributor license agreements. See the NOTICE file distributed
// with this work for additional information regarding copyright
// ownership. The ASF licenses this file to You under the Apache
// License, Version 2.0 (the "License"); you may not use this file
// except in compliance with the License. You may obtain a copy of the
// License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
// implied. See the License for the specific language governing
// permissions and limitations under the License.

package gp

import (
	"regexp"
	"strings"
)

// DatabaseInfo is the parsed identity returned by SELECT version().
type DatabaseInfo struct {
	System          string `json:"system"`
	Version         string `json:"version"`
	PostgresVersion string `json:"postgresVersion"`
	Build           string `json:"build,omitempty"`
	Platform        string `json:"platform,omitempty"`
	Raw             string `json:"raw"`
}

var databaseVersionPattern = regexp.MustCompile(`^PostgreSQL\s+(\S+)\s+\((.+)\)\s+on\s+([^,\s]+)`)

// ParseDatabaseInfo extracts the database product, release, PostgreSQL base
// version, build and platform from a SELECT version() string.
func ParseDatabaseInfo(raw string) DatabaseInfo {
	raw = strings.TrimSpace(raw)
	info := DatabaseInfo{Raw: raw}

	matches := databaseVersionPattern.FindStringSubmatch(raw)
	if len(matches) != 4 {
		fields := strings.Fields(raw)
		if len(fields) > 0 {
			info.System = fields[0]
		}
		if len(fields) > 1 {
			info.Version = fields[1]
		}
		return info
	}

	info.PostgresVersion = matches[1]
	info.Platform = matches[3]
	product := strings.TrimSpace(matches[2])
	if index := strings.LastIndex(product, " build "); index >= 0 {
		info.Build = strings.TrimSpace(product[index+len(" build "):])
		product = strings.TrimSpace(product[:index])
	}

	if index := strings.LastIndex(product, " "); index > 0 {
		candidate := product[index+1:]
		if candidate != "" && candidate[0] >= '0' && candidate[0] <= '9' {
			info.System = strings.TrimSpace(product[:index])
			info.Version = candidate
			return info
		}
	}
	info.System = product
	return info
}
