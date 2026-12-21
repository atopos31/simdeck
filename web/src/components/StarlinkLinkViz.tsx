import { useMemo } from "react"
import { ArrowDown, ArrowUp, Laptop, Radio, Router, Signal } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Card } from "@/components/ui/card"
import type { ConnectedClient, TelemetrySnapshot } from "@/lib/api"
import type { Messages } from "@/lib/i18n"
import { countryFlagEmoji, formatBitsPerSec, formatCompactIPv6, maskIP, maskSecret } from "@/lib/utils"

interface Props {
  telemetry: TelemetrySnapshot | null
  history: { rx: number; tx: number }[]
  activeProfileName?: string
  hideSensitive: boolean
  t: Messages
}

function ClientGlyph({ type, x, y }: { type: ConnectedClient["deviceType"]; x: number; y: number }) {
  switch (type) {
    case "phone":
      return (
        <g transform={`translate(${x}, ${y})`}>
          <rect x="-5" y="-9" width="10" height="18" rx="2.3" fill="none" stroke="#E2E8F0" strokeWidth="1.35" />
          <line x1="-2" y1="6" x2="2" y2="6" stroke="#94A3B8" strokeWidth="1.15" strokeLinecap="round" />
        </g>
      )
    case "tablet":
      return (
        <g transform={`translate(${x}, ${y})`}>
          <rect x="-7.5" y="-9" width="15" height="18" rx="2.3" fill="none" stroke="#E2E8F0" strokeWidth="1.35" />
          <circle cx="0" cy="6" r="1" fill="#94A3B8" />
        </g>
      )
    case "laptop":
      return (
        <g transform={`translate(${x}, ${y})`}>
          <rect x="-8" y="-7" width="16" height="11" rx="1.6" fill="none" stroke="#E2E8F0" strokeWidth="1.35" />
          <line x1="-10.5" y1="6.5" x2="10.5" y2="6.5" stroke="#E2E8F0" strokeWidth="1.5" strokeLinecap="round" />
        </g>
      )
    default:
      return (
        <g transform={`translate(${x}, ${y})`}>
          <rect x="-7" y="-7" width="14" height="14" rx="3" fill="none" stroke="#E2E8F0" strokeWidth="1.35" />
          <circle cx="0" cy="0" r="2" fill="#38BDF8" />
        </g>
      )
  }
}

function ConnIcon({ type, x, y }: { type: ConnectedClient["connection"]; x: number; y: number }) {
  if (type === "usb") {
    // Minimalist crisp USB trident icon (12x12)
    return (
      <g transform={`translate(${x}, ${y})`} stroke="#6EE7B7" strokeWidth="1.25" strokeLinecap="round" strokeLinejoin="round" fill="none">
        <line x1="0" y1="5" x2="0" y2="-4.5" />
        <polyline points="-2,-2.8 0,-5 2,-2.8" />
        <path d="M 0 2 L -3.5 -0.2 L -3.5 -2" />
        <circle cx="-3.5" cy="-2.5" r="0.9" fill="#6EE7B7" stroke="none" />
        <path d="M 0 0.8 L 3.5 -1 L 3.5 -2.2" />
        <rect x="2.6" y="-3.3" width="1.8" height="1.8" rx="0.3" fill="#6EE7B7" stroke="none" />
        <circle cx="0" cy="5.2" r="1.2" fill="#6EE7B7" stroke="none" />
      </g>
    )
  }
  // Minimalist crisp Wi-Fi waves icon (12x12)
  return (
    <g transform={`translate(${x}, ${y})`} stroke="#7DD3FC" strokeWidth="1.25" strokeLinecap="round" fill="none">
      <path d="M -5.5 -2.2 A 7.6 7.6 0 0 1 5.5 -2.2" />
      <path d="M -3.5 0.5 A 4.8 4.8 0 0 1 3.5 0.5" />
      <path d="M -1.6 3 A 2.2 2.2 0 0 1 1.6 3" />
      <circle cx="0" cy="5" r="1" fill="#7DD3FC" stroke="none" />
    </g>
  )
}

// Map bytes/sec to a smooth photon animation duration (calm 4.2s idle -> brisk 1.4s under load)
function photonDuration(bytesPerSec: number): string {
  const mbps = (bytesPerSec * 8) / 1_000_000
  if (mbps >= 20) return "1.4s"
  if (mbps >= 5) return "2.0s"
  if (mbps >= 0.5) return "2.7s"
  if (bytesPerSec > 500) return "3.4s"
  return "4.4s"
}

