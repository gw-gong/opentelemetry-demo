# Go Server02 - HTTP 服务 OpenTelemetry 手动插桩

基于 Go 标准库 net/http 实现的 HTTP 服务，接收 HTTP 请求并通过 gRPC 调用 server03，演示 OpenTelemetry SDK 手动插桩。

> **说明**：本示例直接在业务代码中调用 SDK，目的是清晰展示 OpenTelemetry 的核心 API 用法。生产环境中可将这些逻辑封装为中间件/拦截器以复用。

> **采样率**：本项目所有服务均配置 **100% 采样率**（`AlwaysSample`），无论测试环境还是生产环境都确保每条 trace 完整记录，便于问题排查和全链路分析。

## 运行方式

### 1. 下载依赖

```bash
cd go_server
go mod tidy
```

### 2. 启动服务

```bash
cd go_server/server02
go run main.go
```

服务将在 `http://localhost:8004` 启动。

## 核心依赖说明

| 依赖包                                                          | 用途               |
| --------------------------------------------------------------- | ------------------ |
| go.opentelemetry.io/otel                                        | OpenTelemetry API  |
| go.opentelemetry.io/otel/sdk                                    | OpenTelemetry SDK  |
| go.opentelemetry.io/otel/trace                                  | Trace API          |
| go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc | OTLP gRPC Exporter |
| google.golang.org/grpc                                          | gRPC 客户端/服务端 |
| google.golang.org/protobuf                                      | Protocol Buffers   |

## 手动插桩关键点

### 1. HTTP 入口：提取上游 trace 上下文

```go
func callHandler(w http.ResponseWriter, r *http.Request) {
    // 关键 SDK 调用：从 HTTP Header 提取 trace 上下文
    ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))
  
    // 手动创建 span
    ctx, span := tracer.Start(ctx, "GoServer02_HandleRequest")
    defer span.End()
  
    // 业务逻辑...
    span.SetStatus(codes.Ok, "success")
}
```

### 2. gRPC 调用：注入 trace 上下文到 metadata

```go
func callServer03GRPC(ctx context.Context, payload *RequestPayload) {
    // 创建 gRPC 连接
    conn, _ := grpc.Dial(Server03GRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
    client := pb.NewTraceServiceClient(conn)

    // ===== 关键 SDK 调用：手动注入 trace 上下文到 metadata =====
    md := metadata.MD{}
    otel.GetTextMapPropagator().Inject(ctx, MetadataCarrier(md))
    ctx = metadata.NewOutgoingContext(ctx, md)
  
    // 发起调用，trace 信息通过 metadata 传递给下游
    resp, _ := client.Process(ctx, req)
}
```

### 3. MetadataCarrier：适配 gRPC metadata

```go
// 实现 TextMapCarrier 接口，用于 gRPC metadata 的 trace 传播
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

## 关键 SDK 方法说明

| SDK 方法                                              | 用途                               | 使用场景               |
| ----------------------------------------------------- | ---------------------------------- | ---------------------- |
| `otel.GetTextMapPropagator().Extract(ctx, carrier)` | 从 carrier 提取 trace 上下文到 ctx | 服务入口（接收请求时） |
| `otel.GetTextMapPropagator().Inject(ctx, carrier)`  | 从 ctx 注入 trace 上下文到 carrier | 调用下游（发送请求前） |
| `tracer.Start(ctx, spanName)`                       | 创建新的 span                      | 每个需要追踪的操作     |
| `span.SetStatus(codes.Ok, "msg")`                   | 设置 span 状态                     | 操作完成时             |

## 生产环境建议

本示例直接在业务代码中调用 SDK，适合学习理解。生产环境建议：

1. **封装为拦截器**：将 Inject/Extract 逻辑封装为 gRPC 拦截器
2. ****本次需求不建议使用 otelgrpc**：`go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc` 提供的开箱即用的拦截器，因为会自动为所有请求注册一个span。**

## 生成 gRPC 代码

如需重新生成 protobuf 代码：

```bash
cd go_server/server02/proto
protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative trace.proto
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
