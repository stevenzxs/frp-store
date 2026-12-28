# FRP 管理后台前端契约清单（frontend → backend 对齐稿）

> 来源：`E:\code\frp\user-console.fig` 新增 4 个页面 / 32 张画板（已用 OpenPencil 解析 `canvas.fig` 逐画板提取精确文案、字段、操作与选中态），以及 `www/` 现有路由、组件、主题、API 约定。
> 约定风格沿用现有实现：`POST /api/v2/*`、`application/x-protobuf`（protobuf-ts 生成类型放在 `www/src/lib/pb/`）、统一 `common.Status{code,message}`；认证用 JWT（Cookie + Bearer + `x-set-authorization` 续签）；管理接口统一挂 `middleware.JWTAuth + AuthCtx + RBAC`。
> 本文档为前端期望的最终契约；backend 如有更合适字段名请落盘 `idl/api_admin.proto` 后通知前端同步（前端不会自行臆造与 idl 不一致的字段）。

## 0. 一句话结论

- 新增独立的管理后台壳层 `/admin/*`（侧栏 240px / 窄栏 72px、顶栏全局搜索 + 通知/帮助、页脚版权与备案号），8 个页面：概览、节点管理、隧道管理（列表/卡片）、域名管理、用户管理（含修改密码弹窗）、权限管理（角色列表 + 菜单权限抽屉 + 按钮权限配置）、菜单管理、系统设置。
- 既有 `/console/*` 用户控制台、`/`、`/services`、`/frp/*`、`/wireguard`、`/workers`、`/debug`、`/agents`、`/settings/*` 保持可用，不删除路由。
- 权限分两套：**菜单权限 33 项**（控制菜单可见性与页面访问，抽屉配置）+ **按钮权限 36 项**（7 个功能模块，控制页面内按钮显隐，独立配置页）。两套 code 均由后端常量/种子数据下发，前端只消费，不硬编码清单。
- 会话接口统一返回：用户信息 + 角色标识/名称 + `menu_permissions`（菜单 code 数组）+ `button_permissions`（按钮 code 数组）。前端据此隐藏未授权菜单与按钮；接口层由 backend 同步校验。

---

## 1. 路由与页面结构

### 1.1 新增管理后台路由（本次实现）

| 路由 | 页面 | 设计稿画板 |
| --- | --- | --- |
| `/admin/overview` | 概览 | 01 概览 |
| `/admin/nodes` | 节点管理（表格/卡片视图） | 02 节点管理 |
| `/admin/tunnels` | 隧道管理（`view=cards` 为 4 列卡片视图） | 03 列表 / 04 卡片视图 |
| `/admin/domains` | 域名管理 | 05 域名管理 |
| `/admin/system/users` | 用户管理（列表 + 修改密码弹窗） | 06 用户管理 / 07 修改密码弹窗 |
| `/admin/system/roles` | 权限管理 | 08 权限管理 / 09 菜单权限配置抽屉 |
| `/admin/system/roles?tab=buttons&roleId=<id>` | 权限管理 · 按钮权限配置 | 12 按钮权限配置 |
| `/admin/system/menus` | 菜单管理（目录/菜单/按钮树形表格） | 10 菜单管理 |
| `/admin/settings` | 系统设置 | 11 系统设置 |
| `/admin/downloads` | 软件下载（权限 `admin:download:list`；接口见 §6.10） | —（设计稿未单独出画板） |
| `/admin/ops/audit` | 审计日志（占位页；设计稿权限树列出该菜单，暂无画板/接口，保留路由占位） | —（仅权限抽屉出现） |

> 设计稿菜单管理示例路由为 `/admin/overview`、`/admin/nodes`、`/admin/tunnels`、`/admin/system`、`/admin/system/users`、`/admin/system/roles`、`/admin/system/menus`、`/admin/settings`。前端以 `菜单管理` 下发的 `path` 为准做导航，默认 8 个主菜单见 §2 权限目录。

### 1.2 认证页面

| 路由 | 页面 | 设计稿 |
| --- | --- | --- |
| `/login` | 登录管理后台 | 登录（浅/深） |
| `/register` | 首次初始化超级管理员 / 非首次普通用户注册（按 `register-status` 自动切换） | 初始化管理员 / 注册普通用户（浅/深） |
| `/register?mode=init` | 强制首次初始化管理员视图 | 首次初始化管理员 |
| `/forgot-password` | 忘记密码占位页（提示联系管理员/后续开放自助重置） | 登录页「忘记密码？」链接目标 |

### 1.3 通用壳层

- 侧栏宽 240px（窄侧栏 72px 图标栏，可展开；当前项右侧 Tooltip，含展开按钮）。
- 侧栏顶部品牌：FRP 控制台 / 管理后台；主菜单 8 项（按会话 `menu_permissions` 过滤）；底部固定四项：**主题切换（显示当前模式目标：浅色下显示「深色」，深色下显示「浅色」）、个人资料（→ `/settings/account` 或资料弹窗）、修改密码（弹窗，调用自助改密接口）、退出登录**。
- 顶栏高 56px：左侧当前页面标题/折叠按钮，中间/右侧全局搜索框「全局搜索...」，右侧通知（铃铛）与帮助（问号）图标按钮（占位 + Tooltip）。
- 页脚（可被系统设置 `show_footer` 控制显示）：`© 2026 FRP 控制台 · 保留所有权利` + `京ICP备2026000000号-1` + `京公网安备 11000000000000号`。
- 页面水印（`watermark` 开关开启时在后台主体叠加当前登录账号与时间水印）。
- 主题沿用现有 `$appearance`（light/dark/system）机制；管理后台壳层在浅/深色下使用设计稿配色：
  - 浅色：侧栏 `#FFFFFF`、选中 `#EFF6FF` / 文字 `#2563EB`、主色 `#2563EB`、页面背景 `#F3F4F6`、卡片 `#FFFFFF`、边框 `#E5E7EB`、主文字 `#111827`、次文字 `#6B7280`。
  - 深色：侧栏 `#020617`、主区 `#0F172A`、卡片 `#1E293B`、边框 `#334155`、主文字 `#F1F5F9`、次文字 `#94A3B8`、主色 `#3B82F6`。

---

## 2. 菜单权限 33 项（抽屉内按目录分组，op 管理员默认选中 9 项）

统一 code 规则：`模块:资源:动作`（目录/菜单级 code 也保持三段）。字段建议：`code, name, type(directory|menu|button), parent_code, path, icon, sort, group, group_order, group_icon`。`group` 对应目录（一级分组）；抽屉 UI 要求每个分组带「全选/半选/未选」与 `已选 x / y` 计数，分组内为勾选行（见 §3.1）。

