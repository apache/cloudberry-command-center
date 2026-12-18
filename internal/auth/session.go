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

package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Role string

const (
	RoleBasic    Role = "basic"
	RoleOperator Role = "operator"
	RoleAdmin    Role = "admin"
)

func (r Role) CanOperate() bool {
	return r == RoleOperator || r == RoleAdmin
}

type Identity struct {
	Username  string    `json:"username"`
	Role      Role      `json:"role"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type sessionPayload struct {
	Subject   string `json:"sub"`
	Role      Role   `json:"role"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
}

type Manager struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

func NewManager(secret string, ttl time.Duration) *Manager {
	key := []byte(secret)
	if len(key) == 0 {
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			panic(fmt.Sprintf("generate session secret: %v", err))
		}
	}
	if ttl <= 0 {
		ttl = 12 * time.Hour
	}
	return &Manager{secret: key, ttl: ttl, now: time.Now}
}

func (m *Manager) Issue(username string, role Role) (string, error) {
	now := m.now()
	payload, err := json.Marshal(sessionPayload{
		Subject:   username,
		Role:      role,
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(m.ttl).Unix(),
	})
	if err != nil {
		return "", err
	}
	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	signature := m.sign(encodedPayload)
	return encodedPayload + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

func (m *Manager) Verify(token string) (*Identity, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, errors.New("invalid session token")
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || !hmac.Equal(signature, m.sign(parts[0])) {
		return nil, errors.New("invalid session signature")
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("invalid session payload")
	}
	var payload sessionPayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil || payload.Subject == "" {
		return nil, errors.New("invalid session payload")
	}
	if payload.Role != RoleBasic && payload.Role != RoleOperator && payload.Role != RoleAdmin {
		return nil, errors.New("invalid session role")
	}
	expiresAt := time.Unix(payload.ExpiresAt, 0)
	if !expiresAt.After(m.now()) {
		return nil, errors.New("session expired")
	}
	return &Identity{Username: payload.Subject, Role: payload.Role, ExpiresAt: expiresAt}, nil
}

func (m *Manager) sign(encodedPayload string) []byte {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(encodedPayload))
	return mac.Sum(nil)
}
