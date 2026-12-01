-- Schedules, original documents, and notification inbox for Luma Flow.
CREATE TABLE IF NOT EXISTS business_schedules (
  id VARCHAR(64) PRIMARY KEY,
  project_id VARCHAR(64) NOT NULL,
  release_id VARCHAR(80) NOT NULL,
  flow_name VARCHAR(160) NOT NULL,
  version BIGINT,
  owner_id BIGINT,
  name VARCHAR(160) NOT NULL,
  cron VARCHAR(100) NOT NULL,
  time_zone VARCHAR(100) NOT NULL,
  input MEDIUMTEXT,
  next_at DATETIME(3),
  last_at DATETIME(3),
  last_run_id VARCHAR(64),
  last_error TEXT,
  disabled BOOLEAN,
  created_at DATETIME(3),
  KEY idx_business_schedules_project_id (project_id),
  KEY idx_business_schedule_due (disabled, next_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS business_documents (
  run_id VARCHAR(64) NOT NULL,
  attempt BIGINT NOT NULL,
  field_key VARCHAR(40) NOT NULL,
  name VARCHAR(160) NOT NULL,
  size BIGINT NOT NULL,
  sha256 VARCHAR(64) NOT NULL,
  media_type VARCHAR(100) NOT NULL,
  data MEDIUMBLOB NOT NULL,
  PRIMARY KEY (run_id, attempt, field_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS business_notification_heads (
  project_id VARCHAR(64) PRIMARY KEY
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS business_notifications (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  project_id VARCHAR(64) NOT NULL,
  owner_id BIGINT NOT NULL,
  run_id VARCHAR(64) NOT NULL,
  event_key VARCHAR(96) NOT NULL,
  name VARCHAR(160) NOT NULL,
  status VARCHAR(16) NOT NULL,
  attempt BIGINT,
  created_at DATETIME(3),
  read_at DATETIME(3),
  KEY idx_business_notification_owner (project_id, owner_id),
  UNIQUE KEY idx_business_notifications_event_key (event_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
