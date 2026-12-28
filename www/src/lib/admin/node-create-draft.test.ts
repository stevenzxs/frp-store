import assert from "node:assert/strict"
import { test } from "node:test"
import {
  validateNodeInstallForm,
  validateNodeManualForm,
} from "./node-install"
import {
  createNodeCreateState,
  nodeInstallValuesFromDraft,
  nodeManualValuesFromDraft,
  setNodeCreateMethod,
  updateNodeCreateGateway,
  updateNodeCreateManual,
  updateNodeCreateShared,
  updateNodeCreateSsh,
} from "./node-create-draft"

test("switching between manual and SSH keeps shared fields, gateway overrides and per-method fields", () => {
  let state = createNodeCreateState()
  assert.equal(state.method, "ssh")
  assert.equal(state.draft.shared.region, "华东")
  assert.equal(state.draft.ssh.sshPort, "22")
  assert.equal(state.draft.manual.status, "online")

  state = updateNodeCreateShared(state, {
    name: "上海节点",
    region: "华南",
    remark: "核心节点",
  })
  state = updateNodeCreateGateway(state, {
    gatewayConnectUrl: "tcp://192.0.2.10:7000",
    gatewayBindAddr: "127.0.0.1",
    gatewayBindPort: "7001",
  })
  state = updateNodeCreateSsh(state, {
    sshHost: "203.0.113.10",
    sshPort: "2222",
    sshUser: "root",
    sshPassword: "secret",
    revealPassword: true,
    apiUrl: "https://api.example.com",
    releaseTag: "v1.2.3",
    binarySource: "github",
  })
  state = updateNodeCreateManual(state, {
    code: "cn-sh-01",
    status: "maintenance",
  })

  const manual = setNodeCreateMethod(state, "manual")
  assert.equal(manual.method, "manual")
  assert.deepEqual(manual.draft, state.draft)
  assert.equal(manual.draft.shared.name, "上海节点")
  assert.equal(manual.draft.shared.region, "华南")
  assert.equal(manual.draft.shared.remark, "核心节点")
  assert.deepEqual(manual.draft.shared.gateway, {
    gatewayConnectUrl: "tcp://192.0.2.10:7000",
    gatewayBindAddr: "127.0.0.1",
    gatewayBindPort: "7001",
  })
  assert.equal(manual.draft.ssh.sshHost, "203.0.113.10")
  assert.equal(manual.draft.ssh.sshPort, "2222")
  assert.equal(manual.draft.ssh.sshUser, "root")
  assert.equal(manual.draft.ssh.sshPassword, "secret")
  assert.equal(manual.draft.ssh.revealPassword, true)
  assert.equal(manual.draft.ssh.apiUrl, "https://api.example.com")
  assert.equal(manual.draft.ssh.releaseTag, "v1.2.3")
  assert.equal(manual.draft.ssh.binarySource, "github")
  assert.equal(manual.draft.manual.code, "cn-sh-01")
  assert.equal(manual.draft.manual.status, "maintenance")
  assert.deepEqual(
    validateNodeManualForm(nodeManualValuesFromDraft(manual.draft)),
    {}
  )

  const ssh = setNodeCreateMethod(manual, "ssh")
  assert.equal(ssh.method, "ssh")
  assert.deepEqual(ssh.draft, state.draft)
  assert.deepEqual(
    validateNodeInstallForm(nodeInstallValuesFromDraft(ssh.draft)),
    {}
  )
  assert.equal(nodeInstallValuesFromDraft(ssh.draft).binarySource, "github")
  assert.equal(
    nodeInstallValuesFromDraft(ssh.draft).gatewayConnectUrl,
    "tcp://192.0.2.10:7000"
  )
})

test("switching preserves invalid drafts and validates after switching back", () => {
  let state = createNodeCreateState()
  state = updateNodeCreateShared(state, { name: " " })
  state = updateNodeCreateGateway(state, {
    gatewayConnectUrl: "http://127.0.0.1:7000",
    gatewayBindAddr: "localhost",
    gatewayBindPort: "70000",
  })
  const manual = setNodeCreateMethod(state, "manual")
  const manualErrors = validateNodeManualForm(
    nodeManualValuesFromDraft(manual.draft)
  )
  assert.equal(
    manualErrors.name,
    "admin.nodes.install.validation.nameRequired"
  )
  assert.equal(
    manualErrors.gatewayConnectUrl,
    "admin.nodes.gateway.validation.connectUrlInvalid"
  )
  assert.equal(
    manualErrors.gatewayBindAddr,
    "admin.nodes.gateway.validation.bindAddrInvalid"
  )
  assert.equal(
    manualErrors.gatewayBindPort,
    "admin.nodes.gateway.validation.bindPortInvalid"
  )

  const ssh = setNodeCreateMethod(manual, "ssh")
  const sshErrors = validateNodeInstallForm(
    nodeInstallValuesFromDraft(ssh.draft)
  )
  assert.equal(sshErrors.sshHost, "admin.nodes.install.validation.sshHostRequired")
  assert.equal(
    sshErrors.gatewayConnectUrl,
    "admin.nodes.gateway.validation.connectUrlInvalid"
  )
  assert.equal(ssh.draft.shared.gateway.gatewayBindPort, "70000")
})
