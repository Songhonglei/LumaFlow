-- Keep existing single-reviewer decisions valid. Empty installs use AutoMigrate.
CREATE TABLE IF NOT EXISTS business_delegations (
  project_id VARCHAR(64) NOT NULL,
  principal_id BIGINT NOT NULL,
  delegate_id BIGINT NOT NULL,
  starts_at DATETIME(3) NOT NULL,
  ends_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  PRIMARY KEY (project_id, principal_id)
);
SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='business_decisions')
 AND NOT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='business_decisions' AND column_name='principal_id'),
 'ALTER TABLE business_decisions ADD COLUMN principal_id BIGINT NOT NULL DEFAULT 0','DO 0');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='business_decisions')
 AND NOT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='business_decisions' AND column_name='partial'),
 'ALTER TABLE business_decisions ADD COLUMN partial BOOLEAN NOT NULL DEFAULT FALSE','DO 0');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