export function StarlinkLinkViz({ telemetry, history, activeProfileName, hideSensitive, t }: Props) {
  const primaryCell = telemetry?.nr ?? telemetry?.lte
  const isOnline = Boolean(telemetry?.registered && primaryCell)
  const quality = telemetry?.quality ?? 0

  const wanIP = telemetry?.link.ipv4?.[0]
  const displayWanIP = wanIP ? (hideSensitive ? maskIP(wanIP) : wanIP) : t.noWanIp
  const lanIP = telemetry?.lan?.ip || "192.168.77.1"
  const clients = telemetry?.lan?.clients ?? []

  const egress = telemetry?.egress
  const egressFlag = countryFlagEmoji(egress?.country)
  const egressIPText = egress?.ip ? (hideSensitive ? maskIP(egress.ip) : egress.ip) : null
  const egressV6Raw = egress?.ipv6 || telemetry?.link.ipv6?.[0]
  const egressV6Text = egressV6Raw ? formatCompactIPv6(egressV6Raw, hideSensitive) : null
  const isDualStack = Boolean(egressIPText && egressV6Raw)
  const egressTooltip = egress
    ? [
        egress.ip && `IPv4 ${hideSensitive ? maskIP(egress.ip) : egress.ip}`,
        egressV6Raw && `IPv6 ${hideSensitive ? formatCompactIPv6(egressV6Raw, true) : egressV6Raw}`,
        egress.city,
        egress.country,
        egress.org,
      ]
        .filter(Boolean)
        .join(" · ")
    : undefined

  // Anchor points: F50 (200x160 = 1.25:1 matching real ZTE F50 78.7x62.8mm) bottom-left, Tower bottom-right
  const F50_W = 200
  const F50_H = 160
  const F50_X = 142
  const F50_Y = 278
  const HUB_X = F50_X
  const HUB_Y = F50_Y - F50_H / 2
  const TOWER_X = 724
  const TOWER_Y = 278

  // Place connected client devices in a clean horizontal row across upper canvas
  const clientNodes = useMemo(() => {
    const visible = clients.slice(0, 4)
    const count = visible.length
    const xsByCount: Record<number, number[]> = {
      1: [220],
      2: [148, 356],
      3: [132, 332, 532],
      4: [125, 315, 505, 695],
    }
    const xs = xsByCount[count] ?? []
    return visible.map((c, idx) => ({
      ...c,
      x: xs[idx],
      y: 66,
    }))
  }, [clients])

  const neighborNodes = useMemo(() => {
    const list = telemetry?.neighbors ?? []
    return list.slice(0, 8).map((n, idx) => {
      const angle = ((idx * 137.5 + 25) * Math.PI) / 180
      const norm = Math.min(1, Math.max(0, (-n.rsrp - 75) / 50))
      const radius = 32 + norm * 44
      return {
        ...n,
        x: TOWER_X + Math.cos(angle) * radius,
        y: TOWER_Y + Math.sin(angle) * radius,
      }
    })
  }, [telemetry?.neighbors])

  const sparkline = useMemo(() => {
    const pts = history.slice(-32)
    if (pts.length < 2) return { dlPath: "", ulPath: "", maxVal: 1 }
    const maxVal = Math.max(125_000, ...pts.map((p) => Math.max(p.rx, p.tx)))
    const w = 320
    const h = 54
    const makePath = (vals: number[]) =>
      vals
        .map((v, i) => {
          const x = (i / (vals.length - 1)) * w
          const y = h - (v / maxVal) * (h - 6) - 3
          return `${i === 0 ? "M" : "L"}${x.toFixed(1)},${y.toFixed(1)}`
        })
        .join(" ")
    return {
      dlPath: makePath(pts.map((p) => p.rx)),
      ulPath: makePath(pts.map((p) => p.tx)),
      maxVal,
    }
  }, [history])

  const signalColor = quality >= 70 ? "#38BDF8" : quality >= 40 ? "#F59E0B" : "#F43F5E"
  const dlDur = photonDuration(telemetry?.link.rxBps ?? 0)
  const ulDur = photonDuration(telemetry?.link.txBps ?? 0)

  // Single graceful cellular trunk arc (F50 right bezel <-> Tower left edge)
  const trunkX1 = F50_X + F50_W / 2
  const trunkX2 = TOWER_X - 22
  const trunkMidX = (trunkX1 + trunkX2) / 2
  const trunkArcY = F50_Y - 22
  const trunkMainPath = `M ${trunkX1} ${F50_Y} Q ${trunkMidX} ${trunkArcY} ${trunkX2} ${TOWER_Y}`
  // Slightly flanked (+/- 3px) invisible motion paths for left/right DL & UL photons
  const trunkDlPath = `M ${trunkX2} ${TOWER_Y - 3} Q ${trunkMidX} ${trunkArcY - 3} ${trunkX1} ${F50_Y - 3}`
  const trunkUlPath = `M ${trunkX1} ${F50_Y + 3} Q ${trunkMidX} ${trunkArcY + 3} ${trunkX2} ${TOWER_Y + 3}`

  return (
    <Card className="relative flex flex-1 min-h-0 flex-col justify-between overflow-hidden border-white/12 bg-gradient-to-b from-[#0A0F1A] via-[#070B12] to-[#05070B] p-0 gap-0">
      {/* Top Mission Telemetry Strip */}
      <div className="shrink-0 flex flex-wrap items-center justify-between gap-2 border-b border-white/10 px-4 py-2.5">
        <div className="flex items-center gap-2.5">
          <span className="relative flex size-2.5">
            {isOnline && (
              <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
            )}
            <span
              className={`relative inline-flex size-2.5 rounded-full ${
                isOnline ? "bg-emerald-400" : "bg-amber-400"
              }`}
            />
          </span>
          <span className="text-xs font-semibold uppercase tracking-[0.2em] text-zinc-100">
            {isOnline ? t.online : telemetry?.mode ?? t.linking}
          </span>
          <Badge variant="info" className="font-mono text-[11px]">
            {telemetry?.mode ?? "---"}
          </Badge>
          {telemetry?.operator?.roaming && (
            <Badge variant="warning" className="font-mono text-[10px]">
              {t.roaming}
            </Badge>
          )}
          {telemetry?.lan?.ssid && (
            <Badge variant="outline" className="hidden sm:inline-flex font-mono text-[10px] text-zinc-300">
              Wi-Fi {telemetry.lan.ssid}
            </Badge>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-3.5 font-mono text-xs text-zinc-400">
          <span className="hidden md:inline-flex items-center gap-2 rounded-full border border-white/10 bg-black/30 px-2.5 py-0.5 text-[10px]">
            <span className="inline-flex items-center gap-1 text-sky-300">
              <span className="size-1.5 rounded-full bg-sky-400" />
              {t.legendDl}
            </span>
            <span className="text-zinc-600">·</span>
            <span className="inline-flex items-center gap-1 text-emerald-300">
              <span className="size-1.5 rounded-full bg-emerald-400" />
              {t.legendUl}
            </span>
          </span>
          <span>
            PLMN <strong className="text-zinc-100">{telemetry?.operator?.plmn ?? "---"}</strong>
          </span>
          <span>
            {t.band}{" "}
            <strong className="text-sky-300">
              {primaryCell ? `${primaryCell.rat === "NR" ? "n" : "B"}${primaryCell.band}` : "---"}
            </strong>
          </span>
          <span>
            PCI <strong className="text-zinc-100">{primaryCell?.pci ?? "---"}</strong>
          </span>
          <span>
            {t.quality} <strong className="text-emerald-300">{quality}%</strong>
          </span>
        </div>
      </div>

      {/* Main Starlink-Style Smooth Bezier Topology Canvas */}
      <div className="relative flex flex-1 min-h-0 w-full items-center justify-center overflow-hidden px-2">
        <svg
          viewBox="0 0 860 395"
          preserveAspectRatio="xMidYMid meet"
          className="h-full max-h-full w-full select-none"
          role="img"
          aria-label="Live network topology of connected clients, ZTE F50, and serving cellular base station"
        >
          <defs>
            <linearGradient id="f50ChassisGrad" x1="0%" y1="0%" x2="0%" y2="100%">
              <stop offset="0%" stopColor="#161E2E" />
              <stop offset="55%" stopColor="#0D1320" />
              <stop offset="100%" stopColor="#080C15" />
            </linearGradient>
            <radialGradient id="towerGlow" cx="50%" cy="50%" r="50%">
              <stop offset="0%" stopColor={signalColor} stopOpacity="0.28" />
              <stop offset="65%" stopColor={signalColor} stopOpacity="0.06" />
              <stop offset="100%" stopColor={signalColor} stopOpacity="0" />
            </radialGradient>
            <radialGradient id="deviceGlow" cx="50%" cy="50%" r="50%">
              <stop offset="0%" stopColor="#FFFFFF" stopOpacity="0.14" />
              <stop offset="100%" stopColor="#FFFFFF" stopOpacity="0" />
            </radialGradient>
            <linearGradient id="radarCone" x1="0%" y1="0%" x2="100%" y2="100%">
              <stop offset="0%" stopColor={signalColor} stopOpacity="0.26" />
              <stop offset="100%" stopColor={signalColor} stopOpacity="0" />
            </linearGradient>
            <linearGradient id="trunkRailGrad" x1="0%" y1="0%" x2="100%" y2="0%">
              <stop offset="0%" stopColor="rgba(226,232,240,0.42)" />
              <stop offset="50%" stopColor="rgba(56,189,248,0.55)" />
              <stop offset="100%" stopColor="rgba(52,211,153,0.5)" />
            </linearGradient>
            <linearGradient id="clientRailGrad" x1="0%" y1="0%" x2="0%" y2="100%">
              <stop offset="0%" stopColor="rgba(148,163,184,0.38)" />
              <stop offset="50%" stopColor="rgba(56,189,248,0.34)" />
              <stop offset="100%" stopColor="rgba(226,232,240,0.45)" />
            </linearGradient>
            <filter id="photonGlow" x="-120%" y="-120%" width="340%" height="340%">
              <feGaussianBlur stdDeviation="2.6" result="blur" />
              <feMerge>
                <feMergeNode in="blur" />
                <feMergeNode in="SourceGraphic" />
              </feMerge>
            </filter>
          </defs>

          {/* Subtle horizon arc */}
          <path
            d="M 18 372 Q 430 330 842 372"
            fill="none"
            stroke="rgba(255,255,255,0.055)"
            strokeWidth="1"
          />

          {/* ================================================================ */}
          {/* 1. CLIENT <-> F50 SMOOTH CUBIC BEZIER RAILS + SPARSE PHOTONS     */}
          {/* ================================================================ */}
          {clientNodes.map((c, idx) => {
            const x1 = HUB_X
            const y1 = HUB_Y
            const x2 = c.x
            const y2 = c.y + 27
            const midY = (y1 + y2) / 2
            // Smooth S-curve with vertical tangents at both client port & F50 hub
            const railPath = `M ${x1} ${y1} C ${x1} ${midY}, ${x2} ${midY}, ${x2} ${y2}`
            // Subtle +/- 2.5px horizontal flank for DL (left) and UL (right) photons
            const dlMotionPath = `M ${x1 - 2.5} ${y1} C ${x1 - 2.5} ${midY}, ${x2 - 2.5} ${midY}, ${x2 - 2.5} ${y2}`
            const ulMotionPath = `M ${x2 + 2.5} ${y2} C ${x2 + 2.5} ${midY}, ${x1 + 2.5} ${midY}, ${x1 + 2.5} ${y1}`
            const phase = `${(idx * 0.7).toFixed(1)}s`
            const revPhase = `${(idx * 0.7 + 1.6).toFixed(1)}s`
            return (
              <g key={`curve-${c.mac}`}>
                {/* Soft subtle aura */}
                <path
                  d={railPath}
                  fill="none"
                  stroke="rgba(56,189,248,0.08)"
                  strokeWidth="4.5"
                  strokeLinecap="round"
                />
                {/* Single crisp rail */}
                <path
                  d={railPath}
                  fill="none"
                  stroke="url(#clientRailGrad)"
                  strokeWidth="1.25"
                  strokeLinecap="round"
                />
                {/* Client bottom connector anchor dot */}
                <circle cx={x2} cy={y2} r="2.3" fill="#0B111E" stroke="rgba(148,163,184,0.65)" strokeWidth="1" />

                {/* Sparse glowing photons along left (DL) and right (UL) flanks */}
                {c.active && (
                  <>
                    <g filter="url(#photonGlow)">
                      <circle r="3" fill="#38BDF8" fillOpacity="0.9">
                        <animateMotion dur="3.2s" begin={phase} repeatCount="indefinite" path={dlMotionPath} />
                      </circle>
                      <circle r="1.3" fill="#E0F2FE">
                        <animateMotion dur="3.2s" begin={phase} repeatCount="indefinite" path={dlMotionPath} />
                      </circle>
                    </g>
                    <g filter="url(#photonGlow)">
                      <circle r="2.8" fill="#10B981" fillOpacity="0.88">
                        <animateMotion dur="3.6s" begin={revPhase} repeatCount="indefinite" path={ulMotionPath} />
                      </circle>
                      <circle r="1.2" fill="#D1FAE5">
                        <animateMotion dur="3.6s" begin={revPhase} repeatCount="indefinite" path={ulMotionPath} />
                      </circle>
                    </g>
                  </>
                )}
              </g>
            )
          })}

          {/* F50 top hub junction dot when clients exist */}
          {clientNodes.length > 0 && (
            <circle cx={HUB_X} cy={HUB_Y} r="3" fill="#0B101B" stroke="#38BDF8" strokeWidth="1.3" />
          )}

          {/* ================================================================ */}
          {/* 2. F50 <-> BASE STATION SINGLE GRACEFUL ARC + GLOWING PHOTONS    */}
          {/* ================================================================ */}
          <g>
            {/* Soft outer glow */}
            <path
              d={trunkMainPath}
              fill="none"
              stroke={isOnline ? "rgba(56,189,248,0.12)" : "rgba(255,255,255,0.04)"}
              strokeWidth="6"
              strokeLinecap="round"
            />
            {/* Single sleek optical rail */}
            <path
              d={trunkMainPath}
              fill="none"
              stroke={isOnline ? "url(#trunkRailGrad)" : "rgba(255,255,255,0.16)"}
              strokeWidth="1.4"
              strokeLinecap="round"
            />

            {/* Endpoint anchor ports */}
            <circle cx={trunkX1} cy={F50_Y} r="2.6" fill="#0B101B" stroke="#94A3B8" strokeWidth="1.2" />

            {/* Sparse bi-directional glowing photons flanking top/bottom of single arc */}
            {isOnline && (
              <>
                {/* 2 staggered Downlink photons (Tower -> F50, Sky Blue) */}
                {["0s", `${(parseFloat(dlDur) / 2).toFixed(2)}s`].map((delay, i) => (
                  <g key={`dl-p-${i}`} filter="url(#photonGlow)">
                    <circle r="3.4" fill="#38BDF8" fillOpacity="0.92">
                      <animateMotion dur={dlDur} begin={delay} repeatCount="indefinite" path={trunkDlPath} />
                    </circle>
                    <circle r="1.5" fill="#F0F9FF">
                      <animateMotion dur={dlDur} begin={delay} repeatCount="indefinite" path={trunkDlPath} />
                    </circle>
                  </g>
                ))}
                {/* 2 staggered Uplink photons (F50 -> Tower, Emerald) */}
                {["0.4s", `${(parseFloat(ulDur) / 2 + 0.4).toFixed(2)}s`].map((delay, i) => (
                  <g key={`ul-p-${i}`} filter="url(#photonGlow)">
                    <circle r="3.1" fill="#10B981" fillOpacity="0.9">
                      <animateMotion dur={ulDur} begin={delay} repeatCount="indefinite" path={trunkUlPath} />
                    </circle>
                    <circle r="1.4" fill="#ECFDF5">
                      <animateMotion dur={ulDur} begin={delay} repeatCount="indefinite" path={trunkUlPath} />
                    </circle>
                  </g>
                ))}
              </>
            )}

            {/* Subtle speed readouts above/below the arc apex */}
            <text
              x={trunkMidX}
              y={trunkArcY - 10}
              textAnchor="middle"
              fill="#38BDF8"
              fontSize="10"
              fontFamily="ui-monospace, monospace"
              letterSpacing="0.7"
            >
              ▼ DL {formatBitsPerSec(telemetry?.link.rxBps ?? 0)}
            </text>
            <text
              x={trunkMidX}
              y={F50_Y + 12}
              textAnchor="middle"
              fill="#34D399"
              fontSize="10"
              fontFamily="ui-monospace, monospace"
              letterSpacing="0.7"
            >
              ▲ UL {formatBitsPerSec(telemetry?.link.txBps ?? 0)}
            </text>

            {/* Clean RF Signal HUD Card neatly below the arc */}
            <rect
              x={trunkMidX - 96}
              y={F50_Y + 26}
              width="192"
              height="48"
              rx="10"
              fill="rgba(7,11,18,0.88)"
              stroke="rgba(255,255,255,0.12)"
            />
            <text
              x={trunkMidX}
              y={F50_Y + 46}
              textAnchor="middle"
              fill="#F8FAFC"
              fontSize="12.5"
              fontWeight="700"
              fontFamily="ui-monospace, monospace"
            >
              {primaryCell?.rsrp !== undefined ? `${primaryCell.rsrp.toFixed(1)} dBm` : "-- dBm"}
            </text>
            <text
              x={trunkMidX}
              y={F50_Y + 63}
              textAnchor="middle"
              fill="#94A3B8"
              fontSize="9.5"
              fontFamily="ui-monospace, monospace"
            >
              RSRQ {primaryCell?.rsrq !== undefined ? `${primaryCell.rsrq.toFixed(1)}` : "--"} ·
              SINR {primaryCell?.sinr !== undefined ? `${primaryCell.sinr.toFixed(1)}` : "--"} dB
            </text>
          </g>

          {/* ================================================================ */}
          {/* 3. CONNECTED CLIENT DEVICE CARDS (TIDY UPPER HORIZONTAL ROW)     */}
          {/* ================================================================ */}
          {clientNodes.length === 0 ? (
            <g transform="translate(150, 56)">
              <rect
                x="0"
                y="0"
                width="160"
                height="30"
                rx="15"
                fill="rgba(15,23,42,0.55)"
                stroke="rgba(255,255,255,0.1)"
                strokeDasharray="3 4"
              />
              <text
                x="80"
                y="19"
                textAnchor="middle"
                fill="#64748B"
                fontSize="10"
                fontFamily="ui-monospace, system-ui"
              >
                {t.noClients}
              </text>
            </g>
          ) : (
            clientNodes.map((c) => {
              const displayName =
                c.hostname.length > 14 ? c.hostname.slice(0, 13) + "…" : c.hostname
              const macText = hideSensitive ? maskSecret(c.mac, 4, 4) : c.mac
              const tip = [
                c.hostname,
                c.ip,
                `MAC ${macText}`,
                c.connection.toUpperCase() + (c.interface ? ` (${c.interface})` : ""),
                c.signalDbm !== undefined ? `${c.signalDbm} dBm` : undefined,
                c.state,
              ]
                .filter(Boolean)
                .join(" · ")
              return (
                <g key={c.mac} transform={`translate(${c.x}, ${c.y})`}>
                  <title>{tip}</title>
                  <rect
                    x="-84"
                    y="-27"
                    width="168"
                    height="54"
                    rx="11"
                    fill="#0B111E"
                    stroke={c.active ? "rgba(255,255,255,0.2)" : "rgba(255,255,255,0.1)"}
                    strokeWidth="1.2"
                  />
                  {/* Device Icon */}
                  <rect
                    x="-73"
                    y="-17"
                    width="34"
                    height="34"
                    rx="8"
                    fill="rgba(255,255,255,0.04)"
                    stroke="rgba(255,255,255,0.09)"
                  />
                  <ClientGlyph type={c.deviceType} x={-56} y={0} />

                  {/* Hostname (plenty of room before top-right icon) */}
                  <text
                    x="-30"
                    y="-4"
                    fill="#F8FAFC"
                    fontSize="10.5"
                    fontWeight="600"
                    fontFamily="ui-monospace, system-ui, sans-serif"
                  >
                    {displayName}
                  </text>

                  {/* Client LAN IP */}
                  <text
                    x="-30"
                    y="13"
                    fill="#94A3B8"
                    fontSize="9.4"
                    fontFamily="ui-monospace, monospace"
                  >
                    {c.ip || "---"}
                  </text>

                  {/* Minimalist USB / Wi-Fi icon in top-right corner */}
                  <ConnIcon type={c.connection} x={70} y={-13} />

                  {/* Live status dot in bottom-right corner */}
                  <circle cx="70" cy="11" r="2.5" fill={c.active ? "#10B981" : "#64748B"} />
                </g>
              )
            })
          )}

          {/* ================================================================ */}
          {/* 4. BOTTOM-LEFT: TRUE-SCALE ZTE F50 (200x160 = 1.25:1) WITH INFO  */}
          {/* ================================================================ */}
          <g>
            <circle cx={F50_X} cy={F50_Y} r="118" fill="url(#deviceGlow)" />

            {/* Outer matte-obsidian F50 rounded pebble chassis (78.7mm x 62.8mm -> 200x160) */}
            <rect
              x={F50_X - F50_W / 2}
              y={F50_Y - F50_H / 2}
              width={F50_W}
              height={F50_H}
              rx="22"
              fill="url(#f50ChassisGrad)"
              stroke="rgba(255,255,255,0.28)"
              strokeWidth="1.6"
            />
            {/* Inner recessed OLED surface */}
            <rect
              x={F50_X - F50_W / 2 + 8}
              y={F50_Y - F50_H / 2 + 8}
              width={F50_W - 16}
              height={F50_H - 16}
              rx="15"
              fill="rgba(5,8,14,0.72)"
              stroke="rgba(255,255,255,0.08)"
              strokeWidth="1"
            />

            {/* Top bar inside F50: ZTE F50 5G + authentic dual status LEDs */}
            <text
              x={F50_X - 78}
              y={F50_Y - 52}
              fill="#F8FAFC"
              fontSize="12"
              fontWeight="700"
              letterSpacing="1.4"
              fontFamily="ui-monospace, system-ui, sans-serif"
            >
              ZTE F50
            </text>
            <rect
              x={F50_X - 15}
              y={F50_Y - 62}
              width="24"
              height="13"
              rx="6.5"
              fill="rgba(56,189,248,0.14)"
              stroke="rgba(56,189,248,0.4)"
              strokeWidth="0.8"
            />
            <text
              x={F50_X - 3}
              y={F50_Y - 53}
              textAnchor="middle"
              fill="#7DD3FC"
              fontSize="8"
              fontWeight="700"
              fontFamily="ui-monospace, monospace"
            >
              5G
            </text>
            {/* Dual-Stack IPv6 Badge when public IPv6 is active */}
            {egressV6Raw && (
              <g>
                <title>{`IPv6: ${hideSensitive ? formatCompactIPv6(egressV6Raw, true) : egressV6Raw}`}</title>
                <rect
                  x={F50_X + 13}
                  y={F50_Y - 62}
                  width={isDualStack ? "32" : "22"}
                  height="13"
                  rx="6.5"
                  fill="rgba(16,185,129,0.16)"
                  stroke="rgba(16,185,129,0.48)"
                  strokeWidth="0.8"
                />
                <text
                  x={F50_X + (isDualStack ? 29 : 24)}
                  y={F50_Y - 53}
                  textAnchor="middle"
                  fill="#6EE7B7"
                  fontSize="7.6"
                  fontWeight="700"
                  fontFamily="ui-monospace, monospace"
                >
                  {isDualStack ? "v4+v6" : "v6"}
                </text>
              </g>
            )}
            {/* Status LEDs: Cellular + Wi-Fi */}
            <circle
              cx={F50_X + 60}
              cy={F50_Y - 56}
              r="3"
              fill={isOnline ? "#10B981" : "#F59E0B"}
              filter="url(#photonGlow)"
            />
            <circle
              cx={F50_X + 73}
              cy={F50_Y - 56}
              r="3"
              fill="#38BDF8"
              filter="url(#photonGlow)"
            />

            {/* Hairline divider */}
            <line
              x1={F50_X - 80}
              y1={F50_Y - 41}
              x2={F50_X + 80}
              y2={F50_Y - 41}
              stroke="rgba(255,255,255,0.08)"
              strokeWidth="1"
            />

            {/* Active eSIM Profile row */}
            <text
              x={F50_X - 78}
              y={F50_Y - 22}
              fill="#64748B"
              fontSize="9"
              fontFamily="ui-monospace, monospace"
            >
              eSIM
            </text>
            <text
              x={F50_X + 78}
              y={F50_Y - 22}
              textAnchor="end"
              fill="#F1F5F9"
              fontSize="10"
              fontWeight="600"
              fontFamily="ui-monospace, system-ui, sans-serif"
            >
              {activeProfileName
                ? activeProfileName.length > 18
                  ? activeProfileName.slice(0, 17) + "…"
                  : activeProfileName
                : "---"}
            </text>

            {/* LAN IP row */}
            <text
              x={F50_X - 78}
              y={F50_Y - 3}
              fill="#64748B"
              fontSize="9"
              fontFamily="ui-monospace, monospace"
            >
              LAN
            </text>
            <text
              x={F50_X + 78}
              y={F50_Y - 3}
              textAnchor="end"
              fill="#CBD5E1"
              fontSize="10"
              fontFamily="ui-monospace, monospace"
            >
              {lanIP}
            </text>

            {/* Real-time Public Outbound IPv4 + Country Flag Pill embedded inside chassis */}
            <g>
              {egressTooltip && <title>{egressTooltip}</title>}
              <rect
                x={F50_X - 80}
                y={F50_Y + 9}
                width="160"
                height="24"
                rx="12"
                fill="rgba(15,23,42,0.92)"
                stroke={egressIPText ? "rgba(56,189,248,0.42)" : "rgba(255,255,255,0.12)"}
                strokeWidth="1"
              />
              <text
                x={F50_X}
                y={F50_Y + 24.5}
                textAnchor="middle"
                fill={egressIPText ? "#E0F2FE" : "#64748B"}
                fontSize="10"
                fontWeight="500"
                fontFamily="ui-monospace, system-ui, sans-serif"
              >
                {egressIPText
                  ? `${egressFlag} ${egressIPText}${egress?.country ? ` · ${egress.country}` : ""}`
                  : "🌐 --.--.--.--"}
              </text>
            </g>

            {/* Dual-Stack IPv6 line (or subtle hardware engraving when IPv4-only) */}
            {egressV6Text ? (
              <g>
                <title>{`IPv6: ${hideSensitive ? formatCompactIPv6(egressV6Raw, true) : egressV6Raw}`}</title>
                <rect
                  x={F50_X - 80}
                  y={F50_Y + 39}
                  width="160"
                  height="20"
                  rx="10"
                  fill="rgba(16,185,129,0.08)"
                  stroke="rgba(16,185,129,0.28)"
                  strokeWidth="0.8"
                />
                <text
                  x={F50_X}
                  y={F50_Y + 52}
                  textAnchor="middle"
                  fill="#6EE7B7"
                  fontSize="8.8"
                  fontFamily="ui-monospace, monospace"
                >
                  v6 {egressV6Text}
                </text>
              </g>
            ) : (
              <text
                x={F50_X}
                y={F50_Y + 55}
                textAnchor="middle"
                fill="#475569"
                fontSize="8.2"
                letterSpacing="1.8"
                fontFamily="ui-monospace, monospace"
              >
                {t.terminalLabel} · IPv4
              </text>
            )}
          </g>

          {/* ================================================================ */}
          {/* 5. BOTTOM-RIGHT: SERVING BASE STATION + NEIGHBOR CELL RADAR      */}
          {/* ================================================================ */}
          <g>
            <circle cx={TOWER_X} cy={TOWER_Y} r="90" fill="url(#towerGlow)" />
            {[30, 56, 82].map((r) => (
              <circle
                key={r}
                cx={TOWER_X}
                cy={TOWER_Y}
                r={r}
                fill="none"
                stroke="rgba(255,255,255,0.09)"
                strokeWidth="1"
                strokeDasharray={r === 56 ? "3 5" : undefined}
              />
            ))}

            {/* Rotating Starlink radar sweep wedge */}
            <g className="animate-radar" style={{ transformOrigin: `${TOWER_X}px ${TOWER_Y}px` }}>
              <path
                d={`M ${TOWER_X} ${TOWER_Y} L ${TOWER_X} ${TOWER_Y - 82} A 82 82 0 0 1 ${TOWER_X + 71} ${TOWER_Y - 41} Z`}
                fill="url(#radarCone)"
              />
            </g>

            {/* Neighbor cells plotted around serving tower */}
            {neighborNodes.map((n, i) => (
              <g key={`${n.rat}-${n.pci}-${i}`}>
                <line
                  x1={TOWER_X}
                  y1={TOWER_Y}
                  x2={n.x}
                  y2={n.y}
                  stroke="rgba(255,255,255,0.09)"
                  strokeWidth="0.8"
                  strokeDasharray="2 3"
                />
                <circle
                  cx={n.x}
                  cy={n.y}
                  r={n.rat === "nr" ? 4 : 3.2}
                  fill={n.rat === "nr" ? "#38BDF8" : "#A1A1AA"}
                  fillOpacity="0.9"
                />
                <text
                  x={n.x + 6}
                  y={n.y + 3}
                  fill="#94A3B8"
                  fontSize="8.5"
                  fontFamily="ui-monospace, monospace"
                >
                  {n.rat === "nr" ? `n${n.band}` : `B${n.band}`}·{n.pci}
                </text>
              </g>
            ))}

            {/* Serving Tower pulse ring */}
            {isOnline && (
              <circle
                cx={TOWER_X}
                cy={TOWER_Y}
                r="18"
                fill="none"
                stroke={signalColor}
                strokeWidth="1.5"
                className="animate-pulse-ring"
              />
            )}

            {/* Serving Tower core emblem */}
            <circle
              cx={TOWER_X}
              cy={TOWER_Y}
              r="20"
              fill="#0B1220"
              stroke={signalColor}
              strokeWidth="1.8"
            />
            <path
              d={`M${TOWER_X} ${TOWER_Y - 12} L${TOWER_X} ${TOWER_Y + 12} M${TOWER_X - 7} ${TOWER_Y + 12} L${TOWER_X} ${TOWER_Y - 7} L${TOWER_X + 7} ${TOWER_Y + 12} M${TOWER_X - 5} ${TOWER_Y + 6} L${TOWER_X + 5} ${TOWER_Y + 6}`}
              stroke="#F8FAFC"
              strokeWidth="1.6"
              strokeLinecap="round"
              strokeLinejoin="round"
              fill="none"
            />
            <circle cx={TOWER_X} cy={TOWER_Y - 12} r="2.2" fill={signalColor} />

            {/* Serving Tower Caption */}
            <text
              x={TOWER_X}
              y={TOWER_Y + 99}
              textAnchor="middle"
              fill="#E2E8F0"
              fontSize="10.5"
              fontWeight="600"
              letterSpacing="1.2"
            >
              {telemetry?.operator?.name?.split(" ")[0]?.toUpperCase() || t.servingCellFallback} ·{" "}
              {primaryCell ? `PCI ${primaryCell.pci}` : t.scanning}
            </text>
          </g>
        </svg>
      </div>

      {/* Bottom Live Throughput & Signal Telemetry Footer */}
      <div className="shrink-0 grid grid-cols-1 gap-3 border-t border-white/10 bg-black/30 px-4 py-3 sm:grid-cols-3 sm:items-center">
        <div className="flex items-center gap-6">
          <div>
            <div className="flex items-center gap-1.5 text-[11px] uppercase tracking-wider text-zinc-400">
              <ArrowDown className="size-3.5 text-sky-400" /> {t.downlink}
            </div>
            <div className="mt-0.5 font-mono text-lg font-semibold text-white tabular-nums">
              {formatBitsPerSec(telemetry?.link.rxBps ?? 0)}
            </div>
          </div>
          <div>
            <div className="flex items-center gap-1.5 text-[11px] uppercase tracking-wider text-zinc-400">
              <ArrowUp className="size-3.5 text-emerald-400" /> {t.uplink}
            </div>
            <div className="mt-0.5 font-mono text-lg font-semibold text-white tabular-nums">
              {formatBitsPerSec(telemetry?.link.txBps ?? 0)}
            </div>
          </div>
        </div>

        {/* Live throughput sparkline */}
        <div className="flex flex-col items-start sm:items-center">
          <svg viewBox="0 0 320 54" className="h-11 w-full max-w-[320px]">
            <path d={sparkline.dlPath} fill="none" stroke="#38BDF8" strokeWidth="2" strokeLinecap="round" />
            <path
              d={sparkline.ulPath}
              fill="none"
              stroke="#10B981"
              strokeWidth="1.5"
              strokeOpacity="0.85"
              strokeLinecap="round"
            />
          </svg>
        </div>

        <div className="flex flex-wrap items-center justify-start gap-3.5 text-xs text-zinc-400 sm:justify-end">
          <span className="inline-flex items-center gap-1.5 font-mono">
            <Laptop className="size-3.5 text-sky-400" />
            {t.clientsCount(clients.length)}
          </span>
          <span className="inline-flex items-center gap-1.5 font-mono">
            <Router className="size-3.5 text-zinc-500" />
            {displayWanIP}
          </span>
          <span className="inline-flex items-center gap-1.5 font-mono">
            <Radio className="size-3.5 text-zinc-500" />
            {t.neighborsCount(telemetry?.neighbors.length ?? 0)}
          </span>
          <span className="inline-flex items-center gap-1.5 font-mono">
            <Signal className="size-3.5 text-zinc-500" />
            {primaryCell?.bw || "BW --"}
          </span>
        </div>
      </div>
    </Card>
  )
}