| 分组(group) | # | 名称 | code | 路由 path | 图标(icon) | sort | 类型 | ops_admin 默认 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 用户控制台 | 1 | 仪表盘 | `console:dashboard` | `/console/dashboard` | `layout-dashboard` | 1 | menu | ✅ |
| 用户控制台 | 2 | 创建隧道 | `console:tunnel:create` | `/console/tunnels/create` | `circle-plus` | 2 | menu | — |
| 用户控制台 | 3 | 管理隧道 | `console:tunnel:list` | `/console/tunnels` | `waypoints` | 3 | menu | ✅ |
| 用户控制台 | 4 | 域名管理 | `console:domain:list` | `/console/domains` | `globe` | 4 | menu | ✅ |
| 用户控制台 | 5 | 节点状态 | `console:node:list` | `/console/nodes` | `server` | 5 | menu | — |
| 用户控制台 | 6 | 软件下载 | `console:download:list` | `/console/downloads` | `download` | 6 | menu | — |
| 运维管理 | 7 | 概览 | `admin:overview` | `/admin/overview` | `layout-dashboard` | 1 | menu | ✅ |
| 运维管理 | 8 | 节点管理 | `admin:node:list` | `/admin/nodes` | `server` | 2 | menu | ✅ |
| 运维管理 | 9 | 隧道管理 | `admin:tunnel:list` | `/admin/tunnels` | `waypoints` | 3 | menu | ✅ |
| 运维管理 | 10 | 域名管理 | `admin:domain:list` | `/admin/domains` | `globe` | 4 | menu | ✅ |
| 运维管理 | 11 | 节点列表 | `ops:agent:list` | `/agents` | `server` | 5 | menu | — |
| 运维管理 | 12 | 软件下载 | `admin:download:list` | `/admin/downloads` | `download` | 6 | menu | — |
| 系统管理 | 13 | 用户管理 | `system:user:list` | `/admin/system/users` | `users` | 1 | menu | ✅ |
| 系统管理 | 14 | 权限管理 | `system:role:list` | `/admin/system/roles` | `shield-check` | 2 | menu | ✅ |
| 系统管理 | 15 | 菜单管理 | `system:menu:list` | `/admin/system/menus` | `menu` | 3 | menu | — |
| 系统管理 | 16 | 系统设置 | `system:setting:view` | `/admin/settings` | `settings` | 4 | menu | — |
| 运维 | 17 | 调试工具 | `ops:debug:view` | `/debug` | `terminal` | 1 | menu | — |
| 运维 | 18 | 审计日志 | `ops:audit:view` | `/admin/ops/audit` | `scroll-text` | 2 | menu | — |
| 网络管理 | 19 | 服务管理 | `network:service:list` | `/services` | `boxes` | 1 | menu | — |
| 网络管理 | 20 | 服务详情 | `network:service:detail` | `/services/detail` | `boxes` | 2 | menu | — |
| 网络管理 | 21 | 创建服务 | `network:service:create` | `/services/create` | `circle-plus` | 3 | menu | — |
| 网络管理 | 22 | 公网入口 | `network:gateway:list` | `/frp/servers` | `door-open` | 4 | menu | — |
| 网络管理 | 23 | 创建网关 | `network:gateway:create` | `/frp/servers/create` | `circle-plus` | 5 | menu | — |
| 网络管理 | 24 | 网关详情 | `network:gateway:detail` | `/frp/servers/detail` | `door-open` | 6 | menu | — |
| 网络管理 | 25 | 连接器 | `network:connector:list` | `/frp/clients` | `plug` | 7 | menu | — |
| 网络管理 | 26 | 连接器详情 | `network:connector:detail` | `/frp/clients/detail` | `plug` | 8 | menu | — |
| 网络管理 | 27 | 组网管理 | `network:wireguard:list` | `/wireguard` | `network` | 9 | menu | — |
| 应用 | 28 | Worker 管理 | `app:worker:list` | `/workers` | `cpu` | 1 | menu | — |
| 应用 | 29 | 创建 Worker | `app:worker:create` | `/workers/create` | `circle-plus` | 2 | menu | — |
| 应用 | 30 | 发布 Worker 服务 | `app:worker:publish` | `/workers/publish` | `send` | 3 | menu | — |
| 用户中心 | 31 | 账号设置 | `settings:account:view` | `/settings/account` | `user` | 1 | menu | — |
| 用户中心 | 32 | 外观设置 | `settings:appearance:view` | `/settings/appearance` | `palette` | 2 | menu | — |
| 用户中心 | 33 | 连接偏好 | `settings:connection:view` | `/settings/connection` | `plug-zap` | 3 | menu | — |

- 合计 33 项；分组为 用户控制台(6)、运维管理(6)、系统管理(4)、运维(2)、网络管理(9)、应用(3)、用户中心(3)。
- ops_admin 默认选中 9 项：`console:dashboard`、`console:tunnel:list`、`console:domain:list`、`admin:overview`、`admin:node:list`、`admin:tunnel:list`、`admin:domain:list`、`system:user:list`、`system:role:list`。与设计稿抽屉选中态一致（设计稿用户控制台画了 4 项、此处按实际用户控制台补全为 6 项；被选中的 3 项与设计稿完全一致）。
- 设计稿抽屉分组头部文案如 `用户控制台 3 / 4`、`运维管理 4 / 4`、`系统管理 2 / 4`、`运维 0 / 2` 为示例数据；实现按真实目录分组和数量动态计算。
- 菜单可见性：会话 `menu_permissions` 含该 code 才显示对应菜单并允许进入路由；`super_admin` 拥有全部 33 项。普通用户角色默认可见本人控制台菜单（仪表盘/创建隧道/管理隧道/域名管理/节点状态/软件下载/账号设置）。
- 菜单管理中的目录/菜单/按钮节点与菜单权限共用同一套 code（如按钮节点 `system:user:create`）。

---

## 3. 按钮权限 36 项（7 个功能模块，ops_admin 默认选中 27 项）

统一 code：`system|admin:资源:动作`。字段建议：`code, module, module_name, name, sort, default_selected`；模块字段：`key, name, icon, sort`。

### 3.1 七个功能模块与 36 个按钮权限

| 模块 | 模块图标 | # | 名称 | code | ops_admin 默认 |
| --- | --- | --- | --- | --- | --- |
| 用户管理 (`user`) | `users` | 1 | 查看用户 | `system:user:view` | ✅ |
| 用户管理 | | 2 | 新增用户 | `system:user:create` | ✅ |
| 用户管理 | | 3 | 编辑用户 | `system:user:update` | ✅ |
| 用户管理 | | 4 | 修改密码 | `system:user:reset-password` | ✅ |
| 用户管理 | | 5 | 禁用/启用 | `system:user:toggle-status` | ✅ |
| 用户管理 | | 6 | 导出用户 | `system:user:export` | ✅ |
| 用户管理 | | 7 | 删除用户 | `system:user:delete` | — |
| 权限管理 (`role`) | `shield-check` | 8 | 查看角色 | `system:role:view` | ✅ |
| 权限管理 | | 9 | 新增角色 | `system:role:create` | ✅ |
| 权限管理 | | 10 | 编辑角色 | `system:role:update` | — |
| 权限管理 | | 11 | 配置权限 | `system:role:assign-permission` | ✅ |
| 权限管理 | | 12 | 删除角色 | `system:role:delete` | — |
| 菜单管理 (`menu`) | `menu` | 13 | 查看菜单 | `system:menu:view` | ✅ |
| 菜单管理 | | 14 | 新增菜单 | `system:menu:create` | ✅ |
| 菜单管理 | | 15 | 编辑菜单 | `system:menu:update` | — |
| 菜单管理 | | 16 | 删除菜单 | `system:menu:delete` | — |
| 节点管理 (`node`) | `server` | 17 | 查看节点 | `admin:node:view` | ✅ |
| 节点管理 | | 18 | 新增节点 | `admin:node:create` | ✅ |
| 节点管理 | | 19 | 编辑节点 | `admin:node:update` | ✅ |
| 节点管理 | | 20 | 禁用节点 | `admin:node:toggle-status` | ✅ |
| 节点管理 | | 21 | 导出节点 | `admin:node:export` | ✅ |
| 节点管理 | | 22 | 删除节点 | `admin:node:delete` | — |
| 隧道管理 (`tunnel`) | `waypoints` | 23 | 查看隧道 | `admin:tunnel:view` | ✅ |
| 隧道管理 | | 24 | 复制地址 | `admin:tunnel:copy-address` | ✅ |
| 隧道管理 | | 25 | 禁用隧道 | `admin:tunnel:toggle-status` | ✅ |
| 隧道管理 | | 26 | 导出隧道 | `admin:tunnel:export` | ✅ |
| 隧道管理 | | 27 | 删除隧道 | `admin:tunnel:delete` | — |
| 域名管理 (`domain`) | `globe` | 28 | 查看域名 | `admin:domain:view` | ✅ |
| 域名管理 | | 29 | 新增域名 | `admin:domain:create` | ✅ |
| 域名管理 | | 30 | 重新检查 | `admin:domain:recheck` | ✅ |
| 域名管理 | | 31 | 删除域名 | `admin:domain:delete` | — |
| 系统设置 (`setting`) | `settings` | 32 | 查看设置 | `system:setting:view` | ✅ |
| 系统设置 | | 33 | 保存通用设置 | `system:setting:update-general` | ✅ |
| 系统设置 | | 34 | 更新邮箱 | `system:setting:update-email` | ✅ |
| 系统设置 | | 35 | 测试邮件 | `system:setting:test-email` | ✅ |
| 系统设置 | | 36 | 轮换密钥 | `system:setting:rotate-key` | — |

