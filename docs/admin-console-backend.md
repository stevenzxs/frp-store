# FRP 管理后台后端实现说明

本文档记录管理后台（`/api/v2/admin/*`）后端接口、数据模型、权限与系统设置的实现方式，以及需要前端/运维知晓的配置开关与限制。

## 1. 接口与双协议包装

- 管理后台接口全部为 `POST /api/v2/admin/*`，路由注册在 `biz/master/configure_router.go` 的 v2 路由组下，统一经过 `JWTAuth + AuthCtx + RBAC + AdminPermission`。
- 请求与响应通过 `services/app.WrapperAdmin` 处理，同时支持：
  - `application/x-protobuf`：请求 `proto.Unmarshal`/`binding.ProtoBuf`，响应 `c.ProtoBuf(200, resp)`。
  - `application/json`（默认）：请求 `protojson.Unmarshal`（接受 camelCase，空 body 视为空消息），成功响应 `protojson.Marshal`（camelCase、int64 为字符串、枚举 code 输出数字），失败响应顶层 `{"status":{"code":<RespCode>,"message":"..."}}`。
- HTTP 状态码：业务/参数校验 400，未认证 401（`RESP_CODE_UNAUTHORIZED=6`），无权限 403（`RESP_CODE_FORBIDDEN=9`），不存在 404，冲突/已存在 409，内部错误 500。
- 新增 `idl/api_admin.proto`，生成 `pb/api_admin.pb.go` 与 `www/src/lib/pb/api_admin.ts`（含导出接口 `ExportAdminDataResponse`）。

### 接口清单

| 路径 | 请求 | 权限（菜单/按钮 code） |
| --- | --- | --- |
| `/admin/permissions/catalog` | `{}` | 管理员类登录即可 |
| `/admin/overview/get` | `{range_days}` | `admin:overview` |
| `/admin/options/get` | `{user_id?,only_verified_domains?}` | 管理员类且具备任一列表权限 |
| `/admin/nodes/list` | `{page,page_size,keyword,status,region,sort}` | `admin:node:view` |
| `/admin/nodes/create` | `{name,code,region,status,remark,gateway?}` | `admin:node:create` |
| `/admin/nodes/update` | `{id,name,region,status,remark,expected_version}` | `admin:node:update` |
| `/admin/nodes/check` | `{id}` | `admin:node:update` |
| `/admin/nodes/delete` | `{id}` | `admin:node:delete` |
| `/admin/nodes/export` | 同 list 过滤条件 | `admin:node:export` |
| `/admin/nodes/install` | `{name,code,region,remark,ssh_host,ssh_port,ssh_user,ssh_password,api_url,release_tag,binary_source,gateway?}` | `admin:node:create` |
| `/admin/nodes/install/status` | `{task_id}` | `admin:node:view`（仅任务创建管理员可查） |
| `/admin/nodes/gateway/ensure` | `{id,gateway?}` | `admin:node:update` |
| `/admin/downloads/get` | `{release_tag?}` | `admin:download:list` |
| `/admin/tunnels/list` | `{page,page_size,keyword,protocol,status,sort}` | `admin:tunnel:view` |
| `/admin/tunnels/create` | `{name,protocol,user_id,node_id,local_address,local_port,remote_port,domain_id,idempotency_key,bandwidth_limit_mbps,quota_bytes}` | `admin:tunnel:view` |
| `/admin/tunnels/update` | `{id,expected_version,local_address,local_port,bandwidth_limit_mbps?,quota_bytes?}` | `admin:tunnel:toggle-status` |
| `/admin/tunnels/toggle` | `{id,expected_version,stopped}` | `admin:tunnel:toggle-status` |
| `/admin/tunnels/delete` | `{id,expected_version}` | `admin:tunnel:delete` |
| `/admin/tunnels/export` | 同 list 过滤条件 | `admin:tunnel:export` |
| `/admin/tunnels/traffic-packages/grant` | `{id\|tunnel_id\|frp_client_proxy_id,package_bytes?,package_id?,note?}` | `admin:tunnel:toggle-status` |
| `/admin/domains/list` | `{page,page_size,keyword,verify_status,dns_status,sort}` | `admin:domain:view` |
| `/admin/domains/create` | `{hostname,user_id}` | `admin:domain:create` |
| `/admin/domains/verify` | `{id}` | `admin:domain:recheck` |
| `/admin/domains/check-dns` | `{id}` | `admin:domain:recheck` |
| `/admin/domains/delete` | `{id}` | `admin:domain:delete` |
| `/admin/domains/export` | 同 list 过滤条件 | `admin:domain:view` |
| `/admin/users/list` | `{page,page_size,keyword,role,status,sort}` | `system:user:view` |
| `/admin/users/create` | `{username,email,role,status,password}` | `system:user:create` |
| `/admin/users/update` | `{id,username,email,role,status}` | `system:user:update` |
| `/admin/users/toggle-status` | `{id,status}` | `system:user:toggle-status` |
| `/admin/users/delete` | `{id}` | `system:user:delete` |
| `/admin/users/reset-password` | `{id,password_mode,password}` | `system:user:reset-password` |
| `/admin/users/export` | 同 list 过滤条件 | `system:user:export` |
| `/admin/roles/list` | `{page,page_size,keyword,status,sort}` | `system:role:view` |
| `/admin/roles/create` | `{name,key,description,status}` | `system:role:create` |
| `/admin/roles/update` | `{id,name,description,status}` | `system:role:update` |
| `/admin/roles/delete` | `{id}` | `system:role:delete` |
| `/admin/roles/menu-permissions/get\|save` | `{role_id,codes?}` | `system:role:view` / `system:role:assign-permission` |
| `/admin/roles/button-permissions/get\|save\|reset` | `{role_id,codes?}` | `system:role:view` / `system:role:assign-permission` |
| `/admin/menus/list` | `{keyword,type,status,page,page_size}` | `system:menu:view` |
| `/admin/menus/create\|update\|delete` | 菜单字段 / `{id}` | `system:menu:create\|update\|delete` |
| `/admin/settings/get` | `{}` | `system:setting:view` |
| `/admin/settings/update` | `{general,email,security}` | 按变更段校验 `system:setting:update-general` / `system:setting:update-email` |
| `/admin/settings/test-email` | `{to}` | `system:setting:test-email` |
| `/admin/settings/rotate-key` | `{}` | `system:setting:rotate-key` |

