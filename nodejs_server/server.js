/**
 * Node.js Express HTTP 服务
 * 核心约束：禁用 OpenTelemetry 全局自动注册，仅手动插桩
 */

const express = require('express');
const cors = require('cors');
const http = require('http');

// ==================== OpenTelemetry 手动初始化 ====================
// 核心约束：禁用全局自动注册，纯手动创建 TracerProvider 和 Tracer

const { trace, context, SpanKind, SpanStatusCode } = require('@opentelemetry/api');
const { NodeTracerProvider } = require('@opentelemetry/sdk-trace-node');
const { BatchSpanProcessor } = require('@opentelemetry/sdk-trace-base');
const { Resource } = require('@opentelemetry/resources');
const { SEMRESATTRS_SERVICE_NAME, SEMRESATTRS_SERVICE_VERSION } = require('@opentelemetry/semantic-conventions');
const { OTLPTraceExporter } = require('@opentelemetry/exporter-trace-otlp-http');
const { W3CTraceContextPropagator } = require('@opentelemetry/core');
const { propagation } = require('@opentelemetry/api');

// 服务配置
const SERVICE_NAME = 'NodejsServer';
const PORT = 8002;
const GO_SERVER01_URL = 'http://localhost:8003/api/call';
const JAEGER_HTTP_ENDPOINT = 'http://10.251.179.31:4318/v1/traces';

// ===== 手动创建 Resource =====
const resource = new Resource({
    [SEMRESATTRS_SERVICE_NAME]: SERVICE_NAME,
    [SEMRESATTRS_SERVICE_VERSION]: '1.0.0',
    'deployment.environment': 'demo'
});

// ===== 手动创建 OTLP HTTP Exporter =====
const exporter = new OTLPTraceExporter({
    url: JAEGER_HTTP_ENDPOINT,
});

// ===== 手动创建 TracerProvider（禁用任何自动注册） =====
const tracerProvider = new NodeTracerProvider({
    resource: resource
});

// ===== 手动添加 SpanProcessor =====
tracerProvider.addSpanProcessor(new BatchSpanProcessor(exporter));

// ===== 手动注册 TracerProvider（仅用于获取 tracer，不开启自动插桩） =====
tracerProvider.register();

// ===== 手动设置全局 Propagator（W3C TraceContext） =====
propagation.setGlobalPropagator(new W3CTraceContextPropagator());

// ===== 手动获取 Tracer 实例 =====
const tracer = trace.getTracer(SERVICE_NAME, '1.0.0');

console.log(`[OpenTelemetry] 手动初始化完成，服务名: ${SERVICE_NAME}`);

// ==================== Express 服务初始化 ====================

const app = express();

// 配置 CORS 中间件
app.use(cors({
    origin: '*',
    methods: ['GET', 'POST', 'PUT', 'DELETE', 'OPTIONS'],
    allowedHeaders: ['Content-Type', 'Authorization', 'traceparent', 'tracestate']
}));

// 解析 JSON 请求体
app.use(express.json());

/**
 * 从请求头中提取 trace 上下文
 */
function extractContext(req) {
    const carrier = {
        traceparent: req.headers['traceparent'] || '',
        tracestate: req.headers['tracestate'] || ''
    };
    return propagation.extract(context.active(), carrier);
}

/**
 * 向请求头中注入 trace 上下文
 */
function injectContext(headers) {
    propagation.inject(context.active(), headers);
    return headers;
}

/**
 * POST /api/call
 * 处理来自 python_server 的 HTTP 请求
 * 手动创建 span 包裹服务处理逻辑，调用 go_server01 并自动传递 trace 上下文
 */
