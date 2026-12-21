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
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type BackupRecord struct {
	Timestamp       string     `json:"timestamp"`
	BackupTime      *time.Time `json:"backupTime"`
	EndTime         *time.Time `json:"endTime"`
	Status          string     `json:"status"`
	Database        string     `json:"database"`
	BackupType      string     `json:"backupType"`
	BackupVersion   string     `json:"backupVersion"`
	DatabaseVersion string     `json:"databaseVersion"`
	CompressionType string     `json:"compressionType"`
	Compressed      bool       `json:"compressed"`
	Plugin          string     `json:"plugin"`
	PluginVersion   string     `json:"pluginVersion"`
	SegmentCount    int64      `json:"segmentCount"`
	WithStatistics  bool       `json:"withStatistics"`
	BackupDir       string     `json:"backupDir"`
	DateDeleted     string     `json:"dateDeleted"`
	Deleted         bool       `json:"deleted"`
	DurationSeconds float64    `json:"durationSeconds"`
}

type BackupSummary struct {
	Total         int        `json:"total"`
	Successful    int        `json:"successful"`
	Failed        int        `json:"failed"`
	InProgress    int        `json:"inProgress"`
	Deleted       int        `json:"deleted"`
	LastSuccessAt *time.Time `json:"lastSuccessAt"`
}

type BackupHistoryReport struct {
	Available   bool           `json:"available"`
	Message     string         `json:"message,omitempty"`
	HistoryFile string         `json:"historyFile,omitempty"`
	GeneratedAt time.Time      `json:"generatedAt"`
	Summary     BackupSummary  `json:"summary"`
	Backups     []BackupRecord `json:"backups"`
}

type backupDataDirRow struct {
	DataDirectory string `db:"data_directory"`
}

type backupHistoryRow struct {
	Timestamp       string `db:"timestamp"`
	BackupDir       string `db:"backup_dir"`
	BackupVersion   string `db:"backup_version"`
	Compressed      int64  `db:"compressed"`
	CompressionType string `db:"compression_type"`
	DatabaseName    string `db:"database_name"`
	DatabaseVersion string `db:"database_version"`
	SegmentCount    int64  `db:"segment_count"`
	DataOnly        int64  `db:"data_only"`
	DateDeleted     string `db:"date_deleted"`
	Incremental     int64  `db:"incremental"`
	MetadataOnly    int64  `db:"metadata_only"`
	Plugin          string `db:"plugin"`
	PluginVersion   string `db:"plugin_version"`
	EndTime         string `db:"end_time"`
	WithStatistics  int64  `db:"with_statistics"`
	Status          string `db:"status"`
}

const backupHistoryQuery = `
SELECT COALESCE(timestamp, '') AS timestamp,
       COALESCE(backup_dir, '') AS backup_dir,
       COALESCE(backup_version, '') AS backup_version,
       COALESCE(compressed, 0) AS compressed,
       COALESCE(compression_type, '') AS compression_type,
       COALESCE(database_name, '') AS database_name,
       COALESCE(database_version, '') AS database_version,
       COALESCE(segment_count, 0) AS segment_count,
       COALESCE(data_only, 0) AS data_only,
       COALESCE(date_deleted, '') AS date_deleted,
       COALESCE(incremental, 0) AS incremental,
       COALESCE(metadata_only, 0) AS metadata_only,
       COALESCE(plugin, '') AS plugin,
       COALESCE(plugin_version, '') AS plugin_version,
       COALESCE(end_time, '') AS end_time,
       COALESCE(with_statistics, 0) AS with_statistics,
       COALESCE(status, '') AS status
FROM backups
ORDER BY timestamp DESC`

// GetBackupHistory reads gpbackup's SQLite history database from the
// coordinator data directory. The database is opened read-only.
func GetBackupHistory(ctx context.Context) (*BackupHistoryReport, error) {
	currentDB, err := currentGPConnection()
	if err != nil {
		return nil, err
	}
	dataDirs := make([]backupDataDirRow, 0)
	// Use the reconnect-aware path: the default connection's *sqlx.DB is
	// replaced after a database restart, so a pointer captured earlier can be
	// closed ("sql: database is closed").
	if err = currentDB.ExecQuery(ctx, `SELECT current_setting('data_directory') AS data_directory`, &dataDirs); err != nil {
		return nil, fmt.Errorf("query coordinator data directory: %w", err)
	}
	if len(dataDirs) == 0 || dataDirs[0].DataDirectory == "" {
		return nil, fmt.Errorf("coordinator data directory is unavailable")
	}
	historyFile := filepath.Join(dataDirs[0].DataDirectory, "gpbackup_history.db")
	report := &BackupHistoryReport{
		HistoryFile: historyFile,
		GeneratedAt: time.Now(),
		Backups:     make([]BackupRecord, 0),
	}

	if _, err = os.Stat(historyFile); err != nil {
		if os.IsNotExist(err) {
			report.Message = "No gpbackup history database was found. Run gpbackup to create it."
			return report, nil
		}
		return nil, fmt.Errorf("stat backup history database: %w", err)
	}
	backups, err := loadBackupHistory(ctx, historyFile)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such table") {
			report.Message = "The backup history database does not contain a backups table yet."
			return report, nil
		}
		return nil, err
	}
	report.Available = true
	report.Backups = backups
	report.Summary = summarizeBackups(backups)
	return report, nil
}