- 合计 36 项；模块计数：用户管理 7、权限管理 5、菜单管理 4、节点管理 6、隧道管理 5、域名管理 4、系统设置 5。
- ops_admin 默认选中 27 项 = 用户管理 6 + 权限管理 3 + 菜单管理 2 + 节点管理 5 + 隧道管理 4 + 域名管理 3 + 系统设置 4，与设计稿 chips 勾选态逐一对应（每模块未选：删除用户；编辑角色/删除角色；编辑菜单/删除菜单；删除节点；删除隧道；删除域名；轮换密钥）。
- 按钮权限页顶部角色下拉选中 `运维管理员` 时显示：`菜单权限已配置 9 项`、`4 名成员`；`恢复默认` 后按钮选中集合恢复该角色默认；`保存按钮权限` 立即生效。
- 未授权按钮前端隐藏（不是禁用）；列表行内操作按各自按钮权限逐项隐藏。

### 3.2 菜单权限抽屉 UI 约定（设计稿 09）

- 右侧抽屉宽 440px，头部：标题「配置权限」+ 角色徽标（如「运维管理员」）+ 关闭按钮；副标题「菜单权限 · 已选 {selected} / {total} 项 · 保存后立即生效」。
- 搜索框 placeholder「搜索权限节点…」，按名称/code 过滤分组与子项。
- 主体：按目录分组渲染树：分组行 = 全选复选框（全选/半选 dash/未选三态）+ 名称 + `{已选} / {总数}`；子项行 = 复选框 + 名称；搜索时只显示命中的子项及其分组。
- 底部：取消 / 保存权限（主按钮，带 check 图标）。

### 3.3 按钮权限配置页 UI 约定（设计稿 12）

- 顶部工具栏：标签「配置角色」+ 角色下拉（默认运维管理员）；徽标「菜单权限已配置 9 项」「4 名成员」；右侧按钮「恢复默认」「保存按钮权限」。
- 说明条：「按钮权限控制角色在页面内可执行的操作；未勾选的按钮将在前端隐藏，并由接口层同步校验。菜单可见性与页面访问由「配置权限」抽屉中的菜单权限控制。」
- 主体卡片：标题「按钮权限配置」，副标题「已选 {selected} / 36 项按钮权限 · 按功能模块分组」，右侧 meta「共 7 个功能模块 · 36 个按钮权限」。
- 7 个模块分组：图标 + 模块名 + `已选 x / y` + 右侧「全选本模块」复选框（三态）；下一行一排可切换勾选芯片（选中：浅蓝底/蓝边/蓝字；未选：白底/灰边/灰字），芯片含复选框 + 名称。

---

## 4. 页面字段、筛选与操作清单（设计稿精确文案）

### 4.1 概览 `/admin/overview`
- 页头操作：「导出报表」「刷新数据」。
- 4 个统计卡：
  1. 节点总数：数值（如 `20`）+ 说明 `在线 18 · 维护 1 · 离线 1`
  2. 运行中隧道：`126` + `待确认 4 · 异常 2`
  3. 接入用户：`48` + `本月新增 6 · 管理员 2`
  4. 今日流量：`1.28 TB` + `接收 812 GB · 发送 468 GB`
- 流量趋势卡：标题「流量趋势」，副标题「近 7 天 · 单位 GB (UTC)」；右上切换「近 7 天」「近 30 天」；图例「公网接收」「公网发送」；柱状图 X 轴日期（12-18 … 12-24），双系列。
- 近期隧道卡：标题「近期隧道」，右侧「查看全部」→ `/admin/tunnels`；表格列：隧道名称 / 所属用户 / 状态 / 更新时间。
- 节点健康度卡：标题「节点健康度」，右侧「节点管理」→ `/admin/nodes`；列表项：节点名（`上海电信 · cn-sh-01`）+ 状态（在线/维护中/离线）+ 负载 `负载 72%`；底部提示「心跳监测：节点心跳超时 90 秒自动标记离线，维护中节点暂停新建隧道。」。

### 4.2 节点管理 `/admin/nodes`
- 工具栏：搜索框（placeholder「搜索节点名称或标识…」）、筛选「状态：全部」（全部/在线/维护中/离线）、「区域：全部」（全部/华东/华南/华北/西南/香港/海外…）、表格·卡片视图切换、按钮「导出」「新增节点」（左侧 Plus 图标）。
- 表格列：节点名称（主名称 + 次行标识如 `cn-sh-01`）、区域、状态（在线/维护中/离线状态徽标）、负载（`32%`，离线显示 `—`）、隧道数、软件版本（如 `v2.1.0`）、更新时间（`2 分钟前`）、操作。
- 行内图标操作（带 Tooltip）：查看（eye）、编辑节点（pencil，设计稿 Tooltip 示例「编辑节点」）、禁用/启用（ban）、删除（trash-2）；均按对应按钮权限隐藏。
- 新增/编辑节点弹窗字段（按表格可编辑列）：节点名称、标识、区域、状态、备注。
- 分页：`第 1–7 条，共 20 条 · 每页 20 条` + 上一页/页码/下一页。

### 4.3 隧道管理 `/admin/tunnels`（列表）与卡片视图 `?view=cards`
- 工具栏：搜索框（placeholder「搜索隧道名称、公网地址或用户…」）、筛选「协议：全部」（全部/TCP/UDP/HTTP/HTTPS）、「状态：全部」（全部/运行中/待更新/待接入/节点离线/应用失败/已停用）、视图切换（表格/卡片）、「导出」「新增隧道」。
- 列表列：隧道名称（主名称 + 次行 `TCP · tun_8f2a91`）、所属用户、状态（运行中/待更新/待接入/节点离线/应用失败/已停用）、公网入口（`https://nas.frp.example.com` 或 `预留端口 :40000`）、内网目标（`127.0.0.1:5000`）、更新时间、操作。
- 行操作（Tooltip）：查看（eye）、复制公网地址（copy，设计稿 Tooltip「复制公网地址」）、禁用/启用（ban）、删除（trash-2）。
- 卡片视图：4 列卡片网格（`grid-cols-4`，窄屏降列），每卡：标题 + `协议 · 隧道ID` + 状态徽标；字段行「所属用户」「中转节点」「公网入口」「内网目标」；底部「更新于 2 分钟前」；分页 `每页 8 条`（卡片默认 pageSize=8；列表默认 20）。
- 新增隧道弹窗字段：隧道名称、协议、所属用户（管理员新建时可指定）、中转节点、内网目标（地址/端口）、公网入口（域名或远程端口）。

### 4.4 域名管理 `/admin/domains`
- 工具栏：搜索框（placeholder「搜索域名或所属用户…」）、筛选「验证状态：全部」（全部/已验证/待验证/验证失败）、「DNS：全部」（全部/已指向节点/待配置 CNAME/尚未检查）、「导出」「新增域名」。
- 列：域名（主域名 + 次行 `绑定于 12-08` / `添加于 12-10`）、所属用户、所有权验证（已验证/待验证/验证失败）、DNS 指向（已指向节点/待配置 CNAME/尚未检查）、绑定隧道（隧道名/未绑定）、添加时间（`2026-12-08`）、操作。
- 行动作（Tooltip）：查看（eye）、重新检查解析（refresh-cw，Tooltip「重新检查解析」）、复制（copy）、删除（trash-2）。
- 新增域名弹窗：域名（hostname），可选所属用户；验证/检查 DNS 调用后端接口。

### 4.5 用户管理 `/admin/system/users`
- 工具栏：搜索框（placeholder「搜索用户名、邮箱或手机号…」）、筛选「角色：全部」「状态：全部」、按钮「导出」「新增用户」。
- 列：用户（圆形头像首字 + 姓名）、角色（超级管理员/运维管理员/域名管理员/审计员/普通用户/访客）、邮箱、状态（启用/待激活/已禁用）、注册时间（`2026-11-02`）、最后登录（`2 分钟前` / `—`）、操作。
- 行内图标操作（Tooltip）：修改密码（key-round，Tooltip「修改密码」）、查看（eye）、禁用/启用（ban）、删除（trash-2）；未授权隐藏。
- 新增/编辑用户弹窗字段：用户名、邮箱、角色（下拉）、状态（启用/待激活/已禁用）；新增时可设置初始密码或生成随机密码。
- **修改密码弹窗（设计稿 07）**：
  - 标题「修改密码」；副标题「为用户 {用户名}（{邮箱}）设置新密码」。
  - 单选组：
    - 「使用随机密码」+ `推荐` 徽标（默认选中）：展示 14 位强密码（如 `Kx9#mP2vLq7!`）+「重新生成」+「复制」；提示「随机生成 14 位强密码，提交后仅展示一次，请复制后转交用户。」；提交后接口返回 `temporary_password`，弹窗切换为一次性展示（含复制）后关闭/确认。
    - 「让用户自己设置密码」：字段「新密码」placeholder「请输入至少 8 位新密码」、「确认密码」placeholder「请再次输入新密码」；提示「需包含大小写字母、数字与符号，且不能与最近 3 次密码相同。」。
  - 底部：「取消」「确认修改」。

