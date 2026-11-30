# LumaLoop 早期版本

LumaLoop 在 [Tencent LoopForge v0.4.3](https://github.com/Tencent/LoopForge/releases/tag/v0.4.3) 的执行引擎上增加业务流程设计和工作台。上游及第三方版权见 [LICENSE](../LICENSE) 和 [第三方声明](../THIRD_PARTY_NOTICES.md)。

## 启动业务工作台

1. 按上游要求准备 Go、Node.js、MySQL 和执行环境。第一次从源代码运行先执行 `make build-chatbot`，再执行 `go build -o bin/agentflow ./cmd/agentflow`。
2. 设置 `AGENTFLOW_MYSQL_DSN` 与独立随机的 `AGENTFLOW_SESSION_SECRET`，按 [部署文档](deployment.md) 准备原生部署所需的迁移、种子和沙箱。默认使用 `generic-docker`。本地原生验收使用预先登记的 native 沙箱标识。
3. 设置 `LUMALOOP_ENABLED=1`。如需使用已配置的其他沙箱，设置 `LUMALOOP_SANDBOX_ID`。启动服务后使用 `/work/`。平台管理员可以使用 `/studio` 配置底层资产。
4. 使用两个独立账号验证。负责人创建工作空间并添加成员，配置发起表单及审批人，发布后创建可发起该流程的工作台。

业务接口位于 `/api/work/v1`，见 [OpenAPI 契约](lumaloop-openapi.yaml)。支持平台签发的登录 Cookie 或现有个人 API Token。Cookie 请求的写操作校验来源。公开部署按实际需求配置统一登录、关闭开放注册并使用 HTTPS。审批人必须是当前工作空间中的具备写权限的成员。

## 接入业务系统

| 类型 | 登记与使用 |
| --- | --- |
| API | 登记固定地址、方法与授权空间，节点用字段映射提交请求 |
| 外部 Agent | 登记返回 JSON 的调用端点，节点将返回结果作为产物 |
| MCP | 登记 Streamable HTTP 地址和工具名，运行时完成初始化与工具调用 |
| 模型 API | 登记 Chat Completions 兼容地址和模型名，节点配置任务说明与输入字段 |
| LoopForge Agent 角色 | 在管理界面配置原生执行器、模型、Skills 和 MCP。业务流程选择本空间或共享角色，指定任务说明并读取该节点的 JSON 产物 |

将连接写入仅维护人员可访问的 JSON 文件，并设置 `LUMALOOP_CONNECTIONS_FILE`。API 和 Worker 使用相同的连接配置，密钥使用 `LUMALOOP_SECRET_*` 环境变量引用。节点会继承发布时的连接配置，密钥在执行时读取。生产使用 HTTPS。合成测试可设置 `LUMALOOP_ALLOW_HTTP_CONNECTIONS=1` 使用本地协议夹具。

```json
[
  {
    "id": "lookup",
    "name": "查询材料清单",
    "kind": "api",
    "method": "POST",
    "endpoint": "https://business.example.test/materials",
    "secretEnv": "LUMALOOP_SECRET_MATERIALS",
    "projects": ["workspace-id"]
  }
]
```

回调任务、长时间运行的外部 Agent 轮询、任意二进制附件和连接注册界面另行实现。当前附件用于 UTF-8 文本和 CSV，每文件上限 64 KB。配置有副作用的调用时应由业务接口支持去重和对账。请求结果不明时，当前版本暂不提供 API、MCP 和外部 Agent 节点自动重试。

## 自定义前台

`go run ./cmd/lumaloop-example -platform http://127.0.0.1:18942 -addr 127.0.0.1:18944` 启动独立示例。用实际业务账号登录，选工作空间、工作台和已发布流程。从示例发起后可以在默认工作台审批，并回到示例查看决定和结果。示例的受限代理只转发登录和业务运行请求。

| 接口 | 用途 |
| --- | --- |
| `GET /spaces`、`GET /apps?projectId=…` | 获取账号可以使用的空间及应用 |
| `GET /apps/{appId}/workflows` | 获取可发起版本和表单字段 |
| `POST /runs` | 传入 `appId`、`releaseId`、`input`，带 `Idempotency-Key` |
| `GET /runs?projectId=…&appId=…` | 查询当前账号可见的任务。待办使用 `canReview` |
| `GET /runs/{runId}` | 查看状态、节点、审批和 evidence URLs |
| `POST /runs/{runId}/decision` | 传入 `nodeId`、`attempt`、`nodeAttempt`、`action` 和 `note`。动作支持 `approve` 和 `return` |
| `POST /runs/{runId}/resubmit` | 传入当前尝试号及新表单。当前首版从同一发布版本重新运行，并保留上次产物 |

## 开发验收

`e2e/lumaloop/connections.py` 提供本地合成 API、外部 Agent、MCP 和模型接口。将这些端点登记为工作空间连接后，执行 `e2e/lumaloop/browser.py`。用 `e2e/lumaloop/runtime.py` 的 `prepare` 和 `resume` 验证重复发起、版本隔离和重启恢复。

月结脚本使用示例数据格式和示例规则。真实财务口径、企业连接和模型服务需要在授权环境分别验收。
