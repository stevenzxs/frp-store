import type { ResourceStatus } from "../resource-status"
import type { ConsoleTunnelStatusKind } from "./types"

export function getConsoleTunnelStatus({
  statusKind,
}: Pick<{ statusKind: ConsoleTunnelStatusKind }, "statusKind">): ResourceStatus {
  switch (statusKind) {
    case "running":
      return {
        tone: "success",
        confirmed: true,
        labelKey: "console.status.running",
        detailKeys: [],
        failures: [],
      }
    case "syncing":
      return {
        tone: "warning",
        confirmed: true,
        labelKey: "console.status.syncing",
        detailKeys: ["console.status.syncingDetail"],
        failures: [],
      }
    case "waitingDevice":
      return {
        tone: "warning",
        confirmed: false,
        labelKey: "console.status.waitingDevice",
        detailKeys: ["console.status.waitingDeviceDetail"],
        failures: [],
      }
    case "nodeOffline":
      return {
        tone: "destructive",
        confirmed: true,
        labelKey: "console.status.nodeOffline",
        detailKeys: ["console.status.nodeOfflineDetail"],
        failures: [],
      }
    case "failed":
      return {
        tone: "destructive",
        confirmed: true,
        labelKey: "console.status.failed",
        detailKeys: ["console.status.failedDetail"],
        failures: [],
      }
    case "stopped":
      return {
        tone: "neutral",
        confirmed: true,
        labelKey: "console.status.stopped",
        detailKeys: ["console.status.stoppedDetail"],
        failures: [],
      }
  }
}