### 4.6 权限管理 `/admin/system/roles`（角色列表）
- 工具栏：搜索框（placeholder「搜索角色名称或标识…」）、筛选「状态：全部」、按钮「新增角色」。
- 列：角色名称（盾牌图标 + 名称）、标识（`super_admin`/`ops_admin`/`domain_admin`/`auditor`/`user`/`guest`）、描述、成员数、状态（启用/已停用）、创建时间、操作。
- 行动作（Tooltip）：查看（eye）、配置权限（shield-check，Tooltip「配置权限」，打开菜单权限抽屉）、编辑（pencil）、删除（trash-2）。
- 页内提供切换到「按钮权限配置」的入口（页签或按钮，URL `?tab=buttons&roleId=...`），对应设计稿 12 与独立权限配置页要求。
- 新增/编辑角色弹窗字段：角色名称、标识（新建必填，编辑只读）、描述、状态。

### 4.7 权限管理 · 菜单权限配置抽屉（设计稿 09）
见 §3.2。

### 4.8 权限管理 · 按钮权限配置（设计稿 12）
见 §3.3。

### 4.9 菜单管理 `/admin/system/menus`
- 工具栏：搜索框（placeholder「搜索菜单名称或路由…」）、筛选「类型：全部」（目录/菜单/按钮）、「状态：全部」（启用/停用）、按钮「新增菜单」。
- 树形表格列：菜单名称（缩进 + 展开/收起箭头 + 图标）、图标、路由 / 标识、类型（目录/菜单/按钮）、排序、状态（启用/停用）、操作。
- 示例行：概览 `/admin/overview` 菜单；节点管理 `/admin/nodes`；隧道管理 `/admin/tunnels`；系统管理 `/admin/system` 目录；用户管理 `/admin/system/users`（子）；权限管理 `/admin/system/roles`（子）；菜单管理 `/admin/system/menus`（子）；新增用户 `system:user:create` 按钮（孙级）；系统设置 `/admin/settings`。
- 行动作（Tooltip）：查看（eye）、编辑菜单（pencil，Tooltip「编辑菜单」）、启用/停用（ban）、删除（trash-2）。
- 新增/编辑菜单弹窗字段：菜单名称、类型（目录/菜单/按钮）、上级菜单、路由（目录/菜单）、权限标识 code（菜单/按钮）、图标、排序、状态。
- 分页：`第 1–9 条，共 9 条 · 每页 20 条`。

### 4.10 系统设置 `/admin/settings`
- 页头操作：「恢复默认」「保存设置」。
- 三张卡片：
  1. **通用设置**（说明「配置后台的默认主题与页面显示元素」）：
     - 默认主题（说明「新用户首次进入后台时使用的主题」）：分段选择 浅色 / 深色 / 跟随系统（默认浅色）。
     - 显示页脚（说明「在页面底部显示版权信息与备案号」）：Switch，默认开。
     - 页面水印（说明「在页面背景上叠加当前登录账号与时间水印」）：Switch，默认关。
  2. **邮箱设置**（说明「用于发送注册验证码与安全通知」）：
     - SMTP 服务器（placeholder `smtp.example.com`）
     - 端口（`465`）
     - 发件邮箱（`no-reply@frp.example.com`）
     - 授权码（password，`••••••••••••`，不回显；留空 = 不修改）
     - 加密方式（默认 `SSL / TLS`；选项 SSL / TLS、STARTTLS、无）
     - 注册邮箱验证码（说明「开启后注册流程需通过邮箱验证码校验」）：Switch，默认开
     - 按钮「发送测试邮件」（发到指定/当前管理员邮箱）
     - 底部说明「保存后将使用新的 SMTP 配置发送验证码邮件。」
  3. **业务安全**（说明「管理登录校验与密钥轮换策略」）：
     - 双因子认证（2FA）（说明「管理员登录后台时需额外输入动态验证码」）：Switch
     - 管理密钥轮换（说明「上次轮换 2026-11-18 · 建议每 90 天轮换一次」）：按钮「轮换密钥」→ 确认后返回新密钥（仅展示一次，可复制）
     - 登录失败锁定（说明「连续 5 次密码错误后锁定账号 15 分钟」）

---

## 5. 登录 / 注册 / 忘记密码

### 5.1 登录 `/login`
- 品牌区：Logo + 「FRP 控制台」+ 「内网穿透管理平台」。
- 标题「登录管理后台」，副标题「使用管理员账号进入 FRP 控制台管理后台」。
- 字段：账号（label「账号」，支持用户名/邮箱，placeholder 示例 `admin@frp.example.com`）、密码（label「密码」）。
- 选项行：「记住登录」复选框（默认不勾选；提交字段 `remember`） + 右侧链接「忘记密码？」→ `/forgot-password`。
- 主按钮「登录」；分隔线「或」；次级入口按钮「首次部署 · 初始化管理员」→ `/register?mode=init`。
- 底部「还没有账号？立即注册（普通用户）」→ `/register`。
- 页脚版权 + 备案号。

### 5.2 首次初始化超级管理员 `/register`（`register-status` 表明未初始化时自动进入 / `?mode=init`）
- 徽标/提示「首次部署 · 无需邮箱验证码」。
- 标题「初始化超级管理员」，副标题「当前实例尚未初始化。首个注册账号将自动成为超级管理员。」。
- 字段（无邮箱验证码）：
  - 管理员用户名（placeholder「请输入管理员用户名」）
  - 邮箱（placeholder `admin@example.com`）
  - 设置密码（placeholder「至少 8 位，包含字母与数字」）
  - 确认密码（placeholder「请再次输入密码」）
- 提示块：「初始化完成后，可在「系统设置 → 邮箱设置」中配置 SMTP 服务与注册验证码。」。
- 主按钮「创建管理员并进入后台」（注册成功后自动登录并进入 `/admin/overview`）。
- 底部「已有账号？返回登录」。

### 5.3 非首次普通用户注册 `/register`
- 标题「注册普通用户」，副标题「注册后可使用用户控制台，管理属于你的隧道与域名」。
- 字段：
  - 用户名（示例 `lin.xiao`）
  - 邮箱（示例 `lin.xiao@example.com`）
  - 邮箱验证码（placeholder「请输入 6 位验证码」+ 右侧按钮：未发送「发送验证码」/ 已发送 `59s 后重发`，60 秒倒计时，5 分钟有效）；说明「验证码已发送至 {email}，5 分钟内有效。」
  - 设置密码（placeholder「至少 8 位，包含字母与数字」）
  - 确认密码（placeholder「请再次输入密码」）
- 密码规则提示：「需包含大小写字母、数字与符号，且不能与最近 3 次密码相同。」（前端最小长度 8 + 复杂度校验，后端最终校验）
- 主按钮「注册并返回登录」（注册成功后跳转 `/login` 并提示成功；保留 `returnTo`）。
- 底部「已有账号？返回登录」。

### 5.4 忘记密码 `/forgot-password`
- 占位页：标题「忘记密码」，提示通过已绑定邮箱联系超级管理员在「用户管理 → 修改密码」中重置；提供返回登录链接。若 backend 提供 `/api/v2/auth/forgot-password` 可后续接入。

### 5.5 认证接口契约
- `POST /api/v2/auth/login`：`LoginRequest` 增加可选字段 `bool remember = 3`（现有 username=1, password=2 不变）；`LoginResponse{status, token}` 不变。`remember=true` 时后端可签发更长有效期 Cookie/保持会话；false 时按现有会话策略。账号字段兼容用户名/邮箱登录。
- `POST /api/v2/auth/register`：`RegisterRequest{username, password, email, email_code}` 不变；首次初始化（库中无管理员或 `first_run=true`）允许 `email_code` 为空；普通注册必须校验 `email_code`（5 分钟有效、60s 冷却、一次性）。注册成功返回 `RegisterResponse{status}`。
- `GET /api/v2/auth/register-status`：`GetRegisterStatusResponse` 保留 `code_required = 2`，新增建议字段：
  - `bool initialized = 3`（是否已有管理员账号）
  - `bool first_run = 4`（未初始化，可首次初始化管理员；与 `initialized` 互反）
  - `bool register_enabled = 5`（普通用户注册是否开放）
  - `string mode = 6`（`init_admin` / `register_user` / `disabled`，可选，前端优先按布尔字段判断）
