CREATE TABLE scheduled_tasks (
  id BIGINT NOT NULL AUTO_INCREMENT,
  workspace_id BIGINT NOT NULL,
  session_id BIGINT NOT NULL,
  name VARCHAR(100) NOT NULL,
  cron_expression VARCHAR(100) NOT NULL,
  prompt TEXT NOT NULL,
  enabled TINYINT NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL,
  last_run_at DATETIME(3) NULL,
  last_error VARCHAR(1000) NULL,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  KEY idx_scheduled_tasks_ws_enabled (workspace_id, enabled),
  KEY idx_scheduled_tasks_enabled (enabled)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
