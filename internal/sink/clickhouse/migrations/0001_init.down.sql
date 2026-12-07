{{if .Replicated}}
DROP TABLE IF EXISTS cloudberry_command_center.sessions ON CLUSTER '{cluster}';
DROP TABLE IF EXISTS cloudberry_command_center.statements ON CLUSTER '{cluster}';
DROP TABLE IF EXISTS cloudberry_command_center.segments ON CLUSTER '{cluster}';
{{end}}
DROP TABLE IF EXISTS cloudberry_command_center.segments_part{{if .Replicated}} ON CLUSTER '{cluster}'{{end}};
DROP TABLE IF EXISTS cloudberry_command_center.statements_part{{if .Replicated}} ON CLUSTER '{cluster}'{{end}};
DROP TABLE IF EXISTS cloudberry_command_center.sessions_part{{if .Replicated}} ON CLUSTER '{cluster}'{{end}};
DROP TABLE IF EXISTS cloudberry_command_center._schema_meta;
