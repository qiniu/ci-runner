<h1 align="center">Qiniu Sandbox GitHub Runner</h1>

<p align="center">
  <strong>基于 Qiniu Sandbox，按 Job 即时创建、用完即销毁的 GitHub Actions Runner</strong>
</p>

<p align="center">
  <a href="./README.md">English</a> ·
  <a href="https://runner.qiniuinc.com/docs/getting-started/hosted">托管版指南</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="https://app-6a6b0d723d3a24e095531129.app.qiniucc.com/">一键部署到七牛云 LAS</a> ·
  <a href="https://runner.qiniuinc.com/docs/getting-started/deploy">部署使用指南</a> ·
  <a href="https://runner.qiniuinc.com/docs">文档</a> ·
  <a href="#许可证">许可证</a> ·
  <a href="#社区与贡献">社区与贡献</a>
</p>

---

Qiniu Sandbox GitHub Runner 为每个 GitHub Actions workflow job 按需创建独立的 [Qiniu Sandbox](https://www.qiniu.com/)，即时注册 [self-hosted runner](https://docs.github.com/en/actions/hosting-your-own-runners/about-self-hosted-runners)，并在 job 结束后自动移除 runner、停止沙箱。团队可以沿用熟悉的 GitHub Actions 工作流，同时让每个 job 都在一次性的隔离环境中运行。

Qiniu CI Runner 控制面是开源方案；Workflow Job 实际运行所依赖的 Qiniu Sandbox，是由七牛提供并运营的云服务。

## 核心能力

- **临时 Runner** — 每个 job 一个沙箱，完成后自动清理
- **GitHub App 鉴权** — 推荐的生产鉴权方式，内置 Web 控制台支持 OAuth 登录
- **多数据库支持** — SQLite（默认）、PostgreSQL 或 MySQL 存储运行时状态
- **并发控制** — 全局 `max_concurrent_runners` 和 per-spec `max_concurrency`，基于队列的背压机制
- **内置 Web UI** — 管理控制台（Runner Request、全局 Runner Spec、账户、平台 Sandbox 兜底、审计、匹配和诊断）；普通用户控制台（Job 分组、日志、仓库就绪状态、平台 Runner 规格目录、作用域 Sandbox 管理和账户／Organization 自定义 Runner 规格）
- **配置混淆** — 敏感值可避免在配置文件中直接暴露明文
- **重试与恢复** — 瞬时故障自动退避重试；服务重启后恢复排队任务和仍在运行的远端 runner

## 工作原理

```
GitHub webhook (workflow_job)
        │
        ▼
   ┌─────────┐     创建沙箱             ┌──────────────────┐
   │ runnerd  │ ──────────────────────►  │  Qiniu Sandbox   │
   │ (服务端) │     注册 runner          │  (临时虚拟机)     │
   │          │ ──────────────────────►  │                  │
   └─────────┘                          │  GitHub Actions  │
        │                               │  self-hosted     │
        │  job 完成 / 超时               │  runner          │
        │◄────────────────────────────── │                  │
        │     停止并清理沙箱             └──────────────────┘
        ▼
   状态数据库 (sqlite / postgres / mysql)
```

1. GitHub 向 runnerd 发送 `workflow_job`（queued）webhook。
2. runnerd 先应用仓库 allowlist，再将 job labels 与已启用的 Runner Spec 匹配。
3. runnerd 创建 Qiniu Sandbox 实例，并在其中注册 self-hosted runner。
4. GitHub Actions 将 job 分派到该 runner，job 在沙箱中执行。
5. job 完成（或超时）后，runnerd 移除 runner 注册并停止沙箱。

## 快速开始

```bash
# 1. 构建
task build

# 2. 从示例创建配置
cp runnerd.yaml.example runnerd.yaml
#    编辑 runnerd.yaml：设置数据库、GitHub App 凭据、沙箱参数

# 3. 初始化首个管理员（一次性命令，执行后直接退出，不会启动服务）
./bin/runnerd --bootstrap-admin github:<github-user-id> --config runnerd.yaml

# 4. 启动 runnerd
./bin/runnerd --config runnerd.yaml
```

5. 打开 `http://<host>:25500/`，使用 GitHub OAuth 登录。公开产品首页提供同域 `/docs` 指南，以及指向 `/jobs` 受保护的 Jobs 控制台入口。用户首次登录访问 `/jobs` 时，会看到介绍 Jobs、Repositories、Settings 和 Sandbox 设置的六步引导；之后可从账户菜单重播。
6. 打开 **Repositories** 查看账户或组织的 **Runner readiness**。Cache S3 卡片显示所选账号或组织的缓存来源或配置问题。缓存可选，不影响 Runner 就绪状态。仅有管理权限的用户能看到缓存设置入口。缺少 Sandbox 且用户可管理该 scope 时，通过 **Configure Sandbox** 进入精确的账户或组织 **Preferences** 页面并配置 **Sandbox Service** 凭据。Settings 只列出个人账户，以及 GitHub 返回 active owner membership（`role: admin`）的组织。普通组织成员、outside collaborator 和其他仅有仓库权限的用户只能看到 readiness 只读状态，不能浏览该组织的配置、Sandbox 资源目录或自定义 Runner Specs。管理员可以在 `/admin/sandbox_service` 配置兜底。
7. 在管理控制台配置平台 Runner 规格。原托管规格保留标签和管理员策略，新安装需明确创建。只有经校验为 public 的模板可开启目录展示，名称和 ID 引用均支持；标准及 large 镜像仍须通过区域发布门槛。
8. 配置 GitHub webhook → `POST http://<host>:25500/webhooks/github`。
9. 在 workflow 中使用已启用的 Runner 规格所配置的 labels。例如，管理员已创建匹配规格时，可使用 `runs-on: [qiniu, ubuntu-24.04]`。新安装不会自动创建该示例规格。

Organization owner 可以在 **Settings → Fork 赞助** 中允许可信个人 Fork 使用组织的 Sandbox 服务运行托管 Runner 规格。策略按上游仓库的稳定 GitHub ID 绑定，创建后默认关闭，并具有独立的正数并发上限；准入方式可以是精确 Fork 审批、上游仓库写权限或 active 组织成员。Job 与 GitHub Runner 仍归 Fork 所有；组织 Cache S3、自定义 Runner 规格、物理模板 ID、Runner Group、凭据和 Provider 目录不会被继承。平台使用流程见[使用组织 Sandbox 赞助可信 Fork](https://runner.qiniuinc.com/docs/guides/fork-sponsorship)，实现细节见[组织赞助的 Fork Runner](docs/zh/organization-sponsored-fork-runners.md)。

本地开发请使用 `task dev` 配合 `runnerd.local.yaml`。详细的本地环境搭建（包括 GitHub App 创建和 webhook 转发）请参阅 [docs/zh/testing.md](docs/zh/testing.md)。

Sandbox Deploy 控制面与执行切片见 [docs/zh/deployment.md](docs/zh/deployment.md)。`/deployments` 与部署详情共用仓库侧边栏：点击仓库进入其部署列表，展开后显示活动部署，当前选中的终态部署仍保留入口。导航汇总与部署历史从本地数据库独立分页。列表使用“全部／运行中／处理中／已停止／失败”单选分段筛选，默认“全部”，始终保留一个选中项；全部列表将运行中、处理中的部署优先展示，数量覆盖完整授权范围，URL 保留选择。“创建部署”链接进入 `/deployments/new`，并预选当前仓库。创建页只展示仓库、分支／Tag／PR 和作用域 Sandbox 模板等表单；`deploy.template_id` 仅作为 API 可选默认值。创建成功后进入仓库或 PR 上下文中的部署详情，刷新仍保留该部署与日志。列表、详情、日志与操作复用 Jobs 的 GitHub OAuth/App Installation＋仓库精确授权。内容从本地数据库读取，授权与 Jobs 复用按账户保存的数据库快照（20 秒可刷新，30 秒硬过期）；即使 GitHub 仍返回仓库列表，已暂停的 Installation 也会被拒绝。PR 标题在创建时保存；独立的可选元数据请求补齐旧记录缺失的标题，不阻塞详情和日志。来源标题可以跳转到 GitHub 分支／PR／Tag 页面。仓库成员可以创建和重新部署；Sandbox 设置与私有模板目录仍由 owner 管理。首次部署生成版本 #1，重新部署为固定计划创建新版本并保留旧版状态与日志。详情展示所选模板名称及 CPU、内存、磁盘快照，左侧展示仓库与活动部署，右侧以部署日志、终端和部署历史标签页展示当前部署及所选版本的日志，`?revision=N` 在刷新后恢复版本选择。

Jobs Web 终端绑定到打开它的账户和当次 Runner 执行。连接、输入、调整窗口大小和关闭终端都会校验仓库权限和 shell 所有权。

Web Console 使用单条 WebSocket 承载输入、输出和 resize，无需节点间转发、粘性会话或 `terminal_peer_origin`。数据库记录会话归属、执行批次和清理事实；断连后手动新建 session，不自动恢复旧 shell 或重放输入。发布时刷新旧页面，负载均衡需支持 WebSocket Upgrade。Sandbox 内需要 Linux、Python 3 和 bash。兼容性、限额及发布步骤见 [Web Console 说明](docs/terminal-websocket.md)。

运行中的部署详情还提供当前版本的 Web 终端。手动连接后可检查进程和应用日志文件，离开终端时关闭 shell。终端访问重新校验仓库权限，并隔离每个用户的 shell，并使用部署保存的 Sandbox 凭据。断连后关闭当前会话，需要手动打开新的 shell。
补偿清理保留部署及版本的原始失败证据，清理过程中断后恢复也遵循此规则。创建幂等性使用不可变的请求摘要，不受 Provider 到期时间精度或后续版本变化影响；旧记录缺少摘要时拒绝幂等重放。
部署恢复和排队执行由独立后台调度器推进，不继承 HTTP 启动恢复超时。每次重启后首次追加日志会校准版本预算，也覆盖回滚期间旧版写入的情况；Deploy 只支持单控制器，不支持新旧版本混跑。
启动应用时会为 Vite 的 Host 白名单传入当前 Sandbox 的精确域名，Vite preview 无需在仓库中预先配置公网入口域名。

Jobs 提供部署历史入口，并可按选中 Job 的固定提交创建部署。仓库集合路由使用可读的 Branch／Tag 查询条件（例如 `/github/qiniu/deployment/deployments?branch=example/vite`），PR 使用稳定的 `pull_requests/{number}` 路径。部署详情使用 `/github/{owner}/{repo}/deployments/{id}`（或 PR 路径），来源和 revision 放在查询参数中，URL 不携带 Commit SHA。旧 Jobs 来源路径保持兼容；不兼容旧部署 query-ID 链接，详见 [GitHub 上下文路由](docs/zh/deployment.md#github-上下文路由)。

## 配置

`runnerd` 默认读取 `./runnerd.yaml`，也可通过 `--config` 指定路径。完整注释的参考配置见 [`runnerd.yaml.example`](runnerd.yaml.example)。

| 配置段     | 说明                                                             |
| ---------- | ---------------------------------------------------------------- |
| `server`   | 监听地址、读/写/空闲超时                                         |
| `database` | 后端类型（`sqlite` / `postgres` / `mysql`）和 DSN                |
| `auth`     | Session secret、加密密钥、Session TTL                            |
| `sandbox`  | 沙箱生命周期超时（创建、运行、停止）                             |
| `deploy`   | Deploy worker 设置：可选的默认模板、scope 并发上限、保留期和临时工作目录 |
| `github`   | Webhook secret、鉴权方式（App / PAT / basic）、OAuth、允许的仓库 |
| `worker`   | Lease、重试和并发设置                                            |

运维可通过 `worker.account_concurrency_limits` 按 GitHub 仓库 owner、通过 `worker.repository_concurrency_limits` 按 `owner/repo` 配置跨 Runner Specs 的并发上限。未配置或 `0` 保持原行为，重启生效；详见[并发配置](docs/zh/testing.md#ci-runner-账户与仓库并发限制)。

要点：

- 相对路径的 `database.dsn` 和 `github.app.private_key_file` 按配置文件所在目录解析。
- 本地和单节点部署建议使用 SQLite。支持 PostgreSQL 和 MySQL。重启时保留排队请求的租约，由数据库时钟判断是否到期。worker 更新或释放排队请求时，必须匹配原领取版本和持有者。若 worker 领取后立即退出，接手须等待剩余租期（默认租期 300 秒），同时满足重试时间，随后由队列轮询领取。Runner 准入在同一数据库事务中检查配额并写入 creating，各节点须配置相同额度。两个 runnerd 进程共享 PostgreSQL 的队列接管和全局容量上限已通过验证。MySQL 仍需双进程验证，包括接管时服务端的 `innodb_lock_wait_timeout` 和空闲连接 `wait_timeout`。详见[后端测试说明](docs/zh/testing.md)。运行中任务恢复、Deploy 和终端的故障切换完成验收前，生产保持一个活动 runnerd。
- 一次性 SQLite 到 PostgreSQL 迁移工具已退役，完成记录、历史手册及后续运维边界见[迁移退役记录](docs/zh/database-transfer-retirement.md)。
- CI 会创建全新的 PostgreSQL 与 MySQL schema，并在已有 catalog 上重复执行迁移，再验证 policy-free matching。本地 opt-in 的真实方言命令见 [docs/zh/testing.md](docs/zh/testing.md)。
- 已有 SQLite `runner_requests` 和 `runner_profiles` 表会在启动时补建缺失的 model columns 和 indexes，不会重建整张表，从而保留历史 runner 字段以及旧 profile rows 和 indexes。创建缺失索引不会重写 rows，但大数据库可能出现短暂的启动 I/O 和锁等待；迁移与查询计划检查见 [docs/zh/testing.md](docs/zh/testing.md)。
- **不支持** GitHub Enterprise Server，请使用 GitHub.com App。
- GitHub 鉴权方式三选一：`github.app`、`github.token` 或 `github.basic_auth`。
- 省略 `github.app.installation_id` 时，runnerd 按仓库动态解析 installation，一个 App 可服务多个账号。
- `deploy.template_id` 是可选默认值，与 Runner Spec 分离。独立 worker 始终运行；创建需要可用的所选模板（或默认模板）及符合资格的 Sandbox 服务。`deploy.work_root` 相对于 runnerd 配置目录解析（默认位于状态目录下），解析后的绝对工作目录用于 Sandbox 内，不用于主机执行。
- Deploy 与 Jobs 使用相同的 Sandbox 服务资格规则：scope 自有或继承凭据优先；缺少配置时使用已启用且 audience 按稳定 GitHub ID 与账号类型允许仓库 Installation owner 的平台服务。个人仓库协作者保留自身凭据 scope，但不能用自己的身份替代 owner 通过该检查。平台凭据只允许公共模板，组织 owner 也不例外。已准入部署保留凭据快照及区域／模板绑定；重试重新解析当前凭据，使用平台服务时重新检查公共模板资格。
- `deploy.max_concurrent_per_scope` 默认是 `3`，限制每个账户或组织 scope 的排队／运行部署数；`deploy.retention_hours` 默认是 `168`，释放后的终态记录和有界事件到期清理，审计历史继续保留。

### 配置值混淆

敏感字段支持 `RUNNERD_ENC(v1:...)` 格式，避免配置文件中出现明文：

```bash
read -r -s secret_value
printf '%s' "$secret_value" | ./bin/runnerd --obfuscate-config-value
unset secret_value
```

支持的字段：`database.dsn`、`auth.session_secret`、`auth.encryption_key`、`github.webhook_secret`、`github.token`、`github.basic_auth.password`、`github.oauth.client_secret`。这些值在日志和序列化输出中也会显示为 `******`。

PostgreSQL 可以只混淆密码，保留可读的连接信息。`runnerd` 会在解析 DSN 后解码 password；明文密码和完整 DSN 混淆仍然兼容：

```yaml
database:
  backend: postgres
  dsn: >-
    host=127.0.0.1 port=5432 user=ci_runner dbname=ci_runner
    sslmode=disable password=RUNNERD_ENC(v1:...)
```

使用上面的命令，仅对密码原文生成混淆值即可。PostgreSQL URI 形式的 DSN 也支持混淆后的密码，按 URI 规则进行百分号编码。诊断输出中仍会隐藏完整 DSN。

> **注意：** 此功能仅防止直接查看配置时的明文泄漏，解码 key 内置在二进制中，不能抵御主机级别的攻击者。

### Cache 与 S3

用户可在账户或 GitHub installation 的 Preferences 中配置 Cache S3 Bucket、可选 Prefix、AK 和 SK。默认 Prefix 是 `gh-actions-cache`。S3 region 和 endpoint 由用户选择的 Sandbox service region 决定，并由运维人员在 `runnerd.yaml` 的 `sandbox.regions` 中配置。由于 endpoint 可能只在 Sandbox 内网可访问，runnerd 保存时只校验配置格式；Bucket 的可达性和权限由实际工作流在 Sandbox 中验证。AK/SK 会加密保存在 scoped state，不会返回给浏览器或 Runner。

每次启动沙箱时，runnerd 将 GitHub 仓库解析到对应 installation/account scope，校验 Workflow Run 的可信上下文。Job 启动钩子会请求缓存凭据。首次签发和续签前，runnerd 都会向 GitHub 确认实际接单的 Job 正在指定 Runner 上运行。同标签的并行 Job 交叉接单时，只有两个 Job 属于同一 GitHub App 安装、同一仓库、同一次 Workflow Run 且重跑批次一致，才能沿用原有的缓存读写范围。核验失败时跳过签发，Job 仍可继续。核验通过后，runnerd 通过 `cache.sts_endpoint`（默认 `https://sts-ov.qiniuapi.com`）签发七牛 IAM 联邦凭证。每次 STS 申请最多 3600 秒，与 Sandbox 超时独立。配套 `qiniu/actions-cache` 使用刷新凭据的方式支持 24 小时任务及其 post-job 缓存保存，不缩短 Sandbox 生命周期。Job 启动钩子通过 `GITHUB_ENV` 注入 `RUNS_ON_S3_*` 和 `RUNS_ON_AWS_REGION` 环境变量，使 scoped cache action 可以直接把缓存上传/恢复到用户 bucket，而无需经过 runnerd 转发字节。

管理员可在 `/admin/cache_service` 配置一个共享 Bucket，默认停用。Region 和 Endpoint 根据 `/admin/sandbox_service` 保存的区域及 `sandbox.regions` 自动确定。缺少映射或 S3 区域变化时，暂停全局缓存凭据的签发和续期。区域变化后，请核对或更换 Bucket，确认所在区域后保存。可以面向全部 GitHub 账号开放，也可以从已知安装中勾选多个用户和组织。授权按 GitHub 账号 ID 和类型匹配，与 Sandbox 默认配置的名单相互独立。优先使用安装自己的配置，个人安装其次使用个人账户配置。仅在缺少自有配置且 Sandbox 映射到相同 S3 区域时使用全局配置。获得赞助的 Fork 仍按自身安装判断。

使用全局配置时，下方的配置前缀会追加 `/installations/<安装 ID>`。编辑时两项密钥都留空即可保留原值。若密文无法解密，全局配置暂停生效。管理员可重新填写完整配置和两项密钥，或删除原配置。停用、删除配置或移除账号后，受影响的 Job 无法继续续期，已签发的 STS 凭据按原到期时间失效。

缓存对象 Key 按仓库和工作流上下文隔离：

```text
<配置前缀>/<owner>/<repo>/scopes/branch-<sha256(branch)前16字节的十六进制>/...
<配置前缀>/<owner>/<repo>/scopes/pr-<number>/...
```

配合 scoped `qiniu/actions-cache@v5` action，runnerd 会注入有序读取前缀和唯一写入前缀。可信分支依次搜索自身和默认分支 scope，且只能写入自身 scope；PR（包括 Fork PR）按 PR、自身 base branch、默认分支的顺序搜索，并且只能写入自己的 PR scope。这与 GitHub merge-ref cache 隔离语义一致，Fork 无法污染 base branch Cache。`pull_request_target`、`workflow_run`、`issue_comment` 及无法验证的元数据只能只读默认分支 scope。Kodo list 操作通过 `kodo:prefix` Condition 限定到已授权的前缀范围，授权范围外的缓存 Key 名称不可枚举。

#### 运维配置

```yaml
sandbox:
  regions:
    - id: us-south-1
      label: "United States · Dallas 1"
      sandbox_api_url: https://us-south-1-sandbox.qiniuapi.com
      s3_region: us-north-1
      s3_endpoint: https://internal-s3-las-us-north-1-dal.qiniucs.com

cache:
  sts_endpoint: https://sts-ov.qiniuapi.com
```

`sandbox.regions` 定义通过 `GET /sandbox/regions` 暴露给前端的公开 Sandbox 区域目录；S3 映射只保留在服务端，因为 endpoint 可能是内网地址。每个条目必须包含 `id`、`label` 和 `sandbox_api_url`。`s3_region` 与 `s3_endpoint` 是可选字段，但必须同时配置；只有同时配置的区域支持 Cache S3。必须至少配置一个 region。为了更好地隔离缓存，建议每个 GitHub installation 使用独立 Bucket。`cache.sts_endpoint` 是七牛 IAM 联邦凭证端点，用于签发短期凭证。

启用缓存的 Sandbox 必须能访问 runnerd 的 HTTPS `POST /cache/credentials`。`cache.credentials_url` 默认使用 `github.oauth.redirect_url` 的站点 origin 加 `/cache/credentials`；该地址不可用时需显式配置。更新后的 Action 通过注入的 `RUNS_ON_S3_CREDENTIALS_URL` 和 `RUNS_ON_S3_CREDENTIALS_TOKEN` 刷新短期凭据。加密刷新凭证绑定原 Job ID、Workflow Run ID、重跑批次、Runner 名称、原始请求、创建尝试、缓存配置和读写范围；停止、重试、修改缓存配置或轮换密钥后拒绝继续刷新。已签发的 STS 凭据仍有效至其自身到期。长期 AK/SK 不进入 Sandbox。初次签发及刷新失败会以 `cache_sts` 阶段写入请求时间线，仅保留安全错误分类和 HTTP 状态，不保存上游原文或密钥。

部署顺序：先发布配套 Action，再部署 runnerd；固定旧 Action commit 的工作流需更新引用。启动钩子保留工作流自己的 `AWS_*` 变量。此前通过这些变量读取缓存凭据的脚本需改用缓存专用变量。旧 Action 或只读取静态凭据的脚本不能自动刷新，一小时后可能失效。已有运行中的 Sandbox 不会自动获得刷新凭证，应在上线后重跑受影响任务。反向代理应允许 Sandbox 无浏览器登录访问该端点、透传 Authorization，且不得记录该请求头或缓存响应。刷新不会延长配置的 Sandbox 硬超时。

#### 在 GitHub Actions 工作流中使用缓存

使用 [`qiniu/actions-cache@v5`](https://github.com/qiniu/actions-cache) 替代 `actions/cache`。工作流中无需额外配置，runnerd 会自动注入 S3 凭证、有序读取前缀和唯一写入前缀作为环境变量：

```yaml
steps:
  - uses: qiniu/actions-cache@v5
    with:
      path: |
        ~/.cache/go-build
        ~/go/pkg/mod
      key: ${{ runner.os }}-go-${{ hashFiles('**/go.sum') }}
      restore-keys: |
        ${{ runner.os }}-go-
```

上传/下载并发可通过环境变量调优（以下为默认值）：

```yaml
env:
  UPLOAD_QUEUE_SIZE: "16"    # 并发上传分片数
  UPLOAD_PART_SIZE: "16"     # 分片大小，单位 MiB
  DOWNLOAD_QUEUE_SIZE: "16"  # 并发下载请求数
  DOWNLOAD_PART_SIZE: "16"   # 分片大小，单位 MiB
```

## GitHub App 设置

### 所需权限

| 范围         | 权限                | 访问级别     | 用途                                                             |
| ------------ | ------------------- | ------------ | ---------------------------------------------------------------- |
| Repository   | Actions             | Read-only    | 查询 job/run 状态、列出排队 job；接收 webhook 事件所需 |
| Repository   | Administration      | Read & write | 仓库级 runner 注册（spec 未设置 `runner_group` 时）              |
| Repository   | Metadata            | Read-only    | 识别仓库及其所属账户                                             |
| Repository   | Contents            | Read-only    | Sandbox Deploy：发现分支／Tag／Commit 来源、读取部署配置并检出固定版本源码 |
| Repository   | Pull requests       | Read-only    | 显示 PR 标题并解析 PR 部署来源                                        |
| Organization | Members             | Read-only    | 验证 active 组织所有者角色（`role: admin`），以开放组织 Settings 和 scoped 管理 |
| Organization | Self-hosted runners | Read & write | 组织级 runner 注册（spec 设置了 `runner_group` 时）              |

Deploy 新增 Contents 或 Pull requests 权限后，已有 Installation 的 owner 必须批准
权限更新。批准后若仍提示 `REAUTH_REQUIRED` 或无法加载仓库版本，先退出登录，再通过
GitHub 登录。公开仓库部署成功不证明私有仓库 Contents 权限已就绪。

设置 `github.app.slug` 可在用户 UI 中显示"安装 GitHub App"链接。使用 `github.allowed_repositories`（支持 `owner/repo` 或 `owner/*` 模式）限制哪些仓库可以使用此 runnerd 实例。

### OAuth 登录

`github.oauth` 用于启用内置控制台的 GitHub App OAuth 登录：

- 使用 GitHub App 的 **Client ID** 和 **Client Secret**。
- 将 App callback URL 设置为 `http://<host>:<port>/auth/github/callback`。
- 将 `auth.session_secret`（session 签名）和 `auth.encryption_key`（用户 secret 加密）设为不同的随机值。

首次 OAuth 登录会创建 `role: user` 的账户。使用 `--bootstrap-admin <github-user-id>` 将账户提升为管理员。

### Webhook 事件订阅

在 GitHub App 设置页面（**Settings → Developer settings → GitHub Apps → 你的 App → General**）中配置：

1. 将 **Webhook URL** 设置为 `https://<你的runnerd地址>/webhooks/github`。
2. 在 **Subscribe to events** 中勾选：
   - **Workflow jobs**（`workflow_job`）— **必需**，触发 runner 创建。
   - **Workflow runs**（`workflow_run`）— 可选，作为 `workflow_job` 丢失时的补偿信号。
3. 保存更改。

> **⚠️ 常见坑：** 如果没有订阅任何事件，GitHub 不会发送任何 webhook，job 将永远卡在 queued 状态。此配置在 **GitHub App 设置页面**，不是仓库的 webhook 设置。

## Webhook 与 Workflow 配置

1. 确保已按上述 [Webhook 事件订阅](#webhook-事件订阅) 配置好 GitHub App webhook，且 `webhook_secret` 与配置文件中的 `github.webhook_secret` 一致。
2. 使用与管理后台已配置并启用的 Runner 规格匹配的 labels。例如，配置相应公共规格后可使用：

```yaml
runs-on: [qiniu, ubuntu-24.04]
```

上述标准规格示例必须包含 `qiniu` label。自定义 spec 可以定义自己的
advertised labels 和 required labels。

runnerd 处理 `queued`、`in_progress` 和 `completed` 动作。对于 `workflow_run` 事件，runnerd 会列出该 run 下所有排队 job，并将尚未入队的匹配 job 创建 runner request。

启动前 REST 查询返回 `waiting`、`pending` 或 `requested` 时，请求保留排队状态，按指数退避复查且延迟有上限，不占用 Runner 资源或 lease。`in_progress` 只监测已有执行，不重复创建 Runner。后续 queued 投递可唤醒等待请求；没有新 webhook 也会自动复查。审批及并发等待超时由 GitHub 控制；未知状态或查询失败使用已配置的有限重试次数，耗尽后明确失败，不记为成功完成。HTTP 429 和 GitHub secondary rate limit 即使耗尽该次数也保持排队并按有上限的退避重试，限流解除后自动恢复。历史误标记录的定向恢复见[测试与排查指南](docs/zh/testing.md#等待中的-workflow-job)。

准入事务会同时授予 worker 创建租约。runnerd 在调用 Sandbox 前记录本次创建已发出，收到服务返回的 Sandbox ID 后立即入库。如果节点在保存 ID 前退出，接管节点会按原尝试标识查回。首次查不到时，任务保留在创建状态并继续占用配额，等待服务端确认。此时收到的停止请求也会等待资源查回并清理。确认上一次创建结果后才能开始新的尝试。

停止 Runner 时，节点也会取得数据库租约。接手节点从上一次确认的清理步骤继续，按已保存的 GitHub Runner 数字 ID 删除注册。如果删除响应丢失，同一个资源可能收到第二次删除请求。

Windows Runner 向 GitHub 发送 JIT 注册前，先在数据库记录本次尝试。接手节点按返回的 Runner 数字 ID 清理，也可以通过尝试专属标签和 Runner 名称查回 ID。查询为空时，请求保持 `stopping` 并继续占用配额。如果请求实际未送达 GitHub，或 100 个标签已用满且注册响应丢失，需要运维核实后再释放请求。JIT 凭据仅保存在内存中。

Runner 进程在接受任何 Job 之前结束时（例如 GitHub 终止了 listener 而 `run.sh` 仍返回 0，或 Sandbox 输出流中断且 GitHub 显示 Runner 空闲），runnerd 不把请求记为完成或失败，而是按同样的有限退避重试；重试前会先复查 Job 再创建 Sandbox。

新建 runner request（包括准入拒绝记录）只保存解析后的 GitHub 上下文，不保存 webhook 原文。历史兼容列 `github_payload_json` 及已有值继续保留，用于回填旧记录的元信息；此变更不会清理已有原文、请求历史或日志。

## Runner Spec 与匹配

Runner spec 通过管理 API 和控制台管理，**不在** `runnerd.yaml` 中配置。所有已启用 spec 都可供 `github.allowed_repositories` 放行的仓库按标签匹配。

- **公共名称绑定**：Admin 配置稳定公共模板名，Runnerd 按请求的有效 Sandbox 区域解析物理 ID。发布到 `/runner-specs` 是经过校验的明确选择。
- **固定 ID 引用**：Admin 配置明确的 `template_id`，它也可能指向公共模板。后台只保留一个“模板”字段，目录展示须验证模板实际为 public。新绑定及运行时启动须有非零的有效默认 BuildID；最新重建失败不会使已有默认构建失效。所有平台规格的标签、优先级和容量均可在后台维护，代码不再维护规格清单。新建绑定或发布需配置 Admin Sandbox 凭据，绑定不变的策略调整无需访问 Provider。
- **GitHub Runner Group**：spec 设置了 `runner_group` 时，runnerd 会在该 GitHub Group 中创建组织级 runner；否则创建仓库级 runner。它不是已退役的内部 Runner Group 模型。组织表单说明仓库级默认注册，提供实时组选择器，并生成 `group` + `labels` YAML。创建、修改组及重新启用时会先校验；启动前检查组及精确目标仓库的访问资格。Admin 平台规格面向多个组织，保留手动组名。详见 [GitHub Runner 组](docs/zh/platform-runner-specs.md#github-runner-组)。

> **⚠️ 个人账号注意：** `runner_group` 需要调用组织级 GitHub API。如果仓库属于个人账号（而非组织），必须将 `runner_group` 留**空**，否则组织组预检会拒绝启动。

- **Windows Runner（预览）**：labels 包含 `windows` 的 spec 走 Windows 启动路径：使用 PowerShell 启动脚本和 envd 默认用户，固定 ID 预检下载 Windows 版 Runner，且不要求 Docker。Windows 使用绑定单个临时 Runner 的 GitHub JIT 配置，不向来宾发送可重复使用的注册令牌；创建失败时仍由 runnerd 通过 API 清理。启动文件会在 Runner 启动前清空，但这不隔离同用户工作流对当前 Runner 自身凭据或进程内存的访问。请绑定 [`github-runner-windows-11`](templates/github-runner-windows-11/README.md) 模板 ID，labels 示例为 `self-hosted,windows,x64,qiniu,windows-11`。重建后的模板预装 MSYS2 UCRT64 GCC（`gcc`、`g++`），已加入 `PATH`，不包含 LLVM。网络诊断和 Web Console 暂不支持 Windows Sandbox。

匹配始终遵守 `required_labels ⊆ job_labels ⊆ labels`。迁移后的 Ubuntu 规格保留 `qiniu` 与准确 OS label 的要求，管理员修改目录时也会改变 workflow 契约。启用与公开发布是独立开关。

内部 Runner Group 和 Repository Policy 已移除。旧管理 API 现在统一返回
`404 Not Found`，旧 Admin 书签会重定向到 Runner Specs。它们不再属于受支持的
配置、匹配或恢复行为；当前代码会忽略任何遗留数据库对象。

数据库是唯一目录来源。启动只转换旧托管行一次，保留管理员策略及运行行为，不再恢复已修改或删除的规格。旧私有规格保留物理模板 ID，并清空不参与运行的公共名称，避免后续编辑校验失败。新安装的目录为空，需要明确创建。本次公开性调整不新增表结构或数据迁移，已有名称、ID 和展示开关保持不变。运行时沿用名称和 ID 规格原有的准备、Docker 与赞助行为，本次重构不增加这些策略开关。字段、迁移和校验详见[平台 Runner 规格管理](docs/zh/platform-runner-specs.md)。

支持的 workflow labels、发布状态和区域验证流程见[公共 Runner 模板](docs/zh/default-runner-templates.md)。

`GET /api/public/runner-templates` 无需登录即可返回数据库中已启用且开启展示的公共名称引用，包含配置并验证后的 large 名称引用。固定 ID 规格通过公开性验证后可进入受保护的 `/runner-specs` 目录，但不进入这个稳定名称 API。响应只包含稳定模板名、逻辑规格名及 workflow labels，不包含物理 ID 或凭据，重叠的源站请求共享一次数据库查询。查询完成后的新请求会重新读取目录。浏览器和代理可缓存成功响应 60 秒。依赖凭据的 `GET /user/sandbox/templates?region=<id>` 仍是独立的 scope 资源。

普通用户在 `/runner-specs` 只读浏览平台 Runner 规格及其工作流标签；该页面不提供
个人账号／Organization 选择，也不能修改平台规格的启用状态或并发策略。在
`/account/runner-specs` 或 `/organizations/{login}/runner-specs` 只管理对应作用域自有的
自定义规格。需要登录的 `/user/runner-specs` API 会组合已发布的公共平台规格，以及当前账户或可管理 Organization 自有的自定义规格。平台规格的
可用性和并发仍由 Admin 全局管理。作用域自定义
规格使用精确规范化后的 workflow labels，可以覆盖相同标签集合的全局规格；新建或
更换 template ID 时，只使用当前作用域显式配置或合法继承的 Sandbox credential
验证。`runner_group` 仅供 Organization 自定义规格使用。响应只会为调用者自己的
作用域自定义规格返回 template ID，绝不会暴露平台自定义规格的 template ID。
排队请求在启动前会重新加载并校验原先持久化的 source 与 scope，因此等待期间被
停用的规格不会启动 Runner。

Admin 创建时分别维护平台执行配置和公共可见性。只应服务单个账户或 Organization 的环境应创建为作用域自定义规格。

对于自定义 spec，`template_id` 应指向包含 GitHub runner 镜像的 Qiniu Sandbox 模板。创建沙箱时会使用 **Repositories → Runner readiness** 中显示的仓库 owner 有效 Sandbox service 检查模板访问权限。

## 管理控制台

内置 Web UI 提供：

| 路由                     | 说明                           |
| ------------------------ | ------------------------------ |
| `/admin/`                | 仪表盘：runnerd 运行时诊断与指标 |
| `/admin/reports` | 请求批次趋势、覆盖率、规格用量和 GitHub 账户／仓库排行，可下钻至具体请求。期间用量展示执行尝试时长、Runner 并发峰值和 GitHub Job 时长。参见[报表统计口径与限制](docs/runner-reports.md) · [PostgreSQL 后台统计与重建](docs/account-report-worker.md) |
| `/admin/accounts`        | 账户管理：列表、搜索、角色变更 |
| `/admin/github_accounts` | GitHub 实时返回的 GitHub App 安装账号 |
| `/admin/github_accounts/{installation_id}` | 单个 GitHub App 安装及其当前授权仓库 |
| `/admin/runner_requests` | Runner Request 历史、服务端筛选、游标分页滚动加载、全局状态指标、操作，以及按 Runner Name 或内部 Request ID 精确查找 |
| `/runner_request_metrics` | 仅限管理员访问的全局 Runner Request 状态和 Runner Spec 统计，不受列表筛选影响 |
| `/admin/runner_requests/{id}` | 单个 Runner Request 资源，聚合持久化状态、生命周期时间与清理耗时、启动环境快照（Sandbox 区域、解析后的物理模板 ID、模板版本与预装 Runner 版本）、经过自定义模板预检或官方自更新后的尽力而为实际运行 Runner 版本、结构化终止来源与可选进程退出码、诊断结论、带来源／采集时间的 GitHub Job 终态快照（历史记录回退到实时查询）、运行中 Sandbox 的有界按需网络探测和游标分页的完整时间线；每条 control/stdout/stderr 事件及其可选阶段标识都按时间顺序直接展示 |
| `/admin/runner_specs`    | 平台 Runner 规格管理与公开发布 |
| `/runner-specs` | 只读的平台 Runner 规格目录与工作流标签 |
| `/account/runner-specs`、`/organizations/{login}/runner-specs` | 管理个人或可管理 Organization 自有的自定义 Runner 规格 |
| `/organizations/{login}/fork-sponsorship` | 由 owner 管理可信 Fork 使用组织 Sandbox 执行托管 Runner 的赞助策略 |
| `/admin/sandbox_service` | Sandbox 服务配置               |
| `/admin/match`           | 针对当前已启用 Runner Spec 的标签匹配预览 |
| `/admin/audit`           | 审计事件历史 |
| `/admin/diagnostics`     | runnerd 运行时诊断，用于查看脱敏摘要、pprof discovery 和按需加载的 expvar |

`/` 始终是公开的 Qiniu CI Runner 产品首页。`/docs` 及其固定指南路由公开、同域，并提供英文和简体中文。普通用户 Jobs 首页位于 `/jobs`；其他受保护路由包括 `/repositories`、PR job 分组（`/github/{owner}/{repo}/pull_requests/{number}/jobs`）、账户设置（`/account/preferences`、`/account/sandbox-templates`、`/account/sandbox-instances`），以及对应的 `/organizations/{login}/...` 路由。未登录访问受保护路由时会显示独立的 GitHub 登录页，并在 OAuth 完成后返回原 URL。

Job 详情默认展示 **Runner 日志**，并保留 Web Console 和详细信息。Jobs 与后台请求详情共用事件时间线，混排 control、stdout、stderr，显示时间戳和阶段，支持日志流筛选、加载更早记录及活动期间每五秒增量刷新。`GET /user/runner_requests/{id}/events` 使用与 Job 详情相同的精确安装/仓库权限校验，返回与后台接口相同的事件分页。在 Jobs 面板中，任务名称链接到 GitHub Job，工作流名称链接到对应的 Run。独立 Job 详情页提供 **在 GitHub 查看 Job**；缺少 Job URL 时，若已知仓库和 Run ID，则提供 Workflow Run 跳转。runnerd 不再下载或重复展示 GitHub Actions 日志。已退役的 `/user/runner_requests/{id}/github-log` 接口返回 `404`。

Runner request 列表默认返回最新 100 行，单页最多 500 行，并且只读取公开 runner state 所需字段，不加载已保存的 webhook payload 或 Sandbox credentials。Admin 轮询使用 `(queued_at DESC, id ASC)` 索引；经过 repository 授权的普通用户轮询通过 `(github_installation_id, queued_at DESC, id ASC)` 分别查询每个 installation，再合并有界结果，同时保留精确的 installation/repository 授权关系。

## 常见问题排查

| 现象                                                 | 可能原因                                 | 解决方法                                                                           |
| ---------------------------------------------------- | ---------------------------------------- | ---------------------------------------------------------------------------------- |
| Job 一直卡在 **queued**，runnerd 日志无 webhook 记录 | GitHub App 未订阅事件                    | 进入 GitHub App 设置 → 勾选 **Workflow jobs** 事件                                 |
| `runner_group_permission_denied`（旧版：`github registration token: status 404`） | 无法访问 owner 组织的组，包括个人 owner 或 App 缺少权限 | 个人仓库清空 `runner_group`；组织仓库检查 App 安装及 Self-hosted runners 权限 |
| 日志中出现 `invalid signature`                       | Webhook secret 不匹配                    | 确保 `github.webhook_secret` 与 GitHub App/仓库 webhook 设置中的 secret 一致       |
| `runner_capacity` 事件 | 全局、规格、账户或仓库并发达到上限 | 根据 `last_error_code` 判断受限维度，等待容量释放或调整该维度的限额 |
| 沙箱创建失败                                         | 仓库 owner 没有有效的 Sandbox service    | 打开 **Repositories**，选择账户或组织并完成 **Runner readiness**；管理员也可在 `/admin/sandbox_service` 配置适用的兜底 |
| GitHub 报告 self-hosted runner 失联                  | Runner、Sandbox 或其网络链路停止上报心跳 | 打开 **Admin → Runner 请求**，用 GitHub 显示的 Runner Name（如 `e2b-101445685709`）精确查找请求，再检查诊断结论和生命周期时间线 |

请求仍为 `running` 时，管理员可在详情页对 GitHub API、Ubuntu 软件源或 LLVM APT 主机执行固定目标探测。探测仅作为诊断证据：最多运行 10 秒，下载和命令 stdout/stderr 合计输出分别限制为 64 KiB；同一 Sandbox/PID attempt 每 30 秒最多执行一次，结果保留在运行记录中，且绝不改变或延长 Runner 生命周期。

更多本地调试步骤请参阅 [docs/zh/testing.md](docs/zh/testing.md)。

## Docker

容器镜像仅使用文件配置。将 `runnerd.yaml` 和引用的密钥文件挂载到容器中：

```bash
docker run --rm -p 25500:25500 \
  -v "$PWD/runnerd.yaml:/etc/runnerd/runnerd.yaml:ro" \
  -v "$PWD/secrets:/etc/runnerd/secrets:ro" \
  ghcr.io/qiniu/ci-runner
```

## 构建与开发

```bash
task deps          # 安装 Go 依赖
task ui-deps       # 安装 UI 依赖
task build         # 构建 runnerd（内嵌生产 UI）
task ui-production-smoke # 在 Chromium 中执行生产 UI bundle
task ui-terminal-fault-test # 使用 Chromium 和本地真实 PTY 验证计时断流
task dev           # 启动本地开发环境（runnerd + Vite + smee）
task lint          # 运行代码检查
task test          # 重建 UI + 运行全部测试（Go race detection + Bun UI tests）
task docker-check  # 验证服务 Dockerfile
task release-check # 验证发布构建
```

`task lint` 中的 `staticcheck` 使用 `go.mod` 声明的 Go 版本，与 CI 保持一致。

`Check` workflow 验证应用改动。`Template Check` 仅在相关构建、模板、脚本文件变更或手动触发时运行源码测试、上游兼容性和 Dockerfile 检查；它不构建或发布镜像，镜像仓库错误会在独立 job 中保留。参见 [CI 检查范围](docs/zh/testing.md#ci-检查范围)。

单独运行 UI 测试时使用 `cd ui && bun run test`。修改 UI 依赖、Vite/Rollup 配置或
生产静态资源加载逻辑后，还要运行 `task ui-production-smoke`。

修改终端回放、重连或空闲清理后，运行 `task ui-terminal-fault-test`。
该任务需要 Linux/macOS 上的 Go、Bun 和 Python 3；场景、产物与生产验收边界见
[终端计时断流回归](docs/zh/testing.md#终端计时断流回归)。

### 沙箱模板

| 模板                                   | 说明                                          |
| -------------------------------------- | --------------------------------------------- |
| `templates/github-runner-ubuntu-slim`  | 同时提供标准 20 GiB 与 large 80 GiB 构建配置的 Ubuntu Slim x64 源码 |
| `templates/github-runner-ubuntu-22.04` | 同时提供标准 20 GiB 与 large 80 GiB 构建配置的 Ubuntu 22.04 x64 源码 |
| `templates/github-runner-ubuntu-24.04` | 同时提供标准 20 GiB 与 large 80 GiB 构建配置的 Ubuntu 24.04 x64 源码 |
| `templates/github-runner-ubuntu-26.04` | 同时提供标准 20 GiB 与 large 80 GiB 构建配置的预览版 Ubuntu 26.04 x64 源码 |

对外的 `ubuntu-latest-large` Runner Spec 是映射到
`github-runner-ubuntu-24-04-large` 物理模板的逻辑标签，不会新增源码目录或构建目标。

修改 Python/pipx 安装方式时，运行 `task template-python-test`，通过 Docker 和网络验证
pipx 与 apt 管理的 Python 包相互隔离。
先运行 `task template-check-all`，再通过 `task template-build-all` 默认以 4 并发构建
8 个 Ubuntu 模板（加 `INCLUDE_WINDOWS=1` 包含 Windows），或通过单个 `task template-build-ubuntu-*` target 执行一次真实 qshell
Sandbox 构建。发布与
远程构建超时后的缓存续跑、发布与 smoke 命令见
[公共 Runner 模板](docs/zh/default-runner-templates.md)。公共安装代码和
Actions Runner 版本固定值位于 `templates/common/`。
构建命令先在本机下载并校验官方 Runner 归档，再以较小的 COPY 分片上传，
远端拼接后会再次校验完整归档。
该固定版本仍是经过测试的预装基线。公共名称规格使用该基线并依赖常规模板重建；私有 ID 规格在注册前解析并校验 GitHub 官方 Runner 归档，
在当前 Job 能被领取前替换过期的可写副本。两条路径在注册后都继续保留 GitHub
官方自更新能力。

Fenno 通过 `.fennoai.yml` 和项目内 `maintain-actions-runner` Skill 每天检查官方
Runner 稳定版。确定性更新器验证 Linux x64 与 Windows x64 归档，同步 pin，生成
兼容性清单并通过模板检查后，维护唯一的 `automation/actions-runner-update` PR。
相同提案不重复提交，当前 PR head 的 Check 和 Template Check 必须全部通过；
review 和合并由人工完成。
手动 `Actions Runner Update` 工作流只验证提案，不推送分支、创建 PR 或发布模板。

启用前确认 Fenno 的实际时区、权限和单任务执行限制。源码自动化不接收生产 Sandbox
凭据；合并后由 operator 在本地使用现有构建、发布、catalog 和 smoke Task 完成
双区域推广，在版本化发布记录中保留真实 Job 证据。完整启用、资产校验、no-op、失败
恢复与验收边界见[公共 Runner 模板](docs/zh/default-runner-templates.md#自动创建-runner-基线更新-pr)。

模板源码验证要求 Node.js 24，模板构建要求 qshell 2.21.0 或更高版本。
Ubuntu 模板发布时，标准模板须有至少 20 GiB 可用空间，large 模板须有至少 80 GiB（`runnerd.min_free_disk_mb`）。
qshell 2.21.0 每次构建都通过 `min_free_disk_mb` 请求对应的验收值，同名重建也会应用该参数。
发布和 catalog 检查用验收值筛查总容量，发布前还须在新的 Sandbox 中实测 runner 的可用空间。
2.337.0 基线已完成双区域、8 模板重建、catalog、标准
workflow 与 large workflow 门槛，证据保留在
[Issue #93](https://github.com/qiniu/ci-runner/issues/93)。

## 文档

| 文档                                                                                   | 说明                                                    |
| -------------------------------------------------------------------------------------- | ------------------------------------------------------- |
| [站点指南](https://runner.qiniuinc.com/docs)                                           | 托管版快速开始、runnerd 部署、Workflow 示例、组织 Fork 赞助、自定义模板全流程、故障排查和 managed labels |
| [docs/zh/testing.md](docs/zh/testing.md)                                               | 本地测试、GitHub App/OAuth 设置、webhook 转发、故障排查 |
| [docs/zh/deployment-smoke.md](docs/zh/deployment-smoke.md)                             | 生产环境就绪检查清单                                    |
| [docs/zh/deployment.md](docs/zh/deployment.md)                                         | Sandbox Deploy 配置和当前控制面 API                      |
| [docs/zh/default-runner-templates.md](docs/zh/default-runner-templates.md)             | 公共模板 labels、qshell 发布流程、区域 smoke 和回滚     |
| [docs/zh/runner-architecture-comparison.md](docs/zh/runner-architecture-comparison.md) | 架构图及与 ARC / Fireactions 的对比                     |
| [docs/zh/runner-implementation-review.md](docs/zh/runner-implementation-review.md)     | 实现状态与 schema 迁移说明                              |

## 许可证

Qiniu CI Runner 基于 [Apache License 2.0](LICENSE) 开源。

## 社区与贡献

我们欢迎各种形式的贡献，包括 Bug 报告、功能建议、文档改进和代码提交。

- **发现问题或有新想法？** —— 前往 [GitHub Issues](https://github.com/qiniu/ci-runner/issues) 报告问题或提出建议。
- **想改进代码或文档？** —— 提交 [Pull Request](https://github.com/qiniu/ci-runner/pulls)，与我们一起完善 Qiniu CI Runner。
- **想交流使用经验？** —— 扫描下方二维码，加入交流群。

---

<p align="center">
  <img src="./docs/assets/qrcode.png" width="220" alt="Qiniu CI Runner 交流群二维码" />
</p>
<p align="center">
  <em>扫描上方二维码加入交流群，与维护者和社区用户一起交流使用经验和改进建议。</em>
</p>
