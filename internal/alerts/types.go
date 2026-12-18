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

package alerts

import "time"

type Snapshot struct {
	Time     time.Time
	Segments []SegmentSample
	Queries  []QuerySample
	Hosts    []HostSample
}

type SegmentSample struct {
	DBID          int32
	Content       int32
	Role          string
	PreferredRole string
	Status        string
	Mode          string
	Hostname      string
	Port          int32
}

type QuerySample struct {
	SessID          int64
	SSID            int32
	CCNT            int32
	User            string
	Database        string
	QueryText       string
	DurationSeconds float64
	SpillBytes      int64
	Waiting         bool
	BlockedBySessID int64
	WaitSeconds     float64
	Status          string
}

type HostSample struct {
	Hostname      string
	CPUPercent    float64
	MemoryPercent float64
}

type Finding struct {
	RuleID      string
	Fingerprint string
	Severity    string
	Title       string
	Detail      string
	Target      string
	Value       float64
	Threshold   float64
	Unit        string
	For         time.Duration
}

type Alert struct {
	ID             string     `json:"id"`
	RuleID         string     `json:"ruleId"`
	RuleName       string     `json:"ruleName"`
	Severity       string     `json:"severity"`
	Fingerprint    string     `json:"fingerprint"`
	Title          string     `json:"title"`
	Detail         string     `json:"detail"`
	Target         string     `json:"target"`
	Value          float64    `json:"value,omitempty"`
	Threshold      float64    `json:"threshold,omitempty"`
	Unit           string     `json:"unit,omitempty"`
	StartedAt      time.Time  `json:"startedAt"`
	FiredAt        time.Time  `json:"firedAt"`
	LastSeenAt     time.Time  `json:"lastSeenAt"`
	ResolvedAt     *time.Time `json:"resolvedAt,omitempty"`
	AcknowledgedAt *time.Time `json:"acknowledgedAt,omitempty"`
	AcknowledgedBy string     `json:"acknowledgedBy,omitempty"`
}

type RuleView struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Description   string  `json:"description"`
	Severity      string  `json:"severity"`
	Enabled       bool    `json:"enabled"`
	Threshold     float64 `json:"threshold"`
	ThresholdUnit string  `json:"thresholdUnit"`
	ForSeconds    float64 `json:"forSeconds"`
}

type Summary struct {
	Active       int `json:"active"`
	Critical     int `json:"critical"`
	Warning      int `json:"warning"`
	Acknowledged int `json:"acknowledged"`
}

type View struct {
	GeneratedAt               time.Time  `json:"generatedAt"`
	Enabled                   bool       `json:"enabled"`
	EvaluationIntervalSeconds float64    `json:"evaluationIntervalSeconds"`
	StateFile                 string     `json:"stateFile"`
	Active                    []Alert    `json:"active"`
	History                   []Alert    `json:"history"`
	Rules                     []RuleView `json:"rules"`
	Summary                   Summary    `json:"summary"`
}
