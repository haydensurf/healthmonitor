# Health Monitor

A lightweight backend service that monitors network device health using TCP connection checks.

## Quick Start

```bash
docker compose up --build
```

Starts API on `http://localhost:8181`, Redis on `localhost:6379`, and mock Nginx on `localhost:8081`.

## API

**POST /devices** - Register device
```bash
curl -X POST http://localhost:8181/devices \
  -H "Content-Type: application/json" \
  -d '{"address":"172.19.0.2:80"}'
```

**GET /devices/{address}** - Get status
```bash
curl http://localhost:8181/devices/172.19.0.2:80
```

Response:
```json
{
  "status": "UP",
  "latency_ms": "1.5ms",
  "last_check": "2025-12-07T04:45:00Z"
}
```

## Features

- **Concurrent health checks** - Bounded worker pool (10 workers) for parallel monitoring
- **Background probe** - Checks all devices every 5 seconds (configurable)
- **Redis persistence** - Device states survive container restarts
- **Input validation** - IP:PORT format enforcement
- **Unit tests** - Mock-based with call tracking

## Run Tests

```bash
go test -v ./internal/handler
```

## Project Structure

```
cmd/main.go           # Entry point
internal/
  handler/            # HTTP handlers + tests
  register/           # Health checks & goroutine pool
  database/           # Redis layer
model/                # Domain models
```

## Notes

- Address format: `IP:PORT` only (get container IP via `docker inspect <container> | grep IPAddress`)
- Default probe interval: 5s (configurable via `ping-interval` flag)