认证与用户自助补充：

- `POST /api/v2/auth/login`：新增 `remember`（true 使用 `CookieAge` 持久 Cookie，false 会话 Cookie，同时仍返回 token）与管理员 2FA 用的 `email_code`。
- `POST /api/v2/auth/register`：首管理员不用验证码；普通注册受 `APP_ENABLE_REGISTER` 与系统设置 `email.register_email_code_enabled` 控制；密码至少 8 位且包含字母与数字；支持可选 `confirm_password`。
- `GET /api/v2/auth/register-status`：新增 `initialized/first_run/register_enabled/mode/first_admin_code_required/smtp_configured`。
- `POST /api/v2/auth/send-email-code`：新增 `purpose`（`login` 向已注册邮箱发送登录验证码；`register`/空保持注册防枚举行为；关闭注册验证码时返回明确错误）。
- `POST /api/v2/auth/forgot-password`：占位接口，只校验邮箱格式并返回通用成功，不实际改密。
- `POST /api/v2/user/change-password`：自助改密（双协议），校验当前密码与新密码强度并记录最近密码历史。
- `POST /api/v2/user/get`：顶层新增 `role_key/role_name/menu_permissions/button_permissions/permission_version`。

## 2. 数据模型、迁移与默认权限

新增迁移表（`models/db.go` 的 `migrateCore`）：

- `roles`：`ID/Key/Name/Description/Status/IsSystem/CreatedAt/UpdatedAt`。
- `menus`：`ID/Name/Code/Type/ParentCode/Path/Icon/Sort/Status/CreatedAt/UpdatedAt`；`(type, code)` 唯一，用于同时支持 33 项菜单与 36 项按钮中重复出现的 `system:setting:view`。
- `role_menu_permissions`：`(role_key, menu_code)` 主键。
- `role_button_permissions`：`(role_key, permission_code)` 主键。
- `user_password_histories`：保存最近密码哈希，管理员自定义重置时校验不可与最近 3 次密码重复。
- `agents` 新增维护元数据列 `node_code/region/remark/maintenance`（AutoMigrate 自动加列）。
- `users` 新增 `role_key/last_login_at/login_failed_count/locked_until`，新增 `STATUS_PENDING(3)`。

种子（幂等，也可调用 `models.SeedAdminData(db)`）：

