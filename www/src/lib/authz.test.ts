import assert from "node:assert/strict"
import { test } from "node:test"
import { defaultHomeForUser, isAdminUser } from "./authz"

test("role helpers separate admin from normal users", () => {
  assert.equal(isAdminUser(undefined), false)
  assert.equal(isAdminUser({ role: "normal" } as never), false)
  assert.equal(isAdminUser({ role: "admin" } as never), true)
  assert.equal(defaultHomeForUser(undefined), "/console/dashboard")
  assert.equal(
    defaultHomeForUser({ role: "normal" } as never),
    "/console/dashboard"
  )
  assert.equal(defaultHomeForUser({ role: "admin" } as never), "/admin/overview")
})
