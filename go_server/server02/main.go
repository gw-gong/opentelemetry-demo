// Go HTTP Server 02
// Manual instrumentation demo: Direct OpenTelemetry SDK calls for trace context propagation
// Note: In production, this can be encapsulated as middleware/interceptor; here we demonstrate raw SDK usage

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
	ServiceName        = "GoServer02"
	Port               = ":8004"
	Server03GRPCAddr   = "localhost:8005"
	JaegerGRPCEndpoint = "10.251.179.31:4317"
)

var tracer trace.Tracer

// ==================== HTTP Handler ====================

// RequestPayload defines the request body structure
type RequestPayload struct {
	Message     string `json:"message,omitempty"`
	FromService string `json:"from_service,omitempty"`
	Timestamp   string `json:"timestamp,omitempty"`
}

// ResponsePayload defines the response body structure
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

// callHandler handles HTTP requests from server01
func callHandler(w http.ResponseWriter, r *http.Request) {
	// ===== Extract trace context from request headers =====
	ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))

	// ===== Manually create span (service entry instrumentation) =====
	ctx, span := tracer.Start(ctx, fmt.Sprintf("%s_HandleRequest", ServiceName))
	defer span.End()

	// Parse request body
	var payload RequestPayload
	if r.Body != nil {
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &payload)
	}

	// Get trace info from current span
	spanCtx := span.SpanContext()
	traceID := spanCtx.TraceID().String()
	spanID := spanCtx.SpanID().String()

	log.Printf("[%s] Received request: %+v", ServiceName, payload)
	log.Printf("[%s] TraceID: %s, SpanID: %s", ServiceName, traceID, spanID)

	// ===== Call server03 (gRPC) =====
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

	// Set span success status
	span.SetStatus(codes.Ok, "success")

	writeJSONResponse(w, http.StatusOK, &ResponsePayload{
		Service:            ServiceName,
		TraceID:            traceID,
		SpanID:             spanID,
		Message:            fmt.Sprintf("Processing completed from %s", ServiceName),
		Received:           &payload,
		DownstreamResponse: downstreamResp,
		Timestamp:          time.Now().Format(time.RFC3339),
	})
}

// callServer03GRPC calls server03 via gRPC
func callServer03GRPC(ctx context.Context, payload *RequestPayload) (json.RawMessage, error) {
	log.Printf("[%s] Calling Server03 (gRPC): %s", ServiceName, Server03GRPCAddr)

	// Create gRPC connection
	conn, err := grpc.Dial(
		Server03GRPCAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Printf("[%s] Failed to create gRPC connection: %s", ServiceName, err.Error())
		return json.RawMessage(`{"error": "` + err.Error() + `"}`), nil
	}
	defer conn.Close()

	// Create gRPC client
	client := pb.NewTraceServiceClient(conn)

	// ===== Manually inject trace context into gRPC metadata =====
	// Key SDK call: otel.GetTextMapPropagator().Inject()
	// Inject trace info from current ctx into metadata for cross-service propagation
	md := metadata.MD{}
	otel.GetTextMapPropagator().Inject(ctx, MetadataCarrier(md))
	ctx = metadata.NewOutgoingContext(ctx, md)

	log.Printf("[%s] Manually injected trace into metadata: traceparent=%s", ServiceName, md.Get("traceparent"))

	// Build request
	req := &pb.ProcessRequest{
		Message:     payload.Message,
		FromService: ServiceName,
		Timestamp:   payload.Timestamp,
	}

	// Make gRPC call (trace context passed via metadata)
	resp, err := client.Process(ctx, req)
	if err != nil {
		log.Printf("[%s] Failed to call Server03: %s", ServiceName, err.Error())
		return json.RawMessage(`{"error": "` + err.Error() + `"}`), nil
	}

	// Build response
	respData := map[string]interface{}{
		"service":   resp.Service,
		"trace_id":  resp.TraceId,
		"span_id":   resp.SpanId,
		"message":   resp.Message,
		"timestamp": resp.Timestamp,
	}
	respJSON, _ := json.Marshal(respData)

	log.Printf("[%s] Server03 response: %s", ServiceName, string(respJSON))
	return respJSON, nil
}

// writeJSONResponse writes JSON response
func writeJSONResponse(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(data)
}

// corsMiddleware is the CORS middleware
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

	// Set up routes
	mux := http.NewServeMux()
	mux.HandleFunc("/api/call", callHandler)
	// Start service
	log.Printf("[%s] Service started at http://localhost%s", ServiceName, Port)
	log.Printf("[%s] API endpoint: POST http://localhost%s/api/call", ServiceName, Port)

	if err := http.ListenAndServe(Port, corsMiddleware(mux)); err != nil {
		log.Fatalf("Failed to start service: %v", err)
	}
}