- 6 个系统角色：`super_admin`（超级管理员）、`ops_admin`（运维管理员）、`domain_admin`（域名管理员）、`auditor`（审计员）、`user`（普通用户）、`guest`（访客，默认 disabled）。
- 7 个目录节点（`group:console`、`group:ops`、`group:system`、`group:devops`、`group:network`、`group:application`、`group:account`）+ 33 个菜单节点 + 36 个按钮节点 = 76 个菜单管理节点。按钮节点 `parent_code` 指向对应菜单 code（`system:setting:view` 因菜单与按钮 code 相同，为避免自引用父节点挂到 `group:system` 目录）。
- 默认权限与 `www/src/lib/admin/permissions.ts` 完全一致：`super_admin` 33 菜单/36 按钮；`ops_admin` 9 菜单/27 按钮；`domain_admin` 4 菜单/7 按钮；`auditor` 5 菜单/7 按钮；`user` 7 菜单/0 按钮；`guest` 1 菜单/0 按钮。
- 新增菜单权限 `admin:download:list`（软件下载，`/admin/downloads`，icon `download`，运维管理分组 sort 6）；已有 DB 重启时 `models.SeedAdminData` 的幂等 `OnConflict DoNothing` 插入会自动补入该菜单节点，`super_admin` 的权限列表由 `services/dao/admin.go` 实时返回全部 codes，无需回填；其他默认角色菜单/按钮数保持不变。
- 权限校验实时从数据库读取角色权限，保存后下一次请求立即生效；`permission_version` 随权限保存递增并写入 `system_settings`。

用户角色映射：`UserEntity.RoleKey` 未设置时按旧 `Role` 回退（`admin`→`super_admin`，`normal`→`user`）；管理员类角色（含自定义非 `user`/`guest` 角色）在 legacy `Role` 字段写 `admin`，`IsAdmin()` 对管理员类角色返回 true。

## 3. 认证与 2FA

- 登录失败锁定：默认连续 5 次密码错误锁定 15 分钟，阈值/时长实时读取系统设置 `security.login_failure_limit/login_lock_minutes`；成功登录清零并写入 `LastLoginAt`；非启用状态用户禁止登录（错误文案不泄露账号状态）；锁定期间返回包含剩余分钟数的明确错误。
- 双因子认证：默认关闭。开启后管理员类用户登录需提供 `email_code`，通过 `send-email-code` 的 `purpose=login` 发送到管理员已注册邮箱（5 分钟有效、60 秒冷却、一次性、5 次错误失效），未携带时登录响应 `two_factor_required=true`。
- `APP_REQUIRE_EMAIL_CODE_FOR_FIRST_ADMIN`（默认 `false`）：首个管理员注册默认无需邮箱验证码（与设计稿一致）；设为 `true` 时首次初始化管理员也强制校验 `email_code`，若未配置 SMTP 会返回明确错误，不静默忽略该开关。

## 4. 系统设置与密钥轮换

- 持久化复用 `system_settings`：新增 `general_settings`、`security_settings`、`jwt_signing_key`、`jwt_key_version`、`permission_version`；`smtp_config` 扩展 `encryption`（`ssl_tls/starttls/none`）与 `register_email_code_enabled`（默认 true），保留旧 `use_tls` 字段兼容。
- 默认值：`default_theme=light`、`show_footer=true`、`watermark=false`、`smtp_port=465`、`encryption=ssl_tls`、`register_email_code_enabled=true`、`two_factor_enabled=false`、`key_rotation_days=90`、`login_failure_limit=5`、`login_lock_minutes=15`、`last_key_rotated_at=0`。
- `settings/get` 永不回显 SMTP 授权码，只返回 `auth_code_configured`。`settings/update` 中 `auth_code` 留空表示保留原授权码；启用 2FA 前校验 SMTP host 与发件邮箱已配置；保存后写入数据库并 `SetRuntimeConfig` 热生效。
- 通用设置通过 `/api/v2/platform/baseinfo` 的 `default_theme/show_footer/page_watermark` 字段公开。
- `settings/test-email` 复用当前已保存 SMTP 配置，支持 `ssl_tls/starttls/none` 三种加密方式；发送函数为可替换变量 `admin.TestEmailSender` 便于测试 mock。
- `settings/rotate-key` 生成 32 字节随机密钥（hex，64 字符）仅返回一次，持久化其 SHA-256 哈希与毫秒时间戳并递增 `jwt_key_version`；新签发 token 携带 `kv` claim，轮换后旧 token 校验失败返回 401，用户重新登录即可获得新 token。

## 5. 导出接口

所有导出为 `POST`，请求复用对应列表过滤条件，响应 `ExportAdminDataResponse{filename, content}`（`content` 为 CSV 字符串，无 BOM）：

