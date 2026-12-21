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

package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAlertsConfigValidate(t *testing.T) {
	cfg := DefaultAlertsConfig()
	require.NoError(t, cfg.Validate())
	assert.Equal(t, 30*time.Second, cfg.ResolveFor)
	assert.True(t, cfg.DataCollectionError.Enabled)
	assert.Equal(t, "warning", cfg.DataCollectionError.Severity)
	assert.Equal(t, time.Minute, cfg.DataCollectionError.For)

	for _, limit := range []int{0, -1} {
		bad := DefaultAlertsConfig()
		bad.HistoryLimit = limit
		assert.Error(t, bad.Validate(), "history_limit=%d", limit)
	}

	bad := DefaultAlertsConfig()
	bad.ResolveFor = -time.Second
	assert.Error(t, bad.Validate())

	bad = DefaultAlertsConfig()
	bad.DataCollectionError.Severity = "info"
	assert.Error(t, bad.Validate())
}
