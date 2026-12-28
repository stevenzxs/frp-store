import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import { test } from "node:test"
import {
  adminNodeInstallStepLabelKey,
  adminNodeInstallStepKeys,
  defaultNodeGatewayFormValues,
  isInstallGatewayRolledBack,
  isLoopbackHostname,
  isValidApiUrl,
  isValidGatewayBindAddr,
  isValidReleaseTag,
  isValidSshHost,
  isValidSshPort,
  nodeGatewayInputFromForm,
  shouldWarnLoopbackMaster,
  validateNodeGatewayForm,
  validateNodeInstallForm,
  validateNodeManualForm,
} from "./node-install"

function validValues() {
  return {
    name: "上海节点",
    region: "华东",
    remark: "",
    sshHost: "203.0.113.10",
    sshPort: "22",
    sshUser: "root",
    sshPassword: "secret",
    apiUrl: "",
    releaseTag: "",
    binarySource: "auto" as const,
    ...defaultNodeGatewayFormValues,
  }
}

test("node install validation checks required fields and formats", () => {
  assert.deepEqual(validateNodeInstallForm(validValues()), {})

  const errors = validateNodeInstallForm({
    ...validValues(),
    name: " ",
    sshHost: "bad host",
    sshPort: "70000",
    sshUser: "bad user",
    sshPassword: "",
    apiUrl: "ftp://example.com",
    releaseTag: "bad/tag",
  })
  assert.equal(errors.name, "admin.nodes.install.validation.nameRequired")
  assert.equal(errors.sshHost, "admin.nodes.install.validation.sshHostInvalid")
  assert.equal(errors.sshPort, "admin.nodes.install.validation.sshPortInvalid")
  assert.equal(errors.sshUser, "admin.nodes.install.validation.sshUserInvalid")
  assert.equal(errors.sshPassword, "admin.nodes.install.validation.sshPasswordRequired")
  assert.equal(errors.apiUrl, "admin.nodes.install.validation.apiUrlInvalid")
  assert.equal(errors.releaseTag, "admin.nodes.install.validation.releaseTagInvalid")

  assert.match(
    validateNodeInstallForm({ ...validValues(), name: "a".repeat(256) }).name ?? "",
    /nameTooLong$/
  )
  assert.match(
    validateNodeInstallForm({ ...validValues(), sshPort: "" }).sshPort ?? "",
    /sshPortRequired$/
  )
  assert.match(
    validateNodeInstallForm({ ...validValues(), sshUser: "" }).sshUser ?? "",
    /sshUserRequired$/
  )
})

test("ssh host, port, api url and release tag helpers accept backend-valid values", () => {
  assert.equal(isValidSshHost("203.0.113.10"), true)
  assert.equal(isValidSshHost("[2001:db8::1]"), true)
  assert.equal(isValidSshHost("node.example.com"), true)
  assert.equal(isValidSshHost("localhost"), true)
  assert.equal(isValidSshHost("-bad.example.com"), false)
  assert.equal(isValidSshHost("2001:db8::1"), true)
  assert.equal(isValidSshPort("1"), true)
  assert.equal(isValidSshPort("65535"), true)
  assert.equal(isValidSshPort("0"), false)
  assert.equal(isValidSshPort("65536"), false)
  assert.equal(isValidSshPort("22.5"), false)
  assert.equal(isValidApiUrl("http://203.0.113.10:9881"), true)
  assert.equal(isValidApiUrl("https://frp.example.com"), true)
  assert.equal(isValidApiUrl(""), true)
  assert.equal(isValidApiUrl("203.0.113.10:9881"), false)
  assert.equal(isValidApiUrl("http://example.com/a b"), false)
  assert.equal(isValidReleaseTag("alpha"), true)
  assert.equal(isValidReleaseTag("v0.2.0-rc.1"), true)
  assert.equal(isValidReleaseTag("bad/tag"), false)
  assert.equal(isValidReleaseTag("a..b"), false)
})

