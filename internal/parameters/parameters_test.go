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

package parameters

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/apache/cloudberry-command-center/internal/operations"
)

func ptr(value string) *string { return &value }

var (
	workMem = Parameter{Name: "work_mem", Type: "integer", Context: "user", Unit: "kB", Min: "64", Max: "2147483647", Default: "32MB"}
	buffers = Parameter{Name: "shared_buffers", Type: "integer", Context: "postmaster", Unit: "32kB", Min: "4", Max: "1073741823"}
	timeout = Parameter{Name: "checkpoint_timeout", Type: "integer", Context: "sighup", Unit: "s", Min: "30", Max: "86400"}
	delay   = Parameter{Name: "vacuum_cost_delay", Type: "real", Context: "user", Unit: "ms", Min: "0", Max: "100"}
	conns   = Parameter{Name: "max_connections", Type: "integer", Context: "postmaster", Min: "10", Max: "262143", Default: "200"}
	reserve = Parameter{Name: "superuser_reserved_connections", Type: "integer", Context: "postmaster", Min: "0", Max: "262143", Default: "10"}
	spaces  = Parameter{Name: "temp_tablespaces", Type: "string", Context: "user"}
	mode    = Parameter{Name: "gp_autostats_mode", Type: "enum", Context: "user", Enum: []string{"none", "on_change", "on_no_stats"}}
	hash    = Parameter{Name: "enable_hashjoin", Type: "bool", Context: "user"}
)

func TestNormalize(t *testing.T) {
	for _, test := range []struct {
		p          Parameter
		value, out string // out is empty when the value is refused
	}{
		{workMem, "64MB", "64MB"},
		{workMem, " 64 MB ", "64MB"},
		{workMem, "1.5GB", "1.5GB"},
		{workMem, "64", "64"},
		{workMem, "63", ""},
		{workMem, "64mb", ""}, // the server knows only MB
		{workMem, "10s", ""},
		{workMem, "2TB", ""}, // one more than the largest number
		{workMem, "010", ""}, // octal for the server
		{workMem, "0x100", ""},
		{workMem, "1e5", ""},
		{workMem, "", ""},
		{workMem, "64MB; rm -rf /", ""},
		{buffers, "128MB", "128MB"},
		{buffers, "64kB", ""}, // 2 blocks, but 4 are needed
		{timeout, "5min", "5min"},
		{timeout, "29", ""},
		{timeout, "2d", ""},
		{delay, "2.5", "2.5"},
		{delay, "500us", "500us"},
		{delay, "-1", ""},
		{conns, "100", "100"},
		{conns, "100kB", ""},
		{mode, "ON_CHANGE", "on_change"},
		{mode, "sometimes", ""},
		{hash, "TRUE", "on"},
		{hash, "0", "off"},
		{hash, "maybe", ""},
		{spaces, `"my space", it's`, `"my space", it's`},
		{spaces, "", ""},
		{spaces, "a\nport=1", ""},
		{spaces, "表", ""},
		{spaces, "{dir}/x", ""},
	} {
		out, err := test.p.Normalize(test.value)
		assert.Equal(t, test.out, out, "%s %q", test.p.Name, test.value)
		if test.out == "" && (test.p.Type != "string" || test.value != "") {
			var refused operations.InvalidError
			assert.ErrorAs(t, err, &refused, "%s %q", test.p.Name, test.value)
		} else {
			assert.NoError(t, err)
		}
	}
}

func TestShow(t *testing.T) {
	assert.Equal(t, "64MB", buffers.Show("2048"))
	assert.Equal(t, "5min", timeout.Show("300"))
	assert.Equal(t, "10001kB", workMem.Show("10001"))
	assert.Equal(t, "-1", workMem.Show("-1"))
	assert.Equal(t, "0", workMem.Show("0"))
	assert.Equal(t, "60", conns.Show("60"))
	assert.Equal(t, "on", hash.Show("on"))
}

