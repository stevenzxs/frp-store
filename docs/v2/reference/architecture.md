# 运行原理与系统结构

理解 `Master` 与 `Agent` 的分工有助于排查网络连通性、多跳路由与权限边界问题。对初次部署的用户，只需把 **Master** 当作控制台与配置中心，把 **Agent** 当作跑在每台接入机器上的全能执行程序即可。

## 整体设计原则

1. **单一节点二进制承载多种网络职责**：
   不需要在不同机器上区分安装“服务端程序”或“客户端程序”。同一份 `frp-panel` 二进制在所有工作节点以 `agent` 模式运行；一台公网节点可以同时开启一个网关（FRPS）并加入 WireGuard 网络，而一台内网节点也能一边做服务出口（FRPC），一边运行边缘函数（Worker）。
2. **控制面与数据面分离**：
   - **Master** 只保存期望配置、下发变更并收集状态，**不代理用户的业务数据流量**。
   - **业务流量**在节点之间直接流转：frp 流量由接入节点的连接器（FRPC）连到网关（FRPS），WireGuard 流量直接在组网节点之间（或经具备公网可达地址的中继节点）加密传输。即使 Master 控制台短暂重启维护，已经建立的隧道和数据面进程仍可维持当前运行配置工作。
3. **增量调谐**：
   节点内部各模块相互独立：例如增删单条服务或单独启停一条服务代理时，只作用于该连接器/代理实例；更新某个 Worker 函数只重启该 Worker 对应的 `workerd` 进程，不影响同节点上其他服务或 WireGuard 组网。

## 各模块工作原理

### 1. 控制面（Master）

- **配置持久化**：将节点凭据、服务、网关、连接器、WireGuard 拓扑规则及 Worker 代码保存在 SQLite（默认 `/data/frpp-v02/master.db`，开启 WAL）或 MySQL 中。
- **鉴权与接入隔离**：支持账号会话认证（默认 Cookie `frpp-v02-cookie`）与有时效限制的 Join Token，令牌仅允许注册接入新节点，不暴露管理后台权限。
- **状态与流量聚合**：汇总各节点主动上报的实例版本号、运行时状态、路由变更事件与按日流量统计，直接在控制台展示，无需额外部署时序数据库。
- **隧道带宽与出站配额**：每条控制台隧道可设置带宽上限（写入 FRP `transport.bandwidthLimit`）与 30 天滚动基础出站配额；基础额度用尽后扣减永久流量包余额，用尽自动阻断但保留手动停用标记，流量包到账/新周期/配额调整后自动恢复并通知 Agent，详见 `docs/admin-console-backend.md` 第 9 节。

### 2. 数据面（Agent）

- **frp 网关与连接器**：
  - **网关（FRPS）** 管理公网/入口监听（TCP、KCP、QUIC、WS/WSS 及 HTTP/HTTPS 虚拟主机），支持 `platform_auth` 平台认证校验节点身份。
  - **连接器（FRPC）** 维护节点到网关的长连接，承载公开映射服务与私有访问者（Visitor）。
- **WireGuard 自适应组网**：
  - 托管节点支持 UDP 与 WebSocket（WS/WSS）混合传输及双向节点鉴权。
  - 当两台节点无法直接 UDP 互通时，控制面会根据链路延迟与冷却策略自动规划多跳中继路径；使用平滑延迟估算（EWMA）与切换冷却时间减少链路抖动引起的频繁切换。
  - Linux 节点默认工作在 **System TUN** 模式以获得更好内核直通与子网转发能力；无 TUN 权限的受限容器可开启 `APP_USE_GVISOR_NET=true`（仅支持单点转发，不做宿主机子网路由）；Windows 节点使用 **内核 WireGuard** 后端（仅 UDP，当前不参与中继或子网出口转发）。
- **Worker 运行时（`workerd`）**：
  - 每个启用了的 Worker 在节点由 `workerd` 进程通过本地 Unix Socket 托管运行；当发布为 HTTP 或 TCP 服务时，由对应节点连接器将该本地地址接入指定网关。
- **内置运维通道**：
  - 通过已认证的反连控制信道提供远程 PTY 终端、实时日志流订阅与 `frp-panel dial` 按需拨号，均可由节点侧 `AGENT_FEATURES_*` 环境变量按信任边界独立关闭。

---

## 附录：frp-store 项目架构与核心术语关系（代码级分析）

> **分析范围与依据**：本附录基于当前工作区 `E:\code\frp\frp-store` 的代码、配置、文档与目录结构做只读分析，关键结论附相对路径与行号。当前工作区包含未提交的管理后台等改动，因此内容描述的是工作区当前状态，与 `HEAD`（`5c42d98`）可能存在差异。

### 一、术语定义与关系

#### 1. 隧道（Tunnel）

**业务含义**

- 用户控制台中的「隧道」是一条面向终端用户的公网/私有发布记录，把用户本地设备的服务通过共享网关发布出去。
- 管理后台的「隧道管理」管理同一类控制台托管隧道。
- FRP 术语中的「隧道」还指连接器（frpc）到网关（frps）的穿透通道，或网关的「隧道连接地址」。
- 运维工具 `frp-panel dial` 的「隧道」是经 Master 桥接的反向控制通道，不是业务服务。

**代码对应**

| 层面 | 代码证据 |
| --- | --- |
| 用户控制台隧道投影 | `services/dao/console_tunnel.go:15-40`：`ConsoleTunnelRecord` 聚合 `FRPClientProxy`、父 `FRPClient`、Agent 名、FRPServer 名；查询条件为 `console_managed = true` 且 `frp_clients.config_mode = structured` |
| 投影字段 | `biz/master/console/tunnels_handler.go:66-95`：`Id = FRPClientProxyID`、`NodeId = Client.FRPServerID`、`NodeName = ServerName`、`DeviceId = Client.AgentID`、`DeviceName = AgentName`、`protocol = ProxyType` |
| 运行状态投影 | `biz/master/console/tunnels_handler.go:106-149`：`stopped / failed / nodeOffline / waitingDevice / running / syncing`，由 proxy 停用、Agent/网关在线状态、Agent 上报的 `FRPClientRuntimeInfo` 应用版本计算 |
| 创建隧道 | `biz/master/console/tunnels_handler.go:228-357`：仅支持 `tcp/udp/http/https`；校验共享网关与协议；HTTP/HTTPS 必须绑定已验证且未绑定的域名；TCP/UDP 支持共享端口范围内自动/手工分配；写入 proxy，设置 `console_managed=true` 与幂等键 |
| 管理后台隧道 | `biz/master/admin/tunnels_handler.go:64-115,143-177`：复用 `console.ProjectConsoleTunnel`，只遍历控制台托管隧道 |
| 协议/API | `idl/api_console.proto:63-155`：`ConsoleTunnelItem` 与 `/api/v2/console/tunnels/*`；路由见 `biz/master/configure_router.go:217-226` |
| FRP 隧道连接 | `models/frp_server.go:25,241-263`：`FRPServer.ConnectURLs`；`services/frpconfig/client_server.go:49-52`：FRPC 的 `ServerAddr/ServerPort/Transport.Protocol`；界面文案「隧道连接地址」见 `www/src/i18n/locales/zh-CN.json` 的 `ingress.connectUrl/connection` |
| `dial` 运维隧道 | `idl/rpc_master.proto:229-245,331`、`biz/master/tunnel/mgr.go:51-122`、`biz/master/tunnel/dial_tunnel_handler.go:59-181`、`biz/agent/start_tunnel_dial_rpc_handler.go:9-14`、`biz/common/tunnel.go` |

**关系与生命周期**

- 控制面：隧道记录是数据库中的期望配置；Master 只保存/下发，不代理数据。
- 一条用户控制台隧道底层对应：`UserDomain`（HTTP/HTTPS 时 0/1 个）→ `FRPClientProxy`（`console_managed=true`）→ 父 `FRPClient` → `Agent` + `FRPServer`，是用户视角的组合视图，**没有独立的 tunnels 表**。
- 生命周期：创建后异步下发；是否生效由 Agent 上报的版本与 proxy 状态决定；停用只置 proxy `stopped`；删除 proxy 会清空域名绑定并可能回收自动创建的连接器（`services/dao/frp_service.go:435-442,529-549`）。

**注意区分**

- 用户控制台隧道与经典「服务」共享 `frp_client_proxies` 表，但前者限定 `console_managed=true`，后者只要求连接器为结构化配置（`services/dao/frp_service.go:898-902`）。
- `FRPServer.ConnectURLs` 是连接器接入网关的地址，不是数据库实体。

#### 2. 节点（Node = Agent）

**业务含义**

- 节点是一台被平台管理的机器，运行统一节点程序 `frp-panel agent`，可以是公网入口机、内网服务出口机、WireGuard 成员、Worker 宿主或同时承担多种角色。
- UI 中「节点」「中转节点」「本地设备」都指向 Agent 的不同投影：经典/管理后台「节点」= 所有 Agent；用户控制台「中转节点」= 绑定了 FRPServer 的 Agent；用户控制台「本地设备」= 用户自己的 Agent。

**代码对应**

| 层面 | 代码证据 |
| --- | --- |
| 模型/表 | `models/agent.go:9-30`：`Agent{AgentID, Name, TenantID, OwnerUserID, Secret, DesiredState, Version, Ephemeral, LastSeenAt, LastRemoteIP, NodeCode, Region, Remark, Maintenance, CreatedAt, UpdatedAt}`，表名 `agents` |
| PB/API 类型 | `idl/types_agent.proto:13-27` `AgentInfo`；API `/api/v2/agent/*`（`biz/master/configure_router.go:46-59`） |
| 节点程序入口 | `cmd/frpp/main.go:13-22` 单一二进制；`frp-panel agent` 见 `cmd/frpp/shared/agent_cmd.go:12-32`；运行时见 `cmd/frpp/shared/agent.go:55-131` |
| 接入/身份 | `frp-panel join -j <token>` 调用 `/api/v2/agent/create` 并保存 `agent.json`（`services/rpc/master.go:89-113`、`cmd/frpp/shared/agent_join.go:66-105`）；创建 handler 见 `biz/master/agent/create_agent_handler.go:16-34`；Secret 为 32 字节随机 hex（`biz/master/agent/credential.go:8-15`） |
| 控制连接 | Agent 建立 `Master.Connect` 双向流，首帧发送注册信息（`services/agentrpc/rpc_handler.go:125-155`），Master 鉴权并登记 `Connector`（`services/master/connect_agent_rpc_handler.go:18-59`、`services/master/agent_control.go:14-30`） |
| 心跳/认证 | Agent 每 10 秒发送 Ping，30 秒超时（`services/agentrpc/rpc_handler.go:27-28,303-334`）；所有控制/业务 RPC 用 `AgentBase{agent_id, secret}` 校验（`biz/master/agent/validate_request.go:17-35`）；gRPC TLS 证书经 `/api/v2/agent/cert` 下发（`biz/master/agent/get_agent_cert_handler.go:12-25`、`services/rpc/master.go:34-60,70-86`） |
| 用户控制台设备 | `biz/master/console/devices_handler.go:73-92`：`/api/v2/console/devices/create` 创建 Agent 记录；`list/credential/revoke/delete` 同文件；PB 见 `idl/api_console.proto:7-60` |
| 公共中转节点投影 | `services/dao/platform.go:150-205` + `biz/master/platform/get_public_nodes_handler.go:12-47`：从 `frp_servers.agent_id` 反查 Agent，返回脱敏 `PublicNodeItem` |
| 管理后台节点 | `biz/master/admin/nodes_handler.go:22-57,83-125,203-243`：以 Agent 为实体；在线阈值 90 秒；`CreateAdminNode` 新建 Agent 记录 |
| 前端路由 | `/agents`、`/agents/detail`；`/admin/nodes`；`/console/nodes`（`www/src/router.tsx:269-334`、`www/src/components/admin/admin-nav.ts:28-34`） |

