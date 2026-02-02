# Go Server01 - HTTP Service OpenTelemetry Manual Instrumentation

An HTTP service based on Go standard library net/http, demonstrating Go/OpenTelemetry manual instrumentation.

> **Sampling Rate**: All services in this project are configured with **100% sampling rate** (`AlwaysSample`) to ensure complete trace recording in both test and production environments, facilitating issue troubleshooting and full-chain analysis.

## Running

### 1. Download Dependencies

```bash
cd go_server/server01
go mod tidy
```

### 2. Start Service

```bash
go run main.go
```

Service will start at `http://localhost:8003`.

## Core Dependencies

| Package | Purpose |
| ------- | ------- |
| go.opentelemetry.io/otel | OpenTelemetry API |
| go.opentelemetry.io/otel/sdk | OpenTelemetry SDK |
| go.opentelemetry.io/otel/trace | Trace API |
| go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc | OTLP gRPC Exporter |
| google.golang.org/grpc | gRPC client |

## Manual Instrumentation Key Points

### 1. Manually Initialize TracerProvider

```go
func initTracer(ctx context.Context) (*sdktrace.TracerProvider, error) {
    // Manually create gRPC connection
    conn, _ := grpc.NewClient(JaegerEndpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
    
    // Manually create Exporter
    exporter, _ := otlptracegrpc.New(ctx, otlptracegrpc.WithGRPCConn(conn))
    
    // Manually create Resource
    res, _ := resource.New(ctx, resource.WithAttributes(semconv.ServiceName("GoServer01")))
    
    // Manually create TracerProvider
    tp := sdktrace.NewTracerProvider(
        sdktrace.WithBatcher(exporter),
        sdktrace.WithResource(res),
        sdktrace.WithSampler(sdktrace.AlwaysSample()),
    )
    
    // Manually set global TracerProvider and Propagator
    otel.SetTracerProvider(tp)
    otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
        propagation.TraceContext{},
        propagation.Baggage{},
    ))
    
    // Manually get Tracer
    tracer = tp.Tracer("GoServer01")
    return tp, nil
}
```

### 2. Manually Create Span at Service Entry

```go
func callHandler(w http.ResponseWriter, r *http.Request) {
    // Extract trace context from request headers
    ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))
    
    // Manually create span (service entry instrumentation)
    // Convention: operationName = ServiceName_InterfaceName
    ctx, span := tracer.Start(ctx, "GoServer01_HandleRequest")
    defer span.End()
    
    // Business logic...
    
    // Set status: OK on success, ERROR + message on failure
    span.SetStatus(codes.Ok, "success")
}
```

**Key SDK Calls:**

| SDK Method | Purpose | Corresponding Spec Field |
| ---------- | ------- | ------------------------ |
| `tracer.Start(ctx, "ServiceName_InterfaceName")` | Create span | operationName |
| `span.SetStatus(codes.Ok, "success")` | Set success status | otel.status_code |
| `span.SetStatus(codes.Error, err.Error())` | Set error status | otel.status_code + otel.status_description |

### 3. HTTP Call with Manual Context Propagation

```go
func callServer02(ctx context.Context, payload *RequestPayload) {
    // Manually create span (HTTP call instrumentation)
    ctx, span := tracer.Start(ctx, "GoServer01_CallServer02",
        trace.WithSpanKind(trace.SpanKindClient),
    )
    defer span.End()
    
    // Create HTTP request
    req, _ := http.NewRequestWithContext(ctx, "POST", url, body)
    
    // Inject trace context into request headers (key: propagate traceparent)
    otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))
    
    // Make request...
    span.SetStatus(codes.Ok, "success")
}
```

**Key SDK Calls:**

| SDK Method | Purpose |
| ---------- | ------- |
| `otel.GetTextMapPropagator().Extract()` | Extract trace context from request headers |
| `otel.GetTextMapPropagator().Inject()` | Inject trace context into request headers |

## API Endpoint

### POST /api/call

Receives requests from nodejs_server, processes and calls go_server02.

**Request Example:**

```json
{
    "message": "Hello from Client",
    "from_service": "NodejsServer"
}
```

**Response Example:**

```json
{
    "service": "GoServer01",
    "trace_id": "abc123...",
    "span_id": "def456...",
    "message": "Processed from GoServer01",
    "received": { "message": "Hello from Client" },
    "downstream_response": { /* go_server02 response */ },
    "timestamp": "2024-01-01T00:00:01Z"
}
```

## Call Chain

```
client
    ↓
python_server
    ↓
nodejs_server
    ↓ HTTP POST /api/call
GoServer01 (This Service)
    ↓ HTTP POST /api/call
go_server/server02
    ↓
go_server/server03
```