func TestArgument(t *testing.T) {
	// gpconfig quotes a string itself, and nothing else.
	assert.Equal(t, `it's`, spaces.argument(`it's`))
	assert.Equal(t, "64MB", workMem.argument("64MB"))
	assert.Equal(t, "-1", workMem.argument("-1"))
	assert.Equal(t, "'1.5GB'", workMem.argument("1.5GB"))
	assert.Equal(t, "'read committed'", mode.argument("read committed"))
	// With -P and -M it quotes nothing at all.
	assert.Equal(t, `'it''s a \\ "x"'`, spaces.quoted(`it's a \ "x"`))
	assert.Equal(t, "64MB", workMem.quoted("64MB"))
}

func TestDangerousParametersAreNotEditable(t *testing.T) {
	assert.True(t, Editable("work_mem"))
	for _, name := range strings.Fields(`
		shared_preload_libraries session_preload_libraries local_preload_libraries dynamic_library_path jit_provider
		archive_command restore_command archive_cleanup_command recovery_end_command ssl_passphrase_command
		cluster_key_command pljava_classpath pljava_vmoptions backtrace_functions search_path session_replication_role
		password_encryption authentication_timeout db_user_namespace krb_server_keyfile enable_password_profile ssl ssl_ca_file
		ssl_cert_file ssl_key_file row_security
		data_directory config_file hba_file ident_file external_pid_file unix_socket_directories log_directory
		port listen_addresses unix_socket_permissions bonjour task_host_addr
		synchronous_standby_names synchronous_commit primary_conninfo primary_slot_name wal_level max_wal_senders
		max_replication_slots wal_keep_size hot_standby promote_trigger_file archive_mode fsync full_page_writes
		gp_dbid gp_contentid gp_role gp_session_id gp_resource_manager gp_interconnect_type gp_external_enable_exec
		allow_system_table_mods zero_damaged_pages ignore_checksum_failure default_transaction_read_only
		track_activities track_counts track_activity_query_size gpsc.enable gpsc.uds_path pg_query_state.enable
		gp_enable_query_metrics no_such_parameter`) {
		assert.False(t, Editable(name), name)
	}
	assert.False(t, Editable("WORK_MEM"))
	assert.False(t, Editable("work_mem; port"))
}

// fakeCluster is a coordinator and two segments.
type fakeCluster struct {
	states    map[string]state
	overrides []string
	busy      string
	log       string
	ops       []operations.Operation
	refusal   string
	tried     []string
	broken    error
	changed   int
}

func cluster(p Parameter, coordinator, seg0, seg1 *string) *fakeCluster {
	return &fakeCluster{states: map[string]state{p.Name: {Parameter: p, Instances: []Instance{
		{Content: -1, Host: "cdw", File: coordinator, Running: "a", applied: true},
		{Content: 0, Host: "sdw1", File: seg0, Running: "a", applied: true},
		{Content: 1, Host: "sdw2", File: seg1, Running: "a", applied: true},
	}}}}
}

func (f *fakeCluster) States(_ context.Context, name string) ([]state, error) {
	if f.broken != nil {
		return nil, f.broken
	}
	var found []state
	for _, st := range f.states {
		if name == st.Name || name == "" && st.Instances[0].Pending {
			found = append(found, st)
		}
	}
	return found, nil
}
func (f *fakeCluster) Overrides(context.Context, string) ([]string, error) { return f.overrides, nil }
func (f *fakeCluster) Close()                                              {}
func (f *fakeCluster) Busy(string) string                                  { return f.busy }
func (f *fakeCluster) List() []operations.Operation                        { return f.ops }
func (f *fakeCluster) Log(string, int64) (operations.LogPart, error) {
	return operations.LogPart{Text: f.log}, nil
}

func (f *fakeCluster) service() *Service {
	return &Service{
		enabled: true, runner: f, changed: func() { f.changed++ },
		connect: func(context.Context) (database, error) { return f, nil },
		try: func(_ context.Context, _, value string) (string, error) {
			f.tried = append(f.tried, value)
			return f.refusal, nil
		},
		settle: 20 * time.Millisecond, interval: 5 * time.Millisecond,
	}
}

