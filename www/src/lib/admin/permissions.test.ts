import assert from "node:assert/strict"
import { test } from "node:test"
import {
  allButtonPermissionCodes,
  allMenuPermissionCodes,
  menuPermissionGroups,
  opsAdminMenuCodes,
  rolePermissionDefaults,
} from "./permissions"

test("menu permission catalog matches backend 33 menus including admin downloads", () => {
  assert.equal(allMenuPermissionCodes.length, 33)
  assert.equal(allButtonPermissionCodes.length, 36)
  const opsGroup = menuPermissionGroups.find((group) => group.group === "ops")
  const downloads = opsGroup?.items.find(
    (item) => item.code === "admin:download:list"
  )
  assert.ok(downloads)
  assert.equal(downloads.path, "/admin/downloads")
  assert.equal(downloads.icon, "download")
  assert.equal(downloads.sort, 6)
})

test("default roles keep prior menu and button selections", () => {
  assert.equal(rolePermissionDefaults.super_admin.menus.length, 33)
  assert.equal(rolePermissionDefaults.super_admin.buttons.length, 36)
  assert.deepEqual(rolePermissionDefaults.ops_admin.menus, opsAdminMenuCodes)
  assert.equal(rolePermissionDefaults.ops_admin.menus.length, 9)
  assert.equal(rolePermissionDefaults.ops_admin.buttons.length, 27)
  for (const role of ["ops_admin", "domain_admin", "auditor", "user", "guest"]) {
    assert.equal(
      rolePermissionDefaults[role].menus.includes("admin:download:list"),
      false,
      `${role} should not receive admin:download:list by default`
    )
  }
})
