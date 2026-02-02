// Go gRPC Server 03 (End of trace chain)
// Manual instrumentation demo: Direct OpenTelemetry SDK calls for trace context propagation
// Note: In production, this can be encapsulated as middleware/interceptor; here we demonstrate raw SDK usage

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

// ==================== Trace Propagation Helper Types ====================

// MetadataCarrier implements TextMapCarrier interface for gRPC metadata trace propagation
// In production, this can be encapsulated as a common library; here we define it directly for SDK demonstration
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

// Service configuration
const (
	ServiceName        = "GoServer03"
	Port               = ":8005"
	JaegerGRPCEndpoint = "10.251.179.31:4317"
)

var tracer trace.Tracer

// ==================== gRPC Service Implementation ====================

// traceServer implements the TraceServiceServer interface
type traceServer struct {
	pb.UnimplementedTraceServiceServer
}

// Process handles gRPC requests from server02
func (s *traceServer) Process(ctx context.Context, req *pb.ProcessRequest) (*pb.ProcessResponse, error) {
	// ===== Manually extract trace context from gRPC metadata =====
	// Key SDK call: otel.GetTextMapPropagator().Extract()
	// Extract trace info from metadata and inject into ctx for cross-service trace correlation
	md, ok := metadata.FromIncomingContext(ctx)
	if ok {
		ctx = otel.GetTextMapPropagator().Extract(ctx, MetadataCarrier(md))
		log.Printf("[%s] Manually extracted trace from metadata: traceparent=%s", ServiceName, md.Get("traceparent"))
	}

	// ===== Manually create business span =====
	ctx, span := tracer.Start(ctx, fmt.Sprintf("%s_Process", ServiceName))
	defer span.End()

	// Get trace info from current span
	spanCtx := span.SpanContext()
	traceID := spanCtx.TraceID().String()
	spanID := spanCtx.SpanID().String()

	log.Printf("[%s] Received gRPC request: message=%s, from_service=%s", ServiceName, req.Message, req.FromService)
	log.Printf("[%s] TraceID: %s, SpanID: %s", ServiceName, traceID, spanID)

	// ===== Simulate business processing =====
	processResult := processBusinessLogic(ctx, req)

	// Set span success status
	span.SetStatus(codes.Ok, "success")

	log.Printf("[%s] Processing completed, returning response", ServiceName)

	return &pb.ProcessResponse{
		Service:   ServiceName,
		TraceId:   traceID,
		SpanId:    spanID,
		Message:   fmt.Sprintf("Processing completed from %s: %s", ServiceName, processResult),
		Timestamp: time.Now().Format(time.RFC3339),
	}, nil
}

// processBusinessLogic simulates business processing logic
func processBusinessLogic(_ context.Context, req *pb.ProcessRequest) string {
	// Simulate some processing time
	time.Sleep(10 * time.Millisecond)

	return fmt.Sprintf("Processed message from %s: %s", req.FromService, req.Message)
}

func main() {
	ctx := context.Background()

	// Initialize OpenTelemetry
	result, err := tracing.InitTracer(ctx, tracing.Config{
		ServiceName:        ServiceName,
		JaegerGRPCEndpoint: JaegerGRPCEndpoint,
	})
	if err != nil {
		log.Fatalf("Failed to initialize Tracer: %v", err)
	}
	tracer = result.Tracer
	defer result.TracerProvider.Shutdown(ctx)

	// Create TCP listener
	lis, err := net.Listen("tcp", Port)
	if err != nil {
		log.Fatalf("Failed to listen on port: %v", err)
	}

	// Create gRPC server (no interceptor, manually handle trace in business code)
	grpcServer := grpc.NewServer()

	// Register service
	pb.RegisterTraceServiceServer(grpcServer, &traceServer{})

	log.Printf("[%s] gRPC service started at localhost%s", ServiceName, Port)
	log.Printf("[%s] gRPC method: TraceService.Process", ServiceName)

	// Start service
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("Failed to start gRPC service: %v", err)
	}
}