test("loopback warnings cover explicit and auto-derived master addresses", () => {
  assert.equal(isLoopbackHostname("localhost"), true)
  assert.equal(isLoopbackHostname("127.0.0.1"), true)
  assert.equal(isLoopbackHostname("::1"), true)
  assert.equal(isLoopbackHostname("frp.example.com"), false)
  assert.equal(shouldWarnLoopbackMaster("http://127.0.0.1:9881", "example.com"), true)
  assert.equal(shouldWarnLoopbackMaster("http://localhost:9881", "example.com"), true)
  assert.equal(shouldWarnLoopbackMaster("", "localhost"), true)
  assert.equal(shouldWarnLoopbackMaster("", "127.0.0.1"), true)
  assert.equal(shouldWarnLoopbackMaster("", "frp.example.com"), false)
  assert.equal(shouldWarnLoopbackMaster("http://203.0.113.10:9881", "localhost"), false)
})

test("install steps map to known localized labels in backend order", () => {
  assert.equal(
    adminNodeInstallStepLabelKey("connect"),
    "admin.nodes.install.step.connect"
  )
  assert.equal(
    adminNodeInstallStepLabelKey("wait_online"),
    "admin.nodes.install.step.wait_online"
  )
  assert.equal(adminNodeInstallStepLabelKey("unknown"), undefined)
})

test("default gateway form defaults match backend defaults and validate", () => {
  assert.deepEqual(defaultNodeGatewayFormValues, {
    gatewayConnectUrl: "tcp://127.0.0.1:7000",
    gatewayBindAddr: "0.0.0.0",
    gatewayBindPort: "7000",
  })
  assert.deepEqual(validateNodeGatewayForm(defaultNodeGatewayFormValues), {})

  const errors = validateNodeGatewayForm({
    gatewayConnectUrl: "http://127.0.0.1:7000",
    gatewayBindAddr: "localhost",
    gatewayBindPort: "70000",
  })
  assert.equal(
    errors.gatewayConnectUrl,
    "admin.nodes.gateway.validation.connectUrlInvalid"
  )
  assert.equal(
    errors.gatewayBindAddr,
    "admin.nodes.gateway.validation.bindAddrInvalid"
  )
  assert.equal(
    errors.gatewayBindPort,
    "admin.nodes.gateway.validation.bindPortInvalid"
  )

  const required = validateNodeGatewayForm({
    gatewayConnectUrl: " ",
    gatewayBindAddr: "",
    gatewayBindPort: "",
  })
  assert.equal(
    required.gatewayConnectUrl,
    "admin.nodes.gateway.validation.connectUrlRequired"
  )
  assert.equal(
    required.gatewayBindAddr,
    "admin.nodes.gateway.validation.bindAddrRequired"
  )
  assert.equal(
    required.gatewayBindPort,
    "admin.nodes.gateway.validation.bindPortRequired"
  )
})

test("gateway connect URL, bind address and port accept backend-valid values", () => {
  assert.deepEqual(
    validateNodeGatewayForm({
      gatewayConnectUrl: "tcp://192.0.2.10:7000",
      gatewayBindAddr: "127.0.0.1",
      gatewayBindPort: "1",
    }),
    {}
  )
  assert.deepEqual(
    validateNodeGatewayForm({
      gatewayConnectUrl: "wss://gw.example.com:8443",
      gatewayBindAddr: "::1",
      gatewayBindPort: "65535",
    }),
    {}
  )
  for (const connectUrl of [
    "tcp://127.0.0.1",
    "tcp://127.0.0.1:7000/",
    "http://127.0.0.1:7000",
    "tcp://user:pass@127.0.0.1:7000",
    "tcp://127.0.0.1:0",
  ]) {
    assert.equal(
      validateNodeGatewayForm({
        ...defaultNodeGatewayFormValues,
        gatewayConnectUrl: connectUrl,
      }).gatewayConnectUrl,
      "admin.nodes.gateway.validation.connectUrlInvalid",
      connectUrl
    )
  }
  for (const bindAddr of ["0.0.0.0", "127.0.0.1", "10.0.0.1", "::", "fe80::1"]) {
    assert.equal(isValidGatewayBindAddr(bindAddr), true, bindAddr)
  }
  for (const bindAddr of ["", "localhost", "999.1.1.1", "01.2.3.4", "bad host", "::zz"]) {
    assert.equal(isValidGatewayBindAddr(bindAddr), false, bindAddr)
  }
  for (const bindPort of ["0", "65536", "22.5", "-1"]) {
    assert.equal(
      validateNodeGatewayForm({
        ...defaultNodeGatewayFormValues,
        gatewayBindPort: bindPort,
      }).gatewayBindPort,
      "admin.nodes.gateway.validation.bindPortInvalid",
      bindPort
    )
  }
})

