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
	"strings"
	"testing"
)

func TestTLSConfigValidation(t *testing.T) {
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatalf("DefaultConfig: %v", err)
	}
	cfg.UITLS.Enabled = true
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "ui_tls") {
		t.Fatalf("expected ui_tls validation error, got %v", err)
	}
	cfg.UITLS.CertFile = "/tmp/cert"
	cfg.UITLS.KeyFile = "/tmp/key"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("ui_tls with files should validate, got %v", err)
	}

	cfg.CSVTLS.Enabled = true
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "csv_tls") {
		t.Fatalf("expected csv_tls validation error, got %v", err)
	}
	cfg.CSVTLS.CertFile = "/tmp/cert"
	cfg.CSVTLS.KeyFile = "/tmp/key"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("csv_tls with files should validate, got %v", err)
	}

	cfg.GRPCTLS.Enabled = true
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "grpc_tls") {
		t.Fatalf("expected grpc_tls validation error, got %v", err)
	}
	cfg.GRPCTLS.CertFile = "/tmp/cert"
	cfg.GRPCTLS.KeyFile = "/tmp/key"
	cfg.GRPCTLS.CAFile = "/tmp/ca"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("grpc_tls with files should validate, got %v", err)
	}
}

func TestTLSLoadersReportMissingFiles(t *testing.T) {
	if _, err := LoadGRPCServerTLS(GRPCTLSConfig{CertFile: "/missing/cert", KeyFile: "/missing/key"}); err == nil {
		t.Fatal("expected server TLS load error")
	}
	if _, err := LoadGRPCClientTLS(GRPCTLSConfig{CAFile: "/missing/ca"}); err == nil {
		t.Fatal("expected client TLS load error")
	}
	if _, err := LoadUIServerTLS(UITLSConfig{CertFile: "/missing/cert", KeyFile: "/missing/key"}); err == nil {
		t.Fatal("expected UI TLS load error")
	}
}