func TestCommands(t *testing.T) {
	const reload = "gpstop -u"
	for _, test := range []struct {
		p                     Parameter
		coordinator, segments *string
		want                  []string
	}{
		{workMem, ptr("64MB"), ptr("64MB"), []string{"gpconfig -c work_mem -v 64MB", reload}},
		{conns, ptr("100"), ptr("300"), []string{"gpconfig -c max_connections -v 300 -m 100", reload}},
		{workMem, nil, nil, []string{"gpconfig -r work_mem", reload}},
		{workMem, ptr("64MB"), nil, []string{"gpconfig -r work_mem", "gpconfig -c work_mem -v 64MB --coordinatoronly", reload}},
		{workMem, nil, ptr("64MB"), []string{"gpconfig -r work_mem", "gpconfig -c work_mem -P 64MB -M 64MB", reload}},
		{spaces, ptr(`"my space"`), ptr(`"my space"`), []string{`gpconfig -c temp_tablespaces -v '"my space"'`, reload}},
	} {
		f := cluster(test.p, nil, nil, nil)
		preview, spec, err := f.service().Prepare(context.Background(), Request{test.p.Name, Values{test.coordinator, test.segments}})
		require.NoError(t, err)
		assert.Empty(t, preview.Blockers)
		assert.Equal(t, test.want, preview.Commands)
		for _, step := range spec.Steps {
			assert.NotEmpty(t, step.NoCancel)
			// It must never stop the database.
			if step.Program != "gpconfig" {
				assert.Equal(t, []string{"-u"}, step.Args)
			}
		}
	}
}

func TestValuesStayOneArgument(t *testing.T) {
	value := `x'; $(reboot) "a b" \ --skipvalidation`
	_, spec, err := cluster(spaces, nil, nil, nil).service().Prepare(context.Background(), Request{spaces.Name, Values{&value, &value}})
	require.NoError(t, err)
	assert.Equal(t, []string{"-c", "temp_tablespaces", "-v", value}, spec.Steps[0].Args)
}

func TestPreviewEffect(t *testing.T) {
	for p, want := range map[*Parameter]string{&workMem: EffectReload, &timeout: EffectReload, &conns: EffectRestart, {Name: "log_connections", Context: "superuser-backend"}: EffectSession} {
		assert.Equal(t, want, p.Effect(), p.Name)
	}
	preview, _, err := cluster(buffers, nil, nil, nil).service().Prepare(context.Background(), Request{buffers.Name, Values{ptr("1GB"), ptr("1GB")}})
	require.NoError(t, err)
	assert.Contains(t, strings.Join(preview.Changes, " "), "does not restart the database")
	assert.Contains(t, strings.Join(preview.Warnings, " "), "by hand")
}

func TestPreviewIsRefused(t *testing.T) {
	ctx := context.Background()
	var refused operations.InvalidError

	_, _, err := cluster(workMem, nil, nil, nil).service().Prepare(ctx, Request{"archive_command", Values{ptr("x"), ptr("x")}})
	assert.ErrorAs(t, err, &refused)
	_, _, err = cluster(workMem, nil, nil, nil).service().Prepare(ctx, Request{"jit", Values{ptr("on"), ptr("on")}})
	assert.ErrorAs(t, err, &refused, "the cluster does not have it")
	_, _, err = cluster(workMem, nil, nil, nil).service().Prepare(ctx, Request{"work_mem", Values{ptr("1"), ptr("64MB")}})
	assert.ErrorAs(t, err, &refused)

	broken := cluster(workMem, nil, nil, nil)
	broken.broken = brokenFileError("line 3")
	_, _, err = broken.service().Prepare(ctx, Request{"work_mem", Values{}})
	var unavailable operations.UnavailableError
	assert.ErrorAs(t, err, &unavailable)
}