- `POST /api/v2/auth/send-email-code`：现有 `SendEmailCodeRequest{email}` 不变；成功返回 `SendEmailCodeResponse{status}`；冷却期/未配置 SMTP 返回明确 `Status.message`。
- `POST /api/v2/auth/forgot-password`（可选，占位）：`{email}` → `{status}`；未实现时前端不调用，只显示占位说明。
- `GET /api/v2/auth/logout`：现有逻辑不变。
- 会话/身份：`POST /api/v2/user/get`（现有 `GetUserInfoResponse`）新增建议字段（或等价 `AuthSession` 字段）：
  - `string role_key = 3`（`super_admin`/`ops_admin`/`domain_admin`/`auditor`/`user`/`guest`）
  - `string role_name = 4`（中文显示名，如「运维管理员」）
  - `repeated string menu_permissions = 5`（当前角色/用户拥有的菜单 code，来自 §2 的 33 项口径）
  - `repeated string button_permissions = 6`（当前角色/用户拥有的按钮 code，来自 §3 的 36 项口径）
  - `int64 permission_version = 7`（可选，权限变更后版本号，保存后立即生效；前端在保存权限后重新拉取 `/api/v2/user/get` 刷新会话）
  - 现有 `user_info.role` 保持 `admin`/`user` 兼容；管理员判断仍可用 `role === "admin"` 或 `role_key`。
- `POST /api/v2/user/update`：现有资料更新（修改密码继续兼容 `current_password`）；新增单独自助改密 `POST /api/v2/user/change-password`：`{current_password, new_password}` → `{status}`（供侧栏「修改密码」弹窗使用；若复用 `/user/update` 亦可，请后端正交确认）。
- 错误结构：沿用 `common.Status{code,message}`；HTTP 401 / `RESP_CODE_UNAUTHORIZED` → 前端清会话跳 `/login`；权限不足建议返回 HTTP 403 + `Status{code: RESP_CODE_INVALID(4) 或新增 RESP_CODE_FORBIDDEN=9, message: "permission denied"}`；前端按 `ApiError.httpStatus===403` 或 `code===9` 显示无权限提示且不误清会话。**请 backend 在 §7 确认最终选择。**

---

## 6. 管理后台 API 路径与字段（全部 `POST /api/v2/admin/*`，protobuf）

> 统一请求/响应都带 `common.Status status = 1`（下列仅列业务字段）。列表字段名为 snake_case 的 proto 字段，protobuf-ts 生成后前端使用 camelCase（如 `pageSize`、`updatedAt`）。时间统一用 Unix 毫秒 `int64`（0 表示无）。分页默认 `page=1, page_size=20`（卡片视图 `page_size=8`）。

### 6.1 权限目录与角色
| 路径 | 请求 | 响应 |
| --- | --- | --- |
| `POST /api/v2/admin/permissions/catalog` | `{}` | `menu_groups: repeated MenuPermissionGroup{ group, group_icon, group_order, items: repeated MenuPermissionItem{ code, name, type, parent_code, path, icon, sort } }`, `button_modules: repeated ButtonPermissionModule{ key, name, icon, sort, items: repeated ButtonPermissionItem{ code, name, sort, default_selected } }`, `menu_total`, `button_total` |
| `POST /api/v2/admin/roles/list` | `{ page, page_size, keyword, status, sort? }` | `roles: repeated AdminRoleItem`, `total` |
| `POST /api/v2/admin/roles/create` | `{ name, key, description, status }` | `role: AdminRoleItem` |
| `POST /api/v2/admin/roles/update` | `{ id, name, description, status }` | `role: AdminRoleItem` |
| `POST /api/v2/admin/roles/delete` | `{ id }` | `{}` |
| `POST /api/v2/admin/roles/menu-permissions/get` | `{ role_id }` | `role: AdminRoleItem`, `codes: repeated string`, `menu_selected_count`, `member_count` |
| `POST /api/v2/admin/roles/menu-permissions/save` | `{ role_id, codes: repeated string }` | `role: AdminRoleItem`, `codes: repeated string`, `menu_selected_count` |
| `POST /api/v2/admin/roles/button-permissions/get` | `{ role_id }` | `role: AdminRoleItem`, `codes: repeated string`, `menu_selected_count`, `member_count`, `button_selected_count` |
| `POST /api/v2/admin/roles/button-permissions/save` | `{ role_id, codes: repeated string }` | `role: AdminRoleItem`, `codes: repeated string`, `button_selected_count` |
| `POST /api/v2/admin/roles/button-permissions/reset` | `{ role_id }` | `role: AdminRoleItem`, `codes: repeated string`（返回该角色默认按钮权限集合，前端可继续编辑后保存） |

- `AdminRoleItem`：`id, name, key, description, member_count, status(active|disabled), created_at, menu_permission_count?, button_permission_count?`。
- 角色页面顶部按钮权限配置显示 `菜单权限已配置 {menu_selected_count} 项`、`{member_count} 名成员`；这些计数也可直接由 `button-permissions/get` 返回，避免额外请求。
- `super_admin` 角色权限不可编辑/删除（前端禁用相应按钮，后端校验）。

### 6.2 概览
| 路径 | 请求 | 响应 |
| --- | --- | --- |
| `POST /api/v2/admin/overview/get` | `{ range_days: 7 \| 30 }`（默认 7） | 见下 |

`AdminOverviewResponse` 业务字段：
- `captured_at_ms: int64`
- `int64 nodes_total`, `int64 nodes_online`, `int64 nodes_maintenance`, `int64 nodes_offline`
- `int64 tunnels_running`, `int64 tunnels_pending`, `int64 tunnels_error`
- `int64 users_total`, `int64 users_new_this_month`, `int64 users_admin`
- `int64 today_traffic_in_bytes`, `int64 today_traffic_out_bytes`, `int64 today_traffic_total_bytes`
- `repeated TrafficTrendBucket traffic_series { string day; int64 traffic_in; int64 traffic_out; }`（按天，单位字节；前端格式化为 GB/TB）
- `repeated AdminTunnelItem recent_tunnels`（最近 5 条）
- `repeated NodeHealthItem node_health { string node_id; string name; string region; string status(online|maintenance|offline); int32 load_percent; int64 last_seen_at; }`
- 刷新数据按钮重新请求该接口；导出报表由前端导出当前概览统计/趋势 CSV。

### 6.3 节点管理
| 路径 | 请求 | 响应 |
| --- | --- | --- |
| `POST /api/v2/admin/nodes/list` | `{ page, page_size, keyword, status, region, sort? }` | `nodes: repeated AdminNodeItem`, `total` |
| `POST /api/v2/admin/nodes/create` | `{ name, code?, region, status?, remark?, gateway?: AdminNodeGatewayOptions }` | `node: AdminNodeItem`（含 `gateway`） |
| `POST /api/v2/admin/nodes/update` | `{ id, name, region, status, remark?, expected_version? }` | `node: AdminNodeItem` |
| `POST /api/v2/admin/nodes/check` | `{ id }` | `node: AdminNodeItem`（重新检查状态/负载） |
| `POST /api/v2/admin/nodes/delete` | `{ id }` | `{}` |
| `POST /api/v2/admin/nodes/gateway/ensure` | `{ id, gateway?: AdminNodeGatewayOptions }` | `{ status, node: AdminNodeItem, gateway: AdminNodeGateway, created: bool }`（已有网关时直接返回且 `created=false`，权限 `admin:node:update`） |

- `POST /api/v2/admin/nodes/install`：请求 `{ name, code?, region?, remark?, ssh_host, ssh_port?(默认22), ssh_user, ssh_password, api_url?, release_tag?, binary_source?(auto|github|master), gateway?: AdminNodeGatewayOptions }`，响应 `{ task_id, node: AdminNodeItem, state:"pending", message? }`；`ssh_password` 仅本次内存使用，不回显/不落库/不写日志。
- `POST /api/v2/admin/nodes/install/status`：请求 `{ task_id }`，响应 `{ task_id, state(pending|running|success|failed), message, node?: AdminNodeItem（最新状态；回滚删除时为空）, steps: repeated AdminNodeInstallStep{ key, label, status(pending|running|success|failed), detail } }`；步骤依次为 `connect/probe/download/install/start/wait_online`，未知任务 404，任务按创建管理员隔离。

