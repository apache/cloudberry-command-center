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

package gp

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestBuildXIDAgeReportUsesWorstOfXIDAndMXID(t *testing.T) {
	const mxidAge = int64(1200000000)
	rows := []XIDAgeDatabase{
		{Database: "postgres", XIDAge: 100, MXIDAge: mxidAge},
		{Database: "gpadmin", XIDAge: 700000000, MXIDAge: -5},
	}
	report := buildXIDAgeReport(time.Unix(1700000000, 0), rows)

	postgres := report.Databases[0]
	wantMXIDPct := xidWraparoundPercent(mxidAge)
	if math.Abs(postgres.MXIDWraparoundPct-wantMXIDPct) > 1e-12 {
		t.Fatalf("mxid wraparound percent = %v, want %v", postgres.MXIDWraparoundPct, wantMXIDPct)
	}
	if postgres.WraparoundPct != wantMXIDPct {
		t.Fatalf("wraparound percent = %v, want MXID-derived %v", postgres.WraparoundPct, wantMXIDPct)
	}
	if postgres.RemainingTxns != XIDWraparoundLimit-mxidAge {
		t.Fatalf("remaining = %d, want worst remaining %d", postgres.RemainingTxns, XIDWraparoundLimit-mxidAge)
	}

	if report.MaxXIDAge != 700000000 {
		t.Fatalf("max XID age = %d", report.MaxXIDAge)
	}
	if report.MaxMXIDAge != mxidAge {
		t.Fatalf("max MXID age = %d", report.MaxMXIDAge)
	}
	if report.MaxWraparoundPercent != wantMXIDPct {
		t.Fatalf("max wraparound percent = %v, want %v", report.MaxWraparoundPercent, wantMXIDPct)
	}
	if report.MaxMXIDWraparoundPercent != wantMXIDPct {
		t.Fatalf("max MXID wraparound percent = %v, want %v", report.MaxMXIDWraparoundPercent, wantMXIDPct)
	}

	// A negative age from a bad segment clock must not reduce the wraparound risk.
	if report.Databases[1].MXIDAge != 0 {
		t.Fatalf("negative MXID age was not clamped to zero: %d", report.Databases[1].MXIDAge)
	}
}

func TestXIDAndVacuumQueriesEvaluateAgePerSegment(t *testing.T) {
	if strings.Contains(XIDAgeQ, "MAX(age(") {
		t.Fatal("XIDAgeQ must aggregate precomputed per-host ages, not evaluate age() on the coordinator")
	}
	for _, want := range []string{"FROM pg_database", "FROM gp_dist_random('pg_database')", "age(datfrozenxid)::bigint"} {
		if !strings.Contains(XIDAgeQ, want) {
			t.Fatalf("XIDAgeQ missing %q", want)
		}
	}
	for _, want := range []string{"FROM pg_stat_progress_vacuum", "FROM gp_dist_random('pg_stat_progress_vacuum')"} {
		if !strings.Contains(vacuumProgressQ, want) {
			t.Fatalf("vacuumProgressQ missing %q", want)
		}
	}
}