- `/api/v2/admin/users/export`：`用户名,邮箱,角色,状态,注册时间,最后登录`
- `/api/v2/admin/nodes/export`：`节点名称,标识,区域,状态,负载,隧道数,版本,更新时间,网关名称,网关ID,默认地址,监听地址,监听端口,共享状态,共享协议,共享端口范围`（前 8 列保持原口径，追加列在无网关时为空）
- `/api/v2/admin/tunnels/export`：`隧道名称,协议,状态,所属用户,中转节点,公网入口,内网目标,更新时间`
- `/api/v2/admin/domains/export`：`域名,所属用户,验证状态,DNS状态,绑定隧道,添加时间,最后检查时间`

## 6. 已知口径与限制

- 节点隧道数按 `frp_clients.agent_id == agent_id` 的 `frp_client_proxies` 数量统计；节点负载取 `AgentMetricsCache.Latest` 的 CPU 百分比（无数据 -1）；节点版本取控制连接上报的程序版本。
- 管理员新建隧道时若目标用户没有设备节点，会自动创建一个默认设备节点用于承载 `FRPClient`（设备节点不自动创建网关）。
- 管理后台新建隧道（`POST /api/v2/admin/tunnels/create`）的 `node_id` 必须是共享网关的 `frp_server_id`：`options/get` 新增 `gateways`（`id=frp_server_id`、`name`、`node_id`、`node_name`、`shared`、`protocols`、`port_range_start/end`、`connect_urls`、`bind_addr`、`bind_port`，共享网关排在前面），旧 `nodes`（Agent 列表）字段保留兼容。`options/get` 的 `domains` 补充 `user_id`、`user_name`、`verify_status`、`verified`、`bound` 字段，并支持请求参数 `user_id`（按目标用户过滤）与 `only_verified_domains`（仅已验证域名）。
- 管理员隧道状态映射：`running`→running，`syncing`→pending_update，`waitingDevice`→pending_connect，`nodeOffline`→node_offline，`failed`→apply_failed，`stopped`→stopped。
- `domains` 的 `bound_at` 取所有权验证时间 `VerifiedAt`（当前模型没有独立绑定时间字段）；`dns_status` 映射为 `matched→pointed`、`unconfigured→pending_cname`、其他→`unchecked`。
- `menus` 的 `code` 唯一约束为 `(type, code)`，因为系统设置菜单与按钮权限共用 `system:setting:view`。

## 7. 交付文件与验证结果

主要新增/修改文件：

- 协议与生成物：`idl/common.proto`、`idl/api_auth.proto`、`idl/api_user.proto`、`idl/api_admin.proto`、`pb/*.pb.go`（新增 `pb/api_admin.pb.go`）、`www/src/lib/pb/api_admin.ts` 及更新后的 `api_auth.ts`/`api_user.ts`/`common.ts`。
- 后端实现：`biz/master/admin/*`（common/permissions/roles/menus/users/nodes/tunnels/domains/overview/settings、downloads_handler、node_install_*）、`biz/master/auth/{login_user_handler,register_user_handler,send_email_code_handler,forgot_password_handler,helpers}.go`、`biz/master/user/{get_user_info_handler,change_password_handler,sign_token_handler}.go`、`biz/master/configure_router.go`、`biz/master/console/tunnels_handler.go`、`biz/master/platform/{get_platform_info_handler,runtime_config_handler}.go`。
- 模型与基础：`models/{admin,admin_seed,user,agent,enums,system_setting,db}.go`、`services/dao/{admin,console_tunnel,frp_client,query,system_setting,user}.go`、`services/app/helper.go`、`services/mailer/mailer.go`、`middleware/{jwt,rbac,admin_permission}.go`、`common/{request,response}.go`、`conf/{settings,helper}.go`、`defs/{admin_permissions,rbac_consts}.go`。
- 测试：`biz/master/admin/admin*_test.go`、`biz/master/auth/auth_flags_test.go`、`biz/master/user/change_password_handler_test.go`。

验证结果：

- `go build ./...`：通过。
- 受影响包 `go test`：`biz/master/admin`、`biz/master/auth`、`biz/master/user`、`biz/master/console`、`biz/master/platform`、`biz/master`、`services/dao`、`services/mailer`、`middleware` 全部通过。
- 全量 `go test ./...`：除既有 Windows 环境/文件锁问题外通过；失败项为 `biz/agent`、`biz/master/wg`、`biz/master/worker`、`models`、`services/agentrpc`、`services/workerd`、`utils`、`utils/logger` 中与 TempDir 清理/文件占用相关的既有失败，以及 `services/wg`、`cmd/frpp/shared` 的既有测试编译失败（`syscall.Kill`/`newPingTestWG` 等），均与本次管理后台改动无关。

