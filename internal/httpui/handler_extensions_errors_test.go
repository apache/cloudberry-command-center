// Licensed to the Apache Software Foundation (ASF) under one or more
// contributor license agreements. See the NOTICE file distributed
// with this work for additional information regarding copyright
// ownership. The ASF licenses this file to You under the Apache
// License, Version 2.0 (the "License"); you may not use this file
// except in compliance with the License. You may obtain a copy of
// the License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
// implied. See the License for the specific language governing
// permissions and limitations under the License.

package httpui

import (
	"testing"

	pbm "github.com/apache/cloudberry-command-center/api/proto/agent_coordinator"
)

func TestExtensionDatabaseResponsesPreserveErrors(t *testing.T) {
	resp := &pbm.GetGPExtensionsResponse{Databases: []*pbm.DatabaseExtensionsInfo{
		{
			DatabaseName: "analytics",
			Extensions:   []*pbm.Extension{{Name: "plpgsql", Version: "1.0"}},
		},
		{
			DatabaseName: "broken_db",
			Error:        "permission denied for database broken_db",
		},
	}}
	got := extensionDatabaseResponses(resp)
	if len(got) != 2 {
		t.Fatalf("expected 2 database entries, got %d", len(got))
	}
	if got[1]["databaseName"] != "broken_db" {
		t.Fatalf("unexpected database entry: %#v", got[1])
	}
	if got[1]["error"] != "permission denied for database broken_db" {
		t.Fatalf("database error was dropped: %#v", got[1])
	}
	if _, ok := got[0]["error"]; ok {
		t.Fatalf("empty error should not be emitted: %#v", got[0])
	}
}
