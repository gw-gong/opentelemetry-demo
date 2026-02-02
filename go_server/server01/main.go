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
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"go_server/tracing"
)

// 服务配置
const (
	ServiceName        = "GoServer01"
	Port               = ":8003"
	Server02URL        = "http://localhost:8004/api/call"
	JaegerGRPCEndpoint = "10.251.179.31:4317"
)

var tracer trace.Tracer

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
	ctx, span := tracer.Start(ctx, fmt.Sprintf("%s_HandleRequest", ServiceName))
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
		writeJSONResponse(w, http.StatusInternalServerError, &ResponsePayload{
			Service:   ServiceName,
			Error:     err.Error(),
			Timestamp: time.Now().Format(time.RFC3339),
		})
		return
	}

	// 设置 span 成功状态
	span.SetStatus(codes.Ok, "success")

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
		return json.RawMessage(`{"error": "` + err.Error() + `"}`), nil
	}
	defer resp.Body.Close()

	// 读取响应
	respBody, _ := io.ReadAll(resp.Body)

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
	result, err := tracing.InitTracer(ctx, tracing.Config{
		ServiceName:        ServiceName,
		JaegerGRPCEndpoint: JaegerGRPCEndpoint,
	})
	if err != nil {
		log.Fatalf("初始化 Tracer 失败: %v", err)
	}
	tracer = result.Tracer
	defer func() {
		if err := result.TracerProvider.Shutdown(ctx); err != nil {
			log.Printf("关闭 TracerProvider 失败: %v", err)
		}
	}()

	// 设置路由
	mux := http.NewServeMux()
	mux.HandleFunc("/api/call", callHandler)
	// 启动服务
	log.Printf("[%s] 服务启动在 http://localhost%s", ServiceName, Port)
	log.Printf("[%s] API 接口: POST http://localhost%s/api/call", ServiceName, Port)

	if err := http.ListenAndServe(Port, corsMiddleware(mux)); err != nil {
		log.Fatalf("服务启动失败: %v", err)
	}
}
