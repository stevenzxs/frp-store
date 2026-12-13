import type { ConsoleArch, ConsoleDevice, ConsoleSystem } from "./types"

export function artifactFileName(system: ConsoleSystem, arch: ConsoleArch): string {
  return `frp-panel-${system}-${arch}${system === "windows" ? ".exe" : ""}`
}

export function buildConsoleInstallCommand({
  system,
  device,
  apiUrl,
  secret,
  revealSecret,
  downloadUrl = `https://github.com/VaalaCat/frp-panel/releases/latest/download/frp-panel-${system}-amd64`,
}: {
  system: ConsoleSystem
  device: ConsoleDevice
  apiUrl: string
  secret: string
  revealSecret: boolean
  downloadUrl?: string
}): string {
  const credential = revealSecret ? secret : "••••••••"
  if (system === "windows") {
    return [
      `$dir = "$env:ProgramData\\frpp-agent-v02"`,
      `New-Item -ItemType Directory -Force -Path $dir | Out-Null`,
      `Invoke-WebRequest -Uri ${downloadUrl} -OutFile "$dir\\frp-panel.exe"`,
      `& "$dir\\frp-panel.exe" install agent --id ${device.agentId} --secret ${credential} --api ${apiUrl}`,
      `& "$dir\\frp-panel.exe" start agent`,
    ].join("\n")
  }
  return [
    `sudo curl -fSL ${downloadUrl} -o /usr/local/bin/frp-panel.new && sudo chmod 755 /usr/local/bin/frp-panel.new && sudo mv /usr/local/bin/frp-panel.new /usr/local/bin/frp-panel`,
    `sudo /usr/local/bin/frp-panel install agent --id ${device.agentId} --secret ${credential} --api ${apiUrl}`,
    `sudo /usr/local/bin/frp-panel start agent`,
  ].join("\n")
}
