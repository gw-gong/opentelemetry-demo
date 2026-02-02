# Python Server - Django HTTP 服务 OpenTelemetry 手动插桩

基于 Django 实现的轻量 HTTP 服务，演示 Python/OpenTelemetry 手动插桩。

> **采样率**：本项目所有服务均配置 **100% 采样率**（`AlwaysSample`），无论测试环境还是生产环境都确保每条 trace 完整记录，便于问题排查和全链路分析。

## 运行方式

### 1. 创建虚拟环境

```bash
cd python_server
python -m venv venv

# macOS/Linux
source venv/bin/activate

# Windows
venv\Scripts\activate
```

### 2. 安装依赖

```bash
pip install -r requirements.txt
```

### 3. 启动服务

```bash
python manage.py runserver 8001
```

服务将在 `http://localhost:8001` 启动。

## 核心依赖说明

| 依赖包 | 版本 | 用途 |
|-------|------|------|
| Django | >=4.2 | Web 框架 |
| django-cors-headers | >=4.3.0 | CORS 跨域支持 |
| requests | >=2.31.0 | HTTP 客户端 |
| opentelemetry-api | >=1.20.0 | OpenTelemetry API |
| opentelemetry-sdk | >=1.20.0 | OpenTelemetry SDK |
| opentelemetry-exporter-otlp-proto-http | >=1.20.0 | OTLP HTTP Exporter |

## 手动插桩关键点

### 1. 手动初始化 TracerProvider（禁用自动注册）

```python
from opentelemetry import trace
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor
from opentelemetry.sdk.resources import Resource
from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter

# 手动创建 Resource
resource = Resource.create({
    "service.name": "PythonServer",
    "service.version": "1.0.0"
})

# 手动创建 Exporter
exporter = OTLPSpanExporter(
    endpoint="http://10.251.179.31:4318/v1/traces"
)

# 手动创建 TracerProvider
tracer_provider = TracerProvider(resource=resource)
tracer_provider.add_span_processor(BatchSpanProcessor(exporter))

# 手动设置全局 TracerProvider
trace.set_tracer_provider(tracer_provider)

# 手动获取 Tracer
tracer = trace.get_tracer("PythonServer", "1.0.0")
```

### 2. 服务入口手动创建 Span

```python
from opentelemetry.propagate import extract

def call_handler(request):
    # 从请求头提取 trace 上下文
    carrier = {'traceparent': request.headers.get('traceparent', '')}
    ctx = extract(carrier)
    
    # 手动创建 span（服务入口插桩）
    # 规范：operationName = 服务名_接口名
    with tracer.start_as_current_span(
        "PythonServer_HandleRequest",
        context=ctx,
    ) as span:
        # 业务逻辑...
        span.set_status(Status(StatusCode.OK))
```

**关键 SDK 调用：**
| SDK 方法 | 用途 | 对应规范字段 |
|---------|------|-------------|
| `tracer.start_as_current_span("服务名_接口名", context=ctx)` | 创建 span | operationName |
| `span.set_status(Status(StatusCode.OK))` | 设置成功状态 | otel.status_code |
| `span.set_status(Status(StatusCode.ERROR, str(e)))` | 设置错误状态 | otel.status_code + otel.status_description |

### 3. HTTP 调用手动包裹并传递上下文

```python
from opentelemetry.propagate import inject

def call_nodejs_server(payload):
    # 手动创建 span（HTTP 调用插桩）
    with tracer.start_as_current_span(
        "PythonServer_CallNodejsServer",
        kind=SpanKind.CLIENT
    ) as span:
        headers = {"Content-Type": "application/json"}
        # 使用 propagator 注入 trace 上下文（关键：传递 traceparent）
        inject(headers)
        
        response = requests.post(url, json=payload, headers=headers)
        span.set_status(Status(StatusCode.OK))
```

**关键 SDK 调用：**
| SDK 方法 | 用途 |
|---------|------|
| `extract(carrier)` | 从请求头提取 trace 上下文 |
| `inject(headers)` | 向请求头注入 trace 上下文 |

## 性能说明

### 禁用全局自动插桩的原因

1. **精准控制**：仅在核心业务接口 `/api/call` 创建 span，避免 Django 所有中间件、静态文件等产生无用 trace
2. **降低性能损耗**：
   - 不使用 `DjangoInstrumentor().instrument()` 全局自动插桩
   - 不使用 `RequestsInstrumentor().instrument()` 自动追踪所有 HTTP 请求
3. **减少数据噪音**：只追踪核心调用链路，trace 数据更加清晰
4. **灵活定制**：可以自定义 span 名称、attributes 等

### 手动插桩 vs 自动插桩对比

| 特性 | 手动插桩 | Django 自动插桩 |
|------|---------|----------------|
| 性能开销 | 低（仅核心接口） | 高（所有请求） |
| 中间件影响 | 无 | 每个请求经过所有中间件 |
| 数据量 | 少（精准业务数据） | 多（包含大量框架内部调用） |
| 灵活性 | 高（完全可控） | 低（框架决定） |

## 跨域说明

已在 `settings.py` 中配置 CORS：

```python
CORS_ALLOW_ALL_ORIGINS = True
CORS_ALLOW_HEADERS = [
    # ... 其他 headers
    'traceparent',  # W3C Trace Context
    'tracestate',
]
```

支持前端 client 跨域请求，并允许 `traceparent` header 传递 trace 上下文。

## API 接口

### POST /api/call

接收 client 请求，处理后调用 nodejs_server。

**请求示例：**

```json
{
    "message": "Hello from Client",
    "timestamp": "2024-01-01T00:00:00.000Z"
}
```

**响应示例：**

```json
{
    "service": "PythonServer",
    "trace_id": "abc123...",
    "span_id": "def456...",
    "message": "处理完成 from PythonServer",
    "received": { "message": "Hello from Client" },
    "downstream_response": { /* nodejs_server 响应 */ },
    "timestamp": "2024-01-01T00:00:01.000Z"
}
```

## 调用链路

```
client
    ↓ HTTP POST /api/call
PythonServer (本服务)
    ↓ HTTP POST /api/call
nodejs_server
    ↓
go_server/server01
    ↓
go_server/server02
    ↓
go_server/server03
```