**关系与生命周期**

- 基数：Agent 1:N 网关、连接器、托管 WireGuard 接口、Endpoint；Agent 与 Worker 为 M:N（`worker_agents`，`models/worker.go:24`）。
- 归属：`TenantID + OwnerUserID` 作用域（`services/dao/owner_scope.go:8-22`）；管理员可见全部，普通用户仅见本人资源。
- 生命周期：创建 → `join` 获取 ID/Secret → 建立控制流 → 周期同步与上报 → `DesiredState=STOPPED` 停止业务但保留控制连接（`biz/agent/rpc_pull_config.go:61-73`）→ 轮换 Secret 或删除（检查资源绑定）。
- 临时节点 `Ephemeral=true` 离线超过 5 分钟后在列表/统计中隐藏（`services/dao/agent.go` 的 `visibleAgentScope`）。

**容易混淆**

- 节点不是网关、连接器或 Worker：节点是运行载体，同一节点可同时运行多个上述实例（界面术语见 `www/src/i18n/locales/zh-CN.json` 的 `entities.node`）。
- 用户控制台「中转节点」是 Agent，但 `ConsoleTunnelItem.node_id` 实际存 FRPServerID（`tunnels_handler.go:81`），详见风险一节。

#### 3. 网关（Gateway = FRPServer / frps）

**业务含义**

- 网关是运行在入口节点上的 frps 实例：接收连接器的隧道连接，开放公网端口或 HTTP/HTTPS 虚拟主机入口，把流量转发给服务。网关可由平台管理（绑定 Agent），也可以是登记进来的外部 frps。

**代码对应**

| 层面 | 代码证据 |
| --- | --- |
| 模型/表 | `models/frp_server.go:24-43`：`FRPServer{FRPServerID, Name, TenantID, OwnerUserID, AgentID, Agent, ConnectURLs, AccessHosts, PlatformAuth, RawConfig, ConfigMode, ServerConfig, ConfigFormat, DesiredState, Version, Sharing}`，表 `frp_servers`；`FRPServerSharing` 45-53 |
| 配置字段 | `ConnectURLs`（242-263）；`AccessHosts`（266-277）；`ServerConfig` 为 frp 原生 `v1.ServerConfig`；`Sharing` 要求绑定 Agent 且开启 `PlatformAuth`（56-101） |
| PB/API | `idl/types_frp.proto:43-70`；API `/api/v2/frp/server/*`（`configure_router.go:85-96`）；非管理员访问受限（`middleware/rbac.go:15-19,53-63`） |
| 运行时实现 | 内嵌在 Agent 进程内：`services/frps/frps_service.go:26-61` 使用 `internal/frpserver`（frp v0.65.0 server 本地副本，`internal/frpserver/README.md:1-7`）；`services/frps/manager.go`；Agent 拉取/应用见 `biz/agent/rpc_pull_config.go:208-252`、`biz/agent/apply_frp_server.go:16-108` |
| 平台认证 | `services/frps/auth.go:21-161` 注册 frps 本地 HTTP plugin（Login + NewProxy）；`biz/master/frp/server/load_frp_server_auth.go:17-40` 构造凭据摘要；共享时附带连接器授权白名单（`services/dao/frp_service.go:638-675`） |
| 前端 | 经典 `/frp/servers`（`www/src/components/app-sidebar.tsx:125-129`、`www/src/router.tsx:292-300`）；权限目录含「公网入口」（`defs/admin_permissions.go:109-111`） |

**关系与生命周期**

- 1 个 Agent 可运行 N 个网关；1 个网关可被 N 个连接器连接；间接承载 N 个服务；可配置多个 `ConnectURLs/AccessHosts`。
- 外部网关：`AgentID` 可空；但 `PlatformAuth=true` 时必须绑定 Agent（`models/frp_server.go:125-129`），`Sharing` 开启时必须绑定 Agent 且开启 `PlatformAuth`（56-62）。外部网关不接收 Agent 控制消息。
- 版本与发布：CRUD 后递增版本并尽力通知 Agent（`biz/master/frp/server/notify_frp_server.go:14-34`）；应用失败恢复上一份配置（`biz/agent/apply_frp_server.go:93-108`）。
- 数据面：网关监听用户配置的 frp 端口（结构化默认 `bindPort=7000`，`www/src/lib/frp-server-config.ts:68`），把流量经 FRP 隧道转发到连接器所在节点目标；Master 不参与转发。

**与节点区别**

- 网关是运行在节点上的 frp 进程/配置实体，节点是 Agent 机器；用户控制台「中转节点」是拥有共享网关的 Agent，而隧道记录的 `node_id` 指向网关 `FRPServerID`。

#### 4. 组网（WireGuard 组网）

**业务含义**

- 组网是一张 WireGuard 虚拟网络：多个组网接口获得同网段虚拟 IP，通过接入地址（Endpoint）和连接（WireGuardLink）建立加密通道；平台按延迟/带宽/握手/ACL 规划路由，支持多跳中继、子网宣告、外部设备接入与诊断。

**代码对应**

| 概念 | 代码/表 |
| --- | --- |
| 网络 `Network` | `models/wireguard.go:262-330`：`networks` 表（`UUID, Name, UserId, TenantId, CIDR, ACL, RoutingPolicyOverride`）；PB `idl/types_wg.proto:166-188`；API `/api/v2/wg/network/*`（`configure_router.go:111-118`） |
| 组网接口 `WireGuard` | `models/wireguard.go:18-70`：`wireguards` 表（`UUID, Name, LocalAddress, ListenPort, WsListenPort, InterfaceMtu, DnsServers, AgentID, NetworkID, Tags, BackendType, MemberKind, PublicKey, AccessPointWGID, AdvertisedRoutes, AdvertisedRoutesMasquerade, UseGvisorNet, ConfGeneratedAt`）；PB `idl/types_wg.proto:29-64` |
| 接入地址 `Endpoint` | `models/wireguard.go:341-365`：`endpoints` 表（`UUID, Host, Port, Uri, Type, WireGuardID, AgentID`）；PB `idl/types_wg.proto:73-84` |
| 连接 `WireGuardLink` | `models/wg_link.go:12-57`：`wireguard_links` 表（有向边 `From/ToWireGuardID`、可选 `ToEndpointID`、带宽/延迟、`Active`、`DialMode`）；双向连接由两条反向记录组成 |
| 路由事件 | `models/wg_route_event.go:20-30`：`wg_route_events`（在统计库，记录 `NetworkID/PlanHash/ChangeSummary`） |
| API | `/api/v2/wg/network/{...topology,route_events,diagnose}`、`endpoint/*`、`link/*`、`wireguard/{...runtime/get,next_address,external_device_conf,rotate_key}`（`configure_router.go:111-144`） |
| 前端 | `/wireguard` 网络列表/详情/接口页（`www/src/router.tsx:314-330`）；术语见 `www/src/i18n/locales/zh-CN.json` 的 `entities.network/interface/connection/endpoint` |

**运行时实现要点**

- Agent 拉取：Master 的 `ListAgentWireGuards` 计算每个接口的 Peer 配置（`biz/master/wg/list_agent_wireguards_rpc_handler.go:19-138,140-201`）；变更通过 `EVENT_PULL_WIREGUARD_CONFIG / EVENT_CREATE_WIREGUARD / EVENT_UPDATE_WIREGUARD` 通知（`biz/master/wg/config_push.go:42-99`、`biz/master/wg/create_wireguard_handler.go:145-157`）；Agent 对账创建/更新/删除接口（`biz/agent/rpc_pull_wireguards.go:15-122`）。
- 后端：用户态 `wireguard-go`（`services/wg/wireguard.go`）或内核 `wgctrl`（Linux netlink / Windows `wireguard.exe`，`services/wg/wireguard_kernel.go:21-54`）；可选 gVisor（`conf/settings.go:52`、`services/wg/wireguard.go:35-38,128-134`）。
- 传输：用户态 `MultiBind` 同时支持 UDP 与 WebSocket（`services/wg/wireguard_transport.go:34-69`、`services/wg/multibind/multi_bind.go`）；WS 握手带基于 WireGuard 密钥的证明与 nonce 重放保护（`services/wg/transport/ws/auth.go:22-31,57-105`）；WS 要求双方能力支持（`services/wg/node_capability.go:10-41,73-100`）。
- 自动路由：候选图 = 显式 link + 在线且存在可用接入地址的推断边 + external 静态边（`services/wg/routing_planner.go:500-624`）；过滤握手判死/未握手/不可达/非对称边（`642-715`）；对称权重无向图 + Dijkstra 求每个直连 peer 的 `AllowedIPs = Out ∪ In`（`725-736` 及后续）；边权含延迟、带宽、跳数、握手老化惩罚、钉边折扣与切换冷却（`services/wg/routing_planner_policy.go:11-57,80-104,108-180`、`route_state_cache.go:18-45`）。
- 指标上报：Agent 每 60 秒上报运行信息（`cmd/frpp/shared/agent.go:98-100`、`defs/const.go:69`）；Master 缓存在 `topology_cache`（`services/wg/topology_cache.go:17-111`）；路由变化落库并防抖推送（`cmd/frpp/shared/providers.go:271-300`）。
- 子网/防火墙：宣告路由校验（`services/wg/advertised_routes.go:8-56`）；Linux iptables 转发/NAT（`services/wg/firewall.go:36-86,161-185`）。
- 外部设备：`member_kind=external` 不绑定 Agent，必须有同网络、可中继且具备 UDP 接入地址的托管成员作为接入点（`biz/master/wg/external_device.go:20-128`）；导出标准 `wg-quick` 配置（`biz/master/wg/get_external_device_conf_handler.go:48-137`）。

**关系**

- `Network 1—N WireGuard`；`Network 1—N WireGuardLink`；`WireGuard 1—N Endpoint`；`WireGuardLink` 两端引用 `WireGuard`，可选引用 `ToEndpoint`；external 通过 `AccessPointWGID` 指向托管成员。
- ACL 存于 `Network.ACL`，按标签匹配（`services/wg/acl_builder.go:36-71`）；当前 `CanConnect` 仅在构建推断边时调用（`routing_planner.go:543-570`），详见风险。
- 组网与网关/连接器/服务并列，可同时部署在同一 Agent；FRP 流量与 WireGuard 虚拟 IP 流量互不经过对方数据面。

#### 5. 服务（Service = FRPClientProxy / proxy）

**业务含义**

- 服务是一条发布规则：把节点上的本地地址/端口（或 Worker 的抽象 Unix Socket）通过连接器发布到网关，对应 FRP `proxies`，支持 TCP、UDP、HTTP、HTTPS、TCPMUX、STCP、XTCP、SUDP。

