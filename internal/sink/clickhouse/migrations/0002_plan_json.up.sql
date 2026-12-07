ALTER TABLE cloudberry_command_center.statements_part{{if .Replicated}} ON CLUSTER '{cluster}'{{end}}
    ADD COLUMN IF NOT EXISTS `plan_json` Nullable(String) CODEC(ZSTD(3)) AFTER `plan_text`;

ALTER TABLE cloudberry_command_center.statements_part{{if .Replicated}} ON CLUSTER '{cluster}'{{end}}
    ADD COLUMN IF NOT EXISTS `analyze_json` Nullable(String) CODEC(ZSTD(3)) AFTER `plan_json`;

ALTER TABLE cloudberry_command_center.segments_part{{if .Replicated}} ON CLUSTER '{cluster}'{{end}}
    ADD COLUMN IF NOT EXISTS `plan_json` Nullable(String) CODEC(ZSTD(3)) AFTER `plan_text`;

ALTER TABLE cloudberry_command_center.segments_part{{if .Replicated}} ON CLUSTER '{cluster}'{{end}}
    ADD COLUMN IF NOT EXISTS `analyze_json` Nullable(String) CODEC(ZSTD(3)) AFTER `plan_json`;
{{if .Replicated}}
ALTER TABLE cloudberry_command_center.statements ON CLUSTER '{cluster}'
    ADD COLUMN IF NOT EXISTS `plan_json` Nullable(String) CODEC(ZSTD(3)) AFTER `plan_text`;

ALTER TABLE cloudberry_command_center.statements ON CLUSTER '{cluster}'
    ADD COLUMN IF NOT EXISTS `analyze_json` Nullable(String) CODEC(ZSTD(3)) AFTER `plan_json`;

ALTER TABLE cloudberry_command_center.segments ON CLUSTER '{cluster}'
    ADD COLUMN IF NOT EXISTS `plan_json` Nullable(String) CODEC(ZSTD(3)) AFTER `plan_text`;

ALTER TABLE cloudberry_command_center.segments ON CLUSTER '{cluster}'
    ADD COLUMN IF NOT EXISTS `analyze_json` Nullable(String) CODEC(ZSTD(3)) AFTER `plan_json`;
{{end}}
