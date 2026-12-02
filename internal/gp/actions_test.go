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
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type testCancelRows struct {
	results            []bool
	index              int
	scanErr, streamErr error
}

func (r *testCancelRows) Next() bool {
	if r.index == len(r.results) {
		return false
	}
	r.index++
	return true
}
func (r *testCancelRows) StructScan(dest interface{}) error {
	if r.scanErr != nil {
		return r.scanErr
	}
	dest.(*cancelResult).Result = r.results[r.index-1]
	return nil
}
func (r *testCancelRows) Err() error { return r.streamErr }

func TestReadCancelResults(t *testing.T) {
	failure := errors.New("database failure")
	for _, kill := range []bool{false, true} {
		for _, tc := range []struct {
			name   string
			rows   testCancelRows
			want   error
			failed bool
		}{
			{name: "missing", want: ErrSessionNotFound},
			{name: "success", rows: testCancelRows{results: []bool{true}}},
			{name: "multiple successes", rows: testCancelRows{results: []bool{true, true}}},
			{name: "rejected signal", rows: testCancelRows{results: []bool{false}}, failed: true},
			{name: "partial failure", rows: testCancelRows{results: []bool{true, false}}, failed: true},
			{name: "scan failure", rows: testCancelRows{results: []bool{true}, scanErr: failure}, want: failure},
			{name: "empty stream failure", rows: testCancelRows{streamErr: failure}, want: failure},
			{name: "stream failure after success", rows: testCancelRows{results: []bool{true}, streamErr: failure}, want: failure},
		} {
			t.Run(tc.name+map[bool]string{true: " terminate", false: " cancel"}[kill], func(t *testing.T) {
				err := readCancelResults(&tc.rows, 999999999, kill)
				switch {
				case tc.want != nil:
					require.ErrorIs(t, err, tc.want)
				case tc.failed:
					require.Error(t, err)
					require.NotErrorIs(t, err, ErrSessionNotFound)
				default:
					require.NoError(t, err)
				}
			})
		}
	}
}
