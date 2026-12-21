# Luma Flow 依赖与第三方组件

从 [自托管指南](lumaflow-self-host.md) 启动业务工作台。下表按实际用途说明依赖和版本来源。源码清单与锁文件记录精确版本，[第三方声明](../THIRD_PARTY_NOTICES.md) 和各组件的原始许可随仓库保留。

## 基础安装

| 组件 | 用途 | 版本来源 |
| --- | --- | --- |
| Git、Bash、Python 3 | 获取源码和运行安装配置脚本 | Linux 主机提供 |
| Docker Engine、Compose v2 | 构建、启动服务和执行沙箱 | 主机提供 |
| MySQL | 存储空间、流程、权限、任务和产物 | [compose.yaml](../compose.yaml) 使用 MySQL 8.4 |
| Go、Node.js / npm | 编译平台及内嵌前端 | [go.mod](../go.mod) 与 [Dockerfile](../Dockerfile)。容器方式由构建镜像提供 |
| 镜像、Go 和 npm 仓库 | 首次构建下载基础镜像与已锁定依赖 | 构建阶段需要联网。按所用环境配置镜像与模块缓存 |

两套内置演示使用脚本和人工审批，无需模型密钥、GitHub 授权或 IM 账号。默认运行沙箱通过 Docker socket 管理容器，适用于可信环境。

## 代码和许可

升级执行底座前，查看 [LoopForge 依赖与升级](loopforge-dependencies.md)，核对业务版使用的服务、已隔离的模块和必须保留的本地改动。

| 范围 | 仍在使用的组件 |
| --- | --- |
| 执行平台 | 基于 Tencent LoopForge v0.4.3。引擎、运行状态、版本、产物、Runner 和 Studio 由底座提供。业务版独立启动工作台、业务通知和执行服务，保留共享资源管理。工单同步、合并请求同步、研发助手和研发调度仅在通用模式启动。保留 MIT 署名。 [上游基线](https://github.com/Tencent/LoopForge/tree/v0.4.3) |
| Go 服务 | Gin 处理 HTTP，GORM、MySQL 驱动及 SQLite 测试等依赖由 [go.mod](../go.mod) 和 [go.sum](../go.sum) 锁定。二进制分发保留 [Go 许可清单](../third_party/go/THIRD_PARTY_NOTICES.txt)。 |
| 工作台与落地页 | 原生 HTML、CSS、JavaScript。业务工作台由 Go 嵌入交付，落地页和产品截图静态发布。两者都从本项目加载素材。 |
| 底座前端 | 聊天前端使用 React、Markdown/图表/文稿相关库，构建和测试依赖见 [chatbot 清单](../chatbot/package.json) 和 [锁文件](../chatbot/package-lock.json)。 |
| 内嵌编辑器与图表 | 当前源码的 Luma Flow 安装包和 Compose 使用 `-tags=lumaflow`，保留工作台和 Studio 管理资源。仅通用构建通过[准备脚本](../scripts/prepare-workspace-ide.mjs)下载、校验并嵌入 Code-OSS 1.91.1 原版。仓库只保留版本和许可文件。独立 Monaco 运行包已移除，保留许可。ECharts 6.1.0 由运行观测页面按需加载。 [Monaco](../web/monaco/LICENSE) · [Code-OSS](../web/vscode-web/LICENSE.txt) · [ECharts](../web/vendor/echarts/README.md) |
| UI 素材 | Harness UI、Grasp 和 Lobe Icons 的组件参考或素材均保留来源说明与许可。 [设计来源](../design.md#设计参考) · [图标声明](../chatbot/src/assets/provider-logos/README.md) |
| LoopForge Local | 独立于 Luma Flow 工作台安装的本地工作流工具。依赖、内嵌 Skills 和构建清单在 [local](../local/README.md)。 |

## 可选集成

- **流程资源。** 业务 API、Agent、MCP、模型 API 和模型账号凭据由部署方按流程提供。底座 Agent 使用所选执行器和该执行器支持的模型或登录。 [流程资源配置](lumaflow-alpha.md#接入业务系统)
- **底座 CLI 和 IM。** Luma Flow 完整版预装 Codex、DeepSeek Harness 和 WeCom CLI。推荐版可从 Studio 按需安装支持的执行器。通用 LoopForge 镜像通过构建参数选择 CodeBuddy。飞书、钉钉等 SDK 用于各自的 Bot 适配器。各服务需要部署方配置对应账号与网络权限。 [安装包差异](lumaflow-self-host.md#按版本和架构下载) · [执行器声明](../THIRD_PARTY_NOTICES.md#executor-cli-packages)
- **研发与验证。** Playwright、Vitest、jsdom、c8 等分别用于业务浏览器验收和底座前端测试。 [浏览器验收](../e2e/README.md) · [控制台测试](../webtest/package.json)
- **公开主页。** GitHub Pages 从仓库中的 [site](../site/) 发布静态文件。构建和发布所用 Actions 见 [工作流](../.github/workflows/lumaflow-pages.yml)。站点运行时无需 CDN 字体、第三方统计或 JavaScript 库。

本轮移除了 README 的外部徽章、趋势服务、上游视频和未被引用的旧展示素材，并清理了未引用的 Go Shell 解析依赖、聊天前端独立清单中的 Playwright 和 Prettier，以及独立 IM SDK 探针。浏览器测试继续使用自己的 [E2E 依赖](../e2e/package.json)，IM 适配器与回归测试继续随底座交付。 [历史探针](https://github.com/Songhonglei/LumaFlow/tree/c440e3b12723357813685cfd4a6b31bbf48500a9/scripts/im-sdk-probe)
