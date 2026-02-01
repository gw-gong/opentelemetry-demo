# Client - React 前端 OpenTelemetry 手动插桩

基于纯 HTML + CDN 引入 React 和 OpenTelemetry，实现前端手动插桩链路追踪。

## 运行方式

### 方式一：直接打开

直接用浏览器打开 `index.html` 文件即可。

### 方式二：使用静态服务器（推荐）

```bash
# 使用 Python 内置服务器
python -m http.server 8000

# 或使用 Node.js 的 http-server
npx http-server -p 8000

# 然后访问 http://localhost:8000
```

## 核心依赖说明

所有依赖通过 CDN 引入，无需 npm/yarn 安装：

| 依赖包 | 版本 | 用途 |
|-------|------|------|
| react | 18.x | React 核心库 |
| react-dom | 18.x | React DOM 渲染 |
| @babel/standalone | latest | 浏览器端 JSX 转换 |
| @opentelemetry/api | 1.7.0 | OpenTelemetry API |
| @opentelemetry/sdk-trace-web | 1.20.0 | Web TracerProvider |
| @opentelemetry/sdk-trace-base | 1.20.0 | Trace SDK 基础 |
| @opentelemetry/resources | 1.20.0 | Resource 定义 |
| @opentelemetry/exporter-trace-otlp-http | 0.47.0 | OTLP HTTP Exporter |
| @opentelemetry/context-zone | 1.20.0 | Zone.js 上下文管理 |

## 手动插桩关键点

### 1. 手动初始化 TracerProvider（禁用自动注册）

```javascript
// 手动创建 Resource
const resource = new Resource({
    'service.name': 'Client',
    'service.version': '1.0.0'
});

// 手动创建 Exporter
const exporter = new OTLPTraceExporter({
    url: 'http://10.251.179.31:4318/v1/traces'
});

// 手动创建 TracerProvider
const tracerProvider = new WebTracerProvider({ resource });
tracerProvider.addSpanProcessor(new SimpleSpanProcessor(exporter));

// 手动注册（仅用于获取 tracer，不开启自动插桩）
tracerProvider.register({
    contextManager: new ZoneContextManager()
});

// 手动获取 Tracer
const tracer = trace.getTracer('Client', '1.0.0');
```

### 2. 点击触发时手动创建 Span

```javascript
const handleClick = async () => {
    // 手动创建 span（点击触发时插桩）
    const span = tracer.startSpan('Client_TriggerRequest', {
        kind: SpanKind.CLIENT,
        attributes: {
            'http.method': 'POST',
            'http.url': PYTHON_SERVER_URL
        }
    });
    
    try {
        // 业务逻辑...
        span.setStatus({ code: SpanStatusCode.OK });
    } catch (error) {
        span.setStatus({ code: SpanStatusCode.ERROR, message: error.message });
        span.recordException(error);
    } finally {
        span.end();  // 手动结束 span
    }
};
```

### 3. HTTP 请求链路传递

```javascript
// 构建 W3C Trace Context 格式的 traceparent
const spanContext = span.spanContext();
const traceparent = `00-${spanContext.traceId}-${spanContext.spanId}-01`;

// 在 fetch 请求头中注入 traceparent
fetch(url, {
    headers: {
        'traceparent': traceparent
    }
});
```

## 性能说明

### 禁用全局自动插桩的原因

1. **精准控制**：仅在用户点击按钮时创建 span，避免页面加载、滚动等无关操作产生大量 trace 数据
2. **减少性能消耗**：不使用 fetch/xhr 自动插桩，避免所有网络请求都被追踪（如静态资源、第三方 API）
3. **降低数据噪音**：只追踪核心业务链路，trace 数据更加清晰有价值
4. **灵活可控**：可以根据业务需求精确控制哪些操作需要追踪

### 手动插桩 vs 自动插桩

| 特性 | 手动插桩 | 自动插桩 |
|------|---------|---------|
| 性能开销 | 低（仅核心链路） | 高（全局所有请求） |
| 数据精度 | 高（精准业务 span） | 低（包含大量噪音） |
| 灵活性 | 高（完全可控） | 低（全局统一） |
| 实现复杂度 | 中（需手动编码） | 低（配置即可） |

## 调用链路

```
Client (本服务)
    ↓ HTTP POST /api/call
python_server
    ↓
nodejs_server
    ↓
go_server/server01
    ↓
go_server/server02
    ↓
go_server/server03
```

## Jaeger 查看

trace 数据发送到 Jaeger 后，可以在 Jaeger UI 中搜索服务名 `Client` 查看前端发起的链路追踪信息。
