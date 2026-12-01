-- Additive schema for Webhooks. Standard source installations also create
-- these objects through GORM's additive schema checks.
CREATE TABLE IF NOT EXISTS business_webhooks (
    id varchar(64) NOT NULL PRIMARY KEY,
    project_id varchar(64) NOT NULL,
    name varchar(160) NOT NULL,
    release_id varchar(80) NOT NULL,
    flow_name varchar(160) NOT NULL,
    version bigint,
    owner_id bigint NOT NULL,
    secret_hash varchar(64) NOT NULL,
    disabled boolean,
    created_at datetime(3),
    INDEX idx_business_webhooks_project_id (project_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

SET @luma_047_sql = IF(
    EXISTS(SELECT 1 FROM information_schema.columns
           WHERE table_schema = DATABASE() AND table_name = 'business_runs' AND column_name = 'webhook_id'),
    'SELECT 1',
    'ALTER TABLE business_runs ADD COLUMN webhook_id varchar(64)'
);
PREPARE luma_047 FROM @luma_047_sql;
EXECUTE luma_047;
DEALLOCATE PREPARE luma_047;