## 8. 软件下载与节点 SSH 自动安装

### 8.1 配置项（`conf/settings.go`，`DecodeConfig` 读取）

- `APP_RELEASE_REPO`：默认 `stevenzxs/frp-store`；`APP_DOCKER_IMAGE`：默认 `ghcr.io/stevenzxs/frp-store`；`APP_RELEASE_PROBE`：默认 `true`，关闭后下载探测返回 `unknown`。
- `MASTER_PUBLIC_API_URL`：可选，优先于请求推导的 Master 对外 API 地址（如 `http://1.2.3.4:9881` / `https://frp.example.com`）。
- `AGENT_INSTALL_BINARY_SOURCE`：默认 `auto`（`auto|github|master`）。
- `NODE_INSTALL_CONCURRENCY`：默认 `3`；`NODE_INSTALL_WAIT_ONLINE_SECONDS`：默认 `60`。

### 8.2 软件下载 `POST /api/v2/admin/downloads/get`

- 权限 `admin:download:list`；请求可选 `release_tag`（空则当前 `RuntimeConfig.AgentReleaseTag` → `conf.GetReleaseTag()` 默认 `alpha`）。
- 响应返回 `git_version/git_commit/build_date/release_tag/default_release_tag/repo/docker_image/github_proxy_url/release_status/rows`。
- 固定 18 行：`component ∈ master/agent/client` × `os ∈ linux/windows/darwin` × `arch ∈ amd64/arm64`；master/agent 使用 `frp-panel-{os}-{arch}[.exe]` 与 Docker 镜像 `{APP_DOCKER_IMAGE}:{tag}` 及 master/agent 启动命令（agent 用 `--api-url`）；client 使用 `frp-panel-client-{os}-{arch}[.exe]` 且 docker 字段为空。
- `download_url` 直连 GitHub：`latest` 用 `/releases/latest/download/{asset}`，其他 tag 用 `/releases/download/{url.PathEscape(tag)}/{asset}`；`github_proxy_url` 仅单独返回供前端可选展示。
- 发布探测：默认请求 GitHub API `GET https://api.github.com/repos/{repo}/releases/tags/{tag}`（`latest` 用 `/releases/latest`），4s 超时 + 5 分钟内存缓存 + 环境代理；200→`published`，404→`unpublished`，其他/网络错误/禁用→`unknown`；`availability` 映射为 `available/unpublished/unknown`。探测函数包级变量 `AdminReleaseProbe` / `AdminReleaseStatusFetcher` 可替换，单测不访问真实网络。

### 8.3 节点 SSH 自动安装

- `POST /api/v2/admin/nodes/install`（`admin:node:create`）校验参数并复用 `newAdminAgentIdentity` 创建 Agent（UUID AgentID + 64 位 hex Secret），随后异步执行内存任务（`map[taskID]*InstallTask`，不持久化，任务结构与响应不含 SSH 密码/Agent Secret），立即返回 `{status, task_id, node, state:"pending", message}`。
- 安装步骤：`connect`（SSH 连接，中文分类错误）→ `probe`（`uname -s`/`uname -m`，仅 Linux，架构映射 x86_64→amd64、aarch64/arm64→arm64、armv7l/armv6l/riscv64）→ `download`（`github` 节点上 curl/wget 下载 `frp-panel-linux-{arch}` 到 `/tmp/frp-panel.new`；`master` 将 `os.Executable()` 经 SSH stdin 流式上传，要求 Master `linux` 且架构一致；`auto` 优先 GitHub，失败且满足条件自动回退 Master）→ `install`（`root` 直接执行，非 root 用 `sudo -S -p '' sh -s` 经 stdin 先发密码行再接脚本；写 `/usr/local/bin/frp-panel` 与 `/etc/frpp-v02/agent.env` 0600（`AGENT_ID/AGENT_SECRET/AGENT_API_URL`），执行 `frp-panel install agent --env-file ...`）→ `start`（`/usr/local/bin/frp-panel start agent` 并校验 `systemctl is-active frpp-agent-v02`）→ `wait_online`（轮询控制连接或 `LastSeenAt ≤ 90s`，默认最长 60s）。
- 创建安装任务时即在同一事务内创建 Agent 与默认网关（见 §10）。安装/启动阶段之前失败（连接、探测、取二进制）在同一事务内先删除默认网关再删除 Agent，并在任务 message 中说明“已回滚删除新创建的 Agent 节点记录及默认网关”；进入安装/启动后失败保留 Agent 与默认网关（列表离线），等待上线超时同样保留两者并提示检查 Master 对外地址/网络/防火墙/systemd 日志（message 含“默认网关已保留”）。
- Master 对外地址优先级：请求 `api_url`（`conf.ParseAgentAPIURL` 校验）→ `MASTER_PUBLIC_API_URL` → 请求推导（`X-Forwarded-Proto`/TLS + `X-Forwarded-Host`/`Host`，保留端口；不使用 `MASTER_RPC_HOST`）；回环地址允许但记录提示，实际使用的 `api_url` 会出现在任务 detail/提示中便于排障。
- `POST /api/v2/admin/nodes/install/status`（`admin:node:view`）按 `task_id` 返回任务状态、消息、最新节点与 6 个步骤状态；未知任务返回 404，任务按创建管理员隔离。
- 安全说明：MVP 使用 `ssh.InsecureIgnoreHostKey()`，生产需自行确认网络可信或后续接入主机指纹校验；真实 SSH/systemd 安装链路仅能在 Linux 目标节点上验证，当前仓库单测使用可替换 fake SSH 执行器覆盖。

