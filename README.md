# Hobigon API Server

![Go](https://img.shields.io/badge/Go-1.27.3-blue.svg)
![CI](https://github.com/yyh-gl/hobigon-golang-api-server/actions/workflows/integration.yml/badge.svg?branch=main)

Hobigon is my playground and running on k8s.

## ▼ Observability

The REST server sends traces, metrics and logs to an OpenTelemetry Collector over OTLP/gRPC.  
Logs are also written to stdout as JSON. The CLI writes logs to stdout only.

| Environment variable | Description |
|---|---|
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Collector endpoint, e.g. `http://otel-collector:4317`. Use `http://` for plaintext; the default is `https://localhost:4317` (TLS) |
| `OTEL_RESOURCE_ATTRIBUTES` | Optional extra attributes, e.g. `deployment.environment.name=production` |

`docker compose up` also starts a local Collector. Run `docker compose logs -f otel-collector` to see what it receives.

## ▼ TODO

- Apply the tactical patterns of DDD
  - Fix anemic domain model
    - Slack
    - Task
