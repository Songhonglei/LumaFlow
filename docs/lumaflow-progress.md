# Luma Flow 路线图

当前正式版为 **[v0.4.0](https://github.com/Songhonglei/LumaFlow/releases/tag/v0.4.0)**。纯净版、推荐版与完整版均提供 Linux x86_64 和 ARM64 安装包。[快速开始](lumaflow-self-host.md) · [Webhook](lumaflow-webhooks.md)

## 当前进度

| 阶段 | 已交付 | 验收状态 |
| --- | --- | --- |
| V0.1 | 版本化流程、工作台、表单、人工审批、任务结果、自定义前台、共享资源 | [公开源码快照](https://github.com/Songhonglei/LumaFlow/releases/tag/V0.1) |
| v0.1.5 候选 | 源码自托管、两套无模型密钥模板、重启与数据恢复验证 | 候选已随 PR #11 合入主分支，独立试用仍待完成。 [候选 PR](https://github.com/Songhonglei/LumaFlow/pull/10) |
| v0.2.0-alpha.1 | Webhook 绑定已发布流程，按发布表单校验，支持密钥作废、重发及幂等投递 | 业务浏览器验收覆盖双模板、独立前台、Webhook 和重启前后的发起与审批。 [合并 PR 与 CI](https://github.com/Songhonglei/LumaFlow/pull/11) |
| v0.2.0-alpha.2 | 修复带数据重建、64 KiB 附件和Agent 误报成功 | Linux arm64 Compose 验证重建及重载，真实 MySQL 验证边界附件、旧待办恢复与新任务。 [本版更新](releases/v0.2.0-alpha.2.md) |
| v0.2.0-alpha.3 | 定时触发、运行通知、Agent 异步回执、PDF／DOCX 原件。修复解包恢复、缓存镜像安装和独立前台任务列表。 | 本地 Linux ARM64／MySQL、浏览器和针对性回归通过。 [本版更新](releases/v0.2.0-alpha.3.md) |
| v0.2.0 | 平台成员资料、部署配置的唯一超级管理员、多级管理权限、流程协作与事项范围 | 本地隔离环境验证权限升级、撤销、跨空间隔离和审批。 [权限与部署说明](lumaflow-governance.md) |
| v0.2.0 | 个人工作台、跨空间综合查询、分页与筛选、手机任务和审批界面、发起表单整行／半行布局 | [工作台使用说明](lumaflow-workbench.md) · [发布说明](releases/v0.2.0.md) |
| v0.3.0 | 站外通知、子流程、模板导入导出、运行监控、Agent 授权与 CLI | [发布说明](releases/v0.3.0.md) · [部署验收](lumaflow-operations.md#升级和验收) |
| v0.4.0 | 批量审批、代理、催办、会签与或签、动态审批人，改进并发恢复和查询性能。 | [发布说明](releases/v0.4.0.md) · [审批指南](lumaflow-approvals.md) |

演示和验收使用合成数据，实际财务口径、企业连接、模型服务和独立安装体验按试点环境验证。 [自托管和升级](lumaflow-self-host.md)

## 后续

| 版本 | 工作范围 |
| --- | --- |
| 后续规划 | 企业身份、数据权限、审计、备份恢复和数据保留 |
| 后续集成 | 扩展 SDK、连接协议和前台示例。首版 [Python SDK](lumaflow-python.md) 已发布到 PyPI。 |
| v1.0 | 稳定业务接口与流程格式、兼容迁移和分发产物 |

财务审核、月结和材料审核是当前优先场景。合同审核的真实材料、审批和集成要求进入后续试点。
