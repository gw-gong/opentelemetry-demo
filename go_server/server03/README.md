# Go Server03 - gRPC 服务 OpenTelemetry 手动插桩

基于 Go gRPC 实现的服务，作为链路终点，演示 Go/OpenTelemetry 手动插桩及 gRPC 服务的链路追踪。

## 运行方式

### 1. 下载依赖

```bash
cd go_server/server03
go mod tidy
```

### 2. 启动服务

```bash
go run main.go
```

服务将在 `localhost:8005` 启动（gRPC）。

## 核心依赖说明

| 依赖包 | 用途 |
|-------|------|
| go.opentelemetry.io/otel | OpenTelemetry API |
| go.opentelemetry.io/otel/sdk | OpenTelemetry SDK |
| go.opentelemetry.io/otel/trace | Trace API |
| go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc | OTLP gRPC Exporter |
| google.golang.org/grpc | gRPC 服务端 |
| google.golang.org/protobuf | Protocol Buffers |

## 手动插桩关键点

### 1. gRPC 服务入口手动创建 Span

```go
func (s *traceServer) Process(ctx context.Context, req *pb.ProcessRequest) (*pb.ProcessResponse, error) {
    // 从请求参数中提取 trace 上下文
    carrier := MetadataCarrier{
        "traceparent": req.Traceparent,
        "tracestate":  req.Tracestate,
    }
    ctx = otel.GetTextMapPropagator().Extract(ctx, carrier)
    
    // 手动创建 span（服务入口插桩）
    ctx, span := tracer.Start(ctx, "GoServer03_Process",
        trace.WithSpanKind(trace.SpanKindServer),
        trace.WithAttributes(
            semconv.RPCSystem("grpc"),
            semconv.RPCService("TraceService"),
            semconv.RPCMethod("Process"),
        ),
    )
    defer span.End()
    
    // 业务逻辑...
    span.SetStatus(codes.Ok, "success")
}
```

### 2. Trace 上下文通过请求参数传递

由于 gRPC 的 trace 上下文通常通过 metadata 传递，但为了演示手动方式，本服务通过请求消息字段传递：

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

### 3. 业务逻辑手动创建 Span

```go
func processBusinessLogic(ctx context.Context, req *pb.ProcessRequest) string {
    // 手动创建 span（业务处理插桩）
    _, span := tracer.Start(ctx, "GoServer03_BusinessLogic",
        trace.WithSpanKind(trace.SpanKindInternal),
    )
    defer span.End()
    
    // 业务处理...
    span.SetStatus(codes.Ok, "success")
}
```

## 生成 gRPC 代码

如需重新生成 protobuf 代码：

```bash
cd go_server/server03/proto
protoc --go_out=. --go-grpc_out=. trace.proto
```

## gRPC 接口

### TraceService.Process

处理来自 server02 的 gRPC 请求，作为链路终点。

**请求消息：**

```protobuf
message ProcessRequest {
  string message = 1;
  string from_service = 2;
  string timestamp = 3;
  string traceparent = 4;
  string tracestate = 5;
}
```

**响应消息：**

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

## 调用链路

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
    ↓ gRPC TraceService.Process
GoServer03 (本服务 - 链路终点)
```

## 链路终点说明

本服务是整个调用链路的终点，不再调用下游服务。收到请求后：

1. 从请求参数中提取 trace 上下文
2. 创建服务入口 span
3. 执行业务逻辑（创建内部 span）
4. 返回响应给上游服务

所有 span 数据都会发送到 Jaeger，可以在 Jaeger UI 中看到完整的调用链路。
