import { useState } from 'react';
import { tracer, SpanStatusCode, SpanKind, config } from './tracing';

// Mock custom tag data
const MOCK_CUSTOM_TAGS = {
    // Seatalk user ID (number type)
    seatalkUserId: 123456789,
    // Raw Spark Conversation ID (will be desensitized)
    sparkConversationIdRaw: 'abc123xyz789def456uvw30wn82RV6g'
};

/**
 * Desensitize Spark Conversation ID
 * Rule: Keep the last 20% of the valid ID, replace the preceding part with ***
 * Example: abc123xyz789def456uvw30wn82RV6g -> ***30wn82RV6g
 * @param {string} conversationId - Original conversation ID
 * @returns {string} Desensitized conversation ID
 */
function desensitizeConversationId(conversationId) {
    if (!conversationId || typeof conversationId !== 'string') {
        return '';
    }
    const retainLength = Math.ceil(conversationId.length * 0.2);
    const retainedPart = conversationId.slice(-retainLength);
    return `***${retainedPart}`;
}

function App() {
    const [loading, setLoading] = useState(false);
    const [result, setResult] = useState(null);
    const [traceInfo, setTraceInfo] = useState(null);

    // Get desensitized Spark Conversation ID
    const desensitizedConversationId = desensitizeConversationId(MOCK_CUSTOM_TAGS.sparkConversationIdRaw);

    // Manually create span and send request when button is clicked
    const handleClick = async () => {
        setLoading(true);
        setResult(null);
        setTraceInfo(null);

        // Manually create span using official SDK
        const span = tracer.startSpan('Client_TriggerRequest', {
            kind: SpanKind.CLIENT,
            attributes: {
                // Custom OTel tags
                'custom.seatalk.user.id': MOCK_CUSTOM_TAGS.seatalkUserId,
                'custom.spark.conversation.id': desensitizedConversationId
            }
        });

        // Get trace info for display
        const spanContext = span.spanContext();
        const traceId = spanContext.traceId;
        const spanId = spanContext.spanId;

        console.log('[OpenTelemetry SDK] Span created');
        console.log('  TraceID:', traceId);
        console.log('  SpanID:', spanId);

        // Build traceparent header (W3C Trace Context format)
        const traceFlags = spanContext.traceFlags.toString(16).padStart(2, '0');
        const traceparent = `00-${traceId}-${spanId}-${traceFlags}`;

        setTraceInfo({
            traceId,
            spanId,
            traceparent
        });

        try {
            // Send fetch request, manually inject traceparent header
            const response = await fetch(config.PYTHON_SERVER_URL, {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json',
                    'traceparent': traceparent
                },
                body: JSON.stringify({
                    message: 'Hello from Client',
                    timestamp: new Date().toISOString()
                })
            });

            const data = await response.json();

            // Set span success status
            span.setStatus({ code: SpanStatusCode.OK });
            span.setAttribute('http.status_code', response.status);

            console.log('[Request successful]', data);
            setResult({ success: true, data });

        } catch (error) {
            // Set span error status
            span.setStatus({
                code: SpanStatusCode.ERROR,
                message: error.message
            });
            span.recordException(error);

            console.error('[Request failed]', error);
            setResult({ success: false, error: error.message });

        } finally {
            // Manually end span
            span.end();
            console.log('[OpenTelemetry SDK] Span ended and exported');
            setLoading(false);
        }
    };

    return (
        <div className="container">
            <h1>OpenTelemetry Distributed Tracing Demo</h1>
            <p className="subtitle">Official SDK · Manual Instrumentation · Cross-language Tracing</p>

            <div className="call-chain">
                <strong>Call Chain:</strong>
                <div className="chain-flow">
                    <span className="service client">Client</span>
                    <span className="arrow">→</span>
                    <span className="service">python_server</span>
                    <span className="arrow">→</span>
                    <span className="service">nodejs_server</span>
                    <span className="arrow">→</span>
                    <span className="service">go_server01</span>
                    <span className="arrow">→</span>
                    <span className="service">go_server02</span>
                    <span className="arrow">→</span>
                    <span className="service">go_server03</span>
                </div>
            </div>

            <button
                className="btn"
                onClick={handleClick}
                disabled={loading}
            >
                {loading ? 'Requesting...' : 'Trigger Trace Request'}
            </button>

            {traceInfo && (
                <div className="trace-info">
                    <h4>Trace Info</h4>
                    <div className="trace-item">
                        <span className="label">TraceID:</span>
                        <span className="value">{traceInfo.traceId}</span>
                    </div>
                    <div className="trace-item">
                        <span className="label">SpanID:</span>
                        <span className="value">{traceInfo.spanId}</span>
                    </div>
                    <div className="trace-item">
                        <span className="label">traceparent:</span>
                        <span className="value">{traceInfo.traceparent}</span>
                    </div>
                    <h4 style={{marginTop: '16px'}}>Custom OTel Tags</h4>
                    <div className="trace-item">
                        <span className="label">custom.seatalk.user.id:</span>
                        <span className="value">{MOCK_CUSTOM_TAGS.seatalkUserId}</span>
                    </div>
                    <div className="trace-item">
                        <span className="label">custom.spark.conversation.id:</span>
                        <span className="value">{desensitizedConversationId}</span>
                    </div>
                </div>
            )}

            {result && (
                <div className={`result ${result.success ? 'success' : 'error'}`}>
                    {result.success ? (
                        <div>
                            <strong>✓ Request Successful</strong>
                            <pre className="result-data">
                                {JSON.stringify(result.data, null, 2)}
                            </pre>
                        </div>
                    ) : (
                        <div>
                            <strong>✗ Request Failed</strong>
                            <p className="error-message">{result.error}</p>
                        </div>
                    )}
                </div>
            )}
        </div>
    );
}

export default App;
