"""
Django views for python_server
核心约束：禁用 OpenTelemetry 全局自动注册，仅手动插桩
"""
import json
import logging
from datetime import datetime

import requests
from django.http import JsonResponse
from django.views.decorators.csrf import csrf_exempt
from django.views.decorators.http import require_http_methods

# ==================== OpenTelemetry 手动初始化 ====================
# 核心约束：禁用全局自动注册，纯手动创建 TracerProvider 和 Tracer

from opentelemetry import trace
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor
from opentelemetry.sdk.resources import Resource
from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
from opentelemetry.trace import SpanKind, Status, StatusCode
from opentelemetry.trace.propagation.tracecontext import TraceContextTextMapPropagator
from opentelemetry.propagate import set_global_textmap, extract, inject

# 服务配置
SERVICE_NAME = "PythonServer"
NODEJS_SERVER_URL = "http://localhost:8002/api/call"
JAEGER_HTTP_ENDPOINT = "http://10.251.179.31:4318/v1/traces"

logger = logging.getLogger(__name__)

# ===== 手动创建 Resource =====
resource = Resource.create({
    "service.name": SERVICE_NAME,
    "service.version": "1.0.0",
    "deployment.environment": "demo"
})

# ===== 手动创建 OTLP HTTP Exporter =====
exporter = OTLPSpanExporter(
    endpoint=JAEGER_HTTP_ENDPOINT,
)

# ===== 手动创建 TracerProvider（禁用任何自动注册） =====
tracer_provider = TracerProvider(resource=resource)

# ===== 手动添加 SpanProcessor =====
tracer_provider.add_span_processor(BatchSpanProcessor(exporter))

# ===== 手动设置全局 TracerProvider（仅用于获取 tracer） =====
trace.set_tracer_provider(tracer_provider)

# ===== 手动设置全局 Propagator（W3C TraceContext） =====
propagator = TraceContextTextMapPropagator()
set_global_textmap(propagator)

# ===== 手动获取 Tracer 实例 =====
tracer = trace.get_tracer(SERVICE_NAME, "1.0.0")

logger.info(f"[OpenTelemetry] 手动初始化完成，服务名: {SERVICE_NAME}")


class CarrierGetter:
    """用于从 HTTP 请求头中提取 trace 上下文"""
    def get(self, carrier, key):
        return carrier.get(key)
    
    def keys(self, carrier):
        return carrier.keys()


class CarrierSetter:
    """用于向 HTTP 请求头中注入 trace 上下文"""
    def set(self, carrier, key, value):
        carrier[key] = value


carrier_getter = CarrierGetter()
carrier_setter = CarrierSetter()


@csrf_exempt
@require_http_methods(["POST", "OPTIONS"])
def call_handler(request):
    """
    处理来自 client 的 HTTP 请求
    手动创建 span 包裹服务处理逻辑，调用 nodejs_server 并自动传递 trace 上下文
    """
    # ===== 从请求头中提取 trace 上下文 =====
    carrier = {
        'traceparent': request.headers.get('traceparent', ''),
        'tracestate': request.headers.get('tracestate', ''),
    }
    ctx = extract(carrier)
    
    # ===== 手动创建 span（服务入口插桩） =====
    with tracer.start_as_current_span(
        f"{SERVICE_NAME}_HandleRequest",
        context=ctx,
        kind=SpanKind.SERVER,
        attributes={
            "http.method": request.method,
            "http.url": request.build_absolute_uri(),
            "http.scheme": request.scheme,
            "component": "django",
        }
    ) as span:
        try:
            # 解析请求体
            body = json.loads(request.body) if request.body else {}
            logger.info(f"[{SERVICE_NAME}] 收到请求: {body}")
            
            # 获取当前 span 的 trace 信息
            span_context = span.get_span_context()
            trace_id = format(span_context.trace_id, '032x')
            span_id = format(span_context.span_id, '016x')
            
            logger.info(f"[{SERVICE_NAME}] TraceID: {trace_id}, SpanID: {span_id}")
            
            # ===== 调用 nodejs_server =====
            nodejs_response = call_nodejs_server(body)
            
            # 设置 span 成功状态
            span.set_status(Status(StatusCode.OK))
            span.set_attribute("http.status_code", 200)
            
            return JsonResponse({
                "service": SERVICE_NAME,
                "trace_id": trace_id,
                "span_id": span_id,
                "message": f"处理完成 from {SERVICE_NAME}",
                "received": body,
                "downstream_response": nodejs_response,
                "timestamp": datetime.now().isoformat()
            })
            
        except Exception as e:
            logger.error(f"[{SERVICE_NAME}] 请求处理失败: {str(e)}")
            span.set_status(Status(StatusCode.ERROR, str(e)))
            span.record_exception(e)
            
            return JsonResponse({
                "service": SERVICE_NAME,
                "error": str(e),
                "timestamp": datetime.now().isoformat()
            }, status=500)


def call_nodejs_server(payload):
    """
    调用 nodejs_server
    手动创建 span 包裹 HTTP 请求，SDK 自动传递 trace 上下文
    """
    # ===== 手动创建 span（HTTP 调用插桩） =====
    with tracer.start_as_current_span(
        f"{SERVICE_NAME}_CallNodejsServer",
        kind=SpanKind.CLIENT,
        attributes={
            "http.method": "POST",
            "http.url": NODEJS_SERVER_URL,
            "peer.service": "NodejsServer"
        }
    ) as span:
        try:
            # ===== 准备请求头，注入 trace 上下文 =====
            headers = {
                "Content-Type": "application/json"
            }
            # 使用 propagator 注入 trace 上下文到请求头
            inject(headers, setter=carrier_setter)
            
            logger.info(f"[{SERVICE_NAME}] 调用 NodejsServer: {NODEJS_SERVER_URL}")
            logger.info(f"[{SERVICE_NAME}] 注入 headers: {headers}")
            
            # 发起 HTTP 请求
            response = requests.post(
                NODEJS_SERVER_URL,
                json={
                    **payload,
                    "from_service": SERVICE_NAME
                },
                headers=headers,
                timeout=30
            )
            
            response.raise_for_status()
            result = response.json()
            
            # 设置 span 成功状态
            span.set_status(Status(StatusCode.OK))
            span.set_attribute("http.status_code", response.status_code)
            
            logger.info(f"[{SERVICE_NAME}] NodejsServer 响应: {result}")
            return result
            
        except requests.RequestException as e:
            logger.error(f"[{SERVICE_NAME}] 调用 NodejsServer 失败: {str(e)}")
            span.set_status(Status(StatusCode.ERROR, str(e)))
            span.record_exception(e)
            return {"error": str(e)}