func TestPreviewBlockers(t *testing.T) {
	request := Request{"work_mem", Values{ptr("64MB"), ptr("64MB")}}
	blockers := func(f *fakeCluster, req Request, change func(*Service)) string {
		t.Helper()
		s := f.service()
		if change != nil {
			change(s)
		}
		preview, _, err := s.Prepare(context.Background(), req)
		require.NoError(t, err)
		return strings.Join(preview.Blockers, " ")
	}
	assert.Empty(t, blockers(cluster(workMem, nil, nil, nil), request, nil))
	assert.Contains(t, blockers(cluster(workMem, nil, nil, nil), request, func(s *Service) { s.enabled = false }), "parameter_edit_enabled")

	f := cluster(workMem, nil, nil, nil)
	f.busy = "gprecoverseg runs"
	assert.Contains(t, blockers(f, request, nil), "gprecoverseg")

	f = cluster(workMem, nil, nil, nil)
	f.refusal = "tablespace does not exist"
	assert.Contains(t, blockers(f, request, nil), "tablespace does not exist")
	assert.Equal(t, []string{"64MB"}, f.tried)

	f = cluster(workMem, nil, nil, nil)
	f.states["work_mem"].Instances[2].other = "/data/postgresql.auto.conf"
	assert.Contains(t, blockers(f, request, nil), "ALTER SYSTEM")

	// A text that cannot be tried out could keep the server from starting.
	text := Parameter{Name: "default_tablespace", Type: "string", Context: "postmaster"}
	assert.Contains(t, blockers(cluster(text, nil, nil, nil), Request{text.Name, Values{ptr("x"), ptr("x")}}, nil), "try out")

	f = cluster(conns, ptr("60"), ptr("180"), ptr("180"))
	f.states[reserve.Name] = cluster(reserve, nil, nil, nil).states[reserve.Name]
	assert.Contains(t, blockers(f, Request{conns.Name, Values{ptr("100"), ptr("100")}}, nil), "higher on the segments")
	assert.Contains(t, blockers(f, Request{conns.Name, Values{ptr("10"), ptr("100")}}, nil), "would not start")
	assert.Contains(t, blockers(f, Request{reserve.Name, Values{ptr("60"), ptr("60")}}, nil), "would not start")
	assert.Empty(t, blockers(f, Request{conns.Name, Values{ptr("100"), ptr("300")}}, nil))
	assert.Empty(t, blockers(f, Request{conns.Name, Values{}}, nil))
}

func TestPreviewWarnings(t *testing.T) {
	warnings := func(f *fakeCluster, values Values) string {
		t.Helper()
		preview, _, err := f.service().Prepare(context.Background(), Request{"work_mem", values})
		require.NoError(t, err)
		return strings.Join(preview.Warnings, " ")
	}
	f := cluster(workMem, nil, nil, nil)
	assert.Empty(t, warnings(f, Values{ptr("64MB"), ptr("64MB")}))
	assert.Contains(t, warnings(f, Values{}), "have this already")
	assert.Contains(t, warnings(f, Values{ptr("64MB"), ptr("32MB")}), "no effect on queries")
	f.overrides = []string{"role etl: 1GB"}
	assert.Contains(t, warnings(f, Values{ptr("64MB"), ptr("64MB")}), "role etl: 1GB")
}

// Two admins look at the same preview. The second one must not overwrite the
// change of the first one without seeing it.
func TestSecondChangeIsAConflict(t *testing.T) {
	f := cluster(workMem, ptr("32MB"), ptr("32MB"), ptr("32MB"))
	s := f.service()
	first, _, err := s.Prepare(context.Background(), Request{"work_mem", Values{ptr("64MB"), ptr("64MB")}})
	require.NoError(t, err)
	second, _, err := s.Prepare(context.Background(), Request{"work_mem", Values{ptr("128MB"), ptr("128MB")}})
	require.NoError(t, err)
	assert.NotEqual(t, first.Hash, second.Hash)

	again, _, err := s.Prepare(context.Background(), Request{"work_mem", Values{ptr("64MB"), ptr("64MB")}})
	require.NoError(t, err)
	require.NoError(t, again.Check(first.Hash, ""))
	for i := range f.states["work_mem"].Instances {
		f.states["work_mem"].Instances[i].File = ptr("64MB")
	}
	now, _, err := s.Prepare(context.Background(), Request{"work_mem", Values{ptr("128MB"), ptr("128MB")}})
	require.NoError(t, err)
	assert.ErrorIs(t, now.Check(second.Hash, ""), operations.ErrChanged)
}

