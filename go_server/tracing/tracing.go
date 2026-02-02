// Package tracing provides shared implementation for OpenTelemetry manual initialization
// Core constraint: Disable OpenTelemetry global auto-registration, use manual instrumentation only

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

// Config contains the configuration required to initialize Tracer
type Config struct {
	ServiceName        string
	JaegerGRPCEndpoint string
}

// InitResult contains the initialization result
type InitResult struct {
	TracerProvider *sdktrace.TracerProvider
	Tracer         trace.Tracer
}

// InitTracer manually initializes OpenTelemetry Tracer
func InitTracer(ctx context.Context, cfg Config) (*InitResult, error) {
	// ===== Create gRPC connection to Jaeger Collector =====
	conn, err := grpc.Dial(
		cfg.JaegerGRPCEndpoint,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create gRPC connection: %w", err)
	}

	// ===== Create OTLP gRPC Exporter =====
	exporter, err := otlptracegrpc.New(ctx, otlptracegrpc.WithGRPCConn(conn))
	if err != nil {
		return nil, fmt.Errorf("failed to create exporter: %w", err)
	}

	// ===== Create Resource =====
	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(cfg.ServiceName),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	// ===== Create TracerProvider =====
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
		// Set sampling rate to 100% (AlwaysSample)
		// Ensures complete trace recording in both test and production environments for troubleshooting and full-chain analysis
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
	)

	// ===== Set global TracerProvider =====
	otel.SetTracerProvider(tp)

	// ===== Set global Propagator (W3C TraceContext + Baggage) =====
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	// ===== Get Tracer instance =====
	tracer := tp.Tracer(cfg.ServiceName)

	log.Printf("[OpenTelemetry] Manual initialization completed, service name: %s", cfg.ServiceName)

	return &InitResult{
		TracerProvider: tp,
		Tracer:         tracer,
	}, nil
}
