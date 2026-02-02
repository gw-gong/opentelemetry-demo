// Go HTTP 服务02
// 手动插桩演示：直接调用 OpenTelemetry SDK 进行 trace 上下文传播
// 注意：生产环境可封装为中间件/拦截器，这里为演示 SDK 使用不做封装

package main

import (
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
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	pb "go_server/server02/proto"
	"go_server/tracing"
)

// ==================== Trace 传播辅助类型 ====================

// MetadataCarrier 实现 TextMapCarrier 接口，用于 gRPC metadata 的 trace 传播
// 生产环境可封装为公共库，这里为演示 SDK 使用直接定义
type MetadataCarrier metadata.MD

func (m MetadataCarrier) Get(key string) string {
	vals := metadata.MD(m).Get(key)
	if len(vals) > 0 {
		return vals[0]
	}
	return ""
}

func (m MetadataCarrier) Set(key, value string) {
	metadata.MD(m).Set(key, value)
}

func (m MetadataCarrier) Keys() []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// 服务配置
const (
	ServiceName        = "GoServer02"
	Port               = ":8004"
	Server03GRPCAddr   = "localhost:8005"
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

// callHandler 处理来自 server01 的 HTTP 请求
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

	// ===== 调用 server03 (gRPC) =====
	downstreamResp, err := callServer03GRPC(ctx, &payload)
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

// callServer03GRPC 通过 gRPC 调用 server03
func callServer03GRPC(ctx context.Context, payload *RequestPayload) (json.RawMessage, error) {
	log.Printf("[%s] 调用 Server03 (gRPC): %s", ServiceName, Server03GRPCAddr)

	// 创建 gRPC 连接
	conn, err := grpc.Dial(
		Server03GRPCAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Printf("[%s] 创建 gRPC 连接失败: %s", ServiceName, err.Error())
		return json.RawMessage(`{"error": "` + err.Error() + `"}`), nil
	}
	defer conn.Close()

	// 创建 gRPC 客户端
	client := pb.NewTraceServiceClient(conn)

	// ===== 手动注入 trace 上下文到 gRPC metadata =====
	// 关键 SDK 调用：otel.GetTextMapPropagator().Inject()
	// 将当前 ctx 中的 trace 信息注入到 metadata，实现跨服务传播
	md := metadata.MD{}
	otel.GetTextMapPropagator().Inject(ctx, MetadataCarrier(md))
	ctx = metadata.NewOutgoingContext(ctx, md)

	log.Printf("[%s] 手动注入 trace 到 metadata: traceparent=%s", ServiceName, md.Get("traceparent"))

	// 构建请求
	req := &pb.ProcessRequest{
		Message:     payload.Message,
		FromService: ServiceName,
		Timestamp:   payload.Timestamp,
	}

	// 发起 gRPC 调用（trace 上下文通过 metadata 传递）
	resp, err := client.Process(ctx, req)
	if err != nil {
		log.Printf("[%s] 调用 Server03 失败: %s", ServiceName, err.Error())
		return json.RawMessage(`{"error": "` + err.Error() + `"}`), nil
	}

	// 构建响应
	respData := map[string]interface{}{
		"service":   resp.Service,
		"trace_id":  resp.TraceId,
		"span_id":   resp.SpanId,
		"message":   resp.Message,
		"timestamp": resp.Timestamp,
	}
	respJSON, _ := json.Marshal(respData)

	log.Printf("[%s] Server03 响应: %s", ServiceName, string(respJSON))
	return respJSON, nil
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
	defer result.TracerProvider.Shutdown(ctx)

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
