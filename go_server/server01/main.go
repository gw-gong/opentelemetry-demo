// Go HTTP 服务01
// 核心约束：禁用 OpenTelemetry 全局自动注册，仅手动插桩

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.21.0"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// 服务配置
const (
	ServiceName      = "GoServer01"
	Port             = ":8003"
	Server02URL      = "http://localhost:8004/api/call"
	JaegerGRPCEndpoint = "10.251.179.31:4317"
)

var tracer trace.Tracer

// ==================== OpenTelemetry 手动初始化 ====================

func initTracer(ctx context.Context) (*sdktrace.TracerProvider, error) {
	// ===== 手动创建 gRPC 连接到 Jaeger Collector =====
	conn, err := grpc.Dial(
		JaegerGRPCEndpoint,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create gRPC connection: %w", err)
	}

	// ===== 手动创建 OTLP gRPC Exporter =====
	exporter, err := otlptracegrpc.New(ctx, otlptracegrpc.WithGRPCConn(conn))
	if err != nil {
		return nil, fmt.Errorf("failed to create exporter: %w", err)
	}

	// ===== 手动创建 Resource =====
	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(ServiceName),
			semconv.ServiceVersion("1.0.0"),
			attribute.String("deployment.environment", "demo"),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	// ===== 手动创建 TracerProvider =====
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
	)

	// ===== 手动设置全局 TracerProvider =====
	otel.SetTracerProvider(tp)

	// ===== 手动设置全局 Propagator（W3C TraceContext + Baggage） =====
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	// ===== 手动获取 Tracer 实例 =====
	tracer = tp.Tracer(ServiceName)

	log.Printf("[OpenTelemetry] 手动初始化完成，服务名: %s", ServiceName)
	return tp, nil
}

// ==================== HTTP Handler ====================

// RequestPayload 请求体结构
type RequestPayload struct {
	Message     string `json:"message,omitempty"`
	FromService string `json:"from_service,omitempty"`
	Timestamp   string `json:"timestamp,omitempty"`
}

// ResponsePayload 响应体结构
type ResponsePayload struct {
	Service            string          `json:"service"`
	TraceID            string          `json:"trace_id"`
	SpanID             string          `json:"span_id"`
	Message            string          `json:"message"`
	Received           *RequestPayload `json:"received,omitempty"`
	DownstreamResponse json.RawMessage `json:"downstream_response,omitempty"`
	Timestamp          string          `json:"timestamp"`
	Error              string          `json:"error,omitempty"`
}

// callHandler 处理来自 nodejs_server 的 HTTP 请求
func callHandler(w http.ResponseWriter, r *http.Request) {
	// ===== 从请求头中提取 trace 上下文 =====
	ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))

	// ===== 手动创建 span（服务入口插桩） =====
	ctx, span := tracer.Start(ctx, fmt.Sprintf("%s_HandleRequest", ServiceName),
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(
			semconv.HTTPMethod(r.Method),
			semconv.HTTPURL(r.URL.String()),
			semconv.HTTPScheme(r.URL.Scheme),
			attribute.String("component", "net/http"),
		),
	)
	defer span.End()

	// 解析请求体
	var payload RequestPayload
	if r.Body != nil {
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &payload)
	}

	// 获取当前 span 的 trace 信息
	spanCtx := span.SpanContext()
	traceID := spanCtx.TraceID().String()
	spanID := spanCtx.SpanID().String()

	log.Printf("[%s] 收到请求: %+v", ServiceName, payload)
	log.Printf("[%s] TraceID: %s, SpanID: %s", ServiceName, traceID, spanID)

	// ===== 调用 server02 =====
	downstreamResp, err := callServer02(ctx, &payload)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		writeJSONResponse(w, http.StatusInternalServerError, &ResponsePayload{
			Service:   ServiceName,
			Error:     err.Error(),
			Timestamp: time.Now().Format(time.RFC3339),
		})
		return
	}

	// 设置 span 成功状态
	span.SetStatus(codes.Ok, "success")
	span.SetAttributes(semconv.HTTPStatusCode(200))

	writeJSONResponse(w, http.StatusOK, &ResponsePayload{
		Service:            ServiceName,
		TraceID:            traceID,
		SpanID:             spanID,
		Message:            fmt.Sprintf("处理完成 from %s", ServiceName),
		Received:           &payload,
		DownstreamResponse: downstreamResp,
		Timestamp:          time.Now().Format(time.RFC3339),
	})
}

// callServer02 调用 server02
func callServer02(ctx context.Context, payload *RequestPayload) (json.RawMessage, error) {
	// ===== 手动创建 span（HTTP 调用插桩） =====
	ctx, span := tracer.Start(ctx, fmt.Sprintf("%s_CallServer02", ServiceName),
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			semconv.HTTPMethod("POST"),
			semconv.HTTPURL(Server02URL),
			attribute.String("peer.service", "GoServer02"),
		),
	)
	defer span.End()

	// 构建请求体
	reqBody := map[string]interface{}{
		"message":      payload.Message,
		"from_service": ServiceName,
		"timestamp":    payload.Timestamp,
	}
	jsonBody, _ := json.Marshal(reqBody)

	// 创建 HTTP 请求
	req, err := http.NewRequestWithContext(ctx, "POST", Server02URL, bytes.NewBuffer(jsonBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	// ===== 注入 trace 上下文到请求头 =====
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))

	log.Printf("[%s] 调用 Server02: %s", ServiceName, Server02URL)
	log.Printf("[%s] 注入 headers: traceparent=%s", ServiceName, req.Header.Get("traceparent"))

	// 发起请求
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[%s] 调用 Server02 失败: %s", ServiceName, err.Error())
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return json.RawMessage(`{"error": "` + err.Error() + `"}`), nil
	}
	defer resp.Body.Close()

	// 读取响应
	respBody, _ := io.ReadAll(resp.Body)

	// 设置 span 成功状态
	span.SetStatus(codes.Ok, "success")
	span.SetAttributes(semconv.HTTPStatusCode(resp.StatusCode))

	log.Printf("[%s] Server02 响应: %s", ServiceName, string(respBody))
	return respBody, nil
}

// writeJSONResponse 写入 JSON 响应
func writeJSONResponse(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(data)
}

// corsMiddleware CORS 中间件
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, traceparent, tracestate")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func main() {
	ctx := context.Background()

	// 初始化 OpenTelemetry
	tp, err := initTracer(ctx)
	if err != nil {
		log.Fatalf("初始化 Tracer 失败: %v", err)
	}
	defer func() {
		if err := tp.Shutdown(ctx); err != nil {
			log.Printf("关闭 TracerProvider 失败: %v", err)
		}
	}()

	// 设置路由
	mux := http.NewServeMux()
	mux.HandleFunc("/api/call", callHandler)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"service": ServiceName,
		})
	})

	// 启动服务
	log.Printf("[%s] 服务启动在 http://localhost%s", ServiceName, Port)
	log.Printf("[%s] API 接口: POST http://localhost%s/api/call", ServiceName, Port)

	if err := http.ListenAndServe(Port, corsMiddleware(mux)); err != nil {
		log.Fatalf("服务启动失败: %v", err)
	}
}