app.post('/api/call', async (req, res) => {
    // ===== 从请求头中提取 trace 上下文 =====
    const parentContext = extractContext(req);
    
    // ===== 手动创建 span（服务入口插桩） =====
    const span = tracer.startSpan(
        `${SERVICE_NAME}_HandleRequest`,
        {
            kind: SpanKind.SERVER,
            attributes: {
                'http.method': req.method,
                'http.url': req.originalUrl,
                'http.scheme': req.protocol,
                'component': 'express'
            }
        },
        parentContext
    );
    
    // 在 span 上下文中执行后续逻辑
    return context.with(trace.setSpan(parentContext, span), async () => {
        try {
            const body = req.body || {};
            console.log(`[${SERVICE_NAME}] 收到请求:`, body);
            
            // 获取当前 span 的 trace 信息
            const spanContext = span.spanContext();
            const traceId = spanContext.traceId;
            const spanId = spanContext.spanId;
            
            console.log(`[${SERVICE_NAME}] TraceID: ${traceId}, SpanID: ${spanId}`);
            
            // ===== 调用 go_server01 =====
            const goServerResponse = await callGoServer01(body);
            
            // 设置 span 成功状态
            span.setStatus({ code: SpanStatusCode.OK });
            span.setAttribute('http.status_code', 200);
            
            res.json({
                service: SERVICE_NAME,
                trace_id: traceId,
                span_id: spanId,
                message: `处理完成 from ${SERVICE_NAME}`,
                received: body,
                downstream_response: goServerResponse,
                timestamp: new Date().toISOString()
            });
            
        } catch (error) {
            console.error(`[${SERVICE_NAME}] 请求处理失败:`, error.message);
            span.setStatus({ code: SpanStatusCode.ERROR, message: error.message });
            span.recordException(error);
            
            res.status(500).json({
                service: SERVICE_NAME,
                error: error.message,
                timestamp: new Date().toISOString()
            });
            
        } finally {
            span.end();
        }
    });
});

/**
 * 调用 go_server01
 * 手动创建 span 包裹 HTTP 请求，SDK 自动传递 trace 上下文
 */
function callGoServer01(payload) {
    return new Promise((resolve, reject) => {
        // ===== 手动创建 span（HTTP 调用插桩） =====
        const span = tracer.startSpan(
            `${SERVICE_NAME}_CallGoServer01`,
            {
                kind: SpanKind.CLIENT,
                attributes: {
                    'http.method': 'POST',
                    'http.url': GO_SERVER01_URL,
                    'peer.service': 'GoServer01'
                }
            }
        );
        
        // 在 span 上下文中执行请求
        context.with(trace.setSpan(context.active(), span), () => {
            try {
                // ===== 准备请求头，注入 trace 上下文 =====
                const headers = {
                    'Content-Type': 'application/json'
                };
                injectContext(headers);
                
                console.log(`[${SERVICE_NAME}] 调用 GoServer01: ${GO_SERVER01_URL}`);
                console.log(`[${SERVICE_NAME}] 注入 headers:`, headers);
                
                // 解析 URL
                const url = new URL(GO_SERVER01_URL);
                
                const requestData = JSON.stringify({
                    ...payload,
                    from_service: SERVICE_NAME
                });
                
                const options = {
                    hostname: url.hostname,
                    port: url.port || 80,
                    path: url.pathname,
                    method: 'POST',
                    headers: {
                        ...headers,
                        'Content-Length': Buffer.byteLength(requestData)
                    }
                };
                
                const req = http.request(options, (res) => {
                    let data = '';
                    
                    res.on('data', (chunk) => {
                        data += chunk;
                    });
                    
                    res.on('end', () => {
                        try {
                            const result = JSON.parse(data);
                            
                            // 设置 span 成功状态
                            span.setStatus({ code: SpanStatusCode.OK });
                            span.setAttribute('http.status_code', res.statusCode);
                            span.end();
                            
                            console.log(`[${SERVICE_NAME}] GoServer01 响应:`, result);
                            resolve(result);
                            
                        } catch (parseError) {
                            span.setStatus({ code: SpanStatusCode.ERROR, message: parseError.message });
                            span.end();
                            reject(parseError);
                        }
                    });
                });
                
                req.on('error', (error) => {
                    console.error(`[${SERVICE_NAME}] 调用 GoServer01 失败:`, error.message);
                    span.setStatus({ code: SpanStatusCode.ERROR, message: error.message });
                    span.recordException(error);
                    span.end();
                    resolve({ error: error.message });
                });
                
                req.write(requestData);
                req.end();
                
            } catch (error) {
                span.setStatus({ code: SpanStatusCode.ERROR, message: error.message });
                span.end();
                reject(error);
            }
        });
    });
}

// 健康检查接口
app.get('/health', (req, res) => {
    res.json({ status: 'ok', service: SERVICE_NAME });
});

// 启动服务
app.listen(PORT, () => {
    console.log(`[${SERVICE_NAME}] 服务启动在 http://localhost:${PORT}`);
    console.log(`[${SERVICE_NAME}] API 接口: POST http://localhost:${PORT}/api/call`);
});

// 优雅关闭
process.on('SIGTERM', () => {
    console.log(`[${SERVICE_NAME}] 收到 SIGTERM 信号，正在关闭...`);
    tracerProvider.shutdown().then(() => {
        console.log(`[${SERVICE_NAME}] TracerProvider 已关闭`);
        process.exit(0);
    });
});
