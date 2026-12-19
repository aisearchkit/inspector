# Troubleshooting

## Inspect does not start

- Confirm that the selected port is available. The default listener is `127.0.0.1:8080`.
- Check the process output for database, filesystem permission or configuration errors.
- Confirm that the user running Inspect can read and write the data directory.

## Cannot connect to a cluster

- Confirm that the cluster URL is reachable from the machine running Inspect.
- Check the URL scheme, port, authentication mode and API key / Basic Auth configuration.
- Verify that the account has permission to read the APIs used by the selected feature.
- Check TLS certificate trust. Disabling certificate verification should be limited to controlled environments.
- Review sanitized Inspect logs and the cluster's server-side logs. Remove credentials, tokens, hostnames, IP addresses and customer data before sharing logs publicly.

## A feature reports partial data

Some features query multiple cluster APIs. A failed optional telemetry endpoint may result in partial data while the remaining evidence is still displayed. Inspect the feature's error details and the engine compatibility matrix before treating missing telemetry as a cluster defect.

## Performance or storage data is missing

Confirm that Performance Analyzer is enabled and that the local data directory is writable. Retention settings can remove older samples. A restart should recover persisted samples from the embedded VictoriaMetrics storage; report reproducible recovery failures with the Inspect version and sanitized logs.

## Collecting a useful bug report

Use the GitHub Bug Report form. Include Inspect version, OS and architecture, engine product/version, minimal reproduction steps, expected and actual behavior, and sanitized logs. Never attach credentials, API keys, production dumps or unredacted cluster identifiers.
