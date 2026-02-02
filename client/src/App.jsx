import { useState } from 'react';
import { tracer, SpanStatusCode, SpanKind, config } from './tracing';

// 模拟的自定义标签数据
const MOCK_CUSTOM_TAGS = {
    // Seatalk 用户 ID（数字类型）
    seatalkUserId: 123456789,
    // 原始的 Spark Conversation ID（将被脱敏处理）
    sparkConversationIdRaw: 'abc123xyz789def456uvw30wn82RV6g'
};

/**
 * 脱敏 Spark Conversation ID
 * 规则：保留有效 ID 的后 20%，前面部分用 *** 替代
 * 示例：abc123xyz789def456uvw30wn82RV6g -> ***30wn82RV6g
 * @param {string} conversationId - 原始会话 ID
 * @returns {string} 脱敏后的会话 ID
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

    // 获取脱敏后的 Spark Conversation ID
    const desensitizedConversationId = desensitizeConversationId(MOCK_CUSTOM_TAGS.sparkConversationIdRaw);

    // 点击按钮时手动创建 span 并发起请求
    const handleClick = async () => {
        setLoading(true);
        setResult(null);
        setTraceInfo(null);

        // 使用官方 SDK 手动创建 span
        const span = tracer.startSpan('Client_TriggerRequest', {
            kind: SpanKind.CLIENT,
            attributes: {
                // 自定义 OTel 标签
                'custom.seatalk.user.id': MOCK_CUSTOM_TAGS.seatalkUserId,
                'custom.spark.conversation.id': desensitizedConversationId
            }
        });

        // 获取 trace 信息用于显示
        const spanContext = span.spanContext();
        const traceId = spanContext.traceId;
        const spanId = spanContext.spanId;

        console.log('[OpenTelemetry SDK] Span 创建');
        console.log('  TraceID:', traceId);
        console.log('  SpanID:', spanId);

        // 构建 traceparent header（W3C Trace Context 格式）
        const traceFlags = spanContext.traceFlags.toString(16).padStart(2, '0');
        const traceparent = `00-${traceId}-${spanId}-${traceFlags}`;

        setTraceInfo({
            traceId,
            spanId,
            traceparent
        });

        try {
            // 发起 fetch 请求，手动注入 traceparent header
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

            // 设置 span 成功状态
            span.setStatus({ code: SpanStatusCode.OK });
            span.setAttribute('http.status_code', response.status);

            console.log('[请求成功]', data);
            setResult({ success: true, data });

        } catch (error) {
            // 设置 span 失败状态
            span.setStatus({
                code: SpanStatusCode.ERROR,
                message: error.message
            });
            span.recordException(error);

            console.error('[请求失败]', error);
            setResult({ success: false, error: error.message });

        } finally {
            // 手动结束 span
            span.end();
            console.log('[OpenTelemetry SDK] Span 结束并导出');
            setLoading(false);
        }
    };

    return (
        <div className="container">
            <h1>OpenTelemetry 链路追踪演示</h1>
            <p className="subtitle">官方 SDK · 纯手动插桩 · 跨语言链路</p>

            <div className="call-chain">
                <strong>调用链路：</strong>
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
                {loading ? '请求中...' : '触发链路追踪请求'}
            </button>

            {traceInfo && (
                <div className="trace-info">
                    <h4>Trace 信息</h4>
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
                    <h4 style={{marginTop: '16px'}}>自定义 OTel 标签</h4>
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
                            <strong>✓ 请求成功</strong>
                            <pre className="result-data">
                                {JSON.stringify(result.data, null, 2)}
                            </pre>
                        </div>
                    ) : (
                        <div>
                            <strong>✗ 请求失败</strong>
                            <p className="error-message">{result.error}</p>
                        </div>
                    )}
                </div>
            )}
        </div>
    );
}

export default App;
