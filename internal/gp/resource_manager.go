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
	"sync"
	"time"
)

// gp_resource_manager can only change with a cluster restart, so a short
// cache saves a database round trip on every UI page load while still
// picking up a change after a restart.
const resourceManagerCacheTTL = time.Minute

var (
	resourceManagerCache struct {
		sync.Mutex
		mode      string
		fetchedAt time.Time
	}
	queryResourceManager = queryResourceManagerFromDB
	resourceManagerNow   = time.Now
)

// GetResourceManager returns the active coordinator's resource management
// mode: queue, group or group-v2. Successful lookups are cached for
// resourceManagerCacheTTL; errors are not cached.
func GetResourceManager(ctx context.Context) (string, error) {
	resourceManagerCache.Lock()
	defer resourceManagerCache.Unlock()
	if resourceManagerCache.mode != "" && resourceManagerNow().Sub(resourceManagerCache.fetchedAt) < resourceManagerCacheTTL {
		return resourceManagerCache.mode, nil
	}
	mode, err := queryResourceManager(ctx)
	if err != nil {
		return "", err
	}
	resourceManagerCache.mode = mode
	resourceManagerCache.fetchedAt = resourceManagerNow()
	return mode, nil
}

// UsesResourceGroups reports whether mode is a resource group mode.
func UsesResourceGroups(mode string) bool {
	return mode == "group" || mode == "group-v2"
}

func resetResourceManagerCache() {
	resourceManagerCache.Lock()
	resourceManagerCache.mode = ""
	resourceManagerCache.fetchedAt = time.Time{}
	resourceManagerCache.Unlock()
}

func queryResourceManagerFromDB(ctx context.Context) (string, error) {
	if db == nil {
		return "", fmt.Errorf("internal - DB not initialized")
	}
	var rows []struct {
		Mode string `db:"mode"`
	}
	if err := db.ExecQueryNoRetry(ctx, "SELECT current_setting('gp_resource_manager') AS mode", &rows); err != nil {
		return "", err
	}
	if len(rows) != 1 {
		return "", fmt.Errorf("unexpected resource manager query result")
	}
	return rows[0].Mode, nil
}