**代码对应**

| 层面 | 代码证据 |
| --- | --- |
| 模型/表 | `models/frp_client_proxy.go:18-35`：`frp_client_proxies` 表（`FRPClientProxyID, TenantID, FRPClientID, WorkerID, Name, PublicURL, Stopped, ProxyType, TypedConfig, RawConfig, ConfigFormat, ConsoleManaged, ConsoleIdempotencyKey`） |
| 支持协议 | `models/frp_config.go:160-181`（proxy）；183-194（visitor：stcp/xtcp/sudp） |
| PB/API | `idl/types_frp.proto:72-84`；API `/api/v2/frp/client/proxy/*`（`configure_router.go:69-75`）；Worker 入口 `/api/v2/worker/ingress/{create,list}`（97-99） |
| 结构化服务范围 | `services/dao/frp_service.go:898-902`：结构化连接器上的全部 proxy 都算服务（含停用服务和 Worker 入口）；原文配置连接器上的代理由完整配置文件管理，不算服务；前端通过 `serviceOnly=true` 过滤（`www/src/lib/query/service.ts:54-61`） |
| 自动连接器/创建 | `biz/master/frp/client/proxy/create_frp_client_proxy_handler.go:13-63`；`services/dao/frp_service.go:119-192`（复用条件）、`215-306`（创建 proxy、端口分配、Worker 入口、监听校验） |
| 监听/域名冲突校验 | `services/dao/frp_service.go:708-884` |
| Worker 服务 | `models/frp_client_proxy.go:69-115`：`SetWorkerIngressConfig` 改为 `unixDomainSocket` 插件并设置负载均衡组；`services/dao/worker_ingress.go:48-111` |
| 访问者（Visitor） | `models/frp_client_visitor.go:12-21`：`frp_client_visitors`；API `/api/v2/frp/client/visitor/*`（`configure_router.go:76-80`） |
| 前端 | 经典 `/services`（`www/src/components/app-sidebar.tsx:119-124`）；Worker 详情内嵌服务；页面 `www/src/app/service-*.tsx`、`www/src/components/service/*` |

**关系与生命周期**

- `FRPClient 1—N FRPClientProxy`；`proxy N—1 FRPClient`；`proxy 0/1—1 Worker`（`worker_id` 唯一入口约束）；`proxy 0/1—1 UserDomain`（`user_domains.bound_proxy_id` 唯一索引）；服务所属连接器决定其运行节点与网关。
- 创建/更新/删除以父连接器 `version` 做 CAS 并递增版本（`services/dao/frp_client_config.go:423-444`、`frp_service.go:352-494`）；变更后清运行缓存并通知 Agent（`biz/master/frp/client/proxy/notify_frp_service.go:12-23`）；停用置 `stopped`；删除清域名绑定并可能回收自动连接器（`frp_service.go:435-442,529-549`）。
- 服务是控制面配置，实际数据面是连接器里的 proxy 实例。

**与服务相关的「隧道」**

- 用户控制台隧道就是 `ConsoleManaged=true` 的 proxy；Worker 入口也是服务（`worker_id` 非空），会在服务列表中展示。

#### 6. 域名（Domain）

**业务含义**

- 平台有两套相关域名概念：
  1. 用户自有域名 `UserDomain`：用户在控制台登记并验证所有权的完整主机名，用于绑定一条 HTTP/HTTPS 控制台隧道及 DNS 检查；
  2. FRP/网关配置域名：proxy 的 `customDomains` / `subdomain`、网关 `ServerConfig` 的 `subDomainHost` 与 vhost 端口，决定 frps 按 Host 路由。
- 平台不托管用户域名证书、不自动签发/续期；HTTPS 为 TLS 透传，证书由用户本地 HTTPS 服务提供（`www/src/i18n/locales/zh-CN.json:1662`、`www/src/components/console/domain-wizard.tsx:139`）。`models/cert.go:5-15` 的 `certs` 表保存的是 Master RPC 自签证书。

**代码对应**

| 层面 | 代码证据 |
| --- | --- |
| 模型/表 | `models/user_domain.go:21-36`：`user_domains`（`DomainID, TenantID, OwnerUserID, Hostname, VerifyStatus, TxtToken, TxtExpiresAt, VerifiedAt, BoundProxyID, LastCheckStatus, LastCheckedAt, LastError`）；`(tenant,hostname)` 唯一，`bound_proxy_id` 唯一 |
| 主机名规范化 | `models/user_domain.go:42-73` |
| 所有权验证 | `services/domainverifier/verifier.go:37-64`：`_frp-verify.<hostname>` TXT，期望 `frp-verify=<token>` 或 `<token>` |
| DNS 检查 | `services/domainverifier/verifier.go:67-120`：CNAME/A/AAAA 与网关 `AccessHosts` 解析结果比对；不匹配仅记 `unconfigured`，不自动停用隧道 |
| 控制台 API | `biz/master/console/domains_handler.go:49-175`；`check-dns` 解析目标网关 `AccessHosts`（142-168）；路由 `configure_router.go:227-234` |
| DAO/绑定 | `services/dao/user_domain.go:66-125`（登记/24h TXT token）；`151-168`（已绑定禁止删除）；`142-149`（proxy 删除/迁移解绑） |
| 隧道绑定 | `biz/master/console/tunnels_handler.go:292-343`：锁域名行，校验归属/已验证/未绑定，写 `customDomains`、`public_url`、`bound_proxy_id`，兼容幂等重试 |
| 管理后台 | `biz/master/admin/domains_handler.go`（所有用户域名、验证/DNS/导出/删除） |
| 前端 | `/console/domains`、`www/src/components/console/domain-wizard.tsx`、`www/src/lib/console/domain.ts` |

**关系**

- `UserDomain N—1 User`；`UserDomain 0/1—1 FRPClientProxy`（仅控制台 HTTP/HTTPS 隧道绑定）；proxy 原文配置 `customDomains` 可包含多个域名/模板（`services/dao/frp_service.go:584-598`）；`FRPServer.AccessHosts` 用于生成公网地址与 DNS 检查，`ConnectURLs` 用于连接器接入。
- 生命周期：添加（TXT token 24h 过期）→ 验证 TXT → 可选 DNS 检查 → 创建隧道时绑定 → 删除/迁移隧道时自动解绑 → 解绑后可删除域名。

#### 7. Worker

**业务含义**

- Worker 是运行在节点 `workerd` 上的 JavaScript 函数代码与模板；可同时部署到多个节点（各跑一个 workerd 进程），可发布为 HTTP/TCP 服务经连接器/网关访问。

**代码对应**

| 层面 | 代码证据 |
| --- | --- |
| 模型/表 | `models/worker.go:21-37`：`workers` 表（`ID, Name, UserId, TenantId, Socket, CodeEntry, Code, ConfigTemplate, Version`）；`Agents []Agent many2many:worker_agents`（24 行）；`ToPB` 输出 `AgentIds`（92-97） |
| PB/API | `idl/common.proto:57-88`：`Worker/WorkerRuntimeInfo/Socket`；API `/api/v2/worker/*`（`configure_router.go:97-106`） |
| 创建/部署 | `biz/master/worker/create_worker_handler.go:15-33`；默认值填充 `services/workerd/helper.go:15-44` |
| 配置下发 | `biz/master/worker/pull_worker_config_rpc_handler.go:15-40`；Agent 同步 `biz/agent/rpc_pull_config.go:254-295` → `WorkersManager.ApplyWorker` |
| workerd 运行 | `services/workerd/workers_manager.go:43-62,90-156`；`services/workerd/workerd.go:30-73`；`services/workerd/exec_manager.go:31-35,44-78` 以 `workerd serve --verbose <capnp>` 启动并守护重启 |
| 目录与 Socket | `services/workerd/file.go:12-45`：`workers/<id>/workerd.capnp`、`src/<CodeEntry>`；`defs/const.go:101-136`：默认入口、Socket `unix-abstract:/tmp/frpp-v02-worker-<id>.sock`、默认 capnp 模板 |
| 发布为服务 | `biz/master/frp/client/proxy/create_worker_ingress_handler.go:14-36`、`services/dao/frp_client_versions.go:40-88`（附带 Worker Socket 快照）、`models/frp_client_proxy.go:69-115`、`biz/agent/prepare_frp_client_config.go:68-81` |
| 运行时上报 | `biz/agent/rpc_report_runtime.go:101-125`；Master `services/master/report_worker_runtime_rpc_handler.go`、`services/workerd/runtime_cache.go` |
| 安装 workerd | `services/workerd/workers_manager.go:237-291`（仅 Linux amd64/arm64）；`EVENT_INSTALL_WORKERD`（`biz/agent/dispatch_master_message_rpc_handler.go:46-48`）；Windows 执行器未实现（`services/workerd/exec_manager_windows.go:15-39`） |

**关系与生命周期**

- `Worker M—N Agent`（`worker_agents`）；`Worker 1—N FRPClientProxy`（同一 Worker 在同一连接器/节点最多一个入口，`services/dao/worker_ingress.go:34-46,87-111`）；发布后数据面 = 网关 → 连接器 → 节点抽象 Unix Socket → `workerd`。
- 生命周期：创建（选节点）→ 下发 → 写文件/启动 workerd → 上报 → 发布服务 → 更新代码/重新部署仅重启该 Worker 的 workerd（`workers_manager.go:138-155`）。

#### 8. 连接器（Connector = FRPClient / frpc）

**业务含义**

- 连接器是运行在节点上的 frpc 实例，主动连向一个网关，承载多条服务（proxies），也可携带访问者（visitors）。可由服务自动创建/复用，也可手动创建（含外部运行）。

**代码对应**

| 层面 | 代码证据 |
| --- | --- |
| 模型/表 | `models/frp_client.go:17-38`：`frp_clients` 表（`FRPClientID, Name, TenantID, OwnerUserID, AgentID, FRPServerID, CreatedByService, ConfigMode, RawConfig, CommonConfig, ConfigFormat, DesiredState, Version`） |
| PB/API | `idl/types_frp.proto:25-41`；API `/api/v2/frp/client/*`（`configure_router.go:61-84`） |
| 自动连接器 | `services/dao/frp_service.go:119-192`：`selectServiceClient` 复用/创建 `created_by_service=true` 的结构化连接器；配置由 `frpconfig.BindClientServerWithToken` 生成 |
| 连接网关 | `biz/master/frp/client/select_frp_client_server.go`；`services/frpconfig/client_server.go:32-104`（连接地址/认证；共享网关为普通用户连接器生成 `c_<clientID>` 用户名与随机 token，17-24,71-99） |
| 运行实现 | `services/frpc/frpc_service.go:27-46` 使用上游 `frp/client.NewService`；`services/frpc/manager.go`；Agent 拉取/应用 `biz/agent/rpc_pull_config.go:173-206`、`biz/agent/apply_frp_client.go:18-125`；增量更新 `frpc_service.go:80-145` |
| 配置拼接 | Master 组装 `FRPClientInfo`（`biz/master/frp/client/build_frp_client_config_handler.go:71-102`）；节点渲染/校验（`biz/agent/prepare_frp_client_config.go:20-87`） |
| 共享网关授权 | `services/dao/frp_service.go:638-675`；`biz/master/frp/server/load_frp_server_auth.go:17-40`；`services/frps/auth.go:117-137` |
| 前端 | 经典 `/frp/clients` 与访问者编辑器（`www/src/components/app-sidebar.tsx:130-134`、`www/src/router.tsx:301-309`、`www/src/components/frp/frp-client-visitors.tsx`） |

