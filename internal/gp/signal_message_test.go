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
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func TestSignalMessage(t *testing.T) {
	for _, tc := range []struct{ name, user, reason, want string }{
		{"nothing given", "", "", "cancelled by admin from console"},
		{"user only", "alice", " \n", "CC alice: cancelled from console"},
		{"reason only", "", "maintenance", "CC: maintenance"},
		{"both", "alice", "维护窗口", "CC alice: 维护窗口"},
		{"control characters", "al\x00ice", "a\r\nb\tc\x1b[31md\x7f\u0085e", "CC alice: a b c[31md e"},
		{"invalid UTF-8", "alice", "ok\xff\xfe", "CC alice: ok"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, SignalMessage(tc.user, tc.reason))
		})
	}
}

func TestSignalMessageFitsServerBuffer(t *testing.T) {
	// User names of different lengths move the cut to every position inside a
	// three-byte character.
	for _, user := range []string{"", "a", "ab", "abc", strings.Repeat("u", 63), strings.Repeat("管", 60)} {
		message := SignalMessage(user, strings.Repeat("维护", 100))
		require.True(t, utf8.ValidString(message), user)
		require.LessOrEqual(t, len(message), 127, user)
		require.Greater(t, len(message), 127-3, user)
	}
	require.Len(t, SignalMessage("alice", strings.Repeat("x", 500)), 127)
	require.LessOrEqual(t, len(CleanReason(strings.Repeat("维护", 100))), 127)
}
