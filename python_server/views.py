"""
Django views for python_server
Core constraint: Disable OpenTelemetry global auto-registration, use manual instrumentation only
"""
import json
import logging
from datetime import datetime

import requests
from django.http import JsonResponse
from django.views.decorators.csrf import csrf_exempt
from django.views.decorators.http import require_http_methods

# ==================== OpenTelemetry Manual Initialization ====================
# Core constraint: Disable global auto-registration, manually create TracerProvider and Tracer

from opentelemetry import trace
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor
from opentelemetry.sdk.resources import Resource
from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
from opentelemetry.trace import SpanKind, Status, StatusCode
from opentelemetry.trace.propagation.tracecontext import TraceContextTextMapPropagator
from opentelemetry.propagate import set_global_textmap, extract, inject

# Service configuration
SERVICE_NAME = "PythonServer"
NODEJS_SERVER_URL = "http://localhost:8002/api/call"
JAEGER_HTTP_ENDPOINT = "http://10.251.179.31:4318/v1/traces"

logger = logging.getLogger(__name__)

# ===== Manually create Resource =====
resource = Resource.create({
    "service.name": SERVICE_NAME
})

# ===== Manually create OTLP HTTP Exporter =====
exporter = OTLPSpanExporter(
    endpoint=JAEGER_HTTP_ENDPOINT,
)

# ===== Manually create TracerProvider (disable any auto-registration) =====
tracer_provider = TracerProvider(resource=resource)

# ===== Manually add SpanProcessor =====
tracer_provider.add_span_processor(BatchSpanProcessor(exporter))

# ===== Manually set global TracerProvider (only for getting tracer) =====
trace.set_tracer_provider(tracer_provider)

# ===== Manually set global Propagator (W3C TraceContext) =====
propagator = TraceContextTextMapPropagator()
set_global_textmap(propagator)

# ===== Manually get Tracer instance =====
tracer = trace.get_tracer(SERVICE_NAME, "1.0.0")

logger.info(f"[OpenTelemetry] Manual initialization completed, service name: {SERVICE_NAME}")


class CarrierGetter:
    """Used to extract trace context from HTTP request headers"""
    def get(self, carrier, key):
        return carrier.get(key)
    
    def keys(self, carrier):
        return carrier.keys()


class CarrierSetter:
    """Used to inject trace context into HTTP request headers"""
    def set(self, carrier, key, value):
        carrier[key] = value


carrier_getter = CarrierGetter()
carrier_setter = CarrierSetter()


@csrf_exempt
@require_http_methods(["POST", "OPTIONS"])
def call_handler(request):
    """
    Handle HTTP requests from client
    Manually create span to wrap service processing logic, call nodejs_server and automatically pass trace context
    """
    # ===== Extract trace context from request headers =====
    carrier = {
        'traceparent': request.headers.get('traceparent', ''),
        'tracestate': request.headers.get('tracestate', ''),
    }
    ctx = extract(carrier)
    
    # ===== Manually create span (service entry instrumentation) =====
    with tracer.start_as_current_span(
        f"{SERVICE_NAME}_HandleRequest",
        context=ctx,
    ) as span:
        try:
            # Parse request body
            body = json.loads(request.body) if request.body else {}
            logger.info(f"[{SERVICE_NAME}] Received request: {body}")
            
            # Get trace info from current span
            span_context = span.get_span_context()
            trace_id = format(span_context.trace_id, '032x')
            span_id = format(span_context.span_id, '016x')
            
            logger.info(f"[{SERVICE_NAME}] TraceID: {trace_id}, SpanID: {span_id}")
            
            # ===== Call nodejs_server =====
            nodejs_response = call_nodejs_server(body)
            
            # Set span success status
            span.set_status(Status(StatusCode.OK))
            
            return JsonResponse({
                "service": SERVICE_NAME,
                "trace_id": trace_id,
                "span_id": span_id,
                "message": f"Processing completed from {SERVICE_NAME}",
                "received": body,
                "downstream_response": nodejs_response,
                "timestamp": datetime.now().isoformat()
            })
            
        except Exception as e:
            logger.error(f"[{SERVICE_NAME}] Request processing failed: {str(e)}")
            span.set_status(Status(StatusCode.ERROR, str(e)))
            
            return JsonResponse({
                "service": SERVICE_NAME,
                "error": str(e),
                "timestamp": datetime.now().isoformat()
            }, status=500)


def call_nodejs_server(payload):
    """
    Call nodejs_server
    """
    try:
        # ===== Prepare request headers, inject trace context =====
        headers = {
            "Content-Type": "application/json"
        }
        # Use propagator to inject trace context into request headers
        inject(headers, setter=carrier_setter)
        
        logger.info(f"[{SERVICE_NAME}] Calling NodejsServer: {NODEJS_SERVER_URL}")
        logger.info(f"[{SERVICE_NAME}] Injected headers: {headers}")
        
        # Send HTTP request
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
        
        logger.info(f"[{SERVICE_NAME}] NodejsServer response: {result}")
        return result
        
    except requests.RequestException as e:
        logger.error(f"[{SERVICE_NAME}] Failed to call NodejsServer: {str(e)}")
        return {"error": str(e)}