**关系与生命周期**

- `FRPClient N—1 Agent`（可空表示外部连接器）；`FRPClient N—1 FRPServer`（可空）；`FRPClient 1—N FRPClientProxy`；`FRPClient 1—N FRPClientVisitor`；是 Worker 服务入口的载体。
- `FRPClient` 与 `FRPServer` 是接入方/被接入方的 N:1 关系；`FRPClientProxy` 与 `FRPClientVisitor` 是连接器内部成员。
- 生命周期：创建 → 版本 1 → 成员/配置变更 CAS 递增版本 → Agent 拉取应用 → 删除时网关仍有连接器绑定会返回 `HAS_DEPENDENTS`（`services/dao/frp_server.go:36,184-205`）；无成员时自动连接器回收（`frp_service.go:529-549`）。

**节点/网关/连接器/Worker 对比**

| 术语 | 本质 | 代码载体 | 运行位置 |
| --- | --- | --- | --- |
| 节点 | 被管理的机器/Agent | `agents` | 整机进程 |
| 网关 | frps，入口 | `frp_servers` | Agent 进程内的 frps 实例（或外部 frps） |
| 连接器 | frpc，主动连网关 | `frp_clients` | Agent 进程内的 frpc 实例 |
| Worker | JavaScript 函数 | `workers` | Agent 的 `workerd` 子进程 |

#### 9. 总关系图

```mermaid
flowchart LR
  U["用户 / 租户"] --> A["Agent（节点）"]
  U --> G["FRPServer（网关 frps）"]
  U --> C["FRPClient（连接器 frpc）"]
  U --> N["Network（组网）"]
  U --> W["Worker"]
  U --> D["UserDomain（域名）"]

  A -- "1:N 运行" --> G
  A -- "1:N 运行" --> C
  A -- "1:N 托管接口" --> WG["WireGuard（组网接口）"]
  A -- "M:N 部署 worker_agents" --> W

  G -- "1:N 被连接器接入" --> C
  C -- "1:N 包含" --> P["FRPClientProxy（服务）"]
  C -- "1:N 包含" --> V["FRPClientVisitor（访问者）"]

  P -- "N:1 属于" --> C
  P -- "0/1 绑定 worker_id" --> W
  P -- "0/1 被域名绑定 bound_proxy_id" --> D
  D -- "0/1 指向" --> P

  N -- "1:N 成员" --> WG
  N -- "1:N 有向边" --> L["WireGuardLink（连接）"]
  WG -- "1:N 声明接入地址" --> E["Endpoint（接入地址）"]
  WG -- "From / To 1:N" --> L
  L -- "0/1 指定 ToEndpoint" --> E
  WG -- "external 的 AccessPointWGID" --> WG
```

#### 10. 典型业务链路

**链路 A：用户控制台发布网站（隧道/服务/域名/网关/连接器/节点）**

1. 「软件下载」登记本地设备 → Master 在 `agents` 创建 Agent（`biz/master/console/devices_handler.go:73-92`）；目标机器用 `agent_id/secret` 启动 `frp-panel agent` 接入。
2. 管理员在网关（FRPServer）开启公开共享：绑定 Agent、开启 `PlatformAuth`，配置协议与端口范围（`models/frp_server.go:56-101`）。
3. 用户创建隧道：选择中转节点（共享网关所在节点）、本地设备、协议、内网目标；HTTP/HTTPS 需已验证域名。Master 在同一事务中选中/创建 `FRPClient`（连接器）、创建 `FRPClientProxy`（服务，`console_managed=true`），HTTP/HTTPS 绑定域名 `bound_proxy_id`（`biz/master/console/tunnels_handler.go:228-357`）。
4. Master 提交后通知 Agent（`NotifyFRPServiceChanges` → `NotifyFRPClientChanged`）；Agent 启动/更新内嵌 frpc 的 proxy；frps 依据平台认证授权允许该连接器创建服务。
5. 公网请求进入网关监听端口/HTTP Host → FRP 隧道 → 目标节点上的连接器 → 本地内网目标；状态经 Agent 上报后在隧道/服务页显示。

**链路 B：WireGuard 组网**

1. 创建 Network（CIDR、ACL、可选路由策略覆盖）。
2. 在节点上创建托管 WireGuard 接口（自动分配虚拟 IP、生成密钥、选择用户态/内核）；公网可达节点添加 Endpoint（udp/ws/wss）。
3. 控制面由「显式 link + 在线且存在可用接入地址的推断边 + external 静态边」组成候选图，按延迟/带宽/握手/ACL 过滤并做对称最短路，计算每个节点发往直连 peer 的 `AllowedIPs`（可含其他节点经该 peer 转发的 `/32` 或宣告子网），实现多跳中继（`services/wg/routing_planner.go:25-37,500-736`）。
4. 配置下发 Agent 后建立加密通道；运行信息每 60 秒上报，Master 更新拓扑缓存并重规划、推送。
5. 可选：外部设备以标准 WireGuard 客户端配置连到接入点；节点可宣告内网子网并开启出口 NAT。

**链路 C：Worker 发布**

1. 创建 Worker 并选部署节点（`worker_agents` M:N）；Agent 拉取代码/模板，生成 `workerd.capnp` 与 `src/entry.js`，启动 `workerd serve --verbose` 并监听抽象 Unix Socket。
2. 发布服务：创建带 `worker_id` 的 `FRPClientProxy`；后端把 proxy 后端改写为 `unixDomainSocket`（指向 `@/tmp/frpp-v02-worker-<id>.sock`）并设置负载均衡组（`models/frp_client_proxy.go:69-115`、`services/dao/worker_ingress.go:87-111`）。
3. 由节点连接器接入所选网关；流量：网关 → 连接器 → workerd。

#### 11. 界面命名与后端/数据库命名对照

| 界面/菜单文案 | 出现位置 | 实际实体/表 | 后端入口/类型 | 说明 |
| --- | --- | --- | --- | --- |
| 隧道（创建/管理隧道） | 用户控制台 `/console/tunnels*` | `frp_client_proxies`（`console_managed=true`）+ `frp_clients` 投影 | `/api/v2/console/tunnels/*`；`ConsoleTunnelItem` | 无 tunnels 表；`node_id`=FRPServerID，`device_id`=AgentID |
| 隧道管理 | 管理后台 `/admin/tunnels` | 同上，仅 console_managed proxy | `/api/v2/admin/tunnels/*` | 复用 `console.ProjectConsoleTunnel` |
| 服务 | 经典 `/services` | `frp_client_proxies`（结构化连接器上的 proxy） | `/api/v2/frp/client/proxy/*`；`FRPClientProxyInfo` | 含控制台隧道、Worker 入口、停用服务；原文配置连接器除外 |
| 访问者 | 节点/连接器详情 | `frp_client_visitors` | `/api/v2/frp/client/visitor/*`；`FRPClientVisitorInfo` | 私有入口（STCP/XTCP/SUDP） |
| 节点 | 经典 `/agents`、管理后台 `/admin/nodes` | `agents`（Agent） | `/api/v2/agent/*`、`/api/v2/admin/nodes/*`；`AgentInfo` | 管理后台含 `node_code/region/remark/maintenance` |
| 中转节点/公共节点 | 用户控制台 `/console/nodes` 与创建隧道 | 拥有 FRPServer 的 Agent（public-nodes 投影） | `/api/v2/platform/public-nodes`；`PublicNodeItem` | 返回 Agent 投影；但 `ConsoleTunnelItem.node_id` 是 FRPServerID |
| 本地设备 | 用户控制台「软件下载」 | `agents`（用户自建） | `/api/v2/console/devices/*`；`ConsoleDeviceItem` | 注册设备实际创建 Agent 身份 |
| 网关/公网入口 | 经典 `/frp/servers` | `frp_servers`（FRPServer） | `/api/v2/frp/server/*`；`FRPServerInfo` | 可绑定 Agent 或外部 frps |
| 连接器 | 经典 `/frp/clients` | `frp_clients`（FRPClient） | `/api/v2/frp/client/*`；`FRPClientInfo` | 可手动创建或由服务自动创建/复用 |
| 组网 | 经典 `/wireguard` | `networks` + `wireguards` + `endpoints` + `wireguard_links` | `/api/v2/wg/*`；`Network/WireGuardConfig/Endpoint/WireGuardLink` | 路由事件在统计库 `wg_route_events` |
| 组网接口/接入地址/连接 | 组网详情页 | `wireguards` / `endpoints` / `wireguard_links` | 同上 | 连接是有向记录，通常成对创建 |
| 域名管理 | `/console/domains`、`/admin/domains` | `user_domains`（UserDomain） | `/api/v2/console/domains/*`、`/api/v2/admin/domains/*` | 网关 `subdomain`、proxy `customDomains` 属 FRP 配置 |
| Worker | 经典 `/workers` | `workers` + `worker_agents` | `/api/v2/worker/*`；`Worker` | 多节点部署；发布后生成带 `worker_id` 的服务 |
| 调试/终端/日志/dial | `/debug`、CLI | 非业务表：控制流事件 + PTY/日志/Tunnel gRPC 流 | `EVENT_START_PTY_CONNECT`、`PushAgentStreamLog`、`Master.Tunnel` | 运维通道 |

### 二、项目整体架构

#### 2.1 定位与核心功能

- `frp-panel v0.2` 在一个 Web 控制台管理多台设备的网络与边缘能力，一个二进制包含 Master 与 Agent 子命令（`README_zh.md:1-3,16-27`）。
- 核心能力：**frp 内网穿透**（网关/连接器/服务/访问者）、**WireGuard 组网**（虚拟网络/多跳中继/子网路由/ACL/外部设备）、**边缘 Worker**（workerd 函数与服务发布）、**统一节点运维**（注册/心跳/配置下发、远程日志、PTY、dial、OTA 升级、指标与 GeoIP）。

#### 2.2 技术栈

