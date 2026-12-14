---
name: devflow-codex
description: 当用户要求在 Codex 中启动、查询、恢复或中止 DevFlow Classic 工作流时使用。
---

# DevFlow Codex 工作流

## 依赖与范围

使用项目内的 DevFlow Classic 资产，路径相对包含 `.codex/` 的工作流根目录。与 CodeBuddy 保持流程契约一致，运行时不读取 `.codebuddy/`。

需要派发时，从当前工具清单查找 `spawn_agent`，按实际命名空间和参数调用。没有角色参数时在任务说明中明确角色、文件边界和产物。派发和降级都不能扩大对发布、外部写入或危险操作的授权。

## 按阶段读取

查询状态时只读 `artifacts/{task_slug}/workflow-state.json`，按需核对状态规范。不要创建任务、派发角色或写入文件。启动或恢复时先读 1–3，再按阶段选择 4–7。

1. `.codex/assets/devflow.defaults.yaml`
2. `.codex/runtime/start-workflow.md`
3. `.codex/runtime/workflow-state-spec.md`
4. TASK-01 需求澄清时读取 `.codex/skills/superpowers/brainstorming/SKILL.md`
5. TASK-05 知识沉淀时读取 `.codex/skills/knowledge-distillation/SKILL.md`
6. 当前阶段对应的 `.codex/agents/<role>.md`
7. 当前阶段需要的 `.codex/rules/` 和 `.codex/checklists/`

## 在 Codex 中如何触发

Codex 不会自动把仓库里的命令文件注册进 `/` 菜单。请用自然语言或显式
skill 触发：

```text
$devflow-codex start 需求描述...
$devflow-codex status TASK_SLUG
$devflow-codex resume TASK_SLUG
$devflow-codex abort TASK_SLUG
```

也可以直接说：

```text
用 devflow 跑这个需求：...
```

## 编排规则

- 主 Codex 线程是唯一 orchestrator。
- `workflow-state.json` 是阶段交接和审计的唯一持久化状态。
- 不使用 CodeBuddy 的 `team_create`、`send_message`、`team_delete`。
- medium/large 的 TASK-01 必须使用 `superpowers:brainstorming` 做需求澄清，
  且必须等待用户明确回答或确认后才能进入 TASK-02。
- TASK-02 及之后的角色阶段必须通过 Codex `spawn_agent`
  派发；只有工具不存在或返回 unavailable/not found 时，才允许主线程内联执行
  并在 `workflow-state.json.decisions[]` 记录降级原因。
- 阶段产物和状态 schema 必须保持 devflow 兼容。

## 启动协议

按 `.codex/runtime/start-workflow.md` 执行：

1. 初始化 `artifacts/{task_slug}/` 和 `workflow-state.json`。
2. Phase 0 做需求草图、影响扫描和规模判定。
3. small 进入 SOLO。
4. medium/large 先由主 Codex 线程调用 `superpowers:brainstorming` 完成
   TASK-01 需求分析与澄清，写入 `01-requirement/requirement-report.md`，
   经用户确认后再进入 TASK-02。
5. TASK-02 起使用 `spawn_agent` 派发对应角色。
6. 如果用户要求先确认方案，停在 TASK-03 前。

## 阶段协议

每个阶段：

1. 先读取 `workflow-state.json`。
2. 读取 `.codex/agents/<role>.md`。
3. 写入阶段开始状态。
4. 产出对应 artifact。
5. 更新 `workflow-state.json`。
6. 返回主线程，由主线程按 routing table 决定下一阶段。

## 完成协议

结束时生成 `workflow-summary.md`，更新 summary 字段，保留全部产物，并向用户
汇总改动、验证、审查和知识沉淀结果。
