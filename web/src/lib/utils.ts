import { clsx, type ClassValue } from "clsx"
import { twMerge } from "tailwind-merge"

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

export function formatBitsPerSec(bytesPerSec: number): string {
  const bps = Math.max(0, bytesPerSec * 8)
  if (bps >= 1_000_000_000) return `${(bps / 1_000_000_000).toFixed(2)} Gbps`
  if (bps >= 1_000_000) return `${(bps / 1_000_000).toFixed(1)} Mbps`
  if (bps >= 1_000) return `${(bps / 1_000).toFixed(0)} Kbps`
  return `${Math.round(bps)} bps`
}

export function formatBytes(bytes: number): string {
  if (bytes >= 1_073_741_824) return `${(bytes / 1_073_741_824).toFixed(2)} GB`
  if (bytes >= 1_048_576) return `${(bytes / 1_048_576).toFixed(1)} MB`
  if (bytes >= 1_024) return `${(bytes / 1_024).toFixed(1)} KB`
  return `${bytes} B`
}

export function formatUptime(sec: number): string {
  const d = Math.floor(sec / 86400)
  const h = Math.floor((sec % 86400) / 3600)
  const m = Math.floor((sec % 3600) / 60)
  if (d > 0) return `${d}d ${h}h ${m}m`
  if (h > 0) return `${h}h ${m}m`
  return `${m}m`
}

export function maskSecret(val: string | undefined | null, keepStart = 4, keepEnd = 4): string {
  if (!val) return "---"
  if (val.length <= keepStart + keepEnd) {
    return "•".repeat(Math.max(4, val.length))
  }
  const hiddenLen = Math.min(12, Math.max(4, val.length - keepStart - keepEnd))
  return `${val.slice(0, keepStart)}${"•".repeat(hiddenLen)}${val.slice(-keepEnd)}`
}

export function maskIP(ip: string | undefined | null): string {
  if (!ip) return "No WAN IP"
  if (ip.includes(".")) {
    const parts = ip.split(".")
    if (parts.length === 4) {
      return `${parts[0]}.•••.•••.${parts[3]}`
    }
  }
  return maskSecret(ip, 4, 4)
}

export function formatCompactIPv6(ip: string | undefined | null, masked: boolean): string {
  if (!ip) return ""
  const parts = ip.split(":").filter(Boolean)
  if (parts.length >= 3) {
    if (masked) {
      return `${parts[0]}:${parts[1]}:•••:${parts[parts.length - 1]}`
    }
    if (ip.length > 22) {
      return `${parts[0]}:${parts[1]}:…:${parts[parts.length - 2]}:${parts[parts.length - 1]}`
    }
  }
  return masked ? maskSecret(ip, 5, 4) : ip
}

export function maskPhone(peer: string | undefined | null): string {
  if (!peer) return "---"
  const trimmed = peer.trim()
  if (/^\+?[0-9]{7,}$/.test(trimmed)) {
    const keepStart = trimmed.startsWith("+") ? 4 : 3
    return maskSecret(trimmed, keepStart, 4)
  }
  return trimmed
}

export function countryFlagEmoji(code: string | undefined | null): string {
  if (!code) return "🌐"
  const upper = code.trim().toUpperCase()
  if (upper.length !== 2 || !/^[A-Z]{2}$/.test(upper)) return "🌐"
  return String.fromCodePoint(
    0x1f1e6 + (upper.charCodeAt(0) - 65),
    0x1f1e6 + (upper.charCodeAt(1) - 65)
  )
}
