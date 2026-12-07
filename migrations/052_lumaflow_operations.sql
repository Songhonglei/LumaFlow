-- Luma Flow notification channels, delivery queue, monitoring and Agent grants.
CREATE TABLE IF NOT EXISTS business_notification_channels (
  id VARCHAR(36) PRIMARY KEY,
  name VARCHAR(160) NOT NULL,
  kind VARCHAR(24) NOT NULL,
  spaces TEXT NOT NULL,
  credential TEXT NOT NULL,
  disabled BOOLEAN,
  created_at DATETIME(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS business_notification_recipients (
  channel_id VARCHAR(36) NOT NULL,
  user_id BIGINT NOT NULL,
  external_id VARCHAR(256) NOT NULL,
  PRIMARY KEY(channel_id,user_id),
  UNIQUE KEY idx_business_recipient_external(channel_id,external_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS business_subscriptions (
  id VARCHAR(36) PRIMARY KEY,
  project_id VARCHAR(64) NOT NULL,
  name VARCHAR(160) NOT NULL,
  channel_id VARCHAR(36),
  endpoint TEXT NOT NULL,
  key_id VARCHAR(100) NOT NULL,
  flow_id VARCHAR(64) NOT NULL,
  events TEXT NOT NULL,
  disabled BOOLEAN,
  created_at DATETIME(3),
  KEY idx_business_subscriptions_project_id(project_id),
  KEY idx_business_subscriptions_channel_id(channel_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS business_deliveries (
  id VARCHAR(64) PRIMARY KEY,
  subscription_id VARCHAR(36) NOT NULL,
  project_id VARCHAR(64) NOT NULL,
  flow_id VARCHAR(64),
  run_id VARCHAR(64),
  alert_id VARCHAR(64),
  node_id VARCHAR(40),
  event VARCHAR(32) NOT NULL,
  attempt BIGINT,
  recipient_id BIGINT,
  status VARCHAR(16) NOT NULL,
  tries BIGINT,
  lease_version BIGINT NOT NULL DEFAULT 0,
  last_code BIGINT,
  last_error VARCHAR(160),
  due_at DATETIME(3),
  created_at DATETIME(3),
  KEY idx_business_deliveries_subscription_id(subscription_id),
  KEY idx_business_deliveries_alert_id(alert_id),
  KEY idx_business_delivery_due(status,due_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS business_monitor_rules (
  space_id VARCHAR(64) NOT NULL,
  flow_id VARCHAR(64) NOT NULL,
  kind VARCHAR(24) NOT NULL,
  minutes BIGINT,
  enabled BOOLEAN,
  PRIMARY KEY(space_id,flow_id,kind)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS business_monitor_alerts (
  id VARCHAR(64) PRIMARY KEY,
  project_id VARCHAR(64),
  flow_id VARCHAR(64),
  flow_name VARCHAR(160),
  run_id VARCHAR(64),
  node_id VARCHAR(64),
  node_name TEXT,
  run_attempt BIGINT,
  node_attempt BIGINT,
  assignee_id BIGINT,
  kind VARCHAR(24),
  severity VARCHAR(12),
  status VARCHAR(16),
  observed_since DATETIME(3),
  opened_at DATETIME(3),
  seen_at DATETIME(3),
  recovered_at DATETIME(3),
  snoozed_until DATETIME(3),
  handled_by BIGINT,
  note VARCHAR(500),
  KEY idx_monitor_alert_scope(project_id,kind,status),
  KEY idx_business_monitor_alerts_flow_id(flow_id),
  KEY idx_business_monitor_alerts_seen_at(seen_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS business_monitor_scans (
  id VARCHAR(16) PRIMARY KEY,
  last_at DATETIME(3),
  idle_at DATETIME(3),
  failed_at DATETIME(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS business_flow_activities (
  flow_id VARCHAR(64) PRIMARY KEY,
  last_used_at DATETIME(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Installations upgrading between candidates may already have the generic
-- notification tables. Preserve their subscriptions and delivery attempts.
SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.COLUMNS
  WHERE table_schema=DATABASE() AND table_name='business_subscriptions' AND column_name='channel_id'),
  'DO 0','ALTER TABLE business_subscriptions ADD COLUMN channel_id VARCHAR(36), ADD KEY idx_business_subscriptions_channel_id(channel_id)');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.COLUMNS
  WHERE table_schema=DATABASE() AND table_name='business_deliveries' AND column_name='recipient_id'),
  'DO 0','ALTER TABLE business_deliveries ADD COLUMN recipient_id BIGINT');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.COLUMNS
  WHERE table_schema=DATABASE() AND table_name='business_deliveries' AND column_name='lease_version'),
  'DO 0','ALTER TABLE business_deliveries ADD COLUMN lease_version BIGINT NOT NULL DEFAULT 0');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.COLUMNS
  WHERE table_schema=DATABASE() AND table_name='business_deliveries' AND column_name='alert_id'),
  'DO 0','ALTER TABLE business_deliveries ADD COLUMN alert_id VARCHAR(64), ADD KEY idx_business_deliveries_alert_id(alert_id)');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- The platform creates api_tokens on a fresh database. Existing accounts keep
-- their personal tokens with empty scope and space.
SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.TABLES
  WHERE table_schema=DATABASE() AND table_name='api_tokens') AND NOT EXISTS(SELECT 1 FROM information_schema.COLUMNS
  WHERE table_schema=DATABASE() AND table_name='api_tokens' AND column_name='work_space_id'),
  'ALTER TABLE api_tokens ADD COLUMN work_space_id VARCHAR(64) NOT NULL DEFAULT ''''','DO 0');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.TABLES
  WHERE table_schema=DATABASE() AND table_name='api_tokens') AND NOT EXISTS(SELECT 1 FROM information_schema.COLUMNS
  WHERE table_schema=DATABASE() AND table_name='api_tokens' AND column_name='work_scope'),
  'ALTER TABLE api_tokens ADD COLUMN work_scope VARCHAR(12) NOT NULL DEFAULT ''''','DO 0');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
