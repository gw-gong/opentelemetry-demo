// Go gRPC 服务03（链路终点）
// 核心约束：禁用 OpenTelemetry 全局自动注册，仅手动插桩

package main

import (
	"context"
	"fmt"
	"log"
	"net"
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

	pb "go_server/server03/proto"
)

// 服务配置
const (
	ServiceName        = "GoServer03"
	Port               = ":8005"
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

// ==================== gRPC 服务实现 ====================

// traceServer 实现 TraceServiceServer 接口
type traceServer struct {
	pb.UnimplementedTraceServiceServer
}

// MetadataCarrier 用于 trace 上下文提取的 carrier
type MetadataCarrier map[string]string

func (m MetadataCarrier) Get(key string) string {
	return m[key]
}

func (m MetadataCarrier) Set(key, value string) {
	m[key] = value
}

func (m MetadataCarrier) Keys() []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// Process 处理来自 server02 的 gRPC 请求
func (s *traceServer) Process(ctx context.Context, req *pb.ProcessRequest) (*pb.ProcessResponse, error) {
	// ===== 从请求参数中提取 trace 上下文 =====
	carrier := MetadataCarrier{
		"traceparent": req.Traceparent,
		"tracestate":  req.Tracestate,
	}
	ctx = otel.GetTextMapPropagator().Extract(ctx, carrier)

	// ===== 手动创建 span（服务入口插桩） =====
	ctx, span := tracer.Start(ctx, fmt.Sprintf("%s_Process", ServiceName),
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(
			attribute.String("rpc.system", "grpc"),
			attribute.String("rpc.service", "TraceService"),
			attribute.String("rpc.method", "Process"),
			attribute.String("component", "grpc-server"),
			attribute.String("request.from_service", req.FromService),
			attribute.String("request.message", req.Message),
		),
	)
	defer span.End()

	// 获取当前 span 的 trace 信息
	spanCtx := span.SpanContext()
	traceID := spanCtx.TraceID().String()
	spanID := spanCtx.SpanID().String()

	log.Printf("[%s] 收到 gRPC 请求: message=%s, from_service=%s", ServiceName, req.Message, req.FromService)
	log.Printf("[%s] TraceID: %s, SpanID: %s", ServiceName, traceID, spanID)
	log.Printf("[%s] 收到 traceparent: %s", ServiceName, req.Traceparent)

	// ===== 模拟业务处理 =====
	processResult := processBusinessLogic(ctx, req)

	// 设置 span 成功状态
	span.SetStatus(codes.Ok, "success")

	log.Printf("[%s] 处理完成，返回响应", ServiceName)

	return &pb.ProcessResponse{
		Service:   ServiceName,
		TraceId:   traceID,
		SpanId:    spanID,
		Message:   fmt.Sprintf("处理完成 from %s: %s", ServiceName, processResult),
		Timestamp: time.Now().Format(time.RFC3339),
	}, nil
}

// processBusinessLogic 模拟业务处理逻辑
func processBusinessLogic(ctx context.Context, req *pb.ProcessRequest) string {
	// ===== 手动创建 span（业务处理插桩） =====
	_, span := tracer.Start(ctx, fmt.Sprintf("%s_BusinessLogic", ServiceName),
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String("business.operation", "process_request"),
		),
	)
	defer span.End()

	// 模拟一些处理时间
	time.Sleep(10 * time.Millisecond)

	// 设置 span 成功状态
	span.SetStatus(codes.Ok, "success")

	return fmt.Sprintf("已处理来自 %s 的消息: %s", req.FromService, req.Message)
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

	// 创建 TCP 监听器
	lis, err := net.Listen("tcp", Port)
	if err != nil {
		log.Fatalf("监听端口失败: %v", err)
	}

	// 创建 gRPC 服务器
	grpcServer := grpc.NewServer()

	// 注册服务
	pb.RegisterTraceServiceServer(grpcServer, &traceServer{})

	log.Printf("[%s] gRPC 服务启动在 localhost%s", ServiceName, Port)
	log.Printf("[%s] gRPC 方法: TraceService.Process", ServiceName)

	// 启动服务
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("gRPC 服务启动失败: %v", err)
	}
}