`AdminNodeItem`：`id, name, code, region, status(online|maintenance|offline), load_percent(int32, -1=未知), tunnel_count, version, updated_at, last_seen_at, remark, gateway?: AdminNodeGateway`；无网关时 `gateway` 为空。

- 默认网关（新建节点自动创建，字段号见 proto）：
  - `AdminNodeGatewayOptions`：`name=1, connect_urls=2, bind_addr=3, bind_port=4, sharing_enabled?=5, gateway_name?=6, sharing_protocols=7, sharing_port_start=8, sharing_port_end=9, access_hosts=10`（空/0 回退默认值；`gateway_name` 优先于 `name`）。
  - 默认值：`connect_urls=["tcp://127.0.0.1:7000"]`、`bind_addr="0.0.0.0"`、`bind_port=7000`、`sharing_enabled=true`、`sharing_protocols=["tcp","udp"]`、`sharing_port_start=30000`、`sharing_port_end=30999`、`access_hosts=[]`、名称 `truncateRunes(节点名,247)+"-gateway"`（始终保留后缀，总长 ≤255；显式覆盖名称按 255 rune 截断整名）。`bind_port` 请求留空/0 回退 7000，负数或 >65535 返回 400，前端表单必填 1..65535；`sharing_enabled=false` 时显式传入的共享协议/端口范围仍需合法（`tcp/udp/http/https`，1..65535 且 start≤end）；`access_hosts` 域名总长 ≤253、label 1..63 且仅字母数字/连字符且首尾非连字符（IP 保持非通配校验）。
  - `AdminNodeGateway`：`frp_server_id=1, name=2, connect_urls=3, bind_addr=4, bind_port=5, platform_auth=6, sharing_enabled=7, sharing_protocols=8, sharing_port_start=9, sharing_port_end=10, config_mode=11`（`structured`/`raw`）`, desired_state=12`（`RUNNING`/`STOPPED`）`, access_hosts=13, version=14`。
  - 节点列表/详情/创建/更新/check/安装状态/导出均返回或包含网关信息；导出 CSV 前 8 列不变，追加 `网关名称,网关ID,默认地址,监听地址,监听端口,共享状态,共享协议,共享端口范围`。
- 导出：前端按当前筛选调用 `nodes/list`（`page_size=1000` 或后端支持大页）生成 CSV 下载；无需独立导出接口（或在 §7 确认 backend 是否提供 `admin/nodes/export`）。

### 6.4 隧道管理
| 路径 | 请求 | 响应 |
| --- | --- | --- |
| `POST /api/v2/admin/tunnels/list` | `{ page, page_size, keyword, protocol, status, sort? }` | `tunnels: repeated AdminTunnelItem`, `total` |
| `POST /api/v2/admin/tunnels/create` | `{ name, protocol, user_id, node_id, local_address, local_port, remote_port?, domain_id?, idempotency_key }` | `tunnel: AdminTunnelItem` |
| `POST /api/v2/admin/tunnels/update` | `{ id, expected_version?, local_address, local_port }` | `tunnel: AdminTunnelItem` |
| `POST /api/v2/admin/tunnels/toggle`（或 `/stop` `/start` 与 console 一致） | `{ id, expected_version?, stopped: bool }` | `tunnel: AdminTunnelItem` |
| `POST /api/v2/admin/tunnels/delete` | `{ id, expected_version? }` | `{}` |

`AdminTunnelItem`：`id, name, protocol, status(running|pending_update|pending_connect|node_offline|apply_failed|stopped), user_id, user_name, node_id, node_name, public_entry, local_address, local_port, remote_port, public_url, version, created_at, updated_at`。
- 状态显示映射：运行中/待更新/待接入/节点离线/应用失败/已停用（前端统一由 status 映射，不自行推断）。
- 卡片视图复用同一 `tunnels/list`，仅 `page_size=8` 与呈现方式不同。
- 新增转发弹窗的「所属用户」「中转节点」可选列表：`POST /api/v2/admin/options/get` 返回 `{ users, nodes(Agent 列表兼容保留), gateways, domains, roles }`；新增隧道应取 `gateways` 中的 `id`（=共享网关 `frp_server_id`）作为 `node_id`（共享网关排在前面，`shared=true` 才可用于控制台隧道创建）。

### 6.5 域名管理
| 路径 | 请求 | 响应 |
| --- | --- | --- |
| `POST /api/v2/admin/domains/list` | `{ page, page_size, keyword, verify_status, dns_status, sort? }` | `domains: repeated AdminDomainItem`, `total` |
| `POST /api/v2/admin/domains/create` | `{ hostname, user_id? }` | `domain: AdminDomainItem` |
| `POST /api/v2/admin/domains/verify` | `{ id }` | `domain: AdminDomainItem` |
| `POST /api/v2/admin/domains/check-dns` | `{ id }` | `domain: AdminDomainItem` |
| `POST /api/v2/admin/domains/delete` | `{ id }` | `{}` |

`AdminDomainItem`：`id, hostname, user_id, user_name, verify_status(verified|pending|failed), dns_status(pointed|pending_cname|unchecked), bound_tunnel_id, bound_tunnel_name, created_at, bound_at, last_checked_at, last_error_reason, txt_token`。

### 6.6 用户管理
| 路径 | 请求 | 响应 |
| --- | --- | --- |
| `POST /api/v2/admin/users/list` | `{ page, page_size, keyword, role, status, sort? }` | `users: repeated AdminUserItem`, `total` |
| `POST /api/v2/admin/users/create` | `{ username, email, role, status?, password? }` | `user: AdminUserItem`, `temporary_password?` |
| `POST /api/v2/admin/users/update` | `{ id, username?, email?, role?, status? }` | `user: AdminUserItem` |
| `POST /api/v2/admin/users/toggle-status` | `{ id, status(active|disabled) }` | `user: AdminUserItem` |
| `POST /api/v2/admin/users/delete` | `{ id }` | `{}` |
| `POST /api/v2/admin/users/reset-password` | `{ id, password_mode("random"\|"custom"), password? }` | `{ temporary_password?: string }`（`random` 返回 14 位强密码，仅本次返回，不落库明文；`custom` 校验强度与最近 3 次历史） |

`AdminUserItem`：`id, username, email, role(role key), role_name, status(active|pending|disabled), created_at, last_login_at`。
- 导出用户：前端按当前筛选导出 CSV（同上，无需独立接口）。
- 用户状态：启用/待激活/已禁用（`active`/`pending`/`disabled`）；禁用即停用（`/api/v2/admin/users/toggle-status`）。

### 6.7 菜单管理
| 路径 | 请求 | 响应 |
| --- | --- | --- |
| `POST /api/v2/admin/menus/list` | `{ keyword?, type?, status?, page?, page_size? }` | `menus: repeated AdminMenuItem`, `total` |
| `POST /api/v2/admin/menus/create` | `{ name, code, type(directory\|menu\|button), parent_code?, path?, icon?, sort, status? }` | `menu: AdminMenuItem` |
| `POST /api/v2/admin/menus/update` | `{ id, name, code, type, parent_code?, path?, icon?, sort, status }` | `menu: AdminMenuItem` |
| `POST /api/v2/admin/menus/delete` | `{ id }` | `{}` |

`AdminMenuItem`：`id, name, code, type(directory|menu|button), parent_code, path, icon, sort, status(enabled|disabled), created_at`。
- `menus/list` 返回平铺列表（前端按 `parent_code` 构建树并按 `sort` 排序）；`total` 为总节点数。真实种子为 7 个目录 + 33 个菜单 + 36 个按钮 = 76 个节点，唯一约束为 `(type, code)`（`system:setting:view` 同时存在菜单与按钮两条记录）；前端整树拉取（`page_size=1000`）后按 id 构建树并客户端分页（20 条/页），不会按 code 覆盖节点或丢失跨页父子关系。
- 前端菜单（侧栏）以 `menu_permissions` 过滤后的目录/菜单为数据源；`menu-manage` 中变更后刷新 `/api/v2/user/get` 即可生效。