## 9. 隧道带宽限制、出站流量配额与流量包

### 9.1 接口变更（`idl/api_console.proto`、`idl/api_admin.proto`、`idl/api_user.proto`）

- 控制台（`/api/v2/console/*`）：
  - `CreateConsoleTunnelRequest` 新增 `bandwidth_limit_mbps`（0..1000 Mbps，0 表示不限）与 `quota_bytes`（0 或 1MB..10TB，0 表示不限；创建时 >0 会设置 `quota_cycle_started_at=now`）。
  - `ConsoleTunnelItem` 新增：`bandwidth_limit_mbps`、`quota_bytes`、`quota_cycle_started_at`、`quota_cycle_ends_at`、`quota_cycle_used_out_bytes`、`package_balance_bytes`、`quota_remaining_bytes`、`quota_blocked`、`quota_blocked_at`、`quota_unlimited`、`stopped`（时间戳均为 Unix 毫秒；`stopped` 仅表示手动停用，实际停止状态为 `stopped || quota_blocked`）。
  - `POST /api/v2/console/tunnels/traffic-packages/purchase`：请求 `{tunnel_id|frp_client_proxy_id, package_bytes?, package_id?}`，严格校验隧道属于当前用户；支付尚未接入，按方案 A 立即到账（`source=console_purchase`），返回更新后的 `tunnel` 与 `message`（提示支付未接入/直接到账，实际恢复时追加已自动恢复）。
  - `GET /api/v2/platform/tunnel_plans`（登录可读）：返回 `bandwidth_options`（0/1/2/5/10/20 Mbps）、`quota_options`（0/1/2/5/10/20/50 GB / 30 天）、`package_options`（1/5/10/50 GB，`id=1gb|5gb|10gb|50gb`，含 `bytes/gb/label`）、`quota_cycle_days`、`min_package_bytes`、`max_package_bytes`、`max_bandwidth_mbps` 与 `note`。
- 管理端（`/api/v2/admin/*`，JSON 响应为 ProtoJSON camelCase）：
  - `AdminTunnelItem` 新增与控制台同名、字段号 17~27 一致的字段；`CreateAdminTunnelRequest` 新增 `bandwidth_limit_mbps`、`quota_bytes`；`UpdateAdminTunnelRequest` 新增可选 `bandwidth_limit_mbps`、`quota_bytes`（可不传本地地址端口仅更新配额/带宽；0→>0 设置周期起点并清零当期用量）。
  - `POST /api/v2/admin/tunnels/traffic-packages/grant`（权限沿用 `admin:tunnel:toggle-status`）：请求 `{id|tunnel_id|frp_client_proxy_id, package_bytes?, package_id?, note?}`，立即到账（`source=admin`）、记录流水并返回更新后的 `tunnel` 与 `message`。
- 流量包预设 1GB/5GB/10GB/50GB（1GB=1073741824 字节）；API 同时接受 1MB..10TB 任意正字节数，流水写入 `tunnel_traffic_packages`（`proxy_id/bytes/source/operator_user_id/note/created_at` 等）。

