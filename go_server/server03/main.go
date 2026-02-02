// Go gRPC 服务03（链路终点）
// 手动插桩演示：直接调用 OpenTelemetry SDK 进行 trace 上下文传播
// 注意：生产环境可封装为中间件/拦截器，这里为演示 SDK 使用不做封装

package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	pb "go_server/server03/proto"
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
	ServiceName        = "GoServer03"
	Port               = ":8005"
	JaegerGRPCEndpoint = "10.251.179.31:4317"
)

var tracer trace.Tracer

// ==================== gRPC 服务实现 ====================

// traceServer 实现 TraceServiceServer 接口
type traceServer struct {
	pb.UnimplementedTraceServiceServer
}

// Process 处理来自 server02 的 gRPC 请求
func (s *traceServer) Process(ctx context.Context, req *pb.ProcessRequest) (*pb.ProcessResponse, error) {
	// ===== 手动从 gRPC metadata 中提取 trace 上下文 =====
	// 关键 SDK 调用：otel.GetTextMapPropagator().Extract()
	// 从 metadata 中提取 trace 信息，注入到 ctx，实现跨服务链路关联
	md, ok := metadata.FromIncomingContext(ctx)
	if ok {
		ctx = otel.GetTextMapPropagator().Extract(ctx, MetadataCarrier(md))
		log.Printf("[%s] 手动提取 trace 从 metadata: traceparent=%s", ServiceName, md.Get("traceparent"))
	}

	// ===== 手动创建业务 span =====
	ctx, span := tracer.Start(ctx, fmt.Sprintf("%s_Process", ServiceName))
	defer span.End()

	// 获取当前 span 的 trace 信息
	spanCtx := span.SpanContext()
	traceID := spanCtx.TraceID().String()
	spanID := spanCtx.SpanID().String()

	log.Printf("[%s] 收到 gRPC 请求: message=%s, from_service=%s", ServiceName, req.Message, req.FromService)
	log.Printf("[%s] TraceID: %s, SpanID: %s", ServiceName, traceID, spanID)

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
func processBusinessLogic(_ context.Context, req *pb.ProcessRequest) string {
	// 模拟一些处理时间
	time.Sleep(10 * time.Millisecond)

	return fmt.Sprintf("已处理来自 %s 的消息: %s", req.FromService, req.Message)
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

	// 创建 TCP 监听器
	lis, err := net.Listen("tcp", Port)
	if err != nil {
		log.Fatalf("监听端口失败: %v", err)
	}

	// 创建 gRPC 服务器（不使用拦截器，在业务代码中手动处理 trace）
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