### 6.8 系统设置
| 路径 | 请求 | 响应 |
| --- | --- | --- |
| `POST /api/v2/admin/settings/get` | `{}` | `AdminSettings{ general, email, security }` |
| `POST /api/v2/admin/settings/update` | `AdminSettingsUpdate{ general, email, security? }` | `AdminSettings` |
| `POST /api/v2/admin/settings/test-email` | `{ to? }` | `{ status, message? }` |
| `POST /api/v2/admin/settings/rotate-key` | `{}` | `{ new_key: string, rotated_at: int64 }`（仅返回一次新密钥） |

字段：
- `general { default_theme(light|dark|system), show_footer(bool), watermark(bool) }`
- `email { smtp_host, smtp_port(int32), from_email, auth_code(string, 仅写入；读取时为空), auth_code_configured(bool), encryption(ssl_tls|starttls|none), register_email_code_enabled(bool) }`
- `security { two_factor_enabled(bool), last_key_rotated_at(int64), key_rotation_days(int32, 默认90), login_failure_limit(int32, 默认5), login_lock_minutes(int32, 默认15) }`
- 保存后立即生效（含注册邮箱验证码开关影响 `register-status.code_required`）；「恢复默认」由前端将表单恢复为默认值（`default_theme=light`、`show_footer=true`、`watermark=false`、SMTP 保持当前、加密方式 `ssl_tls`、验证码开、2FA 关、轮换说明静态），点击「保存设置」后提交后端。

### 6.9 选项接口（建议新增，供弹窗下拉）
`POST /api/v2/admin/options/get`：请求 `{ user_id?, only_verified_domains? }`；响应 `{ users: [{ id, username, email }], nodes: [{ id, name, code }], gateways: [{ id(frp_server_id), name, node_id, node_name, shared, protocols, port_range_start, port_range_end, connect_urls, bind_addr, bind_port }], domains: [{ id, hostname, user_id, user_name, verify_status, verified, bound }], roles: [{ id, key, name }] }`。`gateways` 覆盖全部 FRP 网关并优先返回共享网关；`domains` 按“已验证且未绑定优先”排序，可按 `user_id`/`only_verified_domains` 在服务端过滤，也可由前端用 `user_id`/`verified`/`bound` 过滤。

### 6.10 软件下载（backend 新增）
| 路径 | 请求 | 响应 |
| --- | --- | --- |
| `POST /api/v2/admin/downloads/get` | `{ release_tag?: string }`（空用当前 `RuntimeConfig.AgentReleaseTag`/默认 `alpha`） | 见下 |

- 权限：`admin:download:list`（菜单“软件下载” `/admin/downloads`，icon `download`，运维管理分组；ops_admin 默认不自动授予）。
- 响应：`git_version, git_commit, build_date, release_tag, default_release_tag, repo, docker_image, github_proxy_url, release_status(published|unpublished|unknown), rows: repeated AdminDownloadRow{ component(master|agent|client), os(linux|windows|darwin), arch(amd64|arm64), file_name, version, download_url, docker_image, docker_command, availability(available|unpublished|unknown), note }`。
- 固定 18 行：组件 master/agent 共用 `frp-panel-{os}-{arch}[.exe]`（windows 带 `.exe`，macOS 用 `darwin`），client 为 `frp-panel-client-{os}-{arch}[.exe]`；`download_url` 直连 GitHub（`latest` 用 `/releases/latest/download/{asset}`，其他用 `/releases/download/{url.PathEscape(tag)}/{asset}`），`github_proxy_url` 仅单独返回。
- master/agent 行含 `docker_image={APP_DOCKER_IMAGE}:{tag}` 与启动命令（agent 命令使用 `--api-url`）；client 行 docker 字段为空。`availability` 由 release 探测映射：200→`published/available`，404→`unpublished/unpublished`，超时/网络错误/`APP_RELEASE_PROBE=false`→`unknown/unknown`。

---

## 7. 需要 backend 明确确认的点

1. **最终 idl 文件与生成命令**：请落盘 `idl/api_admin.proto` 并生成 `www/src/lib/pb/api_admin.ts`；前端按生成后的类型实现 API 客户端。proto 字段命名遵循 snake_case，前端用 protobuf-ts camelCase。
2. **权限不足错误码**：现有 `middleware.RBAC` 返回 `RESP_CODE_INVALID`；建议新增 `RESP_CODE_FORBIDDEN = 9` 或用 HTTP 403 + `RESP_CODE_INVALID` message `permission denied`，前端据此区分 401（清会话跳登录）与 403（页面提示无权限）。
3. **角色默认权限与种子角色**：确认 6 个角色 key（`super_admin`、`ops_admin`、`domain_admin`、`auditor`、`user`、`guest`）及其默认菜单/按钮权限；ops_admin 默认 9 菜单/27 按钮见 §2/§3；super_admin 默认 33/36 全选；user 默认用户控制台菜单；guest 仅节点状态。
4. **会话返回字段位置**：`menu_permissions` / `button_permissions` / `role_key` / `role_name` 放在 `GetUserInfoResponse` 顶层（推荐）还是 `common.User` 内；登录/初始化/注册后是否直接返回会话权限（前端目前登录后调用 `/api/v2/user/get`，可接受）。
5. **导出报表/导出列表**：是否由前端基于列表查询结果生成 CSV（本文档默认前端生成，不再新增接口），还是 backend 提供导出端点？
6. **自改密码**：侧栏「修改密码」调用 `/api/v2/user/change-password` 还是复用 `/api/v2/user/update`？
7. **首次初始化注册自动登录**：`/api/v2/auth/register` 是否直接返回 token，还是前端注册成功后调用 `/api/v2/auth/login` 自动登录进入 `/admin/overview`？
8. **忘记密码**：本期仅占位页，是否需要 `POST /api/v2/auth/forgot-password` 占位接口？
9. **审计日志**：设计稿权限树列出 `ops:audit:view` 但无画板与接口，本期前端用占位页；确认是否纳入菜单权限（本文档已纳入，现共 33 项）与后续接口计划。
10. **系统设置权限粒度**：按钮权限中 `system:setting:update-general` / `update-email` / `test-email` / `rotate-key` 是否分别对应 `settings/update` 内部字段校验（后端按提交字段检查）或拆分接口？

## 8. 前端实现约定与默认行为

- 所有管理后台写操作成功后刷新相关查询并 toast；失败显示 `RequestError`；未授权按钮直接不渲染。
- 管理后台 API 客户端放 `www/src/lib/api/admin.ts`，查询 hooks 放 `www/src/lib/query/admin.ts`；权限常量/目录（仅用于图标映射与兜底）放 `www/src/lib/admin/permissions.ts`。
- 管理后台页面组件放 `www/src/components/admin/*`，页面入口 `www/src/app/admin/*.tsx`，路由在 `www/src/router.tsx` 用 `lazyPage` 注册。
- 设计稿示例数据（20 节点/24 隧道/48 用户/6 角色等）不写死；接口未就绪前前端只做真实接口对接，不内置假数据。空数据/加载/错误按现有 `DataTable`/`RequestError`/`Skeleton` 约定展示。
- 所有新增文案使用 i18n key（zh-CN/zh-TW/en/fr 四份 locale 同步），通过 `pnpm check:i18n`。

## 9. 实现与最终对齐结果（frontend 回填）

- backend 已落盘 `idl/api_admin.proto` 并生成 `www/src/lib/pb/api_admin.ts`（同步更新 `api_auth.ts`、`api_user.ts`、`common.ts`），前端 `www/src/lib/api/admin.ts` 已切换为 protobuf codec；`/api/v2/user/change-password` 按 `api_user.ChangePasswordRequest/Response` 走 protobuf；登录 `remember`/`email_code`、注册 `confirm_password`、`register-status` 新字段、会话 `role_key/role_name/menu_permissions/button_permissions/permission_version` 均已使用新生成类型。
- 权限清单 `www/src/lib/admin/permissions.ts` 与 backend `defs/admin_permissions.go`、`models/admin_seed.go` 为同一套：菜单 33 项（含 `admin:download:list`）、按钮 36 项、7 个模块、6 个角色默认权限（super_admin 33/36、ops_admin 9/27、domain_admin、auditor、user 7 菜单、guest console:node:list）。
- 双因子登录：后端返回 `two_factor_required=true` 时登录页条件展示邮箱验证码字段，并支持 `send-email-code purpose=login`；默认关闭时保持设计稿登录页字段。导出沿用客户端 CSV；忘记密码与审计日志为占位页。
- 已用 protobuf mock 完成浏览器验证：管理后台 8 页浅/深色、登录/首次初始化/普通注册浅/深色、窄侧栏、修改密码弹窗、菜单权限抽屉（运维管理员 9/33→10/33）、按钮权限配置（27/36→28/36、恢复默认 27、保存）、重置随机密码展示、系统设置保存、ops_admin 菜单/按钮隐藏均通过，控制台无报错。截图存于 `www/.superpowers/admin-verify/`（被 gitignore）。
- 验证结果：`pnpm typecheck`、`pnpm lint`、`pnpm check:i18n`、`pnpm build` 全部通过；`pnpm test` 365/366 通过，唯一失败为既有 `src/lib/agent-deploy.test.ts` 在本机 Git Bash/MSYS 下 `/usr/local/bin` 被自动转成 `D:/Program Files/Git/usr/local/bin` 的环境路径转换问题，与本次改动无关。