### 9.2 口径与算法

- 仅计出站流量 `traffic_out`；Master 侧以 `quota_cycle_used_out_bytes` 为权威用量，按 `frp_server_id + user.name` 精准归属到结构化隧道代理，`tunnel_traffic_meters` 保存各 Agent 进程/日期基线以处理重连、重启计数归零与按日历史窗口。
- 每隧道 30 天滚动周期：周期起点为隧道创建时（配额>0）或管理员首次将 `quota_bytes` 从 0 设为 >0 的时间；到期按 30 天整数倍推进，清零当期用量并刷新基础额度，周期内未用完基础额度不结转。
- 消耗顺序：每个周期先消耗当期基础额度，超出部分再扣减 `package_balance_bytes`；流量包永久有效、用完为止、可结转下个周期；`quota_bytes=0` 或 `bandwidth_limit_mbps=0` 表示不限。
- 用尽（`used >= base` 且流量包余额为 0）时置 `quota_blocked=true`、记录 `quota_blocked_at`，实际停止状态 = `stopped || quota_blocked`，递增 `frp_clients.version` 并通知对应 Agent 使该 proxy 停止。流量包到账、新周期开始或配额调整使剩余>0 时清除阻断并恢复；手动 `stopped` 不会因周期重置或购买流量包自动恢复，手动启动只清 `stopped`，若 `quota_blocked` 仍为 true 则继续停用。
- 带宽限制写入 FRP 代理配置 `transport.bandwidthLimit`：1 Mbps = 1,000,000 bit/s = 125,000 B/s；FRP v1 `BandwidthQuantity` 仅接受 KB/MB（1024B=1KB），故以精确小数 KB 字符串写入（如 1Mbps→`122.0703125KB`、2Mbps→`244.140625KB`）；保留其它 transport 字段与已有 `bandwidthLimitMode`，未设置时默认 `client`；0 时清空。修改带宽/配额/阻断状态递增版本并通知 Agent。
- 邮件通知：仅在 `quota_blocked` 状态转换时发送一次中文邮件（流量已用尽 / 流量包到账已恢复 / 新周期已开始已恢复 / 配额调整恢复），异步发送、失败只记日志；无邮箱或 SMTP 未配置则跳过并记录日志。邮件主题按 RFC 2047 编码（`Subject: =?UTF-8?q?...?=`），纯 ASCII 主题保持原样，正文为 UTF-8 纯文本并带 `MIME-Version: 1.0`、`Content-Type: text/plain; charset=UTF-8`、`Content-Transfer-Encoding: 8bit`。

## 10. 新建节点自动默认网关（一节点一网关）

- 触发范围：`POST /api/v2/admin/nodes/create`、`POST /api/v2/admin/nodes/install` 以及 `POST /api/v2/admin/nodes/gateway/ensure`（补建）。`/console/devices/create`、`/api/v2/agent/create`、管理员代建隧道的默认设备节点不自动创建网关。
- 原子性：DAO `services/dao/admin_node.go` 在同一个数据库事务内创建 Agent + 绑定该 `agent_id` 的 `FRPServer`（`CreateAdminNodeWithDefaultGateway`）；任一校验/落库失败整体回滚，不留孤儿节点或网关。`ensure` 对 Agent 行加 `FOR UPDATE` 行锁并查 `frp_servers.agent_id`，已有任意网关（共享优先、`frp_server_id` 升序）直接返回，不新增不改写。
- 默认网关字段：
  - `name=<truncateRunes(节点名,247)>-gateway`（节点名超过 247 rune 时截断节点名并始终保留 `-gateway` 后缀，总长 ≤255；显式 `gateway.name`/`gateway.gateway_name` 覆盖时按 255 rune 截断整名，`gateway_name` 优先）
  - `connect_urls=["tcp://127.0.0.1:7000"]`、`access_hosts=[]`、`platform_auth=true`
  - `config_mode=structured`、`config_format=JSON`、`raw_config` 空、`desired_state=RUNNING`、`version=1`
  - `server_config` 为 `v1.ServerConfig{bindAddr:"0.0.0.0", bindPort:7000}` 经 `frpconfig.ValidateServer` 校验并 `Complete`（`proxyBindAddr=0.0.0.0` 等默认值已补全）
  - `sharing`：`enabled=true`、`protocols=["tcp","udp"]`、`port_range_start=30000`、`port_range_end=30999`、`bandwidth_mbps=0`、`note=""`
  - `tenant_id/owner_user_id` 由 DAO 按当前管理员强制写入（与 Agent 一致），保证 Agent 可拉取配置；`ensure` 对既有节点沿用 Agent 的归属。
