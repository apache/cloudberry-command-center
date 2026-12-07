{{if .Replicated}}
ALTER TABLE cloudberry_command_center.segments ON CLUSTER '{cluster}'
    DROP COLUMN IF EXISTS `analyze_json`;

ALTER TABLE cloudberry_command_center.segments ON CLUSTER '{cluster}'
    DROP COLUMN IF EXISTS `plan_json`;

ALTER TABLE cloudberry_command_center.statements ON CLUSTER '{cluster}'
    DROP COLUMN IF EXISTS `analyze_json`;

ALTER TABLE cloudberry_command_center.statements ON CLUSTER '{cluster}'
    DROP COLUMN IF EXISTS `plan_json`;
{{end}}
ALTER TABLE cloudberry_command_center.segments_part{{if .Replicated}} ON CLUSTER '{cluster}'{{end}}
    DROP COLUMN IF EXISTS `analyze_json`;

ALTER TABLE cloudberry_command_center.segments_part{{if .Replicated}} ON CLUSTER '{cluster}'{{end}}
    DROP COLUMN IF EXISTS `plan_json`;

ALTER TABLE cloudberry_command_center.statements_part{{if .Replicated}} ON CLUSTER '{cluster}'{{end}}
    DROP COLUMN IF EXISTS `analyze_json`;

ALTER TABLE cloudberry_command_center.statements_part{{if .Replicated}} ON CLUSTER '{cluster}'{{end}}
    DROP COLUMN IF EXISTS `plan_json`;