### 9.1 本轮前后端对齐确认与修正（frontend 回填）

- **类型生成与收敛**：已用 `pnpm generate:types` 重新生成 `www/src/lib/pb/*`（本机 `protoc` 位于 `C:\Users\Administrator\bin`）。`www/src/lib/api/admin.ts` 的视图类型改为从生成消息派生（`Omit`/`Pick` 收窄状态与主题/加密枚举，`AdminSettings` 派生自 `AdminSettingsResponse` 子消息，`RolePermissionSet` 派生自 `RolePermissionsResponse`），不再手写重复字段；`auth.ts`/`session.ts` 直接使用 `GetUserInfoResponse` 字段（仅当响应无任何权限字段时才按旧角色兜底）；`login.tsx`/`register.tsx` 去掉了 `remember`/`emailCode`/`purpose`/`confirmPassword` 等手写类型强转，`GetRegisterStatusResponse` 新字段直接消费。
- **菜单树（唯一约束 `(type, code)`）**：`menus/list` 的 `system:setting:view` 同时存在菜单节点（`parent_code=group:system`）与按钮节点（后端特殊处理为 `parent_code=group:system`）。菜单页改为以 `id` 作为树/折叠/行 key；父节点索引只收录非按钮节点的 `code`（按钮父级若引用 `system:setting:view` 解析到菜单节点），目录 `group:*` 正常作为根节点渲染；父子不再按 code 覆盖。整树 `page_size=1000` 拉取后客户端分页（每页 20 条），真实 76 节点显示 `第 1–20 条，共 76 条 · 每页 20 条`；搜索 `system:setting:view` 同时命中两条记录（「系统设置」菜单行 +「查看设置」按钮行），分别展示 `/admin/settings` 与 `system:setting:view`。
- **系统设置分权限保存**：`settings/update` 仅提交有权限且相对已保存基线实际变更的段（`general`/`security` 需 `system:setting:update-general`，`email` 需 `system:setting:update-email`）。字段级基线对比忽略 `lastKeyRotatedAt`，`authCode` 非空视为变更；未授权段控件禁用、无任何写权限时「恢复默认/保存设置」不渲染，`system:setting:test-email` 未授权时隐藏「发送测试邮件」，`system:setting:rotate-key` 未授权时隐藏「轮换密钥」；「恢复默认」只重置有权限的段。真实后端 + CDP 抓包验证：仅 `update-general` 角色的保存请求体只有 `general` 段（`{general:true,email:false,security:false}`），仅 `update-email` 角色只有 `email` 段（`{general:false,email:true,security:false}`），页面控件禁用状态与权限一致；`super_admin` 的权限抽屉/按钮权限页保存按钮禁用并提示「超级管理员权限不可修改」。
- **通用设置全局生效**：管理壳层通过 `/api/v2/platform/baseinfo`（`default_theme`/`show_footer`/`page_watermark`）同步页脚、水印；仅当本地无 `frp-panel.appearance` 偏好时应用服务端默认主题（不覆盖用户已有外观设置）。保存设置后同步更新该查询缓存。
- **认证与双因子**：`register-status` 按 `mode`（`init_admin`/`register_user`/`disabled`）与 `first_run`/`initialized`/`register_enabled` 自动切换初始化/注册/已关闭三态；`first_admin_code_required=true` 时初始化页显示「首次部署 · 需要邮箱验证码」徽标与验证码字段并发送 `email_code`；普通注册仅在 `code_required=true` 时展示验证码字段，关闭时显示提示。登录响应 `two_factor_required=true` 时登录页条件展示邮箱验证码并支持 `send-email-code purpose=login`（真实后端已验证启用 2FA 后登录进入该状态并显示 `login-email-code`）。账号锁定时后端在 200 响应内返回 `Status.code=FORBIDDEN` + 锁定文案，前端保留原文显示，不误判为 403 无权限。
- **错误处理**：401（`RESP_CODE_UNAUTHORIZED=6`）清会话并跳登录；403（HTTP 403 / `RESP_CODE_FORBIDDEN=9`）显示本地化标题「没有权限执行该操作」+ 后端 detail 且不清会话；404 映射 `notFound`，409（`CONFLICT`/`ALREADY_EXISTS`/`HAS_DEPENDENTS`）映射冲突提示，400/500 显示后端原文。修复概览流量图最大值为 1 时 Y 轴刻度取整重复导致 React duplicate key 的问题（最小值 4，刻度 key 带索引）。
- **真实后端联调冒烟（通过）**：用仓库现有 `internal/testutil/frptest` + `master.ConfigureRouter` 启动真实 Master 路由（SQLite 内存库 + `models.SeedAdminData`，临时测试进程，仅用于验证、已清理），Vite 代理到该后端后用 headless Chrome 完成端到端操作，全部通过且控制台 0 报错：
  - 首次初始化管理员（自动识别 `mode=init_admin`）→ 注册后自动登录进入 `/admin/overview`，`user/get` 返回 `roleKey=super_admin`、33 菜单 / 36 按钮，侧栏 8 项；
  - 概览、节点、隧道（列表/卡片）、域名、用户、角色、菜单、系统设置 8 页真实数据渲染无错误；节点列表显示 frptest agent；
  - 菜单树真实 76 节点、20 条/页、目录/菜单/按钮三级层级与 `system:setting:view` 重复 code 搜索两行均正确；
  - 角色菜单权限 9/33 → 11/33 保存后重开抽屉持久化，按钮权限 27/36 → 28/36 保存后重开持久化；新建 `ops_admin` 用户登录后会话实际获得新增菜单权限（可见菜单管理/系统设置）与按钮权限（用户删除按钮可见，未授予的轮换密钥隐藏）；
  - 系统设置保存 SMTP 配置后重载持久化，关闭「显示页脚」保存后页脚消失；仅通用/仅邮箱权限的段级保存与请求体均符合预期；
  - 侧栏自助修改密码成功且新密码可重新登录；新增用户、随机重置密码一次性展示、`ops_admin` 登录、退出登录、重新登录均通过；
  - 启用 2FA（需先保存 SMTP）后退出登录，管理员登录返回 `two_factor_required`，登录页条件展示邮箱验证码字段。
  - 截图已更新到 `www/.superpowers/admin-verify-real/`（真实后端：8 页浅色、概览/菜单/抽屉/按钮权限/设置深色、普通注册、登录 2FA、设置权限态等），此前 mock 截图在 `www/.superpowers/admin-verify/`（均被 gitignore）。
- **保留差异 / 说明**：后端已提供 `/admin/{nodes,tunnels,domains,users}/export`（`ExportAdminDataResponse`）但按约定前端继续客户端 CSV 导出；`/api/v2/auth/forgot-password` 后端目前为校验邮箱后返回成功的占位实现（不发送邮件/不重置密码），前端保持联系管理员说明页；域名「重新检查解析」调用 `domains/check-dns`，后端另有 `domains/verify` 所有权校验接口且已生成客户端方法，设计稿未提供单独按钮，暂未绑定入口；节点 `nodes/check` 同理由设计稿无对应操作未暴露；审计日志仍为占位路由。本次真实后端联调未接入外部 SMTP 服务，2FA 的“启用→登录返回 two_factor_required→登录页条件展示验证码与发送按钮字段”已实测，实际邮件投递与收码登录仍以 SMTP 配置/邮件服务为准（请求字段 `purpose=login` 已按后端处理逻辑对接）。
