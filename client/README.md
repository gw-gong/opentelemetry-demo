# Client - React 前端 OpenTelemetry 官方 SDK 手动插桩

基于 **Vite + React + OpenTelemetry 官方 SDK**，实现前端手动插桩链路追踪。

> **采样率**：本项目所有服务均配置 **100% 采样率**（`AlwaysSample`），确保每条 trace 完整记录，便于问题排查和全链路分析。

## 特点

- **官方 SDK**：使用 OpenTelemetry 官方 JavaScript SDK（通过 npm 安装）
- **纯手动插桩**：不启用任何自动插桩，完全控制 span 的创建和生命周期
- **现代化构建**：使用 Vite 构建，支持热更新和生产优化
- **自定义标签**：支持业务自定义 OTel 标签，包含数据脱敏处理

## 项目结构

```
client/
├── index.html          # HTML 入口文件
├── package.json        # 依赖配置
├── vite.config.js      # Vite 配置
├── src/
│   ├── main.jsx        # 应用入口
│   ├── App.jsx         # React 主组件
│   ├── App.css         # 样式文件
│   └── tracing.js      # OpenTelemetry 初始化模块
└── README.md
```

## 运行方式

### 1. 安装依赖

```bash
cd client
npm install
```

### 2. 启动开发服务器

```bash
npm run dev
```

访问 http://localhost:8000

### 3. 生产构建（可选）

```bash
npm run build
npm run preview
```

## 核心依赖说明

| 依赖包                                  | 版本   | 用途                   |
| --------------------------------------- | ------ | ---------------------- |
| react                                   | 18.x   | React 核心库           |
| react-dom                               | 18.x   | React DOM 渲染         |
| @opentelemetry/api                      | 1.7.0  | OpenTelemetry 核心 API |
| @opentelemetry/sdk-trace-web            | 1.21.0 | Web TracerProvider     |
| @opentelemetry/sdk-trace-base           | 1.21.0 | Trace SDK 基础模块     |
| @opentelemetry/resources                | 1.21.0 | Resource 定义          |
| @opentelemetry/semantic-conventions     | 1.21.0 | 语义约定（属性名标准） |
| @opentelemetry/exporter-trace-otlp-http | 0.48.0 | OTLP HTTP Exporter     |
| @opentelemetry/context-zone             | 1.21.0 | 异步上下文管理         |

## 手动插桩关键点

### 1. 初始化 TracerProvider（src/tracing.js）

```javascript
import { trace, SpanStatusCode, SpanKind } from '@opentelemetry/api';
import { WebTracerProvider } from '@opentelemetry/sdk-trace-web';
import { SimpleSpanProcessor } from '@opentelemetry/sdk-trace-base';
import { Resource } from '@opentelemetry/resources';
import { ATTR_SERVICE_NAME, ATTR_SERVICE_VERSION } from '@opentelemetry/semantic-conventions';
import { OTLPTraceExporter } from '@opentelemetry/exporter-trace-otlp-http';
import { ZoneContextManager } from '@opentelemetry/context-zone';

// 创建 Resource（定义服务名等元信息）
const resource = new Resource({
    [ATTR_SERVICE_NAME]: 'Client',
    [ATTR_SERVICE_VERSION]: '1.0.0',
});

// 创建 OTLP HTTP 导出器（发送到 Jaeger）
const exporter = new OTLPTraceExporter({
    url: 'http://localhost:3000/proxy/v1/traces',
});

// 创建 TracerProvider（不注册任何自动插桩！）
const provider = new WebTracerProvider({ 
    resource,
    spanProcessors: [new SimpleSpanProcessor(exporter)]
});

// 注册 provider，使用 ZoneContextManager 支持异步上下文传播
provider.register({
    contextManager: new ZoneContextManager()
});

// 获取 Tracer 实例
export const tracer = trace.getTracer('Client', '1.0.0');
```

### 2. 手动创建 Span（完全控制生命周期）

```javascript
import { tracer, SpanStatusCode, SpanKind, config } from './tracing';

const handleClick = async () => {
    // 使用官方 SDK API 手动创建 span
    const span = tracer.startSpan('Client_TriggerRequest', {
        kind: SpanKind.CLIENT,
        attributes: {
            // 自定义 OTel 标签
            'custom.seatalk.user.id': MOCK_CUSTOM_TAGS.seatalkUserId,
            'custom.spark.conversation.id': desensitizedConversationId
        }
    });
  
    try {
        // 业务逻辑...
        span.setAttribute('http.status_code', 200);
        span.setStatus({ code: SpanStatusCode.OK });
    } catch (error) {
        span.setStatus({ code: SpanStatusCode.ERROR, message: error.message });
        span.recordException(error);
    } finally {
        span.end();  // 手动结束 span，SDK 自动处理导出
    }
};
```