| 层 | 技术/依赖（证据） |
| --- | --- |
| 后端语言 | Go 1.27（`go.mod:3`） |
| Web/API | Gin（`go.mod:17`、`biz/master/configure_router.go:26-30`）；HTTP 与 gRPC 按 HTTP/2 + `application/grpc` 分流（`services/mux/mux_service.go:61-72`） |
| RPC/协议 | gRPC + protobuf（`go.mod:58-59`）；WebSocket gRPC `/api/v2/wsgrpc`（`cmd/frpp/shared/master.go:57`、`defs/const.go:58`）；HTTP 默认 protobuf 并兼容 JSON（`common/response.go:16-107`） |
| 数据库 | GORM + SQLite（`glebarez/sqlite`）/ MySQL / PostgreSQL（`go.mod:18-20,61-64`）；核心库与统计库拆分（`models/db.go:28-40,43-72`、`cmd/frpp/shared/providers.go:173-222`） |
| 认证/权限 | JWT（`go.mod:21`）、Casbin + GORM adapter（`go.mod:8-9`）、管理后台角色/菜单/按钮权限表 |
| FRP 内核 | `github.com/fatedier/frp v0.65.0`（`go.mod:14`）；服务端使用本地副本 `internal/frpserver`（`internal/frpserver/README.md:1-7`），客户端使用上游 `frp/client`（`services/frpc/frpc_service.go:38`） |
| WireGuard | 用户态 `wireguard-go` + `wgctrl` + `netlink` + gVisor + WS 传输（`go.mod:50,56-57,65`；`services/wg/*`） |
| Worker | 外部 `workerd` 二进制，`workerd serve --verbose`（`services/workerd/exec_manager.go:31-35`、`defs/const.go:114-136`） |
| 其他依赖 | `fx`、`cobra`、`quic-go`、`yamux`、`gorilla/websocket`、`prometheus/client_golang`、`gopsutil`、GeoIP（maxminddb）、`req`、邮件发送器（`go.mod`） |
| 前端 | React 19.2 + TS 6 + Vite 8 + Tailwind 4（`www/package.json:17-75`）；Base UI/shadcn、React Router 8、TanStack Query 5、nanostores、react-i18next（4 语言）、protobuf-ts、xyflow、Monaco、xterm、d3-force/geo、flexlayout-react、qrcode.react |

#### 2.3 目录与入口职责

```text
cmd/frpp/                     # 主二进制入口（master/agent/join/dial/upgrade/install）
cmd/frpp/shared/              # fx 模块、启动、配置、加入、系统服务
cmd/frppc/                    # 纯客户端构建入口
conf/                         # 环境变量配置、JWT/监听/证书 helper、数据库解析
defs/                         # 常量、错误码、RBAC/管理权限目录、类型定义
idl/                          # protobuf：api_*/rpc_master/types_*/common.proto
pb/                           # protoc 生成的 Go protobuf/gRPC 代码
models/                       # GORM 模型/表迁移、角色菜单种子
services/                     # app/dao/master/agentrpc/rpc/frps/frpc/frpconfig/wg/workerd/mux/rbac/...
biz/master/                   # HTTP API handlers（agent/frp/wg/worker/console/admin/auth/user/platform）
biz/agent/                    # Agent 侧 RPC handler（同步/应用/上报/PTY/日志/dial）
biz/common/                   # PTY、日志流、tunnel dial 共用实现
internal/frpserver/           # frp v0.65.0 server 本地副本
middleware/                   # JWT、AuthCtx、RBAC、AdminPermission、TraceID
common/                       # protobuf 请求/响应包装、双协议错误响应
utils/                        # JWT/证书/网络/配置加载/PTY/logger 等
www/                          # React 前端源码；embed.go 嵌入 www/out
docs/                         # v2 文档
Dockerfile / Dockerfile.standalone / build.sh / codegen.sh
```

- Master：`cmd/frpp/main.go` → `cmd/frpp/shared/cmd.go:186-221` → `fx` 装配（`providers.go`、`modules.go`）→ `runMaster`（`master.go:43-85`）。
- Agent：`cmd/frpp/shared/agent_cmd.go:12-32` → `runAgent`（`cmd/frpp/shared/agent.go:55-131`）。
- HTTP 路由：`biz/master/configure_router.go:33-245`；静态资源：`www/embed.go:5-8` + `biz/master/static.go:34-52`。

#### 2.4 运行时拓扑

```mermaid
flowchart TB
  Browser["浏览器（React SPA）"] -->|HTTP 9881 / WebSocket| MasterHTTP["Master HTTP 服务 :9881<br/>Gin API + 静态前端 + /api/v2/wsgrpc"]
  Browser -.->|可选 HTTPS 反向代理| MasterHTTP
  MasterHTTP --> MasterCore["Master 进程<br/>JWT/AuthCtx/RBAC/AdminPermission<br/>DAO + 核心库/统计库<br/>运行时缓存 + ControlConnections"]
  MasterGRPC["Master gRPC 服务 :9882<br/>TLS 自签证书"] --> MasterCore

  subgraph AgentProc["Agent 节点进程（可多台）"]
    AgentCore["Agent 控制端<br/>Connect 控制流 + 心跳 + 同步循环"]
    FRPS["内嵌 FRPS（网关）实例"]
    FRPC["内嵌 FRPC（连接器）实例"]
    WG["WireGuard 接口<br/>用户态 or 内核"]
    WORKERD["workerd 子进程（N 个）"]
  end

  AgentCore -->|gRPC 9882 或 wss 9881/api/v2/wsgrpc| MasterGRPC
  AgentCore --> FRPS
  AgentCore --> FRPC
  AgentCore --> WG
  AgentCore --> WORKERD
  FRPC -->|unixDomainSocket 插件| WORKERD
  FRPC -->|FRP 隧道连接（TCP/KCP/QUIC/WS/WSS）| FRPS

  Internet["公网用户/客户端"] -->|网关监听端口 / Host| FRPS
  FRPS -->|经 FRP 隧道转发| FRPC
  FRPC -->|TCP/UDP/HTTP 等| Target["内网目标服务"]
  WGPeer["其他节点 / 原生 WireGuard 设备"] <-->|UDP 或 WS 加密包| WG
  WG -->|子网出口/NAT| LAN["节点所在局域网"]
```

- **Master 端口**：默认 API/UI 9881、RPC 9882（`conf/settings.go:64-73`）；同端口时共用 mux（`conf/helper.go:109-135`），否则 9882 提供 TLS gRPC（`cmd/frpp/shared/providers.go:302-333`）。
- **Agent** 主动连接 Master（原生 gRPC 或 WebSocket gRPC），无需开放控制端口；只有网关数据面、WireGuard 监听端口、业务目标端口按需开放。
- **控制面**：Master（DB/API/gRPC/鉴权/版本/缓存/拓扑/DNS 检查）与 AgentController（拉取/应用/回滚/上报）；**数据面**：内嵌 frps/frpc、WireGuard、workerd。Master 不转发业务数据，仅 `dial`/PTY/日志运维通道例外。
- **服务发现**：无注册中心；Agent ID/Secret 即身份；Master 内存 `ControlConnections` 维护 `agentID -> Connector(stream, sessionID, online, lastSeen)`（`defs/types_rpc.go`、`services/rpc/client.go`）；运行时报告带 sessionId + sequence 防止旧会话覆盖（`services/frpc/runtime_cache.go:38-63`）。
- **同步/心跳**：Agent 每 10 秒 Ping，30 秒超时（`services/agentrpc/rpc_handler.go:27-28,303-334`）；每 30 秒拉版本清单（`defs/const.go:67`、`cmd/frpp/shared/agent.go:92-94`）；FRP/Worker 每 30 秒上报、WireGuard 每 60 秒上报（`defs/types_frp.go:32-33`、`defs/const.go:69`）。

#### 2.5 核心数据模型

核心库迁移表见 `models/db.go:43-66`：

| 表名 | 模型/关键字段 | 关系 |
| --- | --- | --- |
| `agents` | `Agent`：AgentID, Name, TenantID, OwnerUserID, Secret, DesiredState, Version, Ephemeral, LastSeenAt, NodeCode, Region, Remark, Maintenance | 1:N 网关/连接器/组网接口/Endpoint；M:N Worker |
| `frp_servers` | `FRPServer`：FRPServerID, AgentID, ConnectURLs, AccessHosts, PlatformAuth, ConfigMode, RawConfig/ServerConfig, DesiredState, Version, Sharing | N:1 Agent（可空）；1:N FRPClient |
| `frp_clients` | `FRPClient`：FRPClientID, AgentID, FRPServerID, CreatedByService, ConfigMode, CommonConfig/RawConfig, DesiredState, Version | N:1 Agent/网关（可空）；1:N Proxies/Visitors |
| `frp_client_proxies` | `FRPClientProxy`：ProxyID, ClientID, WorkerID, Name, ProxyType, TypedConfig/RawConfig, Stopped, PublicURL, ConsoleManaged, ConsoleIdempotencyKey | N:1 连接器；0/1 Worker；0/1 域名绑定 |
| `frp_client_visitors` | `FRPClientVisitor`：VisitorID, ClientID, Name, VisitorType, TypedConfig | N:1 连接器 |
| `workers` + `worker_agents` | `Worker`：ID, Name, UserId, TenantId, Socket, CodeEntry, Code, ConfigTemplate, Version | Worker M:N Agent；1:N 服务入口 |
| `user_domains` | `UserDomain`：DomainID, TenantID, OwnerUserID, Hostname, VerifyStatus, TxtToken/TxtExpiresAt, VerifiedAt, BoundProxyID, LastCheckStatus/At/Error | N:1 用户；0/1 绑定 proxy |
| `networks` | `Network`：ID, UUID, Name, UserId, TenantId, CIDR, ACL, RoutingPolicyOverride | 1:N WireGuard/Link |
| `wireguards` | `WireGuard`：ID, UUID, Name, LocalAddress, ListenPort/WsListenPort, DnsServers, AgentID, NetworkID, Tags, BackendType, MemberKind, PublicKey, AccessPointWGID, AdvertisedRoutes, UseGvisorNet 等 | N:1 Network/Agent；1:N Endpoint |
| `endpoints` | `Endpoint`：ID, UUID, Host, Port, Uri, Type, WireGuardID, AgentID | N:1 WireGuard/Agent |
| `wireguard_links` | `WireGuardLink`：ID, UUID, NetworkID, From/ToWireGuardID, ToEndpointID, 带宽/延迟, Active, DialMode | 有向连接；N:1 Network/WireGuard；0/1 Endpoint |
| `users` | `UserEntity`：UserID, UserName, Password, Email, Status, Role, RoleKey, TenantID, Token, LastLoginAt, LoginFailedCount, LockedUntil | 1:N 资源 |
| `user_groups` + `user_group_memberships` | `UserGroup` | 用户组（M:N users） |
| `roles` / `menus` / `role_menu_permissions` / `role_button_permissions` | 6 个系统角色；`menus(type,code)` 唯一；7 目录 + 33 菜单 + 36 按钮 | 管理后台权限 |
| `user_password_histories` | 最近密码哈希 | 重置/修改密码重复校验 |
| `system_settings` | key/value JSON（SMTP、通用/安全、JWT 密钥、权限版本等，`models/system_setting.go:8-44`） | 运行时配置持久化 |
| `certs` | Master RPC 自签证书 | 供 Agent 拉取 |
| `email_verification_codes` | 邮箱、CodeHash、过期/尝试/发送时间 | 邮箱验证码/限频 |
| `casbin_rule` | Casbin 策略（GORM adapter 自动建表） | 当前仅初始化/测试使用 |

统计库表（`models/db.go:68-72`）：`frp_traffic`（`models/frp_traffic.go:5-21`，按网关/进程/代理/类型/日汇总，带 `OwnerUserID/UsageUserID`；默认 `master-log.db`）与 `wg_route_events`（`models/wg_route_event.go:20-30`）。

