import type { AdminBinarySource, AdminNodeStatus } from "../api/admin"
import {
  defaultNodeGatewayFormValues,
  type NodeGatewayFormValues,
  type NodeInstallFormValues,
  type NodeManualFormValues,
} from "./node-install"

export type NodeCreateMethod = "ssh" | "manual"

export type NodeCreateSharedState = {
  name: string
  region: string
  remark: string
  gateway: NodeGatewayFormValues
}

export type NodeCreateManualState = {
  code: string
  status: AdminNodeStatus
}

export type NodeCreateSshState = {
  sshHost: string
  sshPort: string
  sshUser: string
  sshPassword: string
  revealPassword: boolean
  apiUrl: string
  releaseTag: string
  binarySource: AdminBinarySource
}

export type NodeCreateDraft = {
  shared: NodeCreateSharedState
  manual: NodeCreateManualState
  ssh: NodeCreateSshState
}

export type NodeCreateState = {
  method: NodeCreateMethod
  draft: NodeCreateDraft
}

export function createNodeCreateDraft(): NodeCreateDraft {
  return {
    shared: {
      name: "",
      region: "华东",
      remark: "",
      gateway: { ...defaultNodeGatewayFormValues },
    },
    manual: {
      code: "",
      status: "online",
    },
    ssh: {
      sshHost: "",
      sshPort: "22",
      sshUser: "",
      sshPassword: "",
      revealPassword: false,
      apiUrl: "",
      releaseTag: "",
      binarySource: "auto",
    },
  }
}

export function createNodeCreateState(): NodeCreateState {
  return { method: "ssh", draft: createNodeCreateDraft() }
}

// 切换安装方式只改 method，草稿字段全部保留，手动登记与 SSH 共用基本信息与默认网关。
export function setNodeCreateMethod(
  state: NodeCreateState,
  method: NodeCreateMethod
): NodeCreateState {
  if (state.method === method) return state
  return { ...state, method }
}

export function updateNodeCreateShared(
  state: NodeCreateState,
  patch: Partial<NodeCreateSharedState>
): NodeCreateState {
  return {
    ...state,
    draft: {
      ...state.draft,
      shared: { ...state.draft.shared, ...patch },
    },
  }
}

export function updateNodeCreateGateway(
  state: NodeCreateState,
  patch: Partial<NodeGatewayFormValues>
): NodeCreateState {
  return updateNodeCreateShared(state, {
    gateway: { ...state.draft.shared.gateway, ...patch },
  })
}

export function updateNodeCreateManual(
  state: NodeCreateState,
  patch: Partial<NodeCreateManualState>
): NodeCreateState {
  return {
    ...state,
    draft: {
      ...state.draft,
      manual: { ...state.draft.manual, ...patch },
    },
  }
}

export function updateNodeCreateSsh(
  state: NodeCreateState,
  patch: Partial<NodeCreateSshState>
): NodeCreateState {
  return {
    ...state,
    draft: {
      ...state.draft,
      ssh: { ...state.draft.ssh, ...patch },
    },
  }
}

export function nodeManualValuesFromDraft(
  draft: NodeCreateDraft
): NodeManualFormValues {
  return {
    name: draft.shared.name,
    ...draft.shared.gateway,
  }
}

export function nodeInstallValuesFromDraft(
  draft: NodeCreateDraft
): NodeInstallFormValues {
  return {
    name: draft.shared.name,
    region: draft.shared.region,
    remark: draft.shared.remark,
    sshHost: draft.ssh.sshHost,
    sshPort: draft.ssh.sshPort,
    sshUser: draft.ssh.sshUser,
    sshPassword: draft.ssh.sshPassword,
    apiUrl: draft.ssh.apiUrl,
    releaseTag: draft.ssh.releaseTag,
    binarySource: draft.ssh.binarySource,
    ...draft.shared.gateway,
  }
}
