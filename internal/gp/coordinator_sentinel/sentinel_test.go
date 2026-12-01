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

package coordinator_sentinel_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"github.com/stretchr/testify/assert"

	"github.com/apache/cloudberry-command-center/internal/gp/coordinator_sentinel"
)

func TestSentinel_RunUntilIsCoordinator(t *testing.T) {
	t.Run("stopped by context without error", func(t *testing.T) {
		ctrl := gomock.NewController(t)

		sut := coordinator_sentinel.NewSentinel(NewMockLog(ctrl), NewMockDB(ctrl))

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := sut.RunUntilIsCoordinator(ctx)
		assert.NoError(t, err)
	})

	t.Run("switchover", func(t *testing.T) {
		ctrl := gomock.NewController(t)

		checkAttemptN := 0
		dbMock := NewMockDB(ctrl)
		dbMock.
			EXPECT().
			ExecQueryNoRetry(gomock.Any(), `select pg_is_in_recovery();`, gomock.AssignableToTypeOf(&[]bool{})).
			DoAndReturn(func(_ context.Context, _ string, destination *[]bool) error {
				checkAttemptN++
				if checkAttemptN == 1 {
					*destination = []bool{false}
					return nil
				}

				*destination = []bool{true}
				return nil
			}).
			AnyTimes()

		sut := coordinator_sentinel.NewSentinel(NewMockLog(ctrl), dbMock, coordinator_sentinel.WithCheckInterval(time.Millisecond))

		err := sut.RunUntilIsCoordinator(context.Background())
		assert.EqualError(t, err, "current instance is in recovery mode")
	})

	t.Run("switchover (based on errors)", func(t *testing.T) {
		ctrl := gomock.NewController(t)

		checkAttemptN := 0
		dbMock := NewMockDB(ctrl)
		dbMock.
			EXPECT().
			ExecQueryNoRetry(gomock.Any(), `select pg_is_in_recovery();`, gomock.AssignableToTypeOf(&[]bool{})).
			DoAndReturn(func(_ context.Context, _ string, destination *[]bool) error {
				checkAttemptN++
				if checkAttemptN == 1 {
					*destination = []bool{false}
					return nil
				}

				return fmt.Errorf("server error (FATAL: the database system is in recovery mode (SQLSTATE 57M02)")
			}).
			AnyTimes()

		sut := coordinator_sentinel.NewSentinel(
			NewMockLog(ctrl),
			dbMock,
			coordinator_sentinel.WithCheckInterval(time.Millisecond),
		)

		err := sut.RunUntilIsCoordinator(context.Background())
		assert.EqualError(t, err, "current instance is in recovery mode")
	})

	t.Run("temporary unavailable", func(t *testing.T) {
		ctrl := gomock.NewController(t)

		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)

		checkAttemptN := 0

		logMock := NewMockLog(ctrl)
		logMock.
			EXPECT().
			Warnf("check is in recovery error suppressed (subsequentCheckErrorsN=%d): %s", 1, "test error").
			AnyTimes()

		dbMock := NewMockDB(ctrl)
		dbMock.
			EXPECT().
			ExecQueryNoRetry(gomock.Any(), `select pg_is_in_recovery();`, gomock.AssignableToTypeOf(&[]bool{})).
			DoAndReturn(func(_ context.Context, _ string, destination *[]bool) error {
				checkAttemptN++
				if checkAttemptN == 10 {
					// cancel context to stop test
					cancel()
				}

				if checkAttemptN%2 == 0 {
					return fmt.Errorf("test error")
				}

				*destination = []bool{false}
				return nil
			}).
			AnyTimes()

		sut := coordinator_sentinel.NewSentinel(
			logMock,
			dbMock,
			coordinator_sentinel.WithCheckInterval(time.Millisecond),
			coordinator_sentinel.WithMaxSubsequentCheckErrorsN(2),
		)

		err := sut.RunUntilIsCoordinator(ctx)
		assert.NoError(t, err)
	})

	t.Run("unavailable for too long", func(t *testing.T) {
		ctrl := gomock.NewController(t)

		logMock := NewMockLog(ctrl)
		logMock.EXPECT().Warnf("check is in recovery error suppressed (subsequentCheckErrorsN=%d): %s", 1, "test error")
		logMock.EXPECT().Warnf("check is in recovery error suppressed (subsequentCheckErrorsN=%d): %s", 2, "test error")

		dbMock := NewMockDB(ctrl)
		dbMock.
			EXPECT().
			ExecQueryNoRetry(gomock.Any(), `select pg_is_in_recovery();`, gomock.AssignableToTypeOf(&[]bool{})).
			DoAndReturn(func(context.Context, string, *[]bool) error {
				return fmt.Errorf("test error")
			}).
			Times(3)

		sut := coordinator_sentinel.NewSentinel(
			logMock,
			dbMock,
			coordinator_sentinel.WithCheckInterval(time.Millisecond),
			coordinator_sentinel.WithMaxSubsequentCheckErrorsN(3),
		)

		err := sut.RunUntilIsCoordinator(context.Background())
		assert.EqualError(
			t,
			err,
			"exceeded number of max subsequent check errors (maxSubsequentCheckErrorsN=3), "+
				"last error was: test error",
		)
	})
}
