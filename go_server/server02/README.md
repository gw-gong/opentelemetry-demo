# Go Server02 - HTTP 服务 OpenTelemetry 手动插桩

基于 Go 标准库 net/http 实现的 HTTP 服务，接收 HTTP 请求并通过 gRPC 调用 server03，演示 Go/OpenTelemetry 手动插桩及 HTTP 到 gRPC 的链路传递。

## 运行方式

### 1. 下载依赖

```bash
cd go_server/server02
go mod tidy
```

### 2. 启动服务

```bash
go run main.go
```

服务将在 `http://localhost:8004` 启动。

## 核心依赖说明

| 依赖包 | 用途 |
|-------|------|
| go.opentelemetry.io/otel | OpenTelemetry API |
| go.opentelemetry.io/otel/sdk | OpenTelemetry SDK |
| go.opentelemetry.io/otel/trace | Trace API |
| go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc | OTLP gRPC Exporter |
| google.golang.org/grpc | gRPC 客户端/服务端 |
| google.golang.org/protobuf | Protocol Buffers |

## 手动插桩关键点

### 1. HTTP 服务入口手动创建 Span

```go
func callHandler(w http.ResponseWriter, r *http.Request) {
    // 从请求头提取 trace 上下文
    ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))
    
    // 手动创建 span（服务入口插桩）
    ctx, span := tracer.Start(ctx, "GoServer02_HandleRequest",
        trace.WithSpanKind(trace.SpanKindServer),
    )
    defer span.End()
    
    // 调用 gRPC 服务...
}
```

### 2. gRPC 调用手动包裹并传递上下文

```go
func callServer03GRPC(ctx context.Context, payload *RequestPayload) {
    // 手动创建 span（gRPC 调用插桩）
    ctx, span := tracer.Start(ctx, "GoServer02_CallServer03GRPC",
        trace.WithSpanKind(trace.SpanKindClient),
        trace.WithAttributes(
            semconv.RPCSystem("grpc"),
            semconv.RPCService("TraceService"),
            semconv.RPCMethod("Process"),
        ),
    )
    defer span.End()
    
    // 注入 trace 上下文到请求参数
    md := MetadataCarrier{}
    otel.GetTextMapPropagator().Inject(ctx, md)
    
    // 通过请求消息字段传递 traceparent
    req := &pb.ProcessRequest{
        Traceparent: md["traceparent"],
        Tracestate:  md["tracestate"],
    }
    
    // 发起 gRPC 调用...
}
```

### 3. Protocol Buffer 定义

```protobuf
message ProcessRequest {
  string message = 1;
  string from_service = 2;
  string timestamp = 3;
  // W3C Trace Context headers
  string traceparent = 4;
  string tracestate = 5;
}
```

## 生成 gRPC 代码

如需重新生成 protobuf 代码：

```bash
cd go_server/server02/proto
protoc --go_out=. --go-grpc_out=. trace.proto
```

## API 接口

### POST /api/call

接收 server01 的 HTTP 请求，处理后通过 gRPC 调用 server03。

**请求示例：**

```json
{
    "message": "Hello from Client",
    "from_service": "GoServer01"
}
```

**响应示例：**

```json
{
    "service": "GoServer02",
    "trace_id": "abc123...",
    "span_id": "def456...",
    "message": "处理完成 from GoServer02",
    "received": { "message": "Hello from Client" },
    "downstream_response": { /* go_server03 响应 */ },
    "timestamp": "2024-01-01T00:00:01Z"
}
```

### GET /health

健康检查接口。

```json
{ "status": "ok", "service": "GoServer02" }
```

## 调用链路

```
client
    ↓
python_server
    ↓
nodejs_server
    ↓
go_server/server01
    ↓ HTTP POST /api/call
GoServer02 (本服务)
    ↓ gRPC TraceService.Process
go_server/server03
```
