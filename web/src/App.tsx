import { useCallback, useEffect, useState } from "react"
import {
  Activity,
  Bell,
  Cpu,
  Eye,
  EyeOff,
  Languages,
  MessageSquareText,
  Radio,
  Satellite,
  Thermometer,
} from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { CarrierPanel } from "@/components/CarrierPanel"
import { EsimPanel } from "@/components/EsimPanel"
import { NotificationsPanel } from "@/components/NotificationsPanel"
import { SmsPanel } from "@/components/SmsPanel"
import { StarlinkLinkViz } from "@/components/StarlinkLinkViz"
import {
  api,
  type ChipResponse,
  type HealthResponse,
  type NotificationMetadata,
  type ProfileInfo,
  type SMSCardMeta,
  type TelemetrySnapshot,
} from "@/lib/api"
import { detectInitialLang, MESSAGES, type Lang } from "@/lib/i18n"
import { formatBytes, formatUptime, maskPhone } from "@/lib/utils"

export default function App() {
  const [lang, setLang] = useState<Lang>(detectInitialLang)
  const t = MESSAGES[lang]

  const toggleLang = () => {
    setLang((prev) => {
      const next: Lang = prev === "zh" ? "en" : "zh"
      try {
        localStorage.setItem("simdeck.lang", next)
      } catch {
        // ignore storage errors
      }
      return next
    })
  }

  const [health, setHealth] = useState<HealthResponse | null>(null)
  const [telemetry, setTelemetry] = useState<TelemetrySnapshot | null>(null)
  const [history, setHistory] = useState<{ rx: number; tx: number }[]>([])

  const [se, setSE] = useState("default")
  const [chip, setChip] = useState<ChipResponse | null>(null)
  const [profiles, setProfiles] = useState<ProfileInfo[]>([])
  const [notifications, setNotifications] = useState<NotificationMetadata[]>([])
  const [cardMeta, setCardMeta] = useState<Record<string, SMSCardMeta>>({})
  const [esimLoading, setEsimLoading] = useState(false)
  const [hideSensitive, setHideSensitive] = useState(true)

  const [toast, setToast] = useState<{ msg: string; isError?: boolean } | null>(null)

  const showToast = useCallback((msg: string, isError = false) => {
    setToast({ msg, isError })
    setTimeout(() => {
      setToast((prev) => (prev?.msg === msg ? null : prev))
    }, 4500)
  }, [])

  const loadEsimData = useCallback(async () => {
    setEsimLoading(true)
    try {
      const data = await api.overview(se)
      setChip(data.chip)
      setProfiles(data.profiles ?? [])
      setNotifications(data.notifications ?? [])
      setCardMeta(data.cardMeta ?? {})
    } catch (e) {
      showToast(MESSAGES[lang].toastEuiccErr((e as Error).message), true)
    } finally {
      setEsimLoading(false)
    }
  }, [se, lang, showToast])

  useEffect(() => {
    api.health().then(setHealth).catch(() => {})
  }, [])

  useEffect(() => {
    loadEsimData()
  }, [loadEsimData])

  // Subscribe to live Server-Sent Events telemetry stream (skip React updates while tab is hidden)
  useEffect(() => {
    let latestHidden: TelemetrySnapshot | null = null
    const es = new EventSource("/api/telemetry/stream")
    es.addEventListener("telemetry", (ev) => {
      try {
        const snap = JSON.parse((ev as MessageEvent).data) as TelemetrySnapshot
        if (document.hidden) {
          latestHidden = snap
          return
        }
        setTelemetry(snap)
        setHistory((prev) => [
          ...prev.slice(-31),
          { rx: snap.link.rxBps, tx: snap.link.txBps },
        ])
      } catch {
        // ignore malformed frame
      }
    })
    const onVisibility = () => {
      if (!document.hidden && latestHidden) {
        const snap = latestHidden
        latestHidden = null
        setTelemetry(snap)
        setHistory((prev) => [
          ...prev.slice(-31),
          { rx: snap.link.rxBps, tx: snap.link.txBps },
        ])
      }
    }
    document.addEventListener("visibilitychange", onVisibility)
    return () => {
      document.removeEventListener("visibilitychange", onVisibility)
      es.close()
    }
  }, [])

  const activeProfile = profiles.find((p) => p.profileState === "enabled")
  const maxTemp = telemetry?.system.thermals?.reduce(
    (m, r) => Math.max(m, r.tempC),
    0
  )

  return (
    <div className="flex h-dvh w-screen flex-col overflow-hidden">
      {/* Top Starlink-Style App Bar */}
      <header className="shrink-0 z-30 border-b border-white/10 bg-[#05070B]/95">
        <div className="flex items-center justify-between gap-3 px-4 py-2.5 sm:px-5">
          <div className="flex items-center gap-3 min-w-0">
            <div className="flex size-8 items-center justify-center rounded-lg border border-white/15 bg-white text-zinc-950 shrink-0">
              <Satellite className="size-4" />
            </div>
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <span className="text-sm font-bold tracking-[0.22em] text-white uppercase">
                  SIMDECK
                </span>
                <Badge variant="outline" className="font-mono text-[10px]">
                  {health?.version ?? "v0.1"}
                </Badge>
                {health?.demo && (
                  <Badge variant="warning" className="font-mono text-[10px]">
                    {t.demoMode}
                  </Badge>
                )}
              </div>
              <p className="truncate text-[11px] text-zinc-400">{t.subtitle}</p>
            </div>
          </div>

          <div className="flex items-center gap-2.5 shrink-0">
            <div className="hidden items-center gap-5 font-mono text-xs text-zinc-400 xl:flex">
              <span>
                {t.uptime}{" "}
                <strong className="text-zinc-100">
                  {telemetry ? formatUptime(telemetry.system.uptimeSeconds) : "--"}
                </strong>
              </span>
              <span>
                {t.temp}{" "}
                <strong className={maxTemp && maxTemp > 65 ? "text-amber-300" : "text-zinc-100"}>
                  {maxTemp ? `${maxTemp.toFixed(1)}°C` : "--"}
                </strong>
              </span>
              <span>
                {t.traffic}{" "}
                <strong className="text-zinc-100">
                  {telemetry
                    ? formatBytes(telemetry.link.rxBytes + telemetry.link.txBytes)
                    : "--"}
                </strong>
              </span>
            </div>

            <Button
              variant="outline"
              size="sm"
              onClick={toggleLang}
              title={lang === "zh" ? "Switch to English" : "切换为中文"}
              className="gap-1.5 font-mono text-xs"
            >
              <Languages className="size-3.5 text-zinc-300" />
              <span>{lang === "zh" ? "EN" : "中文"}</span>
            </Button>

            <Button
              variant="outline"
              size="sm"
              onClick={() => setHideSensitive((v) => !v)}
              title={hideSensitive ? t.privacyTitleHidden : t.privacyTitleShown}
              className="gap-1.5 font-mono text-xs"
            >
              {hideSensitive ? (
                <>
                  <EyeOff className="size-3.5 text-sky-400" />
                  <span className="hidden sm:inline">{t.privacyHidden}</span>
                </>
              ) : (
                <>
                  <Eye className="size-3.5 text-amber-400" />
                  <span className="hidden sm:inline">{t.privacyShown}</span>
                </>
              )}
            </Button>
          </div>
        </div>
      </header>

      {/* Floating Global Toast (always visible) */}
      {toast && (
        <div
          className={`fixed bottom-5 right-5 z-50 max-w-md rounded-lg border px-4 py-3 text-xs font-medium shadow-2xl backdrop-blur-md ${
            toast.isError
              ? "border-rose-500/50 bg-[#1B0B10]/95 text-rose-200"
              : "border-emerald-500/50 bg-[#081A14]/95 text-emerald-200"
          }`}
        >
          {toast.msg}
        </div>
      )}

      {/* Split-Screen Desktop Web App Shell (zero outer page scroll) */}
      <main className="grid flex-1 min-h-0 grid-cols-1 gap-3.5 overflow-y-auto p-3.5 lg:grid-cols-[minmax(0,1fr)_380px] xl:grid-cols-[minmax(0,1fr)_410px] lg:overflow-hidden sm:p-4">
        {/* LEFT PANE: Starlink Live Link Topology + Pinned KPI Telemetry Strip */}
        <section className="flex min-h-0 flex-col gap-3 lg:overflow-hidden">
          <StarlinkLinkViz
            telemetry={telemetry}
            history={history}
            activeProfileName={activeProfile?.profileNickname || activeProfile?.profileName}
            hideSensitive={hideSensitive}
            t={t}
          />

          {/* Compact 4-Card KPI Telemetry Strip */}
          <div className="shrink-0 grid grid-cols-2 gap-2.5 xl:grid-cols-4">
            <Card className="gap-0">
              <CardContent className="p-3.5">
                <div className="flex items-center justify-between text-[10px] uppercase tracking-wider text-zinc-400">
                  <span className="truncate">{t.activeEsim}</span>
                  <Cpu className="size-3.5 text-sky-400 shrink-0" />
                </div>
                <div className="mt-1 truncate text-sm font-semibold text-white">
                  {activeProfile?.profileNickname || activeProfile?.profileName || t.none}
                </div>
                <div className="mt-0.5 truncate font-mono text-[11px] text-zinc-500">
                  {activeProfile && cardMeta[activeProfile.iccid]?.msisdn
                    ? hideSensitive
                      ? maskPhone(cardMeta[activeProfile.iccid].msisdn)
                      : cardMeta[activeProfile.iccid].msisdn
                    : activeProfile?.serviceProviderName || t.installedCount(profiles.length)}
                </div>
              </CardContent>
            </Card>

            <Card className="gap-0">
              <CardContent className="p-3.5">
                <div className="flex items-center justify-between text-[10px] uppercase tracking-wider text-zinc-400">
                  <span className="truncate">{t.servingCarrier}</span>
                  <Radio className="size-3.5 text-emerald-400 shrink-0" />
                </div>
                <div className="mt-1 truncate text-sm font-semibold text-white">
                  {telemetry?.operator?.name || t.searching}
                </div>
                <div className="mt-0.5 truncate font-mono text-[11px] text-zinc-500">
                  {telemetry?.operator?.actName || "--"} · {telemetry?.operator?.plmn || "--"}
                </div>
              </CardContent>
            </Card>

            <Card className="gap-0">
              <CardContent className="p-3.5">
                <div className="flex items-center justify-between text-[10px] uppercase tracking-wider text-zinc-400">
                  <span className="truncate">{t.thermalSoc}</span>
                  <Thermometer className="size-3.5 text-amber-400 shrink-0" />
                </div>
                <div className="mt-1 font-mono text-sm font-semibold text-white">
                  {maxTemp ? `${maxTemp.toFixed(1)} °C` : "--"}
                </div>
                <div className="mt-0.5 truncate font-mono text-[11px] text-zinc-500">
                  CPU {telemetry?.system.cpuPercent.toFixed(1) ?? "0.0"}% · RAM{" "}
                  {telemetry
                    ? `${Math.round(
                        ((telemetry.system.memTotalKb - telemetry.system.memAvailKb) /
                          Math.max(1, telemetry.system.memTotalKb)) *
                          100
                      )}%`
                    : "--"}
                </div>
              </CardContent>
            </Card>

            <Card className="gap-0">
              <CardContent className="p-3.5">
                <div className="flex items-center justify-between text-[10px] uppercase tracking-wider text-zinc-400">
                  <span className="truncate">{t.pendingAlerts}</span>
                  <Activity className="size-3.5 text-sky-400 shrink-0" />
                </div>
                <div className="mt-1 font-mono text-sm font-semibold text-white">
                  {t.notificationsCount(notifications.length)}
                </div>
                <div className="mt-0.5 truncate font-mono text-[11px] text-zinc-500">
                  {chip
                    ? t.freeNvm(formatBytes(chip.euiccInfo2.extCardResource.freeNonVolatileMemory))
                    : t.loadingEuicc}
                </div>
              </CardContent>
            </Card>
          </div>
        </section>

        {/* RIGHT PANE: Compact Docked Control & Management Inspector (internally scrollable) */}
        <aside className="flex min-h-0 flex-col overflow-hidden rounded-xl border border-white/10 bg-[#080C14]/95 shadow-xl">
          <Tabs defaultValue="esim" className="flex flex-1 min-h-0 flex-col gap-0">
            <div className="shrink-0 border-b border-white/10 bg-black/30 px-2.5 py-2">
              <TabsList className="grid w-full grid-cols-4 h-9">
                <TabsTrigger value="esim" className="px-1 text-[11px] gap-1">
                  <Cpu className="size-3.5 shrink-0" />
                  <span className="truncate">{t.tabEsim(profiles.length)}</span>
                </TabsTrigger>
                <TabsTrigger value="sms" className="px-1 text-[11px] gap-1">
                  <MessageSquareText className="size-3.5 shrink-0" />
                  <span className="truncate">{t.tabSms}</span>
                  {(telemetry?.smsUnread ?? 0) > 0 && (
                    <span className="rounded-full bg-sky-400 px-1 text-[10px] font-bold text-zinc-950">
                      {telemetry?.smsUnread}
                    </span>
                  )}
                </TabsTrigger>
                <TabsTrigger value="radio" className="px-1 text-[11px] gap-1">
                  <Radio className="size-3.5 shrink-0" />
                  <span className="truncate">{t.tabRadio}</span>
                </TabsTrigger>
                <TabsTrigger value="notifications" className="px-1 text-[11px] gap-1">
                  <Bell className="size-3.5 shrink-0" />
                  <span className="truncate">{t.tabNotifications}</span>
                  {notifications.length > 0 && (
                    <span className="rounded-full bg-amber-400 px-1 text-[10px] font-bold text-zinc-950">
                      {notifications.length}
                    </span>
                  )}
                </TabsTrigger>
              </TabsList>
            </div>

            <div className="app-scroll flex-1 min-h-0 overflow-y-auto p-3">
              <TabsContent value="esim" className="mt-0">
                <EsimPanel
                  key={`esim-${hideSensitive}`}
                  se={se}
                  onSelectSE={setSE}
                  chip={chip}
                  profiles={profiles}
                  cardMeta={cardMeta}
                  loading={esimLoading}
                  hideSensitive={hideSensitive}
                  t={t}
                  onRefresh={loadEsimData}
                  onToast={showToast}
                />
              </TabsContent>

              <TabsContent value="sms" className="mt-0">
                <SmsPanel
                  key={`sms-${hideSensitive}`}
                  profiles={profiles}
                  hideSensitive={hideSensitive}
                  smsUnreadHint={telemetry?.smsUnread}
                  t={t}
                  onToast={showToast}
                />
              </TabsContent>

              <TabsContent value="radio" className="mt-0">
                <CarrierPanel
                  key={`radio-${hideSensitive}`}
                  telemetry={telemetry}
                  hideSensitive={hideSensitive}
                  t={t}
                  onToast={showToast}
                />
              </TabsContent>

              <TabsContent value="notifications" className="mt-0">
                <NotificationsPanel
                  key={`notif-${hideSensitive}`}
                  se={se}
                  notifications={notifications}
                  hideSensitive={hideSensitive}
                  t={t}
                  onRefresh={loadEsimData}
                  onToast={showToast}
                />
              </TabsContent>
            </div>
          </Tabs>
        </aside>
      </main>
    </div>
  )
}
