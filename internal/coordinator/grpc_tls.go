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

package coordinator

import (
	"sync"

	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/apache/cloudberry-command-center/internal/config"
)

var (
	grpcClientCredentialsMu sync.RWMutex
	grpcClientCredentials   credentials.TransportCredentials = insecure.NewCredentials()
)

// ConfigureGRPCTLS replaces the transport credentials used by coordinator to
// segment gRPC connections. It must be called before starting the gather loops.
func ConfigureGRPCTLS(cfg config.GRPCTLSConfig) error {
	creds := credentials.TransportCredentials(insecure.NewCredentials())
	if cfg.Enabled {
		tlsConfig, err := config.LoadGRPCClientTLS(cfg)
		if err != nil {
			return err
		}
		creds = credentials.NewTLS(tlsConfig)
	}
	grpcClientCredentialsMu.Lock()
	grpcClientCredentials = creds
	grpcClientCredentialsMu.Unlock()
	return nil
}

func getGRPCClientCredentials() credentials.TransportCredentials {
	grpcClientCredentialsMu.RLock()
	defer grpcClientCredentialsMu.RUnlock()
	return grpcClientCredentials
}