test("manual node validation covers name and gateway fields", () => {
  assert.deepEqual(
    validateNodeManualForm({
      name: "上海节点",
      ...defaultNodeGatewayFormValues,
    }),
    {}
  )
  const errors = validateNodeManualForm({
    name: " ",
    gatewayConnectUrl: "",
    gatewayBindAddr: "bad",
    gatewayBindPort: "0",
  })
  assert.equal(errors.name, "admin.nodes.install.validation.nameRequired")
  assert.equal(
    errors.gatewayConnectUrl,
    "admin.nodes.gateway.validation.connectUrlRequired"
  )
  assert.equal(
    errors.gatewayBindAddr,
    "admin.nodes.gateway.validation.bindAddrInvalid"
  )
  assert.equal(
    errors.gatewayBindPort,
    "admin.nodes.gateway.validation.bindPortInvalid"
  )
  assert.deepEqual(
    nodeGatewayInputFromForm({
      gatewayConnectUrl: " tcp://192.0.2.10:7000 ",
      gatewayBindAddr: " 0.0.0.0 ",
      gatewayBindPort: " 7001 ",
    }),
    {
      connectUrl: "tcp://192.0.2.10:7000",
      bindAddr: "0.0.0.0",
      bindPort: 7001,
    }
  )
})

test("gateway rollback detection hides deleted gateway only after connect/probe/download failures", () => {
  const stepsWithFailure = (
    failedKey: (typeof adminNodeInstallStepKeys)[number]
  ) =>
    adminNodeInstallStepKeys.map((key) => ({
      key,
      status: key === failedKey ? "failed" : "success",
    }))
  for (const key of ["connect", "probe", "download"] as const) {
    assert.equal(
      isInstallGatewayRolledBack({
        state: "failed",
        steps: stepsWithFailure(key),
        message: "失败（已回滚删除新创建的 Agent 节点记录及默认网关）",
        nodeStillExists: false,
      }),
      true,
      key
    )
  }
  assert.equal(
    isInstallGatewayRolledBack({
      state: "failed",
      steps: stepsWithFailure("connect"),
      message: "失败（回滚删除 Agent 记录失败：仍有依赖）",
      nodeStillExists: false,
    }),
    false
  )
  assert.equal(
    isInstallGatewayRolledBack({
      state: "failed",
      steps: stepsWithFailure("connect"),
      message: "SSH 连接失败：timeout",
      nodeStillExists: false,
    }),
    true
  )
  for (const key of ["install", "start", "wait_online"] as const) {
    assert.equal(
      isInstallGatewayRolledBack({
        state: "failed",
        steps: stepsWithFailure(key),
        message:
          "失败（已保留 Agent 记录便于排查与重试，默认网关已保留）",
        nodeStillExists: true,
      }),
      false,
      key
    )
  }
  assert.equal(
    isInstallGatewayRolledBack({
      state: "failed",
      steps: stepsWithFailure("probe"),
      message: "失败（已回滚删除新创建的 Agent 节点记录及默认网关）",
      nodeStillExists: true,
    }),
    false
  )
  assert.equal(
    isInstallGatewayRolledBack({
      state: "success",
      steps: stepsWithFailure("wait_online").map((step) => ({
        key: step.key,
        status: "success",
      })),
      message: "",
      nodeStillExists: true,
    }),
    false
  )
  assert.equal(
    isInstallGatewayRolledBack({
      state: "running",
      steps: stepsWithFailure("download"),
      message: "",
      nodeStillExists: false,
    }),
    false
  )
})

test("gateway validation copy lists websocket:// in every language", () => {
  for (const language of ["zh-CN", "zh-TW", "en", "fr"]) {
    const resource = JSON.parse(
      readFileSync(
        new URL(`../../i18n/locales/${language}.json`, import.meta.url),
        "utf8"
      )
    )
    const text = resource.admin.nodes.gateway.validation.connectUrlInvalid
    assert.equal(text.includes("websocket://"), true, language)
    assert.equal(text.includes("ws://"), false, language)
    assert.equal(
      resource.admin.nodes.gateway.sharingSummary.includes("{{status}}"),
      true,
      language
    )
    assert.equal(
      resource.admin.tunnels.fields.noGatewayForProtocol.includes(
        "{{protocol}}"
      ),
      true,
      language
    )
  }
})
