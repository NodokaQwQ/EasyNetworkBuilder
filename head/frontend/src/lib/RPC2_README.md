# RPC2 客户端使用指南

`RPC2Client` 通过 WebSocket 或 HTTP POST 调用 Head 的 `/api/rpc2` JSON-RPC 2.0 接口，提供连接管理、超时、批量调用和 React Hooks。

## 选择调用方式

- 查询类请求可使用 `call()`，优先走已连接的 WebSocket，失败时尝试 HTTP。
- 部署、删除、执行命令等变更请求使用 `callViaHTTP()` 或专用单次 HTTP 接口，避免传输回退重复执行。
- `callViaWebSocket()` 指定 WebSocket，`batchCall()` 使用 HTTP。
- 方法名及权限见[服务端 RPC2 架构](../../../backend/web/rpc/jsonrpc/README.md)。示例中的 `getVersion` 为查询请求。

## 基本用法

```typescript
import { RPC2Client } from './lib/rpc2';

const client = new RPC2Client('/api/rpc2');
const version = await client.call('getVersion');
const httpVersion = await client.callViaHTTP('getVersion');
const wsVersion = await client.callViaWebSocket('getVersion');
```

## React 集成

在应用根组件挂载 `RPC2Provider`，组件通过 `useRPC2Call()` 获取调用方法和连接状态。

```tsx
import { RPC2Provider, useRPC2Call } from './contexts/RPC2Context';

function MyComponent() {
  const { call, isConnected } = useRPC2Call();

  async function loadVersion() {
    try {
      const version = await call('getVersion');
      console.log(version);
    } catch (error) {
      console.error('读取版本失败:', error);
    }
  }

  return <button onClick={loadVersion}>读取版本{isConnected ? '（已连接）' : ''}</button>;
}

export function App() {
  return <RPC2Provider><MyComponent /></RPC2Provider>;
}
```

`useRPC2()` 提供完整连接状态与控制方法，`useRPC2Call()` 提供调用方法和 `isConnected`。

## API

```typescript
new RPC2Client(baseUrl?: string, options?: RPC2ConnectionOptions)
```

| 方法 | 用途 |
| --- | --- |
| `call(method, params?, options?)` | 查询请求，自动选择传输 |
| `callViaWebSocket(method, params?, options?)` | 指定 WebSocket 调用 |
| `callViaHTTP(method, params?, options?)` | 指定 HTTP 调用 |
| `batchCall(requests)` | HTTP 批量调用 |
| `connect()` | 建立 WebSocket 连接 |
| `disconnect()` | 断开连接 |
| `setEventListeners(listeners)` | 注册连接与错误事件 |

### 连接选项

```typescript
interface RPC2ConnectionOptions {
  autoConnect?: boolean;           // 默认 true
  autoReconnect?: boolean;         // 默认 true
  reconnectInterval?: number;      // 默认 3000 ms
  maxReconnectAttempts?: number;   // 默认 5
  requestTimeout?: number;         // 默认 30000 ms
  enableHeartbeat?: boolean;       // 默认 true
  heartbeatInterval?: number;      // 默认 15000 ms
  headers?: Record<string, string>;
}
```

默认建立和维护连接，每 15 秒发送心跳。请求超时可通过调用选项调整。

### 批量查询

```typescript
const results = await client.batchCall([
  { method: 'getVersion' },
  { method: 'getMe' },
]);
```

### 通知请求

通知请求省略响应 ID，适用于服务端已定义为通知用途的方法。调用时设置 `{ notification: true }`，完成发送后返回；需要确认执行结果的操作使用普通请求。

### 连接事件

```typescript
client.setEventListeners({
  onConnect: () => console.log('WebSocket 已连接'),
  onDisconnect: () => console.log('WebSocket 已断开'),
  onError: (error) => console.error('连接错误:', error),
  onReconnecting: (attempt) => console.log(`重连尝试 ${attempt}`),
});
```

需要自行管理连接时，创建客户端并传入 `{ autoConnect: false }`，再调用 `connect()` 和 `disconnect()`。

## 错误处理

调用方捕获网络、超时和 JSON-RPC 错误，向用户说明失败原因和下一步。WebSocket 重连恢复连接；变更请求超时或断线后，先读取任务或目标状态，再决定是否重试。
