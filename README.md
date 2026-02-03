# OpenTelemetry Multi-Service Multi-Language Distributed Tracing Demo

A multi-service, multi-language (React/Python/Node.js/Go) distributed tracing demonstration project based on **pure manual instrumentation** with OpenTelemetry.

## Core Features

- **Pure Manual Instrumentation**: Disables global auto-registration/auto-instrumentation, manually creates spans only at service entry points
- **Cross-Language Support**: Covers frontend React, Python Django, Node.js Express, and Go across four languages/frameworks
- **Cross-Protocol Calls**: Supports distributed tracing for both HTTP and gRPC protocols
- **SDK Automatic Context Propagation**: Inter-service calls automatically propagate trace/span context via OpenTelemetry SDK (no manual header/metadata handling required)
- **No Global Performance Overhead**: Avoids indiscriminate performance costs from global instrumentation; manual instrumentation targets only core entry points/call chains
- **100% Sampling Rate**: All services are configured with 100% sampling to ensure every trace is fully recorded, facilitating issue troubleshooting and trace analysis

## Complete Call Chain

```
client (React Frontend)
    ↓ HTTP
python_server (Django HTTP Service)
    ↓ HTTP
nodejs_server (Node.js Express HTTP Service)
    ↓ HTTP
go_server/server01 (Go HTTP Service)
    ↓ HTTP
go_server/server02 (Go HTTP Service)
    ↓ gRPC
go_server/server03 (Go gRPC Service)
```

## Service Port Overview

| Service Name       | Language/Framework | Protocol | Port | Address               |
| ------------------ | ------------------ | -------- | ---- | --------------------- |
| client             | React              | HTTP     | 8000 | http://localhost:8000 |
| proxy              | Go/net/http        | HTTP     | 3000 | http://localhost:3000 |
| python_server      | Python/Django      | HTTP     | 8001 | http://localhost:8001 |
| nodejs_server      | Node.js/Express    | HTTP     | 8002 | http://localhost:8002 |
| go_server/server01 | Go/net/http        | HTTP     | 8003 | http://localhost:8003 |
| go_server/server02 | Go/net/http        | HTTP     | 8004 | http://localhost:8004 |
| go_server/server03 | Go/gRPC            | gRPC     | 8005 | localhost:8005        |

## Quick Start

### Prerequisites

- Python 3.8+ installed
- Node.js 16+ installed
- Go 1.20+ installed
- Jaeger service running (or use the configured remote address)

### Startup Order (Start in reverse order of the chain to ensure downstream services are ready)

**1. Start Go gRPC Service (server03)**

```bash
cd go_server/server03
go run main.go
# Service starts at localhost:8005 (gRPC)
```

**2. Start Go HTTP Service (server02)**

```bash
cd go_server/server02
go run main.go
# Service starts at http://localhost:8004
```

**3. Start Go HTTP Service (server01)**

```bash
cd go_server/server01
go run main.go
# Service starts at http://localhost:8003
```

**4. Start Node.js Service**

```bash
cd nodejs_server
npm install
npm start
# Service starts at http://localhost:8002
```

**5. Start Python Django Service**

```bash
cd python_server
python -m venv venv
source venv/bin/activate
pip install -r requirements.txt
python manage.py runserver 8001
# Service starts at http://localhost:8001
```

**6. Start OTLP Proxy Service (for client frontend)**

```bash
cd go_server/proxy
go run main.go
# Service starts at http://localhost:3000
# Proxy service forwards frontend OTLP requests to Jaeger and handles CORS
# Also serves client static files, accessible directly at http://localhost:3000
```

**7. Start Frontend Page (Optional, can skip when using proxy)**

```bash
cd client
npm install  # Already done
npm run dev  # Already running, access http://localhost:8000/
```

**8. Trigger the Trace**

Open browser and visit http://localhost:8000, click the button on the page to trigger the complete call chain.

## Jaeger Integration

Configured Jaeger Collector addresses for this project:

- **gRPC Endpoint**: `10.251.179.31:4317` (for testing)
- **HTTP Endpoint**: `10.251.179.31:4318` (for testing)

Each service sends trace data to Jaeger via OTLP protocol:

- Go services use gRPC endpoint
- Python/Node.js services use HTTP endpoint
- Frontend sends via proxy service (solves browser CORS restrictions, handled by endpoint provider, can be ignored)
- **Strongly recommended** to set up a sidecar "otel collector" on the server side

View traces: Visit Jaeger UI and search by service name to view the complete call chain.

## Detailed Documentation

- [client/README.md](./client/README.md) - React Frontend Manual Instrumentation Guide
- [python_server/README.md](./python_server/README.md) - Django Service Manual Instrumentation Guide
- [nodejs_server/README.md](./nodejs_server/README.md) - Node.js Service Manual Instrumentation Guide
- [go_server/server01/README.md](./go_server/server01/README.md) - Go HTTP Service 01 Guide
- [go_server/server02/README.md](./go_server/server02/README.md) - Go HTTP Service 02 Guide
- [go_server/server03/README.md](./go_server/server03/README.md) - Go gRPC Service Guide

## preview

![preview_client](./img/preview_client.png)
![preview_jaeger](./img/preview_jaeger.png)
