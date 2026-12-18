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

package gp

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func makeBackupHistoryFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gpbackup_history.db")
	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	_, err = db.Exec(`CREATE TABLE backups (
		timestamp TEXT NOT NULL PRIMARY KEY, backup_dir TEXT, backup_version TEXT,
		compressed INT, compression_type TEXT, database_name TEXT, database_version TEXT,
		segment_count INT, data_only INT, date_deleted TEXT, exclude_schema_filtered INT,
		exclude_table_filtered INT, include_schema_filtered INT, include_table_filtered INT,
		incremental INT, leaf_partition_data INT, metadata_only INT, plugin TEXT, plugin_version TEXT,
		single_data_file INT, end_time TEXT, without_globals INT, with_statistics INT, status TEXT
	)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO backups
		(timestamp, backup_version, compressed, compression_type, database_name, segment_count,
		 data_only, incremental, metadata_only, plugin, end_time, with_statistics, status)
		VALUES
		('20260101010000', '2.2.0', 1, 'gzip', 'ccdemo', 4, 0, 0, 0, '', '20260101010012', 1, 'Success'),
		('20260102010000', '2.2.0', 0, '', 'ccdemo', 4, 1, 0, 0, 's3', '20260102010005', 0, 'Failure'),
		('20260103010000', '2.2.0', 1, 'zstd', 'gpadmin', 4, 0, 1, 0, '', '', 0, 'In Progress')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	return path
}

func TestLoadBackupHistory(t *testing.T) {
	path := makeBackupHistoryFixture(t)
	records, err := loadBackupHistory(context.Background(), path)
	require.NoError(t, err)
	require.Len(t, records, 3)
	assert.Equal(t, "20260103010000", records[0].Timestamp)
	assert.Equal(t, "incremental", records[0].BackupType)
	assert.Equal(t, "20260101010000", records[2].Timestamp)
	assert.Equal(t, "full", records[2].BackupType)
	assert.Equal(t, 12.0, records[2].DurationSeconds)
	assert.Equal(t, "s3", records[1].Plugin)
	assert.Equal(t, "data-only", records[1].BackupType)
	assert.True(t, records[2].Compressed)
	assert.True(t, records[2].WithStatistics)
	require.NotNil(t, records[2].BackupTime)
}

func TestSummarizeBackups(t *testing.T) {
	records := []BackupRecord{
		{Status: "Success", BackupTime: parseBackupTimestamp("20260101010000")},
		{Status: "Failure"},
		{Status: "In Progress"},
		{Status: "Success", BackupTime: parseBackupTimestamp("20260102010000"), Deleted: true},
	}
	summary := summarizeBackups(records)
	assert.Equal(t, 4, summary.Total)
	assert.Equal(t, 2, summary.Successful)
	assert.Equal(t, 1, summary.Failed)
	assert.Equal(t, 1, summary.InProgress)
	assert.Equal(t, 1, summary.Deleted)
	require.NotNil(t, summary.LastSuccessAt)
	assert.Equal(t, "20260102010000", summary.LastSuccessAt.Format("20060102150405"))
}
