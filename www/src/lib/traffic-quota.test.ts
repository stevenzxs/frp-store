import assert from "node:assert/strict"
import { test } from "node:test"
import {
  BYTES_PER_GB,
  formatQuotaBytes,
  formatQuotaTime,
  quotaUsagePercent,
} from "./traffic-quota"

test("formatQuotaBytes uses binary units with 1GB = 1024^3", () => {
  assert.equal(formatQuotaBytes(0), "0 B")
  assert.equal(formatQuotaBytes(512), "512 B")
  assert.equal(formatQuotaBytes(1024), "1 KB")
  assert.equal(formatQuotaBytes(1_048_576), "1 MB")
  assert.equal(formatQuotaBytes(BYTES_PER_GB), "1 GB")
  assert.equal(formatQuotaBytes(5 * BYTES_PER_GB), "5 GB")
  assert.equal(formatQuotaBytes(1.5 * BYTES_PER_GB), "1.5 GB")
  assert.equal(formatQuotaBytes(10 * 1024 ** 4), "10 TB")
  assert.equal(formatQuotaBytes(10n * BigInt(BYTES_PER_GB)), "10 GB")
})

test("quotaUsagePercent tracks used against base plus packages without exceeding 100", () => {
  assert.equal(quotaUsagePercent({ quotaBytes: 0, usedBytes: 5, remainingBytes: 0 }), null)
  assert.equal(
    quotaUsagePercent({
      quotaBytes: 10 * BYTES_PER_GB,
      usedBytes: 2.5 * BYTES_PER_GB,
      remainingBytes: 7.5 * BYTES_PER_GB,
    }),
    25
  )
  assert.equal(
    quotaUsagePercent({
      quotaBytes: BYTES_PER_GB,
      usedBytes: 2 * BYTES_PER_GB,
      remainingBytes: 0,
    }),
    100
  )
  // 基础额度 + 流量包：已用超出基础后，总量按基础 + 流量包总额计算。
  assert.equal(
    quotaUsagePercent({
      quotaBytes: BYTES_PER_GB,
      usedBytes: 2 * BYTES_PER_GB,
      remainingBytes: 2 * BYTES_PER_GB,
    }),
    50
  )
})

test("formatQuotaTime renders local timestamps and rejects missing values", () => {
  assert.equal(formatQuotaTime(0, "zh-CN"), "—")
  assert.equal(formatQuotaTime(undefined, "en"), "—")
  assert.ok(formatQuotaTime(1780000000000, "en").includes("2026"))
})
