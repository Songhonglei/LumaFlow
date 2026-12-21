# Luma Flow

[简体中文](README.zh-CN.md) · [Project site](https://songhonglei.github.io/LumaFlow/) · [Self-hosting](docs/lumaflow-self-host.md#english-quick-start) · [Business API](docs/lumaflow-openapi.yaml) · [Downloads](#release)

Luma Flow is an open-source, self-hosted workflow platform for finance and operations teams. Design a process, publish a version, and let team members submit or review work in the built-in workbench. Existing business systems can start the same process through a Webhook, or build their own workbench on the business API.

![Supplier document review with purchasing approval recorded and finance approval pending](site/assets/approval-detail.webp)

## What you can do

- **Design workflows** with forms, scripts, conditions, parallel steps, and human approval. Start with the month-end exception check or document review template.
- **Work from one inbox**. Open the workbench for your pending and submitted tasks, find a process by name to start it, and search across workspaces you can access.
- **Review work** with a run graph, readable results, application details, and approval history. Return a request when information is missing and track the next attempt on the same run.
- **Connect your systems** with version-bound, idempotent Webhooks, or connect workflow nodes to an Agent, business API, MCP tool, or compatible model API.
- **Manage resources** at platform or workspace level. Share a resource across all or selected workspaces, set defaults, and allow workspace overrides.

| Workflow designer | Business workbench |
| --- | --- |
| [![Workflow designer with a horizontal node toolbar and two required reviewers](site/assets/workflow-designer.webp)](site/assets/workflow-designer.webp) | [![Supplier workbench showing shortcuts, date filters and submitted tasks](site/assets/workbench.webp)](site/assets/workbench.webp) |

The seven-node example uses synthetic data. Complete documents skip the request for additional material. Purchasing has approved the submission, and the workflow is waiting for finance to sign off. Open an image to see it full-size.

## Quick start

Use Linux with Docker Engine 29 (containerd image store), Docker Compose v2, and Python 3. These commands select and install the Standard bundle for your architecture.

```bash
(
  set -eu
  case "$(uname -m)" in
    x86_64) arch=x86_64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) echo 'Unsupported Linux architecture' >&2; exit 1 ;;
  esac
  release=https://github.com/Songhonglei/LumaFlow/releases/download/v0.4.0
  bundle="lumaflow-v0.4.0-standard-linux-$arch"
  curl -fLO "$release/$bundle.tar.gz"
  curl -fLO "$release/SHA256SUMS"
  sha256sum --ignore-missing -c SHA256SUMS
  tar -xzf "$bundle.tar.gz"
  cd "$bundle"
  bash scripts/lumaflow.sh install
)
```

Open [the workbench](http://127.0.0.1:8090/work/). Create the first administrator and a separate reviewer account. Follow the [month-end walkthrough](docs/lumaflow-self-host.md#english-quick-start) to publish a template, submit the sample CSV, and approve its results. The built-in workflow templates run without model credentials.

v0.4.0 adds [batch decisions, time-limited delegation, reminders, all/any approvals and dynamic reviewers](docs/lumaflow-approvals.md).

## Python SDK

Connect Python 3.11+ applications to an existing Luma Flow server. [PyPI release](https://pypi.org/project/lumaflow-sdk/0.4.0/) · [Usage guide](docs/lumaflow-python.md)

```bash
python3 -m pip install lumaflow-sdk==0.4.0
```

## Documentation

| Guide | What it covers |
| --- | --- |
| [Self-hosting](docs/lumaflow-self-host.md) | Setup, demo, backup, restore, and upgrade |
| [Workbench guide](docs/lumaflow-workbench.md) | Personal tasks, cross-workspace search, shortcuts, and full- or half-width form fields |
| [Integrations](docs/lumaflow-alpha.md) | Workflow resources, shared defaults, and a custom frontend |
| [Webhook](docs/lumaflow-webhooks.md) | Version binding, input schema, key lifecycle, and delivery |
| [Users and permissions](docs/lumaflow-governance.md) · [Super administrator setup](docs/lumaflow-self-host.md#配置超级管理员) | Roles and account setup |
| [LoopForge dependencies and upgrades](docs/loopforge-dependencies.md) | Reused, adapted and excluded upstream features, upgrade checks and regression tests (Chinese) |
| [Dependencies](docs/lumaflow-dependencies.md) | Required services, optional integrations, vendored code, and licenses |
| [v0.3 operations guide](docs/lumaflow-operations.md) | Notifications, subflows, operations monitoring, and Agent access |
| [Roadmap](docs/lumaflow-progress.md) · [Python SDK](docs/lumaflow-python.md) | Roadmap and the Python integration guide |

Luma Flow is based on the [Tencent LoopForge v0.4.3](https://github.com/Tencent/LoopForge/tree/v0.4.3) execution platform. [MIT license](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md) · [Contributing](CONTRIBUTING.md) · [CI](https://github.com/Songhonglei/LumaFlow/actions/workflows/platform.yml)

## Release

**[Download v0.4.0](https://github.com/Songhonglei/LumaFlow/releases/tag/v0.4.0)** · [SHA-256 checksums](https://github.com/Songhonglei/LumaFlow/releases/download/v0.4.0/SHA256SUMS) · [All releases](https://github.com/Songhonglei/LumaFlow/releases)

Minimal, Standard, and Full bundles are available for x86_64 and arm64. Full includes MySQL 8.4 for offline installation. [Compare sizes and installation options](https://songhonglei.github.io/LumaFlow/#start).
