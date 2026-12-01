-- Existing Webhooks keep their current hash and endpoint. A display hint is
-- available for keys issued after this migration.
SET @luma_048_sql = IF(
    EXISTS(SELECT 1 FROM information_schema.columns
           WHERE table_schema = DATABASE() AND table_name = 'business_webhooks' AND column_name = 'key_hint'),
    'SELECT 1',
    'ALTER TABLE business_webhooks ADD COLUMN key_hint varchar(24)'
);
PREPARE luma_048 FROM @luma_048_sql;
EXECUTE luma_048;
DEALLOCATE PREPARE luma_048;

SET @luma_048_sql = IF(
    EXISTS(SELECT 1 FROM information_schema.columns
           WHERE table_schema = DATABASE() AND table_name = 'business_webhooks' AND column_name = 'key_revision'),
    'SELECT 1',
    'ALTER TABLE business_webhooks ADD COLUMN key_revision bigint NOT NULL DEFAULT 0'
);
PREPARE luma_048 FROM @luma_048_sql;
EXECUTE luma_048;
DEALLOCATE PREPARE luma_048;
