import { useEffect, useState } from "react"
import { Antenna, Eye, EyeOff, Globe, RadioTower, RefreshCw } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import {
  api,
  type NetworkOperatorOption,
  type ServingCell,
  type TelemetrySnapshot,
} from "@/lib/api"
import type { Messages } from "@/lib/i18n"
import { maskSecret } from "@/lib/utils"

interface Props {
  telemetry: TelemetrySnapshot | null
  hideSensitive: boolean
  t: Messages
  onToast: (msg: string, isError?: boolean) => void
}

function CellDetailCard({
  title,
  cell,
  hideSensitive,
  t,
}: {
  title: string
  cell?: ServingCell
  hideSensitive: boolean
  t: Messages
}) {
  const [override, setOverride] = useState<boolean | null>(null)
  const masked = override ?? hideSensitive

  if (!cell) {
    return (
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-sm">
            <RadioTower className="size-4 text-zinc-500" /> {title}
          </CardTitle>
          <CardDescription>{t.notCamped}</CardDescription>
        </CardHeader>
      </Card>
    )
  }

  const nodeCellVal = masked
    ? `${cell.nodeId ? maskSecret(cell.nodeId, 1, 1) : "--"} / ${cell.cellId ? "•••" : "--"}`
    : `${cell.nodeId || "--"} / ${cell.cellId || "--"}`
  const tacVal = masked ? (cell.tac ? "••••" : "--") : cell.tac || "--"

  const rows = [
    [t.band, `${cell.rat === "NR" ? "n" : "B"}${cell.band}`],
    ["ARFCN", String(cell.arfcn)],
    ["PCI", String(cell.pci)],
    [t.bandwidth, cell.bw || "--"],
    ["RSRP", cell.rsrp !== undefined ? `${cell.rsrp.toFixed(1)} dBm` : "--"],
    ["RSRQ", cell.rsrq !== undefined ? `${cell.rsrq.toFixed(1)} dB` : "--"],
    ["SINR", cell.sinr !== undefined ? `${cell.sinr.toFixed(1)} dB` : "--"],
    [t.nodeCell, nodeCellVal],
    ["TAC", tacVal],
    ["MCS (DL / UL)", `${cell.dlMcs ?? "--"} / ${cell.ulMcs ?? "--"}`],
  ]

  return (
    <Card>
      <CardHeader className="pb-2">
        <div className="flex items-center justify-between">
          <CardTitle className="flex items-center gap-2 text-sm">
            <RadioTower className="size-4 text-sky-400" /> {title}
          </CardTitle>
          <div className="flex items-center gap-1.5">
            <button
              onClick={() => setOverride(!masked)}
              className="rounded p-1 text-zinc-400 hover:bg-white/10 hover:text-white cursor-pointer"
              title={masked ? t.showCellIds : t.hideCellIds}
            >
              {masked ? <Eye className="size-3.5" /> : <EyeOff className="size-3.5" />}
            </button>
            {cell.ca && <Badge variant="info">{cell.ca}</Badge>}
            <Badge variant="secondary" className="font-mono">
              {cell.rat === "NR" ? `n${cell.band}` : `B${cell.band}`}
            </Badge>
          </div>
        </div>
      </CardHeader>
      <CardContent>
        <div className="grid grid-cols-2 gap-x-6 gap-y-2 font-mono text-xs">
          {rows.map(([k, v]) => (
            <div key={k} className="flex items-center justify-between border-b border-white/6 py-1">
              <span className="text-zinc-500">{k}</span>
              <span className="text-zinc-100">{v}</span>
            </div>
          ))}
        </div>
      </CardContent>
    </Card>
  )
}

