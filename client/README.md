# Client - React Frontend OpenTelemetry Official SDK Manual Instrumentation

Based on **Vite + React + OpenTelemetry Official SDK**, implementing frontend manual instrumentation for distributed tracing.

> **Sampling Rate**: All services in this project are configured with **100% sampling rate** (`AlwaysSample`) to ensure complete trace recording for issue troubleshooting and full-chain analysis.

## Features

- **Official SDK**: Uses OpenTelemetry official JavaScript SDK (installed via npm)
- **Pure Manual Instrumentation**: No auto-instrumentation enabled, complete control over span creation and lifecycle
- **Modern Build**: Uses Vite for hot reload and production optimization
- **Custom Tags**: Supports custom business OTel tags with data desensitization

## Project Structure

```
client/
├── index.html          # HTML entry file
├── package.json        # Dependency configuration
├── vite.config.js      # Vite configuration
├── src/
│   ├── main.jsx        # Application entry
│   ├── App.jsx         # React main component
│   ├── App.css         # Styles
│   └── tracing.js      # OpenTelemetry initialization module
└── README.md
```

## Running

### 1. Install Dependencies

```bash
cd client
npm install
```

### 2. Start Development Server

```bash
npm run dev
```

Visit http://localhost:8000

### 3. Production Build (Optional)

```bash
npm run build
npm run preview
```

## Core Dependencies

| Package                                 | Version | Purpose                    |
| --------------------------------------- | ------- | -------------------------- |
| react                                   | 18.x    | React core library         |
| react-dom                               | 18.x    | React DOM rendering        |
| @opentelemetry/api                      | 1.7.0   | OpenTelemetry Core API     |
| @opentelemetry/sdk-trace-web            | 1.21.0  | Web TracerProvider         |
| @opentelemetry/sdk-trace-base           | 1.21.0  | Trace SDK base module      |
| @opentelemetry/resources                | 1.21.0  | Resource definition        |
| @opentelemetry/semantic-conventions     | 1.21.0  | Semantic conventions       |
| @opentelemetry/exporter-trace-otlp-http | 0.48.0  | OTLP HTTP Exporter         |
| @opentelemetry/context-zone             | 1.21.0  | Async context management   |

## Manual Instrumentation Key Points

### 1. Initialize TracerProvider (src/tracing.js)

```javascript
import { trace, SpanStatusCode, SpanKind } from '@opentelemetry/api';
import { WebTracerProvider } from '@opentelemetry/sdk-trace-web';
import { SimpleSpanProcessor } from '@opentelemetry/sdk-trace-base';
import { Resource } from '@opentelemetry/resources';
import { ATTR_SERVICE_NAME, ATTR_SERVICE_VERSION } from '@opentelemetry/semantic-conventions';
import { OTLPTraceExporter } from '@opentelemetry/exporter-trace-otlp-http';
import { ZoneContextManager } from '@opentelemetry/context-zone';

// Create Resource (define service metadata)
const resource = new Resource({
    [ATTR_SERVICE_NAME]: 'Client',
    [ATTR_SERVICE_VERSION]: '1.0.0',
});

// Create OTLP HTTP exporter (send to Jaeger)
const exporter = new OTLPTraceExporter({
    url: 'http://localhost:3000/proxy/v1/traces',
});

// Create TracerProvider (no auto-instrumentation registered!)
const provider = new WebTracerProvider({ 
    resource,
    spanProcessors: [new SimpleSpanProcessor(exporter)]
});

// Register provider, use ZoneContextManager for async context propagation
provider.register({
    contextManager: new ZoneContextManager()
});

// Get Tracer instance
export const tracer = trace.getTracer('Client', '1.0.0');
```

### 2. Manually Create Span (Full Lifecycle Control)

