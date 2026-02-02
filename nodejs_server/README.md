# Node.js Server - Express HTTP 服务 OpenTelemetry 手动插桩

基于 Node.js Express 实现的轻量 HTTP 服务，演示 Node.js/OpenTelemetry 手动插桩。

> **采样率**：本项目所有服务均配置 **100% 采样率**（`AlwaysSample`），无论测试环境还是生产环境都确保每条 trace 完整记录，便于问题排查和全链路分析。

## 运行方式

### 1. 安装依赖

```bash
cd nodejs_server
npm install
```

### 2. 启动服务

```bash
npm start
# 或开发模式（自动重启）
npm run dev
```

服务将在 `http://localhost:8002` 启动。

## 核心依赖说明

| 依赖包                                  | 版本    | 用途                   |
| --------------------------------------- | ------- | ---------------------- |
| express                                 | ^4.18.2 | Web 框架               |
| @opentelemetry/api                      | ^1.7.0  | OpenTelemetry API      |
| @opentelemetry/sdk-trace-node           | ^1.20.0 | Node.js TracerProvider |
| @opentelemetry/sdk-trace-base           | ^1.20.0 | Trace SDK 基础         |
| @opentelemetry/resources                | ^1.20.0 | Resource 定义          |
| @opentelemetry/exporter-trace-otlp-http | ^0.47.0 | OTLP HTTP Exporter     |
| @opentelemetry/core                     | ^1.20.0 | 核心工具（Propagator） |

## 手动插桩关键点

### 1. 手动初始化 TracerProvider（禁用自动注册）

```javascript
const { trace, propagation } = require('@opentelemetry/api');
const { NodeTracerProvider } = require('@opentelemetry/sdk-trace-node');
const { BatchSpanProcessor } = require('@opentelemetry/sdk-trace-base');
const { Resource } = require('@opentelemetry/resources');
const { OTLPTraceExporter } = require('@opentelemetry/exporter-trace-otlp-http');
const { W3CTraceContextPropagator } = require('@opentelemetry/core');

// 手动创建 Resource
const resource = new Resource({
    'service.name': 'NodejsServer',
    'service.version': '1.0.0'
});

// 手动创建 Exporter
const exporter = new OTLPTraceExporter({
    url: 'http://10.251.179.31:4318/v1/traces'
});

// 手动创建 TracerProvider
const tracerProvider = new NodeTracerProvider({ resource });
tracerProvider.addSpanProcessor(new BatchSpanProcessor(exporter));
tracerProvider.register();

// 手动设置 Propagator
propagation.setGlobalPropagator(new W3CTraceContextPropagator());

// 手动获取 Tracer
const tracer = trace.getTracer('NodejsServer', '1.0.0');
```

### 2. 服务入口手动创建 Span

```javascript
app.post('/api/call', async (req, res) => {
    // 从请求头提取 trace 上下文
    const carrier = { traceparent: req.headers['traceparent'] };
    const parentContext = propagation.extract(context.active(), carrier);
  
    // 手动创建 span（服务入口插桩）
    // 规范：operationName = 服务名_接口名
    const span = tracer.startSpan(
        'NodejsServer_HandleRequest',
        {},
        parentContext
    );
  
    return context.with(trace.setSpan(parentContext, span), async () => {
        try {
            // 业务逻辑...
            span.setStatus({ code: SpanStatusCode.OK });
        } catch (error) {
            span.setStatus({ code: SpanStatusCode.ERROR, message: error.message });
        } finally {
            span.end();
        }
    });
});
```

**关键 SDK 调用：**

| SDK 方法                                                    | 用途         | 对应规范字段                               |
| ----------------------------------------------------------- | ------------ | ------------------------------------------ |
| `tracer.startSpan('服务名_接口名', {}, parentContext)`    | 创建 span    | operationName                              |
| `span.setStatus({ code: SpanStatusCode.OK })`             | 设置成功状态 | otel.status_code                           |
| `span.setStatus({ code: SpanStatusCode.ERROR, message })` | 设置错误状态 | otel.status_code + otel.status_description |

### 3. HTTP 调用手动包裹并传递上下文

```javascript
function callGoServer01(payload) {
    // 手动创建 span（HTTP 调用插桩）
    const span = tracer.startSpan('NodejsServer_CallGoServer01', {
        kind: SpanKind.CLIENT
    });
  
    context.with(trace.setSpan(context.active(), span), () => {
        const headers = { 'Content-Type': 'application/json' };
        // 使用 propagator 注入 trace 上下文（关键：传递 traceparent）
        propagation.inject(context.active(), headers);
      
        // 发起 HTTP 请求...
        span.setStatus({ code: SpanStatusCode.OK });
        span.end();
    });
}
```

**关键 SDK 调用：**

| SDK 方法                                           | 用途                      |
| -------------------------------------------------- | ------------------------- |
| `propagation.extract(context.active(), carrier)` | 从请求头提取 trace 上下文 |
| `propagation.inject(context.active(), headers)`  | 向请求头注入 trace 上下文 |

## 性能说明

### 禁用全局自动插桩的原因

1. **精准控制**：仅在核心业务接口 `/api/call` 创建 span，避免 Express 所有路由、中间件产生无用 trace
2. **减少事件循环消耗**：
   - 不使用 `ExpressInstrumentation` 全局自动插桩
   - 不使用 `HttpInstrumentation` 自动追踪所有 HTTP 请求
   - 避免每个请求都触发额外的异步钩子
3. **降低内存占用**：手动控制 span 生命周期，避免大量短生命周期 span 对象

### 手动插桩 vs 自动插桩对比

| 特性         | 手动插桩            | Node.js 自动插桩        |
| ------------ | ------------------- | ----------------------- |
| 事件循环影响 | 低（仅核心接口）    | 高（每个请求都拦截）    |
| 内存占用     | 低（精准创建 span） | 高（自动创建大量 span） |
| 数据量       | 少（精准业务数据）  | 多（包含框架内部调用）  |
| 灵活性       | 高（完全可控）      | 低（框架决定）          |

## API 接口

### POST /api/call

接收 python_server 请求，处理后调用 go_server01。

**请求示例：**

```json
{
    "message": "Hello from Client",
    "from_service": "PythonServer"
}
```

**响应示例：**

```json
{
    "service": "NodejsServer",
    "trace_id": "abc123...",
    "span_id": "def456...",
    "message": "处理完成 from NodejsServer",
    "received": { "message": "Hello from Client" },
    "downstream_response": { /* go_server01 响应 */ },
    "timestamp": "2024-01-01T00:00:01.000Z"
}
```

## 调用链路

```
client
    ↓
python_server
    ↓ HTTP POST /api/call
NodejsServer (本服务)
    ↓ HTTP POST /api/call
go_server/server01
    ↓
go_server/server02
    ↓
go_server/server03
```
