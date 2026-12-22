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
	"unicode"
	"unicode/utf8"
)

const (
	// maxSignalMessageBytes is what fits in the server's 128-byte buffer for
	// cancel and terminate messages, which also holds a terminating zero.
	maxSignalMessageBytes = 127

	defaultSignalMessage = "cancelled by admin from console"
)

// CleanReason makes a user-supplied reason safe to show in a client error and
// in the server log. White space, line breaks included, becomes one space,
// other control characters are removed, and the result has at most
// maxSignalMessageBytes bytes of valid UTF-8.
func CleanReason(reason string) string {
	printable := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !unicode.IsSpace(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(reason, ""))
	return truncateUTF8(strings.Join(strings.Fields(printable), " "), maxSignalMessageBytes)
}

// SignalMessage returns the message passed to pg_cancel_backend or
// pg_terminate_backend. It names the user who asked, when known, and is cut to
// the size the server keeps.
func SignalMessage(user, reason string) string {
	user, reason = CleanReason(user), CleanReason(reason)
	if user == "" && reason == "" {
		return defaultSignalMessage
	}
	if reason == "" {
		reason = "cancelled from console"
	}
	prefix := "CC: "
	if user != "" {
		prefix = "CC " + user + ": "
	}
	return truncateUTF8(prefix+reason, maxSignalMessageBytes)
}

// truncateUTF8 cuts valid UTF-8 text to at most limit bytes without splitting
// a character.
func truncateUTF8(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}
