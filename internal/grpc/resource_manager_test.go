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

package grpc

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	pbm "github.com/apache/cloudberry-command-center/api/proto/agent_coordinator"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	gogrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func resourceManagerClient(t *testing.T, lookup func(context.Context) (string, error)) pbm.GetGPInfoClient {
	t.Helper()
	listener := bufconn.Listen(1 << 20)
	server := gogrpc.NewServer()
	pbm.RegisterGetGPInfoServer(server, &GetCoordinatorInfoServer{
		logger: zap.NewNop().Sugar(), resourceManager: lookup,
	})
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	t.Cleanup(func() { _ = listener.Close() })
	conn, err := gogrpc.NewClient("passthrough:///resource-manager-test",
		gogrpc.WithTransportCredentials(insecure.NewCredentials()),
		gogrpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return pbm.NewGetGPInfoClient(conn)
}

func TestResourceManagerRPC(t *testing.T) {
	for _, mode := range []string{"queue", "group", "group-v2"} {
		t.Run(mode, func(t *testing.T) {
			client := resourceManagerClient(t, func(ctx context.Context) (string, error) {
				deadline, ok := ctx.Deadline()
				if !ok || time.Until(deadline) > 5*time.Second {
					return "", fmt.Errorf("lookup deadline missing or too long")
				}
				return mode, nil
			})
			response, err := client.GetResourceManager(context.Background(), &pbm.GetResourceManagerReq{})
			require.NoError(t, err)
			require.Equal(t, mode, response.GetResourceManager())
		})
	}
}

func TestResourceManagerRPCUnavailable(t *testing.T) {
	client := resourceManagerClient(t, func(context.Context) (string, error) {
		return "", fmt.Errorf("database unavailable")
	})
	_, err := client.GetResourceManager(context.Background(), &pbm.GetResourceManagerReq{})
	require.Equal(t, codes.Unavailable, status.Code(err))
}

func TestResourceManagerRPCCancellation(t *testing.T) {
	started, stopped := make(chan struct{}), make(chan struct{})
	client := resourceManagerClient(t, func(ctx context.Context) (string, error) {
		close(started)
		<-ctx.Done()
		close(stopped)
		return "", ctx.Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := client.GetResourceManager(ctx, &pbm.GetResourceManagerReq{})
		result <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("lookup did not start")
	}
	cancel()
	require.Equal(t, codes.Canceled, status.Code(<-result))
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("lookup did not stop after cancellation")
	}
}

func TestResourceManagerRPCDeadline(t *testing.T) {
	server := &GetCoordinatorInfoServer{
		logger: zap.NewNop().Sugar(),
		resourceManager: func(ctx context.Context) (string, error) {
			<-ctx.Done()
			return "", ctx.Err()
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	_, err := server.GetResourceManager(ctx, &pbm.GetResourceManagerReq{})
	require.Equal(t, codes.DeadlineExceeded, status.Code(err))
}