export function CarrierPanel({ telemetry, hideSensitive, t, onToast }: Props) {
  const [scanning, setScanning] = useState(false)
  const [scanSec, setScanSec] = useState(0)
  const [switching, setSwitching] = useState<string | null>(null)
  const [redialing, setRedialing] = useState(false)
  const [operators, setOperators] = useState<NetworkOperatorOption[]>([])

  const handleRedial = async () => {
    setRedialing(true)
    try {
      await api.redialNetwork()
      onToast(t.toastRedialDone)
    } catch (e) {
      onToast((e as Error).message, true)
    } finally {
      setRedialing(false)
    }
  }

  useEffect(() => {
    if (!scanning) {
      setScanSec(0)
      return
    }
    const timer = setInterval(() => setScanSec((s) => s + 1), 1000)
    return () => clearInterval(timer)
  }, [scanning])

  const quickPresets = [
    { plmn: "46011", label: "CT 46011" },
    { plmn: "46001", label: "CU 46001" },
    { plmn: "46000", label: "CM 46000" },
    { plmn: "46015", label: "CBN 46015" },
  ]

  const handleScan = async () => {
    setScanning(true)
    try {
      const res = await api.scanOperators()
      setOperators(res.operators ?? [])
      onToast(t.toastFoundPlmns(res.operators?.length ?? 0))
    } catch (e) {
      onToast((e as Error).message, true)
    } finally {
      setScanning(false)
    }
  }

  const handleSelect = async (opts: { auto?: boolean; plmn?: string; act?: number }) => {
    const key = opts.auto ? "auto" : opts.plmn ?? ""
    setSwitching(key)
    try {
      await api.selectOperator(opts)
      onToast(opts.auto ? t.toastSwitchedAuto : t.toastSwitchedPlmn(opts.plmn ?? ""))
    } catch (e) {
      onToast((e as Error).message, true)
    } finally {
      setSwitching(null)
    }
  }

  return (
    <div className="space-y-3">
      <div className="grid grid-cols-1 gap-3">
        <CellDetailCard title={t.nrServingCell} cell={telemetry?.nr} hideSensitive={hideSensitive} t={t} />
        <CellDetailCard title={t.lteServingCell} cell={telemetry?.lte} hideSensitive={hideSensitive} t={t} />
      </div>

      <div className="grid grid-cols-1 gap-3">
        {/* Neighbor Cells Table */}
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-sm">
              <Antenna className="size-4 text-sky-400" />
              {t.neighborStations(telemetry?.neighbors.length ?? 0)}
            </CardTitle>
            <CardDescription>{t.neighborStationsDesc}</CardDescription>
          </CardHeader>
          <CardContent>
            {!telemetry?.neighbors.length ? (
              <div className="rounded-lg border border-dashed border-white/10 py-8 text-center text-xs text-zinc-500">
                {t.noNeighbors}
              </div>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-left font-mono text-xs">
                  <thead className="border-b border-white/10 text-[10px] uppercase text-zinc-500">
                    <tr>
                      <th className="py-2">RAT</th>
                      <th className="py-2">{t.band}</th>
                      <th className="py-2">PCI</th>
                      <th className="py-2">ARFCN</th>
                      <th className="py-2 text-right">RSRP</th>
                      <th className="py-2 text-right">RSRQ</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-white/6">
                    {[...telemetry.neighbors]
                      .sort((a, b) => b.rsrp - a.rsrp)
                      .map((n, i) => (
                        <tr key={`${n.rat}-${n.pci}-${i}`} className="text-zinc-200">
                          <td className="py-2 uppercase">
                            <Badge variant={n.rat === "nr" ? "info" : "secondary"}>{n.rat}</Badge>
                          </td>
                          <td className="py-2">{n.rat === "nr" ? `n${n.band}` : `B${n.band}`}</td>
                          <td className="py-2">{n.pci}</td>
                          <td className="py-2 text-zinc-400">{n.arfcn}</td>
                          <td className="py-2 text-right text-sky-300">{n.rsrp.toFixed(1)}</td>
                          <td className="py-2 text-right text-zinc-400">{n.rsrq.toFixed(1)}</td>
                        </tr>
                      ))}
                  </tbody>
                </table>
              </div>
            )}
          </CardContent>
        </Card>

        {/* Carrier / PLMN Selector */}
        <Card>
          <CardHeader className="flex flex-wrap flex-row items-center justify-between gap-2">
            <div className="min-w-0">
              <CardTitle className="flex items-center gap-2 text-sm">
                <Globe className="size-4 text-sky-400 shrink-0" />
                {t.carrierTitle}
              </CardTitle>
              <CardDescription className="mt-1">{t.carrierDesc}</CardDescription>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              <Button
                size="sm"
                variant="outline"
                disabled={redialing || switching !== null || scanning}
                onClick={handleRedial}
              >
                <RefreshCw className={`size-3.5 ${redialing ? "animate-spin" : ""}`} />
                {redialing ? t.redialingWan : t.redialWan}
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={switching !== null || scanning || redialing}
                onClick={() => handleSelect({ auto: true })}
              >
                {t.autoSelect}
              </Button>
              <Button size="sm" onClick={handleScan} disabled={scanning || switching !== null || redialing}>
                <RefreshCw className={`size-3.5 ${scanning ? "animate-spin" : ""}`} />
                {scanning ? t.scanningPlmns(scanSec) : t.scanPlmns}
              </Button>
            </div>
          </CardHeader>
          <CardContent className="space-y-3">
            {/* Quick-lock PLMN presets */}
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="text-[11px] text-zinc-500 mr-1">{t.quickSwitchLabel}:</span>
              {quickPresets.map((p) => {
                const isCur = telemetry?.operator?.plmn === p.plmn
                return (
                  <Button
                    key={p.plmn}
                    size="sm"
                    variant={isCur ? "secondary" : "outline"}
                    className="h-7 px-2 font-mono text-[11px]"
                    disabled={switching !== null || scanning}
                    onClick={() => handleSelect({ plmn: p.plmn })}
                  >
                    {switching === p.plmn ? t.switching : p.label}
                  </Button>
                )
              })}
            </div>

            {scanning ? (
              <div className="rounded-lg border border-sky-500/25 bg-sky-500/5 py-6 px-4 text-center text-xs text-sky-200">
                <RefreshCw className="mx-auto mb-2 size-4 animate-spin text-sky-400" />
                {t.scanRunningHint(scanSec)}
              </div>
            ) : operators.length === 0 ? (
              <div className="rounded-lg border border-dashed border-white/10 py-6 px-3 text-center text-xs text-zinc-500">
                {t.scanHint}
              </div>
            ) : (
              <div className="space-y-2">
                {operators.map((op) => (
                  <div
                    key={`${op.plmn}-${op.act}`}
                    className="flex items-center justify-between rounded-lg border border-white/10 bg-black/25 px-3 py-2.5"
                  >
                    <div>
                      <div className="flex items-center gap-2 text-xs font-medium text-white">
                        <span>{op.longName || op.plmn}</span>
                        <Badge
                          variant={
                            op.status === 2
                              ? "success"
                              : op.status === 3
                                ? "destructive"
                                : "secondary"
                          }
                        >
                          {t.opStatus[op.statusName] ?? op.statusName}
                        </Badge>
                      </div>
                      <div className="font-mono text-[11px] text-zinc-400">
                        PLMN {op.plmn} · {op.actName}
                      </div>
                    </div>
                    <Button
                      size="sm"
                      variant={op.status === 2 ? "secondary" : "outline"}
                      disabled={switching !== null || op.status === 3}
                      onClick={() => handleSelect({ plmn: op.plmn, act: op.act })}
                    >
                      {switching === op.plmn
                        ? t.switching
                        : op.status === 2
                          ? t.connected
                          : t.select}
                    </Button>
                  </div>
                ))}
              </div>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  )
}
