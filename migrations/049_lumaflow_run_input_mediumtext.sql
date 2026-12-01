-- Preserve the full JSON input, including text attachments, in legacy runs.
-- Fresh schemas use MEDIUMTEXT. Apply before starting Luma Flow on MySQL.
SET @lumaflow_input_ddl = (
  SELECT CONCAT(
    'ALTER TABLE `runs` MODIFY COLUMN `input` MEDIUMTEXT',
    ' CHARACTER SET ', CHARACTER_SET_NAME, ' COLLATE ', COLLATION_NAME,
    IF(IS_NULLABLE = 'YES', ' NULL', ' NOT NULL')
  )
  FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'runs'
    AND COLUMN_NAME = 'input'
    AND DATA_TYPE = 'text'
);
SET @lumaflow_input_ddl = COALESCE(@lumaflow_input_ddl, 'DO 0');
PREPARE lumaflow_input_stmt FROM @lumaflow_input_ddl;
EXECUTE lumaflow_input_stmt;
DEALLOCATE PREPARE lumaflow_input_stmt;
