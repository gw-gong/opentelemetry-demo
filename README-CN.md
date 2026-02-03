# OpenTelemetry 多服务多语言链路追踪演示

基于 OpenTelemetry **纯手动插桩**的多服务多语言（React/Python/Node.js/Go）链路追踪演示项目。

## 核心特性

- **纯手动插桩**：禁用全局自动注册/自动插桩模式，仅在服务入口手动创建 span
- **跨语言支持**：覆盖前端 React、Python Django、Node.js Express、Go 四种语言/框架
- **跨协议调用**：支持 HTTP 和 gRPC 协议的链路追踪
- **SDK 自动传上下文**：服务间调用通过 OpenTelemetry SDK 自动传递 trace/span 上下文（无需手动处理 header/metadata）
- **无全局性能损耗**：避免全局埋点带来的无差别性能消耗，手动插桩仅针对核心入口/调用链路
- **100% 采样率**：所有服务均配置 100% 采样，确保每条 trace 都被完整记录，便于问题排查和链路分析

## 完整调用链路

```
client (React前端)
    ↓ HTTP
python_server (Django HTTP服务)
    ↓ HTTP
nodejs_server (Node.js Express HTTP服务)
    ↓ HTTP
go_server/server01 (Go HTTP服务)
    ↓ HTTP
go_server/server02 (Go HTTP服务)
    ↓ gRPC
go_server/server03 (Go gRPC服务)
```

## 服务端口总览

| 服务名称           | 语言/框架       | 协议 | 端口 | 地址                  |
| ------------------ | --------------- | ---- | ---- | --------------------- |
| client             | React           | HTTP | 8000 | http://localhost:8000 |
| proxy              | Go/net/http     | HTTP | 3000 | http://localhost:3000 |
| python_server      | Python/Django   | HTTP | 8001 | http://localhost:8001 |
| nodejs_server      | Node.js/Express | HTTP | 8002 | http://localhost:8002 |
| go_server/server01 | Go/net/http     | HTTP | 8003 | http://localhost:8003 |
| go_server/server02 | Go/net/http     | HTTP | 8004 | http://localhost:8004 |
| go_server/server03 | Go/gRPC         | gRPC | 8005 | localhost:8005        |

## 目录结构

```
opentelemetry-demo/
├── README-CN.md              # 本文件 - 项目总览导航（中文版）
├── client/                   # React 前端
│   ├── index.html           # 主页面（CDN引入React/OpenTelemetry）
│   └── README.md            # 前端说明文档
├── python_server/           # Python Django HTTP 服务
│   ├── manage.py
│   ├── settings.py
│   ├── urls.py
│   ├── views.py
│   ├── requirements.txt
│   └── README.md
├── nodejs_server/           # Node.js Express HTTP 服务
│   ├── server.js
│   ├── package.json
│   └── README.md
└── go_server/               # Go 多服务
    ├── proxy/               # OTLP 代理服务（给 client 前端使用）
    │   └── main.go
    ├── server01/            # Go HTTP 服务
    │   ├── main.go
    │   └── README.md
    ├── server02/            # Go HTTP 服务
    │   ├── main.go
    │   └── README.md
    └── server03/            # Go gRPC 服务
        ├── main.go
        ├── proto/           # Protocol Buffer 定义
        └── README.md
```

## 快速启动

### 前置条件

- 安装 Python 3.8+
- 安装 Node.js 16+
- 安装 Go 1.20+
- Jaeger 服务已启动（或使用配置的远程地址）

### 启动顺序（按链路逆序启动，确保下游服务就绪）

**1. 启动 Go gRPC 服务 (server03)**

```bash
cd go_server/server03
go run main.go
# 服务启动在 localhost:8005 (gRPC)
```

**2. 启动 Go HTTP 服务 (server02)**

```bash
cd go_server/server02
go run main.go
# 服务启动在 http://localhost:8004
```

**3. 启动 Go HTTP 服务 (server01)**

```bash
cd go_server/server01
go run main.go
# 服务启动在 http://localhost:8003
```

**4. 启动 Node.js 服务**

```bash
cd nodejs_server
npm install
npm start
# 服务启动在 http://localhost:8002
```

**5. 启动 Python Django 服务**

```bash
cd python_server
python -m venv venv
source venv/bin/activate
pip install -r requirements.txt
python manage.py runserver 8001
# 服务启动在 http://localhost:8001
```

**6. 启动 OTLP 代理服务（给 client 前端使用）**

```bash
cd go_server/proxy
go run main.go
# 服务启动在 http://localhost:3000
# 代理服务会将前端的 OTLP 请求转发到 Jaeger，并处理 CORS
# 同时托管 client 静态文件，可直接访问 http://localhost:3000 使用前端
```

**7. 启动前端页面（可选，使用 proxy 时可跳过）**

```bash
cd client
npm install  # 已完成
npm run dev  # 已运行，访问 http://localhost:8000/
```

**8. 触发链路**

打开浏览器访问  http://localhost:8000，点击页面上的按钮触发完整链路调用。

## Jaeger 接入说明

本项目配置的 Jaeger Collector 地址：

- **gRPC 端点**: `10.251.179.31:4317` 测试使用
- **HTTP 端点**: `10.251.179.31:4318` 测试使用

各服务使用 OTLP 协议将 trace 数据发送到 Jaeger：

- Go 服务使用 gRPC 端点
- Python/Node.js 服务使用 HTTP 端点
- 前端通过 proxy 代理服务发送（解决浏览器 CORS 限制，由端点提供方解决，可以直接忽略）
- **强烈建议**服务端搭建一个sidecar，Jaeger Agent。

查看链路追踪：访问 Jaeger UI 搜索对应服务名即可查看完整链路。

## 各目录详细说明

- [client/README-CN.md](./client/README-CN.md) - React 前端手动插桩说明
- [python_server/README-CN.md](./python_server/README-CN.md) - Django 服务手动插桩说明
- [nodejs_server/README-CN.md](./nodejs_server/README-CN.md) - Node.js 服务手动插桩说明
- [go_server/server01/README-CN.md](./go_server/server01/README-CN.md) - Go HTTP 服务01说明
- [go_server/server02/README-CN.md](./go_server/server02/README-CN.md) - Go HTTP 服务02说明
- [go_server/server03/README-CN.md](./go_server/server03/README-CN.md) - Go gRPC 服务说明

## 预览

![preview_client](./img/preview_client.png)
![preview_jaeger](./img/preview_jaeger.png)
