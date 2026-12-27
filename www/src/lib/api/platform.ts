import {
  GetOverviewTrafficResponse,
  GetPlatformInfoResponse,
  GetPlatformOverviewResponse,
  GetPlatformInfoRequest,
  GetTunnelPlansRequest,
  GetTunnelPlansResponse,
  PublicNodesResponse,
} from "../pb/api_user"
import {
  RuntimeConfigResponse,
  UpdateRuntimeConfigRequest,
} from "../pb/api_runtime_config"
import type { OverviewRange } from "../platform-overview"
import { request } from "./request"
import type { RequestOptions } from "./request"

export function getPlatformInfo(
  options?: RequestOptions
): Promise<GetPlatformInfoResponse> {
  return request(
    "/api/v2/platform/baseinfo",
    "GET",
    undefined,
    GetPlatformInfoResponse,
    undefined,
    options
  )
}

// getRuntimeConfig 读取 Master 当前运行时配置。
export function getRuntimeConfig(options?: RequestOptions) {
  // 1. 获取已应用的来源 IP 请求头。
  return request(
    "/api/v2/platform/runtime-config",
    "GET",
    undefined,
    RuntimeConfigResponse,
    undefined,
    options
  )
}

// updateRuntimeConfig 保存并应用 Master 运行时配置。
export function updateRuntimeConfig(config: UpdateRuntimeConfigRequest) {
  // 1. 提交请求头优先级和下载标签。
  return request(
    "/api/v2/platform/runtime-config",
    "PUT",
    UpdateRuntimeConfigRequest,
    RuntimeConfigResponse,
    config
  )
}

// getOverviewTraffic 请求指定日期范围的流量概览。
export function getOverviewTraffic(
  range: OverviewRange,
  options?: RequestOptions
): Promise<GetOverviewTrafficResponse> {
  // 1. 编码日期参数并请求流量概览。
  const query = new URLSearchParams(range)
  return request(
    `/api/v2/platform/overview/traffic?${query}`,
    "GET",
    undefined,
    GetOverviewTrafficResponse,
    undefined,
    options
  )
}

// getPlatformOverview 请求当前运行快照。
export function getPlatformOverview(
  options?: RequestOptions
): Promise<GetPlatformOverviewResponse> {
  // 1. 请求当前账户的运行快照。
  return request(
    "/api/v2/platform/overview",
    "GET",
    undefined,
    GetPlatformOverviewResponse,
    undefined,
    options
  )
}

// getPublicNodes 读取绑定了网关的公共中转节点。
export function getPublicNodes(options?: RequestOptions): Promise<PublicNodesResponse> {
  return request(
    "/api/v2/platform/public-nodes",
    "GET",
    GetPlatformInfoRequest,
    PublicNodesResponse,
    undefined,
    options
  )
}

// getTunnelPlans 读取控制台创建隧道与购买流量包可选的档位与限制。
export function getTunnelPlans(
  options?: RequestOptions
): Promise<GetTunnelPlansResponse> {
  return request(
    "/api/v2/platform/tunnel_plans",
    "GET",
    GetTunnelPlansRequest,
    GetTunnelPlansResponse,
    undefined,
    options
  )
}
