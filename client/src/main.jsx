import React from 'react';
import ReactDOM from 'react-dom/client';
import App from './App';
import './App.css';

// 导入 OpenTelemetry 初始化模块（确保在应用启动前完成初始化）
import './tracing';

ReactDOM.createRoot(document.getElementById('root')).render(
    <React.StrictMode>
        <App />
    </React.StrictMode>
);
