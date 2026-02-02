# Node.js Server - Express HTTP Service OpenTelemetry Manual Instrumentation

A lightweight HTTP service based on Node.js Express, demonstrating Node.js/OpenTelemetry manual instrumentation.

> **Sampling Rate**: All services in this project are configured with **100% sampling rate** (`AlwaysSample`) to ensure complete trace recording in both test and production environments, facilitating issue troubleshooting and full-chain analysis.

## Running

### 1. Install Dependencies

```bash
cd nodejs_server
npm install
```

### 2. Start Service

```bash
npm start
# Or development mode (auto-restart)
npm run dev
```

Service will start at `http://localhost:8002`.

## Core Dependencies

| Package                                 | Version | Purpose                  |
| --------------------------------------- | ------- | ------------------------ |
| express                                 | ^4.18.2 | Web framework            |
| @opentelemetry/api                      | ^1.7.0  | OpenTelemetry API        |
| @opentelemetry/sdk-trace-node           | ^1.20.0 | Node.js TracerProvider   |
| @opentelemetry/sdk-trace-base           | ^1.20.0 | Trace SDK base           |
| @opentelemetry/resources                | ^1.20.0 | Resource definition      |
| @opentelemetry/exporter-trace-otlp-http | ^0.47.0 | OTLP HTTP Exporter       |
| @opentelemetry/core                     | ^1.20.0 | Core utilities (Propagator) |

## Manual Instrumentation Key Points

### 1. Manually Initialize TracerProvider (Disable Auto-Registration)

```javascript
const { trace, propagation } = require('@opentelemetry/api');
const { NodeTracerProvider } = require('@opentelemetry/sdk-trace-node');
const { BatchSpanProcessor } = require('@opentelemetry/sdk-trace-base');
const { Resource } = require('@opentelemetry/resources');
const { OTLPTraceExporter } = require('@opentelemetry/exporter-trace-otlp-http');
const { W3CTraceContextPropagator } = require('@opentelemetry/core');

// Manually create Resource
const resource = new Resource({
    'service.name': 'NodejsServer',
    'service.version': '1.0.0'
});

// Manually create Exporter
const exporter = new OTLPTraceExporter({
    url: 'http://10.251.179.31:4318/v1/traces'
});

// Manually create TracerProvider
const tracerProvider = new NodeTracerProvider({ resource });
tracerProvider.addSpanProcessor(new BatchSpanProcessor(exporter));
tracerProvider.register();

// Manually set Propagator
propagation.setGlobalPropagator(new W3CTraceContextPropagator());

// Manually get Tracer
const tracer = trace.getTracer('NodejsServer', '1.0.0');
```

### 2. Manually Create Span at Service Entry

```javascript
app.post('/api/call', async (req, res) => {
    // Extract trace context from request headers
    const carrier = { traceparent: req.headers['traceparent'] };
    const parentContext = propagation.extract(context.active(), carrier);
  
    // Manually create span (service entry instrumentation)
    // Convention: operationName = ServiceName_InterfaceName
    const span = tracer.startSpan(
        'NodejsServer_HandleRequest',
        {},
        parentContext
    );
  
    return context.with(trace.setSpan(parentContext, span), async () => {
        try {
            // Business logic...
            span.setStatus({ code: SpanStatusCode.OK });
        } catch (error) {
            span.setStatus({ code: SpanStatusCode.ERROR, message: error.message });
        } finally {
            span.end();
        }
    });
});
```

**Key SDK Calls:**

| SDK Method                                                  | Purpose           | Corresponding Spec Field                   |
| ----------------------------------------------------------- | ----------------- | ------------------------------------------ |
| `tracer.startSpan('ServiceName_InterfaceName', {}, parentContext)` | Create span       | operationName                              |
| `span.setStatus({ code: SpanStatusCode.OK })`               | Set success status | otel.status_code                           |
| `span.setStatus({ code: SpanStatusCode.ERROR, message })`   | Set error status   | otel.status_code + otel.status_description |

### 3. HTTP Call with Manual Context Propagation

```javascript
function callGoServer01(payload) {
    // Manually create span (HTTP call instrumentation)
    const span = tracer.startSpan('NodejsServer_CallGoServer01', {
        kind: SpanKind.CLIENT
    });
  
    context.with(trace.setSpan(context.active(), span), () => {
        const headers = { 'Content-Type': 'application/json' };
        // Use propagator to inject trace context (key: propagate traceparent)
        propagation.inject(context.active(), headers);
      
        // Make HTTP request...
        span.setStatus({ code: SpanStatusCode.OK });
        span.end();
    });
}
```

**Key SDK Calls:**

| SDK Method                                          | Purpose                                  |
| --------------------------------------------------- | ---------------------------------------- |
| `propagation.extract(context.active(), carrier)`    | Extract trace context from request headers |
| `propagation.inject(context.active(), headers)`     | Inject trace context into request headers  |

## Performance Notes

### Reasons for Disabling Global Auto-Instrumentation

1. **Precise Control**: Create spans only at core business endpoint `/api/call`, avoid useless traces from all Express routes and middleware
2. **Reduced Event Loop Overhead**:
   - No `ExpressInstrumentation` global auto-instrumentation
   - No `HttpInstrumentation` auto-tracking of all HTTP requests
   - Avoid extra async hooks triggered on every request
3. **Lower Memory Usage**: Manual span lifecycle control, avoid massive short-lived span objects

### Manual vs Auto-Instrumentation Comparison

| Feature           | Manual Instrumentation     | Node.js Auto-Instrumentation |
| ----------------- | -------------------------- | ---------------------------- |
| Event Loop Impact | Low (core endpoints only)  | High (intercepts every request) |
| Memory Usage      | Low (precise span creation) | High (auto-creates many spans) |
| Data Volume       | Small (precise business)   | Large (includes framework internals) |
| Flexibility       | High (full control)        | Low (framework decides)       |

## API Endpoint

### POST /api/call

Receives requests from python_server, processes and calls go_server01.

**Request Example:**

```json
{
    "message": "Hello from Client",
    "from_service": "PythonServer"
}
```

**Response Example:**

```json
{
    "service": "NodejsServer",
    "trace_id": "abc123...",
    "span_id": "def456...",
    "message": "Processed from NodejsServer",
    "received": { "message": "Hello from Client" },
    "downstream_response": { /* go_server01 response */ },
    "timestamp": "2024-01-01T00:00:01.000Z"
}
```

## Call Chain

```
client
    ↓
python_server
    ↓ HTTP POST /api/call
NodejsServer (This Service)
    ↓ HTTP POST /api/call
go_server/server01
    ↓
go_server/server02
    ↓
go_server/server03
```
