/**
 * OpenTelemetry 官方 SDK 初始化模块
 * 使用纯手动插桩模式，不启用自动插桩
 */
import { trace, SpanStatusCode, SpanKind } from '@opentelemetry/api';
import { WebTracerProvider } from '@opentelemetry/sdk-trace-web';
import { SimpleSpanProcessor } from '@opentelemetry/sdk-trace-base';
import { Resource } from '@opentelemetry/resources';
import { ATTR_SERVICE_NAME, ATTR_SERVICE_VERSION } from '@opentelemetry/semantic-conventions';
import { OTLPTraceExporter } from '@opentelemetry/exporter-trace-otlp-http';
import { ZoneContextManager } from '@opentelemetry/context-zone';

// 服务配置
export const config = {
    SERVICE_NAME: 'Client',
    PYTHON_SERVER_URL: 'http://localhost:8001/api/call',
    JAEGER_HTTP_ENDPOINT: 'http://localhost:3000/proxy/v1/traces'
};

// 创建 Resource（定义服务名等元信息）
const resource = new Resource({
    [ATTR_SERVICE_NAME]: config.SERVICE_NAME,
    [ATTR_SERVICE_VERSION]: '1.0.0',
});

// 创建 OTLP HTTP 导出器（发送到 Jaeger）
const exporter = new OTLPTraceExporter({
    url: config.JAEGER_HTTP_ENDPOINT,
});

// 创建 TracerProvider
const provider = new WebTracerProvider({ 
    resource,
    spanProcessors: [new SimpleSpanProcessor(exporter)]
});

// 注册 provider，使用 ZoneContextManager 支持异步上下文传播
provider.register({
    contextManager: new ZoneContextManager()
});

// 获取 tracer 实例
export const tracer = trace.getTracer(config.SERVICE_NAME, '1.0.0');

// 导出常用的 SDK 枚举和工具
export { SpanStatusCode, SpanKind };

console.log('[OpenTelemetry] 官方 SDK 初始化完成（纯手动插桩模式）');
console.log('[OpenTelemetry] 服务名:', config.SERVICE_NAME);
console.log('[OpenTelemetry] 导出地址:', config.JAEGER_HTTP_ENDPOINT);
