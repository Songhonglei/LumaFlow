-- The Luma Flow default uses the packaged platform image for business scripts.
-- Keep the Dockerfile in sync with businessIsolatedDockerfile in the runtime.
INSERT IGNORE INTO sandboxes (id, name, payload) VALUES (
  'lumaflow-docker',
  'Luma Flow 业务沙箱',
  JSON_OBJECT(
    'id', 'lumaflow-docker',
    'name', 'Luma Flow 业务沙箱',
    'projectId', 'platform',
    'shared', CAST('true' AS JSON),
    'driver', 'docker',
    'dockerfile', JSON_OBJECT('content', CONVERT(CONCAT_WS(CHAR(10),
      'FROM debian:bookworm-slim',
      'RUN apt-get update && apt-get install -y --no-install-recommends bash ca-certificates curl git openssh-client python3 ripgrep && rm -rf /var/lib/apt/lists/*',
      'WORKDIR /workspace',
      ''
    ) USING utf8mb4))
  )
);
