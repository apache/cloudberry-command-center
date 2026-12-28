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
	"slices"
	"strings"
)

// allowed are the parameters that can be changed here. It is a list of what is
// allowed, not of what is forbidden: a parameter of a new version or of an
// extension may load code or run a command, and nobody would notice that it is
// missing in a list of forbidden ones.
//
// Before you add one, check that it
//   - cannot load a library, run a command, or name a file or a program,
//   - is not about authentication, TLS, ports, addresses or replication,
//   - is not needed to connect, or to run gpconfig for the way back,
//   - is not what the collector of Command Center relies on, such as
//     track_activities.
//
// A string must be one that a session can set, because only those are tried out
// before they are written (see Service.try).
var allowed = strings.Fields(`
	statement_mem max_statement_mem work_mem maintenance_work_mem autovacuum_work_mem temp_buffers hash_mem_multiplier
	shared_buffers huge_pages gp_vmem_protect_limit gp_vmem_protect_segworker_cache_limit
	runaway_detector_activation_percent gp_max_plan_size gp_resqueue_memory_policy gp_resgroup_memory_policy
	explain_memory_verbosity optimizer_mdcache_size

	temp_file_limit gp_workfile_compression gp_workfile_limit_files_per_query gp_workfile_limit_per_query
	gp_workfile_limit_per_segment

	max_connections superuser_reserved_connections max_prepared_transactions
	statement_timeout lock_timeout idle_in_transaction_session_timeout idle_session_timeout
	gp_vmem_idle_resource_timeout client_connection_check_interval
	tcp_keepalives_count tcp_keepalives_idle tcp_keepalives_interval tcp_user_timeout

	deadlock_timeout max_locks_per_transaction gp_enable_global_deadlock_detector gp_global_deadlock_detector_period

	gp_cached_segworkers_threshold gp_segment_connect_timeout gp_connection_send_timeout
	gp_dispatch_keepalives_count gp_dispatch_keepalives_idle gp_dispatch_keepalives_interval
	gp_interconnect_fc_method gp_interconnect_queue_depth gp_interconnect_snd_queue_depth
	gp_interconnect_setup_timeout gp_interconnect_transmit_timeout gp_interconnect_min_retries_before_timeout
	gp_max_packet_size gp_udp_bufsize_k
	gp_fts_probe_interval gp_fts_probe_retries gp_fts_probe_timeout gp_fts_mark_mirror_down_grace_period

	gp_resource_group_queuing_timeout gp_resource_group_move_timeout gp_resource_group_cpu_priority
	max_resource_queues max_resource_portals_per_transaction
	max_worker_processes max_parallel_workers max_parallel_workers_per_gather max_parallel_maintenance_workers
	parallel_leader_participation effective_io_concurrency maintenance_io_concurrency max_files_per_process

	autovacuum autovacuum_analyze_scale_factor autovacuum_analyze_threshold autovacuum_freeze_max_age
	autovacuum_max_workers autovacuum_multixact_freeze_max_age autovacuum_naptime autovacuum_vacuum_cost_delay
	autovacuum_vacuum_insert_scale_factor autovacuum_vacuum_insert_threshold autovacuum_vacuum_scale_factor
	autovacuum_vacuum_threshold
	vacuum_cost_delay vacuum_cost_limit vacuum_cost_page_dirty vacuum_cost_page_hit vacuum_cost_page_miss
	vacuum_freeze_min_age vacuum_freeze_table_age vacuum_failsafe_age
	vacuum_multixact_freeze_min_age vacuum_multixact_freeze_table_age vacuum_multixact_failsafe_age
	gin_pending_list_limit gp_appendonly_compaction_threshold

	checkpoint_timeout checkpoint_completion_target checkpoint_flush_after max_wal_size min_wal_size
	wal_buffers wal_compression wal_writer_delay wal_writer_flush_after bgwriter_flush_after backend_flush_after

	optimizer optimizer_analyze_root_partition optimizer_array_expansion_threshold optimizer_cte_inlining_bound
	optimizer_enable_dynamicbitmapscan optimizer_enable_dynamicindexonlyscan optimizer_enable_dynamicindexscan
	optimizer_enable_right_outer_join optimizer_force_three_stage_scalar_dqa optimizer_join_order
	optimizer_join_order_threshold optimizer_join_arity_for_associativity_commutativity optimizer_metadata_caching
	optimizer_nestloop_factor optimizer_sort_factor optimizer_penalize_broadcast_threshold
	optimizer_push_group_by_below_setop_threshold optimizer_xform_bind_threshold
	enable_answer_query_using_materialized_views enable_async_append enable_bitmapscan enable_gathermerge
	enable_groupagg enable_hashagg enable_hashjoin enable_incremental_sort enable_indexonlyscan enable_indexscan
	enable_material enable_memoize enable_mergejoin enable_nestloop enable_parallel enable_parallel_append
	enable_parallel_hash enable_partition_pruning enable_partitionwise_aggregate enable_partitionwise_join
	enable_seqscan enable_sort enable_tidscan
	gp_cte_sharing gp_dynamic_partition_pruning gp_enable_agg_distinct gp_enable_agg_distinct_pruning
	gp_enable_agg_pushdown gp_enable_ao_indexscan gp_enable_direct_dispatch gp_enable_fast_sri
	gp_enable_minmax_optimization gp_enable_multiphase_agg gp_enable_multiphase_limit
	gp_enable_predicate_propagation gp_enable_preunique gp_enable_relsize_collection gp_enable_runtime_filter
	gp_enable_runtime_filter_pushdown gp_enable_sort_limit gp_adjust_selectivity_for_outerjoins
	gp_motion_cost_per_row gp_segments_for_planner gp_statistics_pullup_from_child_partition gp_statistics_use_fkeys
	constraint_exclusion cursor_tuple_fraction from_collapse_limit join_collapse_limit plan_cache_mode
	cpu_index_tuple_cost cpu_operator_cost cpu_tuple_cost effective_cache_size random_page_cost seq_page_cost
	min_parallel_index_scan_size min_parallel_table_scan_size parallel_setup_cost parallel_tuple_cost
	jit jit_above_cost jit_inline_above_cost jit_optimize_above_cost

	default_statistics_target gp_autostats_mode gp_autostats_mode_in_functions gp_autostats_on_change_threshold
	gp_autostats_allow_nonowner gp_autostats_lock_wait track_functions track_io_timing track_wal_io_timing

	log_autostats log_autovacuum_min_duration log_checkpoints log_connections log_disconnections log_duration
	log_error_verbosity log_hostname log_lock_waits log_min_duration_sample log_min_duration_statement
	log_min_error_statement log_min_messages log_parameter_max_length log_parameter_max_length_on_error
	log_rotation_age log_rotation_size log_statement log_statement_sample_rate log_temp_files
	log_transaction_sample_rate optimizer_trace_fallback

	default_tablespace temp_tablespaces gp_default_storage_options gp_create_table_random_default_distribution
	gp_external_max_segs gp_external_enable_filter_pushdown gp_initial_bad_row_limit gp_reject_percent_threshold
	gpfdist_retry_timeout readable_external_table_timeout writable_external_table_bufsize
`)

// Editable tells if a parameter can be changed here.
func Editable(name string) bool { return slices.Contains(allowed, name) }
