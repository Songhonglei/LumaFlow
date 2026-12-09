-- Preserve the destination of each delivery across notification setting edits.
SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.COLUMNS
  WHERE table_schema=DATABASE() AND table_name='business_subscriptions' AND column_name='route_version'),
  'DO 0','ALTER TABLE business_subscriptions ADD COLUMN route_version BIGINT NOT NULL DEFAULT 0');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.COLUMNS
  WHERE table_schema=DATABASE() AND table_name='business_deliveries' AND column_name='channel_id'),
  'DO 0','ALTER TABLE business_deliveries ADD COLUMN channel_id VARCHAR(36)');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.COLUMNS
  WHERE table_schema=DATABASE() AND table_name='business_deliveries' AND column_name='route_version'),
  'DO 0','ALTER TABLE business_deliveries ADD COLUMN route_version BIGINT NOT NULL DEFAULT 0');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.STATISTICS
  WHERE table_schema=DATABASE() AND table_name='business_deliveries' AND index_name='idx_business_delivery_project_date'),
  'DO 0','ALTER TABLE business_deliveries ADD KEY idx_business_delivery_project_date(project_id,created_at,id)');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.STATISTICS
  WHERE table_schema=DATABASE() AND table_name='business_deliveries' AND index_name='idx_business_delivery_project_channel'),
  'DO 0','ALTER TABLE business_deliveries ADD KEY idx_business_delivery_project_channel(project_id,channel_id)');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
