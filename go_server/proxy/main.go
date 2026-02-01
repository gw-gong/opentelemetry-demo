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
	// OTLP traces 代理
	http.HandleFunc("/proxy/v1/traces", proxyHandler)

	// 静态文件服务（用于托管 HTML）
	http.Handle("/", http.FileServer(http.Dir("../client")))

	log.Printf("[Proxy] Server starting on %s", proxyPort)
	log.Printf("[Proxy] Proxying OTLP requests to %s", jaegerEndpoint)
	log.Printf("[Proxy] Serving static files from ../client")
	log.Printf("[Proxy] Open http://localhost%s in your browser", proxyPort)

	if err := http.ListenAndServe(proxyPort, nil); err != nil {
		log.Fatalf("Failed to start proxy server: %v", err)
	}
}

// proxyHandler 代理 OTLP 请求到 Jaeger，并处理 CORS
func proxyHandler(w http.ResponseWriter, r *http.Request) {
	// 获取请求来源
	origin := r.Header.Get("Origin")
	if origin == "" {
		origin = "null" // 处理 file:// 协议
	}

	// 设置 CORS 头
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With, traceparent, tracestate")
	w.Header().Set("Access-Control-Allow-Credentials", "true")
	w.Header().Set("Access-Control-Max-Age", "86400")

	// 处理预检请求
	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// 构建目标 URL，去掉 /proxy 前缀
	path := strings.TrimPrefix(r.URL.Path, "/proxy")
	targetURL := jaegerEndpoint + path

	log.Printf("[Proxy] Forwarding %s %s -> %s", r.Method, r.URL.Path, targetURL)

	// 创建代理请求
	proxyReq, err := http.NewRequest(r.Method, targetURL, r.Body)
	if err != nil {
		log.Printf("[Proxy] Error creating request: %v", err)
		http.Error(w, "Failed to create proxy request", http.StatusInternalServerError)
		return
	}

	// 复制请求头
	for key, values := range r.Header {
		for _, value := range values {
			proxyReq.Header.Add(key, value)
		}
	}

	// 发送请求到 Jaeger
	client := &http.Client{}
	resp, err := client.Do(proxyReq)
	if err != nil {
		log.Printf("[Proxy] Error forwarding request: %v", err)
		http.Error(w, "Failed to forward request to Jaeger", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	// 复制响应头
	for key, values := range resp.Header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}

	// 确保 CORS 头存在
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Credentials", "true")

	// 设置状态码
	w.WriteHeader(resp.StatusCode)

	// 复制响应体
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("[Proxy] Error reading response: %v", err)
		return
	}

	w.Write(body)

	log.Printf("[Proxy] Response: %d, body length: %d bytes", resp.StatusCode, len(body))
}
