# Luma Flow 路线图

当前预发行版为 **[v0.2.0-alpha.3](https://github.com/Songhonglei/LumaFlow/releases/tag/v0.2.0-alpha.3)**，提供固定镜像摘要的自托管安装包。[快速开始](lumaflow-self-host.md) · [Webhook](lumaflow-webhooks.md)

## 当前进度

| 阶段 | 已交付 | 验收状态 |
| --- | --- | --- |
| V0.1 | 版本化流程、工作台、表单、人工审批、任务结果、自定义前台、共享资源 | [公开源码快照](https://github.com/Songhonglei/LumaFlow/releases/tag/V0.1) |
| v0.1.5 候选 | 源码自托管、两套无模型密钥模板、重启与数据恢复验证 | 候选已随 PR #11 合入主分支，独立试用仍待完成。 [候选 PR](https://github.com/Songhonglei/LumaFlow/pull/10) |
| v0.2.0-alpha.1 | Webhook 绑定已发布流程，按发布表单校验，支持密钥作废、重发及幂等投递 | 业务浏览器验收覆盖双模板、独立前台、Webhook 和重启前后的发起与审批。 [合并 PR 与 CI](https://github.com/Songhonglei/LumaFlow/pull/11) |
| v0.2.0-alpha.2 | 修复带数据重建、64 KiB 附件和外部 Agent 误报成功 | Linux arm64 Compose 验证重建及重载，真实 MySQL 验证边界附件、旧待办恢复与新任务。 [本版更新](releases/v0.2.0-alpha.2.md) |
| v0.2.0-alpha.3 | 定时触发、运行通知、外部 Agent 异步回执、PDF／DOCX 原件。修复解包恢复、缓存镜像安装和独立前台任务列表。 | 本地 Linux ARM64／MySQL、浏览器和针对性回归通过。 [本版更新](releases/v0.2.0-alpha.3.md) |
| 新版源码 | 平台成员资料、部署配置的唯一超级管理员、多级管理权限、流程协作与事项范围 | 已合入 `main`，本地权限端到端验收和 PR 检查通过。 [PR #20](https://github.com/Songhonglei/LumaFlow/pull/20) · [权限与部署说明](lumaflow-governance.md) |

演示和验收使用合成数据，实际财务口径、企业连接、模型服务和独立安装体验按试点环境验证。 [自托管和升级](lumaflow-self-host.md)

## 后续

### v0.2.0-alpha.6 候选

三个阶段在同一候选中验收。当前安装包仍是上方的 alpha.3。

| 阶段 | 候选范围 |
| --- | --- |
| alpha.4 | 含新版权限的安装、alpha.3 升级和备份恢复 |
| alpha.5 | 站外 Webhook 通知、签名、测试、暂停和重投 |
| alpha.6 | 子流程固定版本、字段映射、同事项审批、模板交换 |

[候选版本说明](releases/v0.2.0-alpha.6.md)

### 交付检查

- [ ] 验证新版权限的全新安装和旧版升级。覆盖超级管理员建号、从 `v0.2.0-alpha.3` 升级后的已有账号与角色、流程与待办、历史任务和附件。
- [x] 本地更新。按 [PR #20](https://github.com/Songhonglei/LumaFlow/pull/20) 更新 GitHub 中英文 README 和项目落地页。介绍平台与空间管理、流程管理员协作、事项可见范围，补上超级管理员部署说明，更新包含分支和审批的流程截图。标明主分支可用的功能和安装包版本，补充 CI、PyPI 来源证明、安装包校验与上游项目链接，核对 CLI 命令和 Agent 安装指令。 [英文 README](../README.md) · [中文 README](../README.zh-CN.md) · [项目落地页](https://songhonglei.github.io/LumaFlow/)

### 功能规划

| 版本 | 工作范围 |
| --- | --- |
| v0.3 | 企业身份、数据权限、审计、运行监控、备份恢复和数据保留 |
| v0.4 系列 | 扩展 SDK、连接协议和前台示例。首版 [Python SDK](lumaflow-python.md) 已发布到 PyPI。 |
| v1.0 | 稳定业务接口与流程格式、兼容迁移和分发产物 |

财务审核、月结和材料审核是当前优先场景。合同审核的真实材料、审批和集成要求进入后续试点。
