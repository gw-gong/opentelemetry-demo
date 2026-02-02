# Go Server03 - gRPC Service OpenTelemetry Manual Instrumentation

A Go gRPC service that serves as the chain endpoint, demonstrating OpenTelemetry SDK manual instrumentation.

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
cd go_server/server03
go run main.go
```

Service will start at `localhost:8005` (gRPC).

## Core Dependencies

| Package                                                         | Purpose              |
| --------------------------------------------------------------- | -------------------- |
| go.opentelemetry.io/otel                                        | OpenTelemetry API    |
| go.opentelemetry.io/otel/sdk                                    | OpenTelemetry SDK    |
| go.opentelemetry.io/otel/trace                                  | Trace API            |
| go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc | OTLP gRPC Exporter   |
| google.golang.org/grpc                                          | gRPC server          |
| google.golang.org/protobuf                                      | Protocol Buffers     |

## Manual Instrumentation Key Points

### 1. gRPC Entry: Extract Upstream Trace Context from Metadata

```go
func (s *traceServer) Process(ctx context.Context, req *pb.ProcessRequest) (*pb.ProcessResponse, error) {
    // ===== Key SDK call: Extract trace context from gRPC metadata =====
    md, ok := metadata.FromIncomingContext(ctx)
    if ok {
        ctx = otel.GetTextMapPropagator().Extract(ctx, MetadataCarrier(md))
    }

    // Manually create span (this span automatically becomes child of upstream span)
    ctx, span := tracer.Start(ctx, "GoServer03_Process")
    defer span.End()
  
    // Business logic...
    span.SetStatus(codes.Ok, "success")
}
```

### 2. MetadataCarrier: Adapter for gRPC Metadata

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

| SDK Method                                            | Purpose                                   | Use Case                    |
| ----------------------------------------------------- | ----------------------------------------- | --------------------------- |
| `metadata.FromIncomingContext(ctx)`                 | Get gRPC request metadata                 | gRPC server entry           |
| `otel.GetTextMapPropagator().Extract(ctx, carrier)` | Extract trace context from carrier to ctx | Service entry (receiving)   |
| `tracer.Start(ctx, spanName)`                       | Create new span                           | Each operation to trace     |
| `span.SetStatus(codes.Ok, "msg")`                   | Set span status                           | On operation completion     |

## Production Recommendations

This example directly calls SDK in business code, suitable for learning. For production:

1. **Encapsulate as Interceptors**: Wrap Extract logic into gRPC server interceptors
2. **Not recommended to use otelgrpc for this requirement**: The `go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc` package provides ready-to-use interceptors, but it automatically registers a span for all requests.

## Generate gRPC Code

To regenerate protobuf code:

```bash
cd go_server/server03/proto
protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative trace.proto
```

## gRPC Interface

### TraceService.Process

Handles gRPC requests from server02, serves as chain endpoint.

**Request Message:**

```protobuf
message ProcessRequest {
  string message = 1;
  string from_service = 2;
  string timestamp = 3;
}
```

**Response Message:**

```protobuf
message ProcessResponse {
  string service = 1;
  string trace_id = 2;
  string span_id = 3;
  string message = 4;
  string timestamp = 5;
  string error = 6;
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
    ↓
go_server/server02
    ↓ gRPC TraceService.Process (trace propagates via metadata automatically)
GoServer03 (This Service - Chain Endpoint)
```

## Chain Endpoint Notes

This service is the endpoint of the entire call chain, no downstream services are called. Upon receiving a request:

1. otelgrpc interceptor automatically extracts trace context from metadata
2. Creates business span
3. Executes business logic
4. Returns response to upstream service

All span data is sent to Jaeger, where you can view the complete call chain in Jaeger UI.
