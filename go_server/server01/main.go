// Go HTTP Server 01
// Core constraint: Disable OpenTelemetry global auto-registration, use manual instrumentation only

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

// Service configuration
const (
	ServiceName        = "GoServer01"
	Port               = ":8003"
	Server02URL        = "http://localhost:8004/api/call"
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

// callHandler handles HTTP requests from nodejs_server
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

	// ===== Call server02 =====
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

// callServer02 calls server02
func callServer02(ctx context.Context, payload *RequestPayload) (json.RawMessage, error) {
	// Build request body
	reqBody := map[string]interface{}{
		"message":      payload.Message,
		"from_service": ServiceName,
		"timestamp":    payload.Timestamp,
	}
	jsonBody, _ := json.Marshal(reqBody)

	// Create HTTP request
	req, err := http.NewRequestWithContext(ctx, "POST", Server02URL, bytes.NewBuffer(jsonBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	// ===== Inject trace context into request headers =====
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))

	log.Printf("[%s] Calling Server02: %s", ServiceName, Server02URL)
	log.Printf("[%s] Injected headers: traceparent=%s", ServiceName, req.Header.Get("traceparent"))

	// Send request
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[%s] Failed to call Server02: %s", ServiceName, err.Error())
		return json.RawMessage(`{"error": "` + err.Error() + `"}`), nil
	}
	defer resp.Body.Close()

	// Read response
	respBody, _ := io.ReadAll(resp.Body)

	log.Printf("[%s] Server02 response: %s", ServiceName, string(respBody))
	return respBody, nil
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
	defer func() {
		if err := result.TracerProvider.Shutdown(ctx); err != nil {
			log.Printf("Failed to shutdown TracerProvider: %v", err)
		}
	}()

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
