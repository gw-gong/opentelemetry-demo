package main

import (
	"io"
	"log"
	"net/http"
	"strings"
)

const (
	proxyPort      = ":3000"
	jaegerEndpoint = "http://10.251.179.31:4318"
)

func main() {
	// OTLP traces proxy
	http.HandleFunc("/proxy/v1/traces", proxyHandler)

	// Static file server (for hosting HTML)
	http.Handle("/", http.FileServer(http.Dir("../client")))

	log.Printf("[Proxy] Server starting on %s", proxyPort)
	log.Printf("[Proxy] Proxying OTLP requests to %s", jaegerEndpoint)
	log.Printf("[Proxy] Serving static files from ../client")
	log.Printf("[Proxy] Open http://localhost%s in your browser", proxyPort)

	if err := http.ListenAndServe(proxyPort, nil); err != nil {
		log.Fatalf("Failed to start proxy server: %v", err)
	}
}

// proxyHandler proxies OTLP requests to Jaeger and handles CORS
func proxyHandler(w http.ResponseWriter, r *http.Request) {
	// Get request origin
	origin := r.Header.Get("Origin")
	if origin == "" {
		origin = "null" // Handle file:// protocol
	}

	// Set CORS headers
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With, traceparent, tracestate")
	w.Header().Set("Access-Control-Allow-Credentials", "true")
	w.Header().Set("Access-Control-Max-Age", "86400")

	// Handle preflight request
	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// Build target URL, remove /proxy prefix
	path := strings.TrimPrefix(r.URL.Path, "/proxy")
	targetURL := jaegerEndpoint + path

	log.Printf("[Proxy] Forwarding %s %s -> %s", r.Method, r.URL.Path, targetURL)

	// Create proxy request
	proxyReq, err := http.NewRequest(r.Method, targetURL, r.Body)
	if err != nil {
		log.Printf("[Proxy] Error creating request: %v", err)
		http.Error(w, "Failed to create proxy request", http.StatusInternalServerError)
		return
	}

	// Copy request headers
	for key, values := range r.Header {
		for _, value := range values {
			proxyReq.Header.Add(key, value)
		}
	}

	// Send request to Jaeger
	client := &http.Client{}
	resp, err := client.Do(proxyReq)
	if err != nil {
		log.Printf("[Proxy] Error forwarding request: %v", err)
		http.Error(w, "Failed to forward request to Jaeger", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	// Copy response headers
	for key, values := range resp.Header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}

	// Ensure CORS headers are present
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Credentials", "true")

	// Set status code
	w.WriteHeader(resp.StatusCode)

	// Copy response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("[Proxy] Error reading response: %v", err)
		return
	}

	w.Write(body)

	log.Printf("[Proxy] Response: %d, body length: %d bytes", resp.StatusCode, len(body))
}
