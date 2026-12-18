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

package auth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionRoundTripAndExpiry(t *testing.T) {
	now := time.Unix(1700000000, 0)
	manager := NewManager("test-secret", time.Hour)
	manager.now = func() time.Time { return now }
	token, err := manager.Issue("alice", RoleOperator)
	require.NoError(t, err)
	identity, err := manager.Verify(token)
	require.NoError(t, err)
	assert.Equal(t, "alice", identity.Username)
	assert.Equal(t, RoleOperator, identity.Role)
	assert.Equal(t, now.Add(time.Hour), identity.ExpiresAt)

	_, err = manager.Verify(token + "x")
	assert.Error(t, err)
	other := NewManager("another-secret", time.Hour)
	other.now = manager.now
	_, err = other.Verify(token)
	assert.Error(t, err)

	manager.now = func() time.Time { return now.Add(2 * time.Hour) }
	_, err = manager.Verify(token)
	assert.Error(t, err)
}