### 3. 手动注入 traceparent（W3C Trace Context）

```javascript
// 从 span 获取 context
const spanContext = span.spanContext();
const traceFlags = spanContext.traceFlags.toString(16).padStart(2, '0');

// 构建 W3C Trace Context 格式的 traceparent
// 格式: {version}-{traceId}-{spanId}-{traceFlags}
const traceparent = `00-${spanContext.traceId}-${spanContext.spanId}-${traceFlags}`;

// 在 fetch 请求头中手动注入 traceparent
fetch(url, {
    headers: {
        'Content-Type': 'application/json',
        'traceparent': traceparent  // 手动注入，而非自动插桩
    }
});
```

### 4. 自定义 OTel 标签

本项目支持业务自定义的 OTel 标签，用于关联业务上下文：

| OTel Custom Tag Name         | Field Type | Field Description                  | Remarks                                                                                                                           |
| ---------------------------- | ---------- | ---------------------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| custom.seatalk.user.id       | number     | seatalk user id                    | not seatalk id                                                                                                                    |
| custom.spark.conversation.id | String     | Desensitized spark conversation id | 1. 脱敏规则：保留有效 ID 的后 20%（示例：***30wn82RV6g）`<br>`2. 在 IM 相关请求中强制携带，当没有 Trace ID 时作为回退检索标识符 |

#### 脱敏函数实现

```javascript
/**
 * 脱敏 Spark Conversation ID
 * 规则：保留有效 ID 的后 20%，前面部分用 *** 替代
 * 示例：abc123xyz789def456uvw30wn82RV6g -> ***30wn82RV6g
 */
function desensitizeConversationId(conversationId) {
    if (!conversationId || typeof conversationId !== 'string') {
        return '';
    }
    const retainLength = Math.ceil(conversationId.length * 0.2);
    const retainedPart = conversationId.slice(-retainLength);
    return `***${retainedPart}`;
}
```

#### 使用示例

```javascript
// 模拟的自定义标签数据
const MOCK_CUSTOM_TAGS = {
    seatalkUserId: 123456789,
    sparkConversationIdRaw: 'abc123xyz789def456uvw30wn82RV6g'
};

// 脱敏处理
const desensitizedConversationId = desensitizeConversationId(
    MOCK_CUSTOM_TAGS.sparkConversationIdRaw
);
// 结果: "***30wn82RV6g"

// 在创建 span 时添加自定义标签
const span = tracer.startSpan('Client_TriggerRequest', {
    attributes: {
        'custom.seatalk.user.id': MOCK_CUSTOM_TAGS.seatalkUserId,
        'custom.spark.conversation.id': desensitizedConversationId
    }
});
```

## 为什么使用手动插桩？

### 禁用自动插桩的原因

1. **精准控制**：仅在用户点击按钮时创建 span，避免页面加载、滚动等无关操作产生大量 trace 数据
2. **减少性能消耗**：不使用 fetch/xhr 自动插桩，避免所有网络请求都被追踪（如静态资源、第三方 API）
3. **降低数据噪音**：只追踪核心业务链路，trace 数据更加清晰有价值
4. **教学目的**：手动注入 traceparent 可以清楚理解链路传播原理

### 手动插桩 vs 自动插桩

| 特性       | 官方 SDK + 手动插桩 | 官方 SDK + 自动插桩 |
| ---------- | ------------------- | ------------------- |
| 性能开销   | 低（仅核心链路）    | 高（全局所有请求）  |
| 数据精度   | 高（精准业务 span） | 低（包含大量噪音）  |
| 灵活性     | 高（完全可控）      | 中（可配置过滤）    |
| 实现复杂度 | 中（需手动编码）    | 低（配置即可）      |

## 调用链路

```
Client (本服务) - React + OpenTelemetry SDK
    ↓ HTTP POST /api/call (手动注入 traceparent)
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

## 配置说明

在 `src/tracing.js` 中修改以下配置：

```javascript
export const config = {
    SERVICE_NAME: 'Client',                              // 服务名
    PYTHON_SERVER_URL: 'http://localhost:8001/api/call', // 后端 API 地址
    JAEGER_HTTP_ENDPOINT: 'http://localhost:3000/proxy/v1/traces' // Jaeger OTLP 端点
};
```
