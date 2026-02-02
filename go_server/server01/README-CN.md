# Go Server01 - HTTP 服务 OpenTelemetry 手动插桩

基于 Go 标准库 net/http 实现的 HTTP 服务，演示 Go/OpenTelemetry 手动插桩。

> **采样率**：本项目所有服务均配置 **100% 采样率**（`AlwaysSample`），无论测试环境还是生产环境都确保每条 trace 完整记录，便于问题排查和全链路分析。

## 运行方式

### 1. 下载依赖

```bash
cd go_server/server01
go mod tidy
```

### 2. 启动服务

```bash
go run main.go
```

服务将在 `http://localhost:8003` 启动。

## 核心依赖说明

| 依赖包 | 用途 |
|-------|------|
| go.opentelemetry.io/otel | OpenTelemetry API |
| go.opentelemetry.io/otel/sdk | OpenTelemetry SDK |
| go.opentelemetry.io/otel/trace | Trace API |
| go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc | OTLP gRPC Exporter |
| google.golang.org/grpc | gRPC 客户端 |

## 手动插桩关键点

### 1. 手动初始化 TracerProvider

```go
func initTracer(ctx context.Context) (*sdktrace.TracerProvider, error) {
    // 手动创建 gRPC 连接
    conn, _ := grpc.NewClient(JaegerEndpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
    
    // 手动创建 Exporter
    exporter, _ := otlptracegrpc.New(ctx, otlptracegrpc.WithGRPCConn(conn))
    
    // 手动创建 Resource
    res, _ := resource.New(ctx, resource.WithAttributes(semconv.ServiceName("GoServer01")))
    
    // 手动创建 TracerProvider
    tp := sdktrace.NewTracerProvider(
        sdktrace.WithBatcher(exporter),
        sdktrace.WithResource(res),
        sdktrace.WithSampler(sdktrace.AlwaysSample()),
    )
    
    // 手动设置全局 TracerProvider 和 Propagator
    otel.SetTracerProvider(tp)
    otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
        propagation.TraceContext{},
        propagation.Baggage{},
    ))
    
    // 手动获取 Tracer
    tracer = tp.Tracer("GoServer01")
    return tp, nil
}
```

### 2. 服务入口手动创建 Span

```go
func callHandler(w http.ResponseWriter, r *http.Request) {
    // 从请求头提取 trace 上下文
    ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))
    
    // 手动创建 span（服务入口插桩）
    // 规范：operationName = 服务名_接口名
    ctx, span := tracer.Start(ctx, "GoServer01_HandleRequest")
    defer span.End()
    
    // 业务逻辑...
    
    // 设置状态：成功时 OK，失败时 ERROR + 错误信息
    span.SetStatus(codes.Ok, "success")
}
```

**关键 SDK 调用：**
| SDK 方法 | 用途 | 对应规范字段 |
|---------|------|-------------|
| `tracer.Start(ctx, "服务名_接口名")` | 创建 span | operationName |
| `span.SetStatus(codes.Ok, "success")` | 设置成功状态 | otel.status_code |
| `span.SetStatus(codes.Error, err.Error())` | 设置错误状态 | otel.status_code + otel.status_description |

### 3. HTTP 调用手动包裹并传递上下文

```go
func callServer02(ctx context.Context, payload *RequestPayload) {
    // 手动创建 span（HTTP 调用插桩）
    ctx, span := tracer.Start(ctx, "GoServer01_CallServer02",
        trace.WithSpanKind(trace.SpanKindClient),
    )
    defer span.End()
    
    // 创建 HTTP 请求
    req, _ := http.NewRequestWithContext(ctx, "POST", url, body)
    
    // 注入 trace 上下文到请求头（关键：传递 traceparent）
    otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))
    
    // 发起请求...
    span.SetStatus(codes.Ok, "success")
}
```

**关键 SDK 调用：**
| SDK 方法 | 用途 |
|---------|------|
| `otel.GetTextMapPropagator().Extract()` | 从请求头提取 trace 上下文 |
| `otel.GetTextMapPropagator().Inject()` | 向请求头注入 trace 上下文 |

## API 接口

### POST /api/call

接收 nodejs_server 请求，处理后调用 go_server02。

**请求示例：**

```json
{
    "message": "Hello from Client",
    "from_service": "NodejsServer"
}
```

**响应示例：**

```json
{
    "service": "GoServer01",
    "trace_id": "abc123...",
    "span_id": "def456...",
    "message": "处理完成 from GoServer01",
    "received": { "message": "Hello from Client" },
    "downstream_response": { /* go_server02 响应 */ },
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
    ↓ HTTP POST /api/call
GoServer01 (本服务)
    ↓ HTTP POST /api/call
go_server/server02
    ↓
go_server/server03
```