```javascript
import { tracer, SpanStatusCode, SpanKind, config } from './tracing';

const handleClick = async () => {
    // Use official SDK API to manually create span
    const span = tracer.startSpan('Client_TriggerRequest', {
        kind: SpanKind.CLIENT,
        attributes: {
            // Custom OTel tags
            'custom.seatalk.user.id': MOCK_CUSTOM_TAGS.seatalkUserId,
            'custom.spark.conversation.id': desensitizedConversationId
        }
    });
  
    try {
        // Business logic...
        span.setAttribute('http.status_code', 200);
        span.setStatus({ code: SpanStatusCode.OK });
    } catch (error) {
        span.setStatus({ code: SpanStatusCode.ERROR, message: error.message });
        span.recordException(error);
    } finally {
        span.end();  // Manually end span, SDK handles export automatically
    }
};
```

### 3. Manually Inject traceparent (W3C Trace Context)

```javascript
// Get context from span
const spanContext = span.spanContext();
const traceFlags = spanContext.traceFlags.toString(16).padStart(2, '0');

// Build W3C Trace Context format traceparent
// Format: {version}-{traceId}-{spanId}-{traceFlags}
const traceparent = `00-${spanContext.traceId}-${spanContext.spanId}-${traceFlags}`;

// Manually inject traceparent in fetch request headers
fetch(url, {
    headers: {
        'Content-Type': 'application/json',
        'traceparent': traceparent  // Manual injection, not auto-instrumentation
    }
});
```

### 4. Custom OTel Tags

This project supports custom business OTel tags for correlating business context:

| OTel Custom Tag Name         | Field Type | Field Description                  | Remarks                                                                                                                                   |
| ---------------------------- | ---------- | ---------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| custom.seatalk.user.id       | number     | seatalk user id                    | not seatalk id                                                                                                                            |
| custom.spark.conversation.id | String     | Desensitized spark conversation id | 1. Desensitization rule: retain last 20% of valid ID (example: ***30wn82RV6g)<br>2. Required in IM-related requests, fallback ID when no Trace ID |

#### Desensitization Function Implementation

```javascript
/**
 * Desensitize Spark Conversation ID
 * Rule: Retain last 20% of valid ID, replace front part with ***
 * Example: abc123xyz789def456uvw30wn82RV6g -> ***30wn82RV6g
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

#### Usage Example

```javascript
// Mock custom tag data
const MOCK_CUSTOM_TAGS = {
    seatalkUserId: 123456789,
    sparkConversationIdRaw: 'abc123xyz789def456uvw30wn82RV6g'
};

// Desensitize
const desensitizedConversationId = desensitizeConversationId(
    MOCK_CUSTOM_TAGS.sparkConversationIdRaw
);
// Result: "***30wn82RV6g"

// Add custom tags when creating span
const span = tracer.startSpan('Client_TriggerRequest', {
    attributes: {
        'custom.seatalk.user.id': MOCK_CUSTOM_TAGS.seatalkUserId,
        'custom.spark.conversation.id': desensitizedConversationId
    }
});
```

## Why Use Manual Instrumentation?

### Reasons for Disabling Auto-Instrumentation

1. **Precise Control**: Create spans only on user button clicks, avoid generating massive trace data from page loads, scrolls, etc.
2. **Reduced Performance Cost**: No fetch/xhr auto-instrumentation, avoid tracking all network requests (static resources, third-party APIs, etc.)
3. **Lower Data Noise**: Track only core business chains, making trace data clearer and more valuable
4. **Educational Purpose**: Manual traceparent injection clearly demonstrates trace propagation principles

### Manual vs Auto-Instrumentation Comparison

| Feature              | Official SDK + Manual   | Official SDK + Auto     |
| -------------------- | ----------------------- | ----------------------- |
| Performance Overhead | Low (core chain only)   | High (all requests)     |
| Data Precision       | High (precise business) | Low (includes noise)    |
| Flexibility          | High (full control)     | Medium (configurable)   |
| Implementation       | Medium (manual coding)  | Low (config only)       |

## Call Chain

```
Client (This Service) - React + OpenTelemetry SDK
    ↓ HTTP POST /api/call (manually inject traceparent)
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

## Configuration

Modify the following in `src/tracing.js`:

```javascript
export const config = {
    SERVICE_NAME: 'Client',                              // Service name
    PYTHON_SERVER_URL: 'http://localhost:8001/api/call', // Backend API address
    JAEGER_HTTP_ENDPOINT: 'http://localhost:3000/proxy/v1/traces' // Jaeger OTLP endpoint
};
```
