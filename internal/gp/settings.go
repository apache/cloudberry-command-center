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
	"context"
	"fmt"
	"time"
)

type GpSetting struct {
	Name      string `json:"name" db:"name"`
	Setting   string `json:"setting" db:"setting"`
	Unit      string `json:"unit" db:"unit"`
	Category  string `json:"category" db:"category"`
	ShortDesc string `json:"short_desc" db:"short_desc"`
	Default   string `json:"default_setting" db:"default_setting"`
	Source    string `json:"source" db:"source"` // default, configuration file, ALTER SYSTEM, etc.
}

type GpSettingsConfiguration []GpSetting

const (
	GpSettingsConfig = "GpSettingsConfig"
	SettingsQ        = `
SELECT
  name,
  setting,
  COALESCE(unit, '') AS unit,
  COALESCE(category, '') AS category,
  COALESCE(short_desc, '') AS short_desc,
  COALESCE(boot_val, '') AS default_setting,
  COALESCE(source, '') AS source
FROM pg_settings
ORDER BY category, name
`
)

// GetGpSettings queries pg_settings and returns all configuration parameters
func GetGpSettings(ctx context.Context, durability time.Duration) (GpSettingsConfiguration, error) {
	cachedItem, ok := GetCachedItem(GpSettingsConfig)
	if ok && checkCacheItem(cachedItem, durability) {
		return cachedItem.ItemValue.(GpSettingsConfiguration), nil
	}

	settings := make(GpSettingsConfiguration, 0)
	if db == nil {
		return settings, fmt.Errorf("internal - DB not initialized")
	}

	err := db.ExecQuery(ctx, SettingsQ, &settings)
	if err != nil {
		return nil, err
	}

	SetCachedItem(GpSettingsConfig, &CacheItem{
		ItemValue:   settings,
		Status:      CacheOk,
		RefreshDate: time.Now(),
	})

	return settings, nil
}
