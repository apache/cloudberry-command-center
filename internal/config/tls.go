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
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
)

type UITLSConfig struct {
	Enabled  bool   `config:"enabled" yaml:"enabled" json:"enabled"`
	CertFile string `config:"cert_file" yaml:"cert_file" json:"certFile"`
	KeyFile  string `config:"key_file" yaml:"key_file" json:"keyFile"`
}

type GRPCTLSConfig struct {
	Enabled           bool   `config:"enabled" yaml:"enabled" json:"enabled"`
	CertFile          string `config:"cert_file" yaml:"cert_file" json:"certFile"`
	KeyFile           string `config:"key_file" yaml:"key_file" json:"keyFile"`
	CAFile            string `config:"ca_file" yaml:"ca_file" json:"caFile"`
	RequireClientCert bool   `config:"require_client_cert" yaml:"require_client_cert" json:"requireClientCert"`
	ServerName        string `config:"server_name" yaml:"server_name" json:"serverName"`
}

func loadCertPool(path string) (*x509.CertPool, error) {
	pem, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("no certificates found in %s", path)
	}
	return pool, nil
}

func LoadGRPCServerTLS(cfg GRPCTLSConfig) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("load gRPC server certificate: %w", err)
	}
	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}
	if cfg.RequireClientCert {
		pool, err := loadCertPool(cfg.CAFile)
		if err != nil {
			return nil, fmt.Errorf("load gRPC client CA: %w", err)
		}
		tlsConfig.ClientAuth = tls.RequireAndVerifyClientCert
		tlsConfig.ClientCAs = pool
	}
	return tlsConfig, nil
}

func LoadGRPCClientTLS(cfg GRPCTLSConfig) (*tls.Config, error) {
	pool, err := loadCertPool(cfg.CAFile)
	if err != nil {
		return nil, fmt.Errorf("load gRPC CA: %w", err)
	}
	tlsConfig := &tls.Config{
		RootCAs:    pool,
		ServerName: cfg.ServerName,
		MinVersion: tls.VersionTLS12,
	}
	if cfg.CertFile != "" || cfg.KeyFile != "" {
		cert, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("load gRPC client certificate: %w", err)
		}
		tlsConfig.Certificates = []tls.Certificate{cert}
	}
	return tlsConfig, nil
}

func LoadUIServerTLS(cfg UITLSConfig) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("load UI server certificate: %w", err)
	}
	return &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}, nil
}
