# Python Server - Django HTTP Service OpenTelemetry Manual Instrumentation

A lightweight HTTP service based on Django, demonstrating Python/OpenTelemetry manual instrumentation.

> **Sampling Rate**: All services in this project are configured with **100% sampling rate** (`AlwaysSample`) to ensure complete trace recording in both test and production environments, facilitating issue troubleshooting and full-chain analysis.

## Running

### 1. Create Virtual Environment

```bash
cd python_server
python -m venv venv

# macOS/Linux
source venv/bin/activate

# Windows
venv\Scripts\activate
```

### 2. Install Dependencies

```bash
pip install -r requirements.txt
```

### 3. Start Service

```bash
python manage.py runserver 8001
```

Service will start at `http://localhost:8001`.

## Core Dependencies

| Package                                | Version  | Purpose               |
| -------------------------------------- | -------- | --------------------- |
| Django                                 | >=4.2    | Web framework         |
| django-cors-headers                    | >=4.3.0  | CORS support          |
| requests                               | >=2.31.0 | HTTP client           |
| opentelemetry-api                      | >=1.20.0 | OpenTelemetry API     |
| opentelemetry-sdk                      | >=1.20.0 | OpenTelemetry SDK     |
| opentelemetry-exporter-otlp-proto-http | >=1.20.0 | OTLP HTTP Exporter    |

## Manual Instrumentation Key Points

### 1. Manually Initialize TracerProvider (Disable Auto-Registration)

```python
from opentelemetry import trace
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor
from opentelemetry.sdk.resources import Resource
from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter

# Manually create Resource
resource = Resource.create({
    "service.name": "PythonServer",
    "service.version": "1.0.0"
})

# Manually create Exporter
exporter = OTLPSpanExporter(
    endpoint="http://10.251.179.31:4318/v1/traces"
)

# Manually create TracerProvider
tracer_provider = TracerProvider(resource=resource)
tracer_provider.add_span_processor(BatchSpanProcessor(exporter))

# Manually set global TracerProvider
trace.set_tracer_provider(tracer_provider)

# Manually get Tracer
tracer = trace.get_tracer("PythonServer", "1.0.0")
```

### 2. Manually Create Span at Service Entry

```python
from opentelemetry.propagate import extract

def call_handler(request):
    # Extract trace context from request headers
    carrier = {'traceparent': request.headers.get('traceparent', '')}
    ctx = extract(carrier)
    
    # Manually create span (service entry instrumentation)
    # Convention: operationName = ServiceName_InterfaceName
    with tracer.start_as_current_span(
        "PythonServer_HandleRequest",
        context=ctx,
    ) as span:
        # Business logic...
        span.set_status(Status(StatusCode.OK))
```

**Key SDK Calls:**

| SDK Method | Purpose | Corresponding Spec Field |
| ---------- | ------- | ------------------------ |
| `tracer.start_as_current_span("ServiceName_InterfaceName", context=ctx)` | Create span | operationName |
| `span.set_status(Status(StatusCode.OK))` | Set success status | otel.status_code |
| `span.set_status(Status(StatusCode.ERROR, str(e)))` | Set error status | otel.status_code + otel.status_description |

### 3. HTTP Call with Manual Context Propagation

```python
from opentelemetry.propagate import inject

def call_nodejs_server(payload):
    # Manually create span (HTTP call instrumentation)
    with tracer.start_as_current_span(
        "PythonServer_CallNodejsServer",
        kind=SpanKind.CLIENT
    ) as span:
        headers = {"Content-Type": "application/json"}
        # Use propagator to inject trace context (key: propagate traceparent)
        inject(headers)
        
        response = requests.post(url, json=payload, headers=headers)
        span.set_status(Status(StatusCode.OK))
```

**Key SDK Calls:**

| SDK Method | Purpose |
| ---------- | ------- |
| `extract(carrier)` | Extract trace context from request headers |
| `inject(headers)` | Inject trace context into request headers |

## Performance Notes

### Reasons for Disabling Global Auto-Instrumentation

1. **Precise Control**: Create spans only at core business endpoint `/api/call`, avoid useless traces from all Django middleware, static files, etc.
2. **Reduced Performance Overhead**:
   - No `DjangoInstrumentor().instrument()` global auto-instrumentation
   - No `RequestsInstrumentor().instrument()` auto-tracking of all HTTP requests
3. **Lower Data Noise**: Track only core call chains, making trace data clearer
4. **Flexible Customization**: Customize span names, attributes, etc.

### Manual vs Auto-Instrumentation Comparison

| Feature           | Manual Instrumentation    | Django Auto-Instrumentation |
| ----------------- | ------------------------- | --------------------------- |
| Performance Cost  | Low (core endpoints only) | High (all requests)         |
| Middleware Impact | None                      | Every request through all   |
| Data Volume       | Small (precise business)  | Large (includes framework internals) |
| Flexibility       | High (full control)       | Low (framework decides)     |

## CORS Configuration

CORS is configured in `settings.py`:

```python
CORS_ALLOW_ALL_ORIGINS = True
CORS_ALLOW_HEADERS = [
    # ... other headers
    'traceparent',  # W3C Trace Context
    'tracestate',
]
```

Supports cross-origin requests from frontend client and allows `traceparent` header for trace context propagation.

## API Endpoint

### POST /api/call

Receives requests from client, processes and calls nodejs_server.

**Request Example:**

```json
{
    "message": "Hello from Client",
    "timestamp": "2024-01-01T00:00:00.000Z"
}
```

**Response Example:**

```json
{
    "service": "PythonServer",
    "trace_id": "abc123...",
    "span_id": "def456...",
    "message": "Processed from PythonServer",
    "received": { "message": "Hello from Client" },
    "downstream_response": { /* nodejs_server response */ },
    "timestamp": "2024-01-01T00:00:01.000Z"
}
```

## Call Chain

```
client
    ↓ HTTP POST /api/call
PythonServer (This Service)
    ↓ HTTP POST /api/call
nodejs_server
    ↓
go_server/server01
    ↓
go_server/server02
    ↓
go_server/server03
```
