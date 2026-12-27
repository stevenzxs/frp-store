import assert from "node:assert/strict"
import { test } from "node:test"
import {
  adminNodeInstallStepLabelKey,
  isLoopbackHostname,
  isValidApiUrl,
  isValidReleaseTag,
  isValidSshHost,
  isValidSshPort,
  shouldWarnLoopbackMaster,
  validateNodeInstallForm,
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