```mermaid
erDiagram
  USERS ||--o{ AGENTS : owns
  USERS ||--o{ FRP_SERVERS : owns
  USERS ||--o{ FRP_CLIENTS : owns
  USERS ||--o{ USER_DOMAINS : owns
  USERS ||--o{ NETWORKS : owns
  USERS ||--o{ WORKERS : owns
  USERS }o--o{ USER_GROUPS : "user_group_memberships"

  AGENTS ||--o{ FRP_SERVERS : "runs, agent_id"
  AGENTS ||--o{ FRP_CLIENTS : "runs, agent_id"
  AGENTS ||--o{ WIREGUARDS : "managed member"
  AGENTS ||--o{ ENDPOINTS : "advertises"
  AGENTS }o--o{ WORKERS : "worker_agents"

  FRP_SERVERS ||--o{ FRP_CLIENTS : "connected by, frp_server_id"
  FRP_CLIENTS ||--o{ FRP_CLIENT_PROXIES : contains
  FRP_CLIENTS ||--o{ FRP_CLIENT_VISITORS : contains
  WORKERS ||--o{ FRP_CLIENT_PROXIES : "ingress worker_id"
  USER_DOMAINS ||--o| FRP_CLIENT_PROXIES : "bound_proxy_id"

  NETWORKS ||--o{ WIREGUARDS : contains
  NETWORKS ||--o{ WIREGUARD_LINKS : has
  WIREGUARDS ||--o{ ENDPOINTS : "advertises"
  WIREGUARDS ||--o{ WIREGUARD_LINKS : "from/to"
  ENDPOINTS ||--o{ WIREGUARD_LINKS : "to_endpoint"
  WIREGUARDS ||--o| WIREGUARDS : "external -> access_point"

  ROLES ||--o{ ROLE_MENU_PERMISSIONS : grants
  ROLES ||--o{ ROLE_BUTTON_PERMISSIONS : grants
  MENUS ||--o{ MENUS : "parent_code"
```

#### 2.6 接口与协议

- **HTTP API**：公共认证接口在 `configure_router.go:34-43`；需登录接口经过 `JWTAuth + AuthCtx + RBAC`（45 行），覆盖 `/api/v2/agent/*`、`/frp/client/*`、`/frp/server/*`、`/worker/*`、`/wg/*`、`/user/*`、`/admin/*`（另有 `AdminPermission`）、`/console/{devices,tunnels,domains}/*`、`/platform/*`。双协议响应见 `common/response.go:16-107`、`services/app/helper.go:17-87`；错误码到 HTTP 状态映射见 `common/response.go:61-78`。
- **Agent RPC**：`Master` 服务包含 `Connect` 双向控制流、版本清单/拉配置、运行时上报、流量/指标上报与 `PushAgentStreamLog / PTYConnect / Tunnel` 流（`idl/rpc_master.proto:315-333`）；事件枚举见 `rpc_master.proto:10-38`。传输支持原生 gRPC（9882 TLS）或 WebSocket gRPC（`/api/v2/wsgrpc`，`conf/helper.go:152-195`、`cmd/frpp/shared/master.go:57`）。所有消息带 Kind/RequestId/SessionId，错误用 protobuf `ControlError`（`services/app/helper.go:89-120`、`services/rpc/client.go:213-286`）。
- **账户认证**：用户名/邮箱 + 密码（bcrypt），失败锁定（默认 5 次/15 分钟）、管理员可选邮箱 2FA（`biz/master/auth/login_user_handler.go:22-132`）；JWT 支持 query/Cookie/Bearer，自动续签（`middleware/jwt.go:37-173`）；`remember` 决定会话/持久 Cookie（`login_user_handler.go:120-126`）；密钥轮换与 `kv` claim 校验（`middleware/jwt.go:19-34`、`biz/master/admin/settings_handler.go:312-334`）。
- **RBAC/管理权限**：`middleware.RBAC` 依据 JWT `permissions` 正则匹配，并拦截非管理员访问 `/api/v2/frp/server/`、`/worker/`、`/wg/`（`middleware/rbac.go:15-19,31-87`）；登录会话 JWT 携带 `AllPermission`（`*/*`，`biz/master/auth/login_user_handler.go:111-115`、`conf/helper.go:58-63`）；限制型 Token 由 `/api/v2/user/sign-token` 签发，普通用户禁止签发 `*` 或受限 Ops 路径（`biz/master/user/sign_token_handler.go:19-62`）。管理后台 6 角色、33 菜单/36 按钮权限种子在 `defs/admin_permissions.go`、`models/admin_seed.go`；`AdminPermission` 对 `/api/v2/admin/*` 逐请求实时读库校验（`middleware/admin_permission.go:47-136`），`/user/get` 返回权限与 `permission_version`（`biz/master/user/get_user_info_handler.go:13-47`）。
- **多租户/属主**：`TenantID + OwnerUserID` 作用域（`services/dao/owner_scope.go:8-22`）；`users.user_name/email` 全局唯一（`models/user.go:35-37`）。
- **Agent 认证**：`AgentBase{agent_id, secret}` 校验（`biz/master/agent/validate_request.go:17-35`）；Join Token 是仅含 `POST /api/v2/agent/create` 权限的短时 JWT（`www/src/components/agent/agent-join-dialog.tsx:101-109`）；RPC TLS 根证书由 Agent 用 Secret 通过 `/api/v2/agent/cert` 领取。
- **Casbin 现状**：`services/rbac` 初始化 Casbin + GORM Adapter 并提供权限 API（`services/rbac/init.go`、`perm_manager.go`），但 HTTP 中间件尚未调用 `Enforce/CheckPermission`。

#### 2.7 前端架构

- **构建**：Vite 8 + React 19 + TS 6；`pnpm build` 输出 `www/out`，Go 通过 `//go:embed all:out` 嵌入（`www/embed.go:5-8`、`www/package.json:7-15`）；开发时 `pnpm dev` 9890 端口代理 `/api` 到 `VITE_MASTER_URL || http://127.0.0.1:9881`（`www/vite.config.ts:23-44`）。
- **入口/状态**：`www/src/main.tsx` 初始化外观与 i18n、创建 Router、`Providers` 包裹；`Providers` 创建 TanStack QueryClient 并恢复会话（`www/src/components/providers.tsx:19-84`）；`$session` nanostores atom（`www/src/lib/api/session.ts:1-43`）。
- **API 层**：`www/src/lib/api/request.ts:110-279` 统一 protobuf 请求/解码、Bearer/JWT、错误分类（401 清会话、403 无权限、404/409/业务错误码）；客户端在 `www/src/lib/api/{auth,user,admin,agent,console,platform,wireguard,worker}.ts` 与 `frp/*`；查询 hooks 在 `www/src/lib/query/*`。
- **协议生成**：`./codegen.sh` 用 `protoc` 生成 `pb/*.pb.go` 并通过 `pnpm generate:types` 生成 `www/src/lib/pb/*.ts`（protobuf-ts，`long_type_bigint`，`www/scripts/generate-types.mjs:1-31`）。
- **路由**（`www/src/router.tsx:227-364`）：认证 `/login`、`/register`（按 `register-status` 自动切换首次初始化/普通注册/关闭）、`/forgot-password`；用户控制台 `/console/{dashboard,tunnels*,domains,nodes,downloads}`；管理后台 `/admin/{overview,nodes,tunnels,domains,system/users,system/roles,system/menus,settings,ops/audit}`；经典运维 `/`、`/services*`、`/frp/servers*`、`/frp/clients*`、`/workers*`、`/wireguard*`、`/debug`、`/agents*`、`/settings/*`。守卫：`RequireUser`、`RequireAdmin`、`RequireAdminArea`（`router.tsx:187-225`）；默认首页 `authz.ts:13-15`。
- **UI**：`AppLayout` 与 `AdminLayout`（管理后台壳层：侧栏、顶栏、页脚/水印、主题、全局搜索）；实体关系图统一用 `RuntimeGraph`/`RuntimeFlow`（xyflow）与 `FRPResourceGraph`；前端规范详见 `www/AGENTS.md`；四语言 locale 由 `pnpm check:i18n` 校验。

#### 2.8 关键模块实现细节

**A. 节点接入、认证、心跳与离线**

1. 创建身份：用户控制台 `/console/devices/create`、管理后台 `/api/v2/admin/nodes/create` 或 Join Token `/api/v2/agent/create` 写入 `AgentID`（UUID）和 Secret（32 字节 hex）。
2. 目标机执行 `frp-panel join -j <token> --api-url ... --rpc-url ...`：`joinAgent` POST `/api/v2/agent/create`，将身份与地址原子写入 `agent.json`（`cmd/frpp/shared/agent_join.go:66-105`）；`frp-panel agent` 恢复身份（`cmd/frpp/shared/agent_config.go:19-79`）。
3. 建立 `Master.Connect` 流，首帧注册，Master 校验后登记 `Connector` 并回 `AgentRegistered`（`services/agentrpc/rpc_handler.go:126-155`、`services/master/connect_agent_rpc_handler.go:24-53`）。
4. 心跳：10 秒 Ping、30 秒超时，超时断开重连；在线 UI 判定：管理后台 90 秒（`biz/master/admin/nodes_handler.go:20-38`），用户控制台/公共节点约 2 分钟且优先控制连接在线（`tunnels_handler.go:113-129`、`get_public_nodes_handler.go:21-24`）。`PublicNodeItem.online` 只看 Agent 在线。
5. Agent 期望状态 `STOPPED` 会停止 frpc/frps/Worker/WireGuard，但保留控制连接（`biz/agent/rpc_pull_config.go:61-73`）；功能开关 `AGENT_FEATURES_ENABLE_*`（`conf/settings.go:32-36`）。

**B. 配置同步、版本收敛与回滚**

- AgentController 串行消费 `RequestSync`，先拉三类版本清单，再按需拉详情并应用（`biz/agent/rpc_pull_config.go:15-86,173-295`）。
- 每个受管对象带 `DesiredState + Version`；Agent 记录 `AttemptedVersion/AppliedVersion/ApplyError/RestoreError`，旧版本不覆盖新目标；网关/连接器应用失败恢复上一份配置（`apply_frp_client.go:31-62,109-125`、`apply_frp_server.go:26-108`）；FRPC 在 common config 不变时增量 `UpdateAllConfigurer`（`frpc_service.go:80-145`）。
- Agent 每 30 秒上报运行信息；Master 缓存校验 sessionId、sequence 且版本不回退（`services/frpc/runtime_cache.go:38-63` 等）；超过 3 个周期（90 秒）视为陈旧（`defs/types_frp.go:32-33`、`defs/types_worker.go:17`）。

**C. 网关/连接器的控制与数据面**

- frps/frpc 均为库形式内嵌在 Agent 进程内，由 Manager 管理实例与锁（`services/frps/manager.go`、`services/frpc/manager.go`）。
- 网关下发生成 `RawConfig`；`PlatformAuth` 时附带属主凭据摘要与共享连接器白名单（`biz/master/frp/server/load_frp_server_auth.go:17-40`、`services/dao/frp_service.go:638-675`）；frps 本地 HTTP plugin 在 Login/NewProxy 校验（`services/frps/auth.go:62-137`）；认证快照更新无需重启（`services/frps/frps_service.go:116-125`、`biz/agent/apply_frp_server.go:34-39`）。
- 连接器目标由 Master 用 common config + 每个未停用/选中 proxy 源 + visitors 构造（`build_frp_client_target`、`biz/master/frp/client/build_frp_client_config_handler.go:71-102`、`services/dao/frp_client_versions.go:40-88`）；节点侧渲染模板、校验身份、绑定 Worker Socket 后交给 `frpc.NewFRPClientService`（`biz/agent/prepare_frp_client_config.go:20-87`）。

