-- Unix millisecond expiry for the current attempt. Zero means unclaimed.
-- Empty installations create business_runs via AutoMigrate on first boot.
SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.TABLES
  WHERE table_schema=DATABASE() AND table_name='business_runs')
  AND NOT EXISTS(SELECT 1 FROM information_schema.COLUMNS
  WHERE table_schema=DATABASE() AND table_name='business_runs' AND column_name='launch_until'),
  'ALTER TABLE business_runs ADD COLUMN launch_until BIGINT NOT NULL DEFAULT 0','DO 0');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
