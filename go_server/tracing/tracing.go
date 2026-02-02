// Package tracing 提供 OpenTelemetry 手动初始化的共享实现
// 核心约束：禁用 OpenTelemetry 全局自动注册，仅手动插桩

package tracing

import (
	"context"
	"fmt"
	"log"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.21.0"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Config 包含初始化 Tracer 所需的配置
type Config struct {
	ServiceName        string
	JaegerGRPCEndpoint string
}

// InitResult 包含初始化结果
type InitResult struct {
	TracerProvider *sdktrace.TracerProvider
	Tracer         trace.Tracer
}

// InitTracer 手动初始化 OpenTelemetry Tracer
func InitTracer(ctx context.Context, cfg Config) (*InitResult, error) {
	// ===== 创建 gRPC 连接到 Jaeger Collector =====
	conn, err := grpc.Dial(
		cfg.JaegerGRPCEndpoint,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create gRPC connection: %w", err)
	}

	// ===== 创建 OTLP gRPC Exporter =====
	exporter, err := otlptracegrpc.New(ctx, otlptracegrpc.WithGRPCConn(conn))
	if err != nil {
		return nil, fmt.Errorf("failed to create exporter: %w", err)
	}

	// ===== 创建 Resource =====
	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(cfg.ServiceName),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	// ===== 创建 TracerProvider =====
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
		// 采样率设置为 100%（AlwaysSample）
		// 无论测试环境还是生产环境都确保每条 trace 完整记录，便于问题排查和全链路分析
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
	)

	// ===== 设置全局 TracerProvider =====
	otel.SetTracerProvider(tp)

	// ===== 设置全局 Propagator（W3C TraceContext + Baggage） =====
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	// ===== 获取 Tracer 实例 =====
	tracer := tp.Tracer(cfg.ServiceName)

	log.Printf("[OpenTelemetry] 手动初始化完成，服务名: %s", cfg.ServiceName)

	return &InitResult{
		TracerProvider: tp,
		Tracer:         tracer,
	}, nil
}