**D. 域名绑定、DNS/TXT 与入口证书边界**

- `UserDomain` 只存主机名、TXT 校验 token/过期时间、验证状态、绑定 proxy、DNS 检查结果（`models/user_domain.go:21-36`）；无自动修改 DNS、无证书字段、无 ACME 逻辑。
- 验证：`VerifyTXT` 查 `_frp-verify.<hostname>`；失败记录原因（`biz/master/console/domains_handler.go:77-109`、`services/domainverifier/verifier.go:37-64`）。
- DNS 检查：根据已绑定 proxy → 连接器 → 网关 `access_hosts`，或按 nodeId 查网关 `access_hosts`，比较 CNAME/A/AAAA（`domains_handler.go:111-168`、`verifier.go:67-120`）。
- 绑定：HTTP/HTTPS 隧道创建事务内锁定域名行并校验/写入 `customDomains`、`public_url`、`bound_proxy_id`（`tunnels_handler.go:259-343`）。
- 证书：HTTPS TLS 透传，证书由内网 HTTPS 服务提供（`www/src/i18n/locales/zh-CN.json:1662`）；需要边缘终止 TLS 时使用服务插件或前置 Nginx/Caddy（`docs/v2/guides/services.md:73-83`）。

**E. Worker 部署与入口**

- Master 保存代码、入口、模板与 `worker_agents`；`FillWorkerValue` 生成 ID/默认代码/`entry.js`/模板/抽象 Unix Socket 地址（`services/workerd/helper.go:15-44`）。
- Agent 应用（`services/workerd/workers_manager.go:99-156`）：先生成配置（失败不覆盖旧代码）→ 写 `src/entry.js` → 停旧进程 → `workerd serve --verbose <capnp>` 启动并守护重启；更新/重部署仅影响自身。
- 发布：`worker_id` 入口唯一（`models/frp_client_proxy.go:20-24,32`）；`SetWorkerIngressConfig` 改为 `unixDomainSocket` 插件（`@socketName`）并设置负载均衡组（69-115、`models/worker.go:100-102`）；拉取目标时注入 `WorkerTarget` Socket 快照（`services/dao/frp_client_versions.go:54-81`）。
- 安装 workerd 仅 Linux amd64/arm64（`services/workerd/workers_manager.go:237-291`）；Windows 执行器为空实现（`services/workerd/exec_manager_windows.go:15-39`）。

**F. 组网实现细节**

- 对象：Network（CIDR/ACL/路由策略）、WireGuard（成员接口）、Endpoint（UDP/WS 接入地址）、WireGuardLink（有向连接与指标）、WGRouteEvent（路由翻转事件）。创建/更新接口时校验展示名、路由重叠、access point 资格；自动生成密钥并分配 IP（`biz/master/wg/create_wireguard_handler.go:21-160`、`services/dao/wireguard.go`、`biz/master/wg/external_device.go`）。
- 路由规划：节点能力决定可用 endpoint（`node_capability.go`）；候选图 = 显式 link + 在线节点推断边（ACL 判断）+ external 静态边（`routing_planner.go:500-624`）；剔除握手过旧（>300s）/未握手/不可达/非对称边（`642-715`）；对称权重无向图 + 每源 Dijkstra 求 AllowedIPs（Out∪In），支持多跳与子网路由（`725-736`）；边权含延迟限幅/分桶/log1p、反带宽、跳数、握手老化惩罚、钉边折扣与 180 秒冷却（`routing_planner_policy.go:11-57,80-104,108-180`、`route_state_cache.go`）；路由变化落库并防抖通知（`cmd/frpp/shared/providers.go:271-300`）。
- 诊断：`ExpectedPath` 算预期路径，再逐跳下发 `EVENT_WG_DIAGNOSE` 对比实测（`biz/master/wg/diagnose_network_handler.go:66-...`、`services/wg/expected_path.go:12-47`）。
- 子网/外部设备：`ValidateAdvertisedRoutes` 拒绝 IPv6/重叠 CIDR；Linux iptables 转发与 NAT；外部设备导出 `wg-quick` 配置并提示过期（`services/wg/advertised_routes.go:8-56`、`services/wg/firewall.go`、`biz/master/wg/get_external_device_conf_handler.go:48-137`）。

**G. 运维通道**

- 日志：Agent `StreamLogHookMgr` 收集/持久化历史日志，通过 `EVENT_START_STREAM_LOG` + `PushAgentStreamLog` 流推送，本地历史查询使用独立短连接。
- 远程 PTY：`EVENT_START_PTY_CONNECT` + `Master.PTYConnect` + `utils/pty`。
- 远程拨号：`GET /api/v2/agent/:agentID/tunnel/dial` → 校验归属/目标/Origin → 预留 session → `EVENT_START_TUNNEL_DIAL` → Agent 回连 `Master.Tunnel` → Master 与 WebSocket 桥接（`biz/master/tunnel/dial_tunnel_handler.go:65-181`）。
- OTA 升级：`biz/common/upgrade` 下载替换二进制、支持系统服务重启与 `EVENT_UPGRADE_FRPP` 下发；同时支持控制台触发安装 workerd。

#### 2.9 关键业务流程时序

**流程 1：用户控制台创建隧道并上线**

```mermaid
sequenceDiagram
  participant B as 浏览器
  participant M as Master HTTP
  participant DB as 数据库
  participant AC as AgentController
  participant A as Agent进程
  participant F as 内嵌 frpc
  participant G as 内嵌 frps 网关

  B->>M: POST /api/v2/console/tunnels/create
  M->>DB: 校验共享网关/协议/域名，事务内选或建 FRPClient，创建 FRPClientProxy(console_managed=true)，可选绑定 domain
  DB-->>M: 提交成功
  M->>A: 通过控制流发 EVENT_FRPCLIENT_CHANGED（尽力通知）
  M-->>B: 返回 ConsoleTunnelItem（状态先为 waitingDevice/syncing）
  A->>AC: 触发 RequestSync
  AC->>M: ListFRPClientVersions / ListFRPServerVersions / ListWorkerVersions
  AC->>M: PullFRPClientConfig(frp_client_id)
  M-->>AC: FRPClientInfo + proxy 源 + visitor
  AC->>A: ApplyFRPClient：渲染模板、校验、启动或增量更新
  A->>F: frpc.NewService + Run / UpdateAllConfigurer
  F->>G: 使用平台认证用户/token 接入网关，按白名单创建 proxy
  A->>M: ReportFRPClientRuntime(sessionId, sequence, appliedVersion, proxies)
  M->>M: 校验会话与序号并缓存运行报告
  B->>M: 轮询 /console/tunnels/list 或详情
  M-->>B: 根据运行版本与在线状态投影 running / syncing / nodeOffline / failed / stopped
```

**流程 2：WireGuard 组网配置下发与路由收敛**

```mermaid
sequenceDiagram
  participant B as 浏览器
  participant M as Master
  participant P as 路由规划器/拓扑缓存
  participant A as Agent进程
  participant W as WireGuard 接口

  B->>M: 创建 Network / WireGuard 接口 / Endpoint / Link
  M->>M: 持久化配置，校验 CIDR/路由重叠/接入点
  M->>P: PlanAllowedIPsWithState(全网络 peers+links+ACL+策略)
  P->>P: 构建候选图，过滤握手/对称/ACL，Dijkstra 计算 AllowedIPs
  P-->>M: 每节点 PeerConfigs + Adjs
  M->>A: 通知 EVENT_PULL_WIREGUARD_CONFIG / CREATE / UPDATE
  A->>M: ListAgentWireGuards（带 AgentBase 认证）
  M-->>A: WireGuardConfig（含 Peers、AllowedIPs、Endpoint、Adjs）
  A->>W: Create/Patch 接口与 Peer，启动 UDP/WS 监听
  W->>P: 每 60 秒上报握手/流量/延迟/中继能力
  P->>M: 更新拓扑缓存；若图或计划变化则重新规划
  M->>A: 路由变化防抖通知拉取新配置
  Note over W: 数据面：节点间 UDP/WS 加密包直达，或经中继节点多跳转发
```

**流程 3：Worker 部署与发布服务**

```mermaid
sequenceDiagram
  participant B as 浏览器
  participant M as Master
  participant A as Agent进程
  participant WD as workerd子进程
  participant F as 内嵌 frpc
  participant G as 内嵌 frps 网关

  B->>M: 创建 Worker（worker + agent_ids M:N）
  M->>A: 通知 WORKER_CHANGED
  A->>M: PullWorkerConfig(worker_id)
  M-->>A: Worker（代码/入口/模板/Socket）
  A->>WD: 生成 workerd.capnp + src/entry.js，启动 workerd serve
  WD-->>A: 监听 unix-abstract:/tmp/frpp-v02-worker-<id>.sock
  A->>M: ReportWorkerRuntime(appliedVersion, running)
  B->>M: 发布服务（POST proxy/create 或 worker/ingress/create）
  M->>M: 创建 FRPClientProxy(worker_id)，改写为 unixDomainSocket 插件并绑定 LB 组
  M->>A: 通知 FRPCLIENT_CHANGED
  A->>M: PullFRPClientConfig
  M-->>A: 含 Worker Socket 快照的 FRPClientInfo
  A->>F: 应用 proxy（后端指向抽象 Unix Socket）
  Note over G,F,WD: 公网流量：网关 -> 连接器 frpc -> 本机抽象 Unix Socket -> workerd
```

**域名与访问（补充）**：添加域名 → TXT `_frp-verify.<hostname>` 验证 → DNS CNAME/A 检查 → 创建 HTTP/HTTPS 隧道时事务内绑定 `bound_proxy_id` → 域名解析到网关 `access_hosts` → 浏览器访问域名，网关按 vhost Host 路由；HTTPS 透传到内网 HTTPS 目标（平台不托管证书）。删除隧道解绑域名，删除域名前必须先解绑。

#### 2.10 部署方式

**本地/二进制构建**

```bash
pnpm --dir www install --frozen-lockfile
pnpm --dir www build          # 产出 www/out，Go 编译时嵌入
go build -o frp-panel ./cmd/frpp
# 或跨平台脚本（先 pnpm build，再 CGO_ENABLED=0 交叉编译到 dist/）
./build.sh --platform linux --arch amd64
```

- `build.sh:65-75,121-123` 定义 ldflags 与前端构建/Go 交叉编译；`www/embed.go:5-8` 嵌入 `www/out`，因此必须先构建前端再编译 Go。`./codegen.sh` 重新生成 Go/TS 协议代码（需 `protoc` 及插件）。

**Docker**