- 覆盖与校验：`AdminNodeGatewayOptions{name,connect_urls,bind_addr,bind_port,sharing_enabled,gateway_name,sharing_protocols,sharing_port_start,sharing_port_end,access_hosts}` 所有字段为空/0 时回退默认值；非法 connect URL（scheme/端口/路径）、非法 `bind_addr`（须为 IP）、非法共享协议/端口范围、非法 access host 均返回 400 `RESP_CODE_INVALID` 且 Agent/FRPServer 都不落库。其中 `bind_port`：请求中为空/0 回退默认 7000，负数或 >65535 返回 400，前端表单必填 1..65535；`sharing_enabled=false` 时仍校验显式传入的 `sharing_protocols` 仅允许 `tcp/udp/http/https`、端口范围 1..65535 且 start≤end（空/未传用默认）；`access_hosts` 仅接受域名或非通配 IP，域名总长 ≤253、每个 label 1..63 且仅字母数字/连字符、首尾不能是连字符；显式网关名按 255 rune 截断整名。
- 响应与查询：`AdminNodeItem.gateway`（`AdminNodeGateway{frp_server_id,name,connect_urls,bind_addr,bind_port,platform_auth,sharing_enabled,sharing_protocols,sharing_port_start,sharing_port_end,config_mode,desired_state,access_hosts,version}`）在 list/create/update/check/install 响应及 `/nodes/install/status` 的 `node` 中返回；列表批量查询网关避免 N+1，同节点多网关选择规则与 public-nodes 一致（共享优先、`frp_server_id` 升序）；无网关的普通用户设备 Agent `gateway` 为空。
- 删除节点：`DeleteAdminNode` 保留对 `frp_clients.agent_id`、`wireguards`、`endpoints`、`worker_agents` 的依赖检查；若该节点任一网关被 `frp_clients.frp_server_id` 引用，返回 409 `RESP_CODE_HAS_DEPENDENTS` 并保留节点与网关；否则在同一事务内先删该节点全部 `FRPServer` 再删 Agent，成功后清理 `FRPServerRuntimeCache`（逐网关）、控制连接与 `AgentMetricsCache`。经典 `dao.DeleteAgent` 仍将任何绑定资源（含网关）视为依赖，提示先删除绑定资源。
- 通知：默认网关落库后，若节点在线（控制连接在线或心跳 ≤ 90s）异步发送 `EVENT_FRPSERVER_CHANGED`；离线时由 Agent 注册后的 `RequestSync` 与 30s 轮询兜底。
- 选项与契约：`POST /api/v2/admin/nodes/gateway/ensure` 请求 `{id,gateway?}`、响应 `EnsureAdminNodeGatewayResponse{status,node,gateway,created}`；权限 `admin:node:update`（`defs/admin_permissions.go` 已登记，不新增菜单/按钮权限 code，33 菜单/36 按钮计数不变）。`GetAdminOptionsResponse` 新增 `gateways` 字段（`AdminOptionGateway`，共享网关优先排序）供管理端新增隧道选择共享网关；`AdminOptionDomain` 新增 `user_id/user_name/verify_status/verified/bound`（已验证且未绑定优先排序），并支持可选请求参数 `user_id`、`only_verified_domains`。

### 9.3 配置项（`conf/settings.go`）

- `APP_TRAFFIC_QUOTA_CHECK_INTERVAL_SECONDS`：Master 配额检查 ticker 间隔秒数，默认 `10`。
- `APP_TRAFFIC_CYCLE_DAYS`：滚动周期天数，默认 `30`。
- `APP_QUOTA_EMAIL_NOTIFY`：配额用尽/恢复邮件通知开关，默认 `true`。

### 9.4 相关实现文件

`defs/traffic_quota.go`、`models/{frp_client_proxy,tunnel_traffic,db}.go`、`services/trafficquota/`、`services/frpconfig/bandwidth.go`、`services/dao/quota.go`、`services/mailer/mailer.go`、`biz/master/quota/`、`biz/master/console/tunnels_handler.go`、`biz/master/admin/tunnels_handler.go`、`biz/master/platform/tunnel_plans_handler.go`、`biz/master/frp/client/build_frp_client_config_handler.go`、`biz/master/frp/server/report_frp_traffic_rpc_handler.go`、`cmd/frpp/shared/master.go`。
