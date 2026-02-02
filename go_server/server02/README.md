# Go Server02 - HTTP Service OpenTelemetry Manual Instrumentation

An HTTP service based on Go standard library net/http that receives HTTP requests and calls server03 via gRPC, demonstrating OpenTelemetry SDK manual instrumentation.

> **Note**: This example directly calls SDK in business code to clearly demonstrate OpenTelemetry core API usage. In production, consider encapsulating this logic into middleware/interceptors for reuse.

> **Sampling Rate**: All services in this project are configured with **100% sampling rate** (`AlwaysSample`) to ensure complete trace recording in both test and production environments, facilitating issue troubleshooting and full-chain analysis.

## Running

### 1. Download Dependencies

```bash
cd go_server
go mod tidy
```

### 2. Start Service

```bash
cd go_server/server02
go run main.go
```

Service will start at `http://localhost:8004`.

## Core Dependencies

| Package                                                         | Purpose              |
| --------------------------------------------------------------- | -------------------- |
| go.opentelemetry.io/otel                                        | OpenTelemetry API    |
| go.opentelemetry.io/otel/sdk                                    | OpenTelemetry SDK    |
| go.opentelemetry.io/otel/trace                                  | Trace API            |
| go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc | OTLP gRPC Exporter   |
| google.golang.org/grpc                                          | gRPC client/server   |
| google.golang.org/protobuf                                      | Protocol Buffers     |

## Manual Instrumentation Key Points

### 1. HTTP Entry: Extract Upstream Trace Context

```go
func callHandler(w http.ResponseWriter, r *http.Request) {
    // Key SDK call: Extract trace context from HTTP Header
    ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))
  
    // Manually create span
    ctx, span := tracer.Start(ctx, "GoServer02_HandleRequest")
    defer span.End()
  
    // Business logic...
    span.SetStatus(codes.Ok, "success")
}
```

### 2. gRPC Call: Inject Trace Context into Metadata

```go
func callServer03GRPC(ctx context.Context, payload *RequestPayload) {
    // Create gRPC connection
    conn, _ := grpc.Dial(Server03GRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
    client := pb.NewTraceServiceClient(conn)

    // ===== Key SDK call: Manually inject trace context into metadata =====
    md := metadata.MD{}
    otel.GetTextMapPropagator().Inject(ctx, MetadataCarrier(md))
    ctx = metadata.NewOutgoingContext(ctx, md)
  
    // Make call, trace info propagates to downstream via metadata
    resp, _ := client.Process(ctx, req)
}
```

### 3. MetadataCarrier: Adapter for gRPC Metadata

```go
// Implements TextMapCarrier interface for gRPC metadata trace propagation
type MetadataCarrier metadata.MD

func (m MetadataCarrier) Get(key string) string {
    vals := metadata.MD(m).Get(key)
    if len(vals) > 0 {
        return vals[0]
    }
    return ""
}

func (m MetadataCarrier) Set(key, value string) {
    metadata.MD(m).Set(key, value)
}

func (m MetadataCarrier) Keys() []string {
    keys := make([]string, 0, len(m))
    for k := range m {
        keys = append(keys, k)
    }
    return keys
}
```

## Key SDK Method Reference

| SDK Method                                            | Purpose                              | Use Case                   |
| ----------------------------------------------------- | ------------------------------------ | -------------------------- |
| `otel.GetTextMapPropagator().Extract(ctx, carrier)` | Extract trace context from carrier to ctx | Service entry (receiving)   |
| `otel.GetTextMapPropagator().Inject(ctx, carrier)`  | Inject trace context from ctx to carrier   | Downstream call (sending)   |
| `tracer.Start(ctx, spanName)`                       | Create new span                          | Each operation to trace     |
| `span.SetStatus(codes.Ok, "msg")`                   | Set span status                          | On operation completion     |

## Production Recommendations

This example directly calls SDK in business code, suitable for learning. For production:

1. **Encapsulate as Interceptors**: Wrap Inject/Extract logic into gRPC interceptors
2. **Not recommended to use otelgrpc for this requirement**: The `go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc` package provides ready-to-use interceptors, but it automatically registers a span for all requests.

## Generate gRPC Code

To regenerate protobuf code:

```bash
cd go_server/server02/proto
protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative trace.proto
```

## API Endpoint

### POST /api/call

Receives HTTP requests from server01, processes and calls server03 via gRPC.

**Request Example:**

```json
{
    "message": "Hello from Client",
    "from_service": "GoServer01"
}
```

**Response Example:**

```json
{
    "service": "GoServer02",
    "trace_id": "abc123...",
    "span_id": "def456...",
    "message": "Processed from GoServer02",
    "received": { "message": "Hello from Client" },
    "downstream_response": { /* go_server03 response */ },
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
    ↓
go_server/server01
    ↓ HTTP POST /api/call
GoServer02 (This Service)
    ↓ gRPC TraceService.Process
go_server/server03
```