func TestHistoryKeepsTheOldValue(t *testing.T) {
	for _, test := range []struct {
		f      *fakeCluster
		old    Values
		mixed  bool
		target string
	}{
		{cluster(workMem, nil, nil, nil), Values{}, false, "work_mem: not set -> 64MB"},
		{cluster(workMem, ptr("1MB"), nil, nil), Values{ptr("1MB"), nil}, false, "work_mem: coordinator 1MB, segments not set -> 64MB"},
		{cluster(workMem, ptr("1MB"), ptr("1MB"), ptr("2MB")), Values{ptr("1MB"), ptr("1MB")}, true, "work_mem: different values on the segments -> 64MB"},
	} {
		s := test.f.service()
		_, spec, err := s.Prepare(context.Background(), Request{"work_mem", Values{ptr("64MB"), ptr("64MB")}})
		require.NoError(t, err)
		assert.Equal(t, test.target, spec.Target)
		test.f.ops = []operations.Operation{
			{ID: "2", Kind: "segment-recovery"},
			{ID: "1", Kind: kindChange, User: "alice", State: operations.StateSucceeded, Params: spec.Params},
		}
		changes := s.Overview(context.Background()).Changes
		require.Len(t, changes, 1)
		assert.Equal(t, "alice", changes[0].User)
		assert.Equal(t, test.old, changes[0].Old)
		assert.Equal(t, test.mixed, changes[0].Mixed)
		assert.Equal(t, Values{ptr("64MB"), ptr("64MB")}, changes[0].New)
	}
}

func TestOverviewWithoutDatabase(t *testing.T) {
	f := cluster(workMem, nil, nil, nil)
	f.broken = errors.New("the database is down")
	f.ops = []operations.Operation{{ID: "1", Kind: kindChange, Params: json.RawMessage(`{"name":"work_mem"}`)}}
	overview := f.service().Overview(context.Background())
	assert.Contains(t, overview.WaitingError, "the database is down")
	assert.Len(t, overview.Changes, 1)
	assert.NotNil(t, overview.Waiting)
}

func TestCheck(t *testing.T) {
	op := operations.Operation{Kind: kindChange, Params: json.RawMessage(`{"name":"work_mem","new":{"coordinator":"64MB","segments":"64MB"}}`)}
	check := func(f *fakeCluster) operations.Result {
		t.Helper()
		result, err := f.service().check(context.Background(), op)
		require.NoError(t, err)
		assert.Equal(t, 1, f.changed)
		return result
	}
	value := ptr("64MB")

	result := check(cluster(workMem, value, value, value))
	assert.True(t, result.OK)
	assert.Empty(t, result.NextSteps)

	f := cluster(workMem, value, value, value)
	f.states["work_mem"].Instances[1].applied, f.states["work_mem"].Instances[1].Pending = false, true
	result = check(f)
	assert.True(t, result.OK)
	assert.Contains(t, result.Message, "waits for a restart")
	assert.Contains(t, result.NextSteps[0], restartCommand)

	result = check(cluster(workMem, value, value, nil))
	assert.False(t, result.OK)
	assert.Contains(t, result.Message, "2 of the 3 servers")
	assert.Contains(t, result.Message, "segment 1 on sdw2: found not set, expected 64MB")

	f = cluster(workMem, value, value, value)
	f.states["work_mem"].Instances[2].applied = false
	assert.Contains(t, check(f).Message, "does not accept")

	// A mirror cannot be asked; only gpconfig tells.
	f = cluster(workMem, value, value, value)
	f.log = "2026:gpconfig:cdw:gpadmin-[ERROR]:-failed updating the postgresql.conf files on host: sdw3 msg:full\n" +
		"2026:gpconfig:cdw:gpadmin-[ERROR]:-finished with errors, parameter string '-c'\n"
	result = check(f)
	assert.False(t, result.OK)
	assert.Contains(t, result.Message, "sdw3 msg:full")

	f = cluster(workMem, value, value, value)
	f.broken = errors.New("a segment is down")
	_, err := f.service().check(context.Background(), op)
	assert.Error(t, err, "it is tried again")
}

func TestAllowedHasNoDuplicates(t *testing.T) {
	names := slices.Clone(allowed)
	slices.Sort(names)
	assert.Len(t, slices.Compact(names), len(allowed))
}