- `Dockerfile:1-26`（预编译二进制）：基础 `alpine` + `curl bash sqlite`；`TZ=Asia/Shanghai`；复制 `./frp-panel-${ARCH}` 与 `./etc`；链接 `/etc/localtime` 与 CA 证书；暴露 9881/9882；默认 `DB_DSN=/data/frpp-v02/master.db?...`；入口 `/app/frp-panel`，默认 `master`。需要仓库根存在 `frp-panel-amd64` 与 `etc/`（当前工作区为未跟踪文件）。
- `Dockerfile.standalone:1-36`：三阶段（Node 24 构建前端 → Go 1.27 `build.sh --skip-frontend --current` → Alpine 运行）。
- 当前本地 `docker-compose.yml`（未跟踪）：镜像 `frp-store:local`，容器 `frp-store`，端口 9881/9882，环境变量 `APP_GLOBAL_SECRET`、`APP_ENABLE_REGISTER=true`、`MASTER_API_HOST=localhost`、`MASTER_RPC_HOST=127.0.0.1`、`CLIENT_API_URL/RPC_URL`，卷 `./data:/data`。注意 `CLIENT_*` 无对应配置字段（`conf/settings.go:20-92`），`MASTER_RPC_HOST=127.0.0.1` 仅适合本机验证。

**环境变量与端口**

- 配置优先级（高→低）：显式命令行参数 > 进程环境变量 > 当前目录 `.env` > `/etc/frpp-v02/.env` > 默认值；`--env-file` 只加载指定文件（`docs/v2/getting-started/install.md:68-72`、`conf/settings.go:103-127`）。
- Master：`MASTER_API_PORT`(9881)、`MASTER_API_HOST/SCHEME`、`MASTER_RPC_PORT`(9882)、`MASTER_RPC_HOST`(默认 127.0.0.1)、`DB_TYPE/DSN/LOGDB_*`、`APP_GLOBAL_SECRET`、`APP_ENABLE_REGISTER`、`APP_COOKIE_*`、`APP_USE_GVISOR_NET`、`APP_GITHUB_PROXY_URL`、`LOGGER_*`、`DEBUG_PROFILER_*`（`conf/settings.go:49-92`）。
- Agent：`AGENT_ID/SECRET/API_URL/RPC_URL/TLS_RPC/TLS_INSECURE_SKIP_VERIFY/EPHEMERAL/STATE_FILE`、`AGENT_FEATURES_ENABLE_*`、`AGENT_WORKER_WORKERD_*`（`conf/settings.go:20-47`、`docs/v2/configuration/agent.md`）。
- 端口/卷：Master 9881（HTTP/UI/WS）、9882（gRPC）；SQLite 数据目录 `/data/frpp-v02`；Agent 业务端口取决于网关/服务/WireGuard；Agent 身份文件默认 `~/.config/frpp/agent.json`（或 `--state-file`）；日志历史目录 `LOGGER_HISTORY_DIR`（Linux root 默认 `/var/log/frpp-v02`）。

**本地开发**

- 前端：`pnpm --dir www dev`（9890，`/api` 代理到 `VITE_MASTER_URL || http://127.0.0.1:9881`，`www/vite.config.ts:23-44`）。
- 后端：`go run ./cmd/frpp master`（需已有 `www/out` 以通过 embed 编译；必要时设置可写 `DB_DSN`）。
- Agent：`go run ./cmd/frpp join -j <join-token> --api-url http://127.0.0.1:9881 --rpc-url grpc://127.0.0.1:9882 --tls-insecure-skip-verify` 后 `go run ./cmd/frpp agent`。
- 系统服务：`frp-panel install master|agent`、`start/stop/restart/uninstall`（`docs/v2/getting-started/install.md:41-66`；服务名 `frpp-master-v02`/`frpp-agent-v02`）。

#### 2.11 现状、风险与未知点

| 类别 | 观察与证据 | 影响/建议 |
| --- | --- | --- |
| 工作区状态 | 当前 `git status` 有 68 个已修改文件与大量未跟踪的 admin/console 文件；`docs/admin-console-backend.md`、`docs/admin-contract-frontend.md` 为近期设计/交付文档 | 代码与 `HEAD` 不一致；评审/合并前需确认改动范围与提交基线 |
| 疑似字段语义冲突 | `/api/v2/platform/public-nodes` 返回的 `PublicNodeItem.id` = AgentID（`services/dao/platform.go:187-205`、`biz/master/platform/get_public_nodes_handler.go:29-42`）；前端 `mapPublicNode` 直接使用该 id（`www/src/lib/console/public-nodes.ts:4-6`）并作为创建隧道的 `nodeId`（`www/src/app/console/tunnel-create.tsx:358-370`）；但后端 `CreateConsoleTunnelForUser` 的 `node_id` 按 `frp_server_id` 查询（`tunnels_handler.go:403-409`），返回的 `node_id` 也是 FRPServerID（81 行） | 静态代码显示 UI 创建隧道/过滤节点时可能混用 AgentID 与 FRPServerID；需运行验证，若属实应统一口径 |
| 权限/安全边界 | 登录 JWT 携带 `AllPermission`（`biz/master/auth/login_user_handler.go:111-115`）；`middleware.RBAC` 仅拦截非管理员受限前缀（`middleware/rbac.go:53-63`）；`AdminPermission` 只作用于 `/api/v2/admin/*`；Casbin 未接入中间件；`console:*` 菜单权限主要在前端隐藏/守卫（`www/src/router.tsx:205-225`） | 用户控制台 API 实际按属主范围开放给所有登录用户；若要求按角色/菜单权限后端强制，需补充后端校验；普通用户越权访问他人资源已被 DAO 属主范围拦截（`services/dao/owner_scope.go`） |
| ACL 语义 | `ACL.CanConnect` 仅在 `routing_planner.go:543,558` 的推断边分支调用；显式 `WireGuardLink` 与 `computeAllowedIPs` 未再经过 ACL | 若预期 ACL 限制所有成员互访（含手工 link），当前实现可能不完整，需确认设计 |
| Docker 可复现性 | `Dockerfile:11-14` 依赖未跟踪的 `./frp-panel-${ARCH}` 与 `./etc`；镜像未安装 tzdata，仅设 `TZ=Asia/Shanghai` 并链接 `/etc/localtime` | 全新 clone 不能直接复现当前镜像；只读检查现有运行容器时 `date` 显示 UTC（Alpine 缺 `/usr/share/zoneinfo`），可能影响日志/按日流量统计与运维显示；建议安装 `tzdata/ca-certificates` 或让构建流程生成并跟踪相关文件 |
| 本地 compose | `MASTER_RPC_HOST=127.0.0.1`；`CLIENT_API_URL/CLIENT_RPC_URL` 无对应配置字段（`docker-compose.yml:12-15`、`conf/settings.go:20-92`） | 仅适合本机测试；跨机接入生成的节点加入地址不可达，两个 CLIENT 变量无效 |
| 占位功能 | 忘记密码仅校验邮箱返回成功（`biz/master/auth/forgot_password_handler.go:12-20`）；审计日志前端为占位页（`www/src/components/admin/audit-page.tsx:5-19`），无审计 API；`docs/admin-contract-frontend.md` §9.1 已说明 | 产品化前需补齐或明确限制 |
| 平台限制 | Worker 自动安装仅 Linux amd64/arm64（`services/workerd/workers_manager.go:237-291`），Windows Worker 执行器未实现（`services/workerd/exec_manager_windows.go:15-39`）；gVisor 仅单点转发不做宿主机子网路由；Windows 内核 WG 不参与中继/子网出口；macOS 无内核后端（`docs/v2/reference/architecture.md:28-31`、`docs/v2/getting-started/overview.md:21-28`）；`GenWGConfig` 仍 `panic("unimplemented")`（`services/wg/wireguard.go:245-248`） | 跨平台部署需按文档选择功能组合 |
| 文档与实现差异 | `docs/v2/guides/quickstart.md` 仍描述旧「加入节点弹窗」路径，而当前工作区已有新 `/agents`、用户控制台设备登记与管理后台；`PublicNodeItem.online` 只看 Agent 连接，用户控制台脚注却称需同时确认 FRPS 运行报告（`get_public_nodes_handler.go:21-24` vs i18n `console.nodes.footnote`） | 文档/文案与实现需同步 |
| 测试与环境 | `docs/admin-console-backend.md` §7 记录全量 `go test ./...` 在 Windows 下存在 TempDir/文件占用/平台编译等既有失败；本次只读分析未执行测试 | 不能替代 CI 结论；发布前需在目标平台重跑 |

### 三、证据与不确定性

#### 3.1 证据方法

- 主要通过阅读代码、协议定义、前端源码、配置与仓库内文档得出结论；关键结论附「相对路径:行号」或符号名。
- 对生成代码（`pb/*.pb.go`、`www/src/lib/pb/*.ts`）只用于核对字段命名，以其源 `idl/*.proto` 为准。
- 本次未执行 `go test`/`pnpm test`/`pnpm build`，未启动或停止服务、容器、数据库；没有修改仓库文件或安装依赖。

#### 3.2 需要运行验证/待确认的点

1. **公共节点 ID 与隧道创建 `node_id` 的语义冲突**（见 2.11）：静态代码显示前端将 public-nodes 返回的 AgentID 作为 `node_id` 提交，而后端按 FRPServerID 查询，需要优先运行验证。
2. **ACL 生效范围**：当前只在推断边构建时过滤（`routing_planner.go:543,558`）；显式 link 是否应受 ACL 限制、是否需要包级过滤需确认。
3. **管理后台菜单/按钮权限的强制范围**：管理 API 已有 `AdminPermission` 实时校验；用户控制台接口是否也应按 `console:*` 菜单权限后端校验，需结合产品权限规范确认。
4. **外部集成与平台相关行为**：真实 SMTP 发信/2FA 收码登录、Windows/macOS WireGuard 内核行为、`workerd` 实际运行时、各平台 `iptables` 可用性、外部 frps 兼容性等未运行验证。
5. **上游 frp 默认值**：如 `bindPort=7000` 来自前端结构化默认（`www/src/lib/frp-server-config.ts:68`）与文档示例；具体端口以用户保存的 frp ServerConfig 为准。
6. **Git 工作区差异**：当前工作区包含大量未提交改动，`docs/admin-*` 为近期说明；若后续已提交/调整，部分行号与行为可能变化。

#### 3.3 建议优先核对的关键文件清单

- 术语与映射：`www/src/i18n/locales/zh-CN.json`（`entities.*`、`console.*`、`ingress.*`、`connector.*`、`service.*`、`worker.*`、`wg.*`）
- 核心模型：`models/agent.go`、`models/frp_server.go`、`models/frp_client.go`、`models/frp_client_proxy.go`、`models/frp_client_visitor.go`、`models/worker.go`、`models/user_domain.go`、`models/wireguard.go`、`models/wg_link.go`、`models/db.go`
- 控制面与权限：`biz/master/configure_router.go`、`middleware/{jwt,rbac,admin_permission}.go`、`biz/master/auth/login_user_handler.go`、`biz/master/admin/*`、`services/dao/admin.go`
- 数据面编排：`biz/agent/rpc_pull_config.go`、`biz/agent/apply_frp_{client,server}.go`、`services/frpc/*`、`services/frps/*`、`services/workerd/*`、`biz/master/wg/*`、`services/wg/*`
- 前端路由/权限/接口：`www/src/router.tsx`、`www/src/lib/authz.ts`、`www/src/lib/api/request.ts`、`www/src/lib/api/*.ts`、`www/src/lib/console/*`
- 协议：`idl/api_*.proto`、`idl/types_*.proto`、`idl/rpc_master.proto`、`idl/common.proto`
- 部署：`Dockerfile`、`Dockerfile.standalone`、`docker-compose.yml`、`build.sh`、`conf/settings.go`、`www/vite.config.ts`
