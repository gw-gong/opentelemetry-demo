# Go Server03 - gRPC 服务 OpenTelemetry 手动插桩

基于 Go gRPC 实现的服务，作为链路终点，演示 OpenTelemetry SDK 手动插桩。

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
cd go_server/server03
go run main.go
```

服务将在 `localhost:8005` 启动（gRPC）。

## 核心依赖说明

| 依赖包                                                          | 用途               |
| --------------------------------------------------------------- | ------------------ |
| go.opentelemetry.io/otel                                        | OpenTelemetry API  |
| go.opentelemetry.io/otel/sdk                                    | OpenTelemetry SDK  |
| go.opentelemetry.io/otel/trace                                  | Trace API          |
| go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc | OTLP gRPC Exporter |
| google.golang.org/grpc                                          | gRPC 服务端        |
| google.golang.org/protobuf                                      | Protocol Buffers   |

## 手动插桩关键点

### 1. gRPC 入口：从 metadata 提取上游 trace 上下文

```go
func (s *traceServer) Process(ctx context.Context, req *pb.ProcessRequest) (*pb.ProcessResponse, error) {
    // ===== 关键 SDK 调用：从 gRPC metadata 提取 trace 上下文 =====
    md, ok := metadata.FromIncomingContext(ctx)
    if ok {
        ctx = otel.GetTextMapPropagator().Extract(ctx, MetadataCarrier(md))
    }

    // 手动创建 span（此 span 会自动成为上游 span 的子 span）
    ctx, span := tracer.Start(ctx, "GoServer03_Process")
    defer span.End()
  
    // 业务逻辑...
    span.SetStatus(codes.Ok, "success")
}
```

### 2. MetadataCarrier：适配 gRPC metadata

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
| `metadata.FromIncomingContext(ctx)`                 | 获取 gRPC 请求的 metadata          | gRPC 服务端入口        |
| `otel.GetTextMapPropagator().Extract(ctx, carrier)` | 从 carrier 提取 trace 上下文到 ctx | 服务入口（接收请求时） |
| `tracer.Start(ctx, spanName)`                       | 创建新的 span                      | 每个需要追踪的操作     |
| `span.SetStatus(codes.Ok, "msg")`                   | 设置 span 状态                     | 操作完成时             |

## 生产环境建议

本示例直接在业务代码中调用 SDK，适合学习理解。生产环境建议：

1. **封装为拦截器**：将 Extract 逻辑封装为 gRPC 服务端拦截器
2. **本次需求不建议使用 otelgrpc**：`go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc` 提供的开箱即用的拦截器，因为会自动为所有请求注册一个span。

## 生成 gRPC 代码

如需重新生成 protobuf 代码：

```bash
cd go_server/server03/proto
protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative trace.proto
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
    ↓ gRPC TraceService.Process (trace 通过 metadata 自动传递)
GoServer03 (本服务 - 链路终点)
```

## 链路终点说明

本服务是整个调用链路的终点，不再调用下游服务。收到请求后：

1. otelgrpc 拦截器自动从 metadata 提取 trace 上下文
2. 创建业务 span
3. 执行业务逻辑
4. 返回响应给上游服务

所有 span 数据都会发送到 Jaeger，可以在 Jaeger UI 中看到完整的调用链路。
