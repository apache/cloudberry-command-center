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

package httpui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResourceManager(t *testing.T) {
	for _, mode := range []string{"queue", "group", "group-v2"} {
		t.Run(mode, func(t *testing.T) {
			s, mux := newTestMux()
			s.resourceManager = func(ctx context.Context) (string, error) {
				_, hasDeadline := ctx.Deadline()
				require.True(t, hasDeadline)
				return mode, nil
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/resource-manager", nil))
			require.Equal(t, http.StatusOK, w.Code)
			var body map[string]string
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			require.Equal(t, mode, body["resourceManager"])
		})
	}
}

func TestResourceManagerUnavailable(t *testing.T) {
	s, mux := newTestMux()
	s.resourceManager = func(context.Context) (string, error) {
		return "", fmt.Errorf("connection unavailable")
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/resource-manager", nil))
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	require.Contains(t, w.Body.String(), "could not determine cluster resource manager")
}

func TestResourceManagerMethod(t *testing.T) {
	s, mux := newTestMux()
	s.resourceManager = func(context.Context) (string, error) {
		t.Fatal("unexpected lookup for POST")
		return "", nil
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/resource-manager", nil))
	require.Equal(t, http.StatusMethodNotAllowed, w.Code)
}
