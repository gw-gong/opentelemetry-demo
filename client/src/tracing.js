/**
 * OpenTelemetry Official SDK Initialization Module
 * Uses pure manual instrumentation mode, no auto-instrumentation enabled
 */
import { trace, SpanStatusCode, SpanKind } from '@opentelemetry/api';
import { WebTracerProvider } from '@opentelemetry/sdk-trace-web';
import { SimpleSpanProcessor } from '@opentelemetry/sdk-trace-base';
import { Resource } from '@opentelemetry/resources';
import { ATTR_SERVICE_NAME, ATTR_SERVICE_VERSION } from '@opentelemetry/semantic-conventions';
import { OTLPTraceExporter } from '@opentelemetry/exporter-trace-otlp-http';
import { ZoneContextManager } from '@opentelemetry/context-zone';

// Service configuration
export const config = {
    SERVICE_NAME: 'Client',
    PYTHON_SERVER_URL: 'http://localhost:8001/api/call',
    JAEGER_HTTP_ENDPOINT: 'http://localhost:3000/proxy/v1/traces'
};

// Create Resource (define service name and other metadata)
const resource = new Resource({
    [ATTR_SERVICE_NAME]: config.SERVICE_NAME,
    [ATTR_SERVICE_VERSION]: '1.0.0',
});

// Create OTLP HTTP exporter (send to Jaeger)
const exporter = new OTLPTraceExporter({
    url: config.JAEGER_HTTP_ENDPOINT,
});

// Create TracerProvider
const provider = new WebTracerProvider({ 
    resource,
    spanProcessors: [new SimpleSpanProcessor(exporter)]
});

// Register provider, use ZoneContextManager for async context propagation
provider.register({
    contextManager: new ZoneContextManager()
});

// Get tracer instance
export const tracer = trace.getTracer(config.SERVICE_NAME, '1.0.0');

// Export commonly used SDK enums and utilities
export { SpanStatusCode, SpanKind };

console.log('[OpenTelemetry] Official SDK initialization completed (pure manual instrumentation mode)');
console.log('[OpenTelemetry] Service name:', config.SERVICE_NAME);
console.log('[OpenTelemetry] Export endpoint:', config.JAEGER_HTTP_ENDPOINT);
