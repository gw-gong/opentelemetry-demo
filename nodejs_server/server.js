/**
 * Node.js Express HTTP Service
 * Core constraint: Disable OpenTelemetry global auto-registration, use manual instrumentation only
 */

const express = require('express');
const http = require('http');

// ==================== OpenTelemetry Manual Initialization ====================
// Core constraint: Disable global auto-registration, manually create TracerProvider and Tracer

const { trace, context, SpanKind, SpanStatusCode } = require('@opentelemetry/api');
const { NodeTracerProvider } = require('@opentelemetry/sdk-trace-node');
const { BatchSpanProcessor } = require('@opentelemetry/sdk-trace-base');
const { Resource } = require('@opentelemetry/resources');
const { SEMRESATTRS_SERVICE_NAME } = require('@opentelemetry/semantic-conventions');
const { OTLPTraceExporter } = require('@opentelemetry/exporter-trace-otlp-http');
const { W3CTraceContextPropagator } = require('@opentelemetry/core');
const { propagation } = require('@opentelemetry/api');

// Service configuration
const SERVICE_NAME = 'NodejsServer';
const PORT = 8002;
const GO_SERVER01_URL = 'http://localhost:8003/api/call';
const JAEGER_HTTP_ENDPOINT = 'http://10.251.179.31:4318/v1/traces';

// ===== Manually create Resource =====
const resource = new Resource({
    [SEMRESATTRS_SERVICE_NAME]: SERVICE_NAME
});

// ===== Manually create OTLP HTTP Exporter =====
const exporter = new OTLPTraceExporter({
    url: JAEGER_HTTP_ENDPOINT,
});

// ===== Manually create TracerProvider (disable any auto-registration) =====
const tracerProvider = new NodeTracerProvider({
    resource: resource
});

// ===== Manually add SpanProcessor =====
tracerProvider.addSpanProcessor(new BatchSpanProcessor(exporter));

// ===== Manually register TracerProvider (only for getting tracer, no auto-instrumentation) =====
tracerProvider.register();

// ===== Manually set global Propagator (W3C TraceContext) =====
propagation.setGlobalPropagator(new W3CTraceContextPropagator());

// ===== Manually get Tracer instance =====
const tracer = trace.getTracer(SERVICE_NAME, '1.0.0');

console.log(`[OpenTelemetry] Manual initialization completed, service name: ${SERVICE_NAME}`);

// ==================== Express Service Initialization ====================

const app = express();

// Parse JSON request body
app.use(express.json());

/**
 * Extract trace context from request headers
 */
function extractContext(req) {
    const carrier = {
        traceparent: req.headers['traceparent'] || '',
        tracestate: req.headers['tracestate'] || ''
    };
    return propagation.extract(context.active(), carrier);
}

/**
 * Inject trace context into request headers
 */
function injectContext(headers) {
    propagation.inject(context.active(), headers);
    return headers;
}

/**
 * POST /api/call
 * Handle HTTP requests from python_server
 * Manually create span to wrap service processing logic, call go_server01 and automatically pass trace context
 */
app.post('/api/call', async (req, res) => {
    // ===== Extract trace context from request headers =====
    const parentContext = extractContext(req);
    
    // ===== Manually create span (service entry instrumentation) =====
    const span = tracer.startSpan(
        `${SERVICE_NAME}_HandleRequest`,
        {},
        parentContext
    );
    
    // Execute subsequent logic within span context
    return context.with(trace.setSpan(parentContext, span), async () => {
        try {
            const body = req.body || {};
            console.log(`[${SERVICE_NAME}] Received request:`, body);
            
            // Get trace info from current span
            const spanContext = span.spanContext();
            const traceId = spanContext.traceId;
            const spanId = spanContext.spanId;
            
            console.log(`[${SERVICE_NAME}] TraceID: ${traceId}, SpanID: ${spanId}`);
            
            // ===== Call go_server01 =====
            const goServerResponse = await callGoServer01(body);
            
            // Set span success status
            span.setStatus({ code: SpanStatusCode.OK });
            
            res.json({
                service: SERVICE_NAME,
                trace_id: traceId,
                span_id: spanId,
                message: `Processing completed from ${SERVICE_NAME}`,
                received: body,
                downstream_response: goServerResponse,
                timestamp: new Date().toISOString()
            });
            
        } catch (error) {
            console.error(`[${SERVICE_NAME}] Request processing failed:`, error.message);
            span.setStatus({ code: SpanStatusCode.ERROR, message: error.message });
            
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
 * Call go_server01
 */
function callGoServer01(payload) {
    return new Promise((resolve, reject) => {
        try {
            // ===== Prepare request headers, inject trace context =====
            const headers = {
                'Content-Type': 'application/json'
            };
            injectContext(headers);
            
            console.log(`[${SERVICE_NAME}] Calling GoServer01: ${GO_SERVER01_URL}`);
            console.log(`[${SERVICE_NAME}] Injected headers:`, headers);
            
            // Parse URL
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
                        console.log(`[${SERVICE_NAME}] GoServer01 response:`, result);
                        resolve(result);
                    } catch (parseError) {
                        reject(parseError);
                    }
                });
            });
            
            req.on('error', (error) => {
                console.error(`[${SERVICE_NAME}] Failed to call GoServer01:`, error.message);
                resolve({ error: error.message });
            });
            
            req.write(requestData);
            req.end();
            
        } catch (error) {
            reject(error);
        }
    });
}

// Start service
app.listen(PORT, () => {
    console.log(`[${SERVICE_NAME}] Service started at http://localhost:${PORT}`);
    console.log(`[${SERVICE_NAME}] API endpoint: POST http://localhost:${PORT}/api/call`);
});

// Graceful shutdown
process.on('SIGTERM', () => {
    console.log(`[${SERVICE_NAME}] Received SIGTERM signal, shutting down...`);
    tracerProvider.shutdown().then(() => {
        console.log(`[${SERVICE_NAME}] TracerProvider has been shut down`);
        process.exit(0);
    });
});