func loadBackupHistory(ctx context.Context, historyFile string) ([]BackupRecord, error) {
	u := url.URL{Scheme: "file", Path: historyFile, RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, fmt.Errorf("open backup history database: %w", err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	_, _ = db.ExecContext(ctx, "PRAGMA busy_timeout = 2000")

	rows, err := db.QueryContext(ctx, backupHistoryQuery)
	if err != nil {
		return nil, fmt.Errorf("query backup history database: %w", err)
	}
	defer func() { _ = rows.Close() }()

	records := make([]BackupRecord, 0)
	for rows.Next() {
		row := backupHistoryRow{}
		if err := rows.Scan(
			&row.Timestamp, &row.BackupDir, &row.BackupVersion, &row.Compressed, &row.CompressionType,
			&row.DatabaseName, &row.DatabaseVersion, &row.SegmentCount, &row.DataOnly, &row.DateDeleted,
			&row.Incremental, &row.MetadataOnly, &row.Plugin, &row.PluginVersion, &row.EndTime,
			&row.WithStatistics, &row.Status,
		); err != nil {
			return nil, fmt.Errorf("scan backup history row: %w", err)
		}
		records = append(records, backupRecordFromRow(row))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate backup history rows: %w", err)
	}
	return records, nil
}

func backupRecordFromRow(row backupHistoryRow) BackupRecord {
	record := BackupRecord{
		Timestamp:       row.Timestamp,
		BackupTime:      parseBackupTimestamp(row.Timestamp),
		EndTime:         parseBackupTimestamp(row.EndTime),
		Status:          row.Status,
		Database:        row.DatabaseName,
		BackupType:      backupType(row.Incremental, row.MetadataOnly, row.DataOnly),
		BackupVersion:   row.BackupVersion,
		DatabaseVersion: row.DatabaseVersion,
		CompressionType: row.CompressionType,
		Compressed:      row.Compressed != 0,
		Plugin:          row.Plugin,
		PluginVersion:   row.PluginVersion,
		SegmentCount:    row.SegmentCount,
		WithStatistics:  row.WithStatistics != 0,
		BackupDir:       row.BackupDir,
		DateDeleted:     row.DateDeleted,
		Deleted:         row.DateDeleted != "",
	}
	if record.BackupTime != nil && record.EndTime != nil && !record.EndTime.Before(*record.BackupTime) {
		record.DurationSeconds = record.EndTime.Sub(*record.BackupTime).Seconds()
	}
	return record
}

func backupType(incremental, metadataOnly, dataOnly int64) string {
	switch {
	case incremental != 0:
		return "incremental"
	case metadataOnly != 0:
		return "metadata-only"
	case dataOnly != 0:
		return "data-only"
	default:
		return "full"
	}
}

func parseBackupTimestamp(value string) *time.Time {
	if value == "" {
		return nil
	}
	parsed, err := time.ParseInLocation("20060102150405", value, time.Local)
	if err != nil {
		if parsedRFC, parseErr := time.Parse(time.RFC3339, value); parseErr == nil {
			return &parsedRFC
		}
		return nil
	}
	return &parsed
}

func summarizeBackups(backups []BackupRecord) BackupSummary {
	summary := BackupSummary{Total: len(backups)}
	for _, backup := range backups {
		switch {
		case strings.EqualFold(backup.Status, "Success"):
			summary.Successful++
			if backup.BackupTime != nil && (summary.LastSuccessAt == nil || backup.BackupTime.After(*summary.LastSuccessAt)) {
				summary.LastSuccessAt = backup.BackupTime
			}
		case strings.EqualFold(backup.Status, "Failure"):
			summary.Failed++
		case strings.EqualFold(backup.Status, "In Progress"):
			summary.InProgress++
		}
		if backup.Deleted {
			summary.Deleted++
		}
	}
	return summary
}
