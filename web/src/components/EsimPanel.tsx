import { memo, useState } from "react"
import {
  Check,
  Copy,
  Cpu,
  Download,
  Eye,
  EyeOff,
  Pencil,
  Power,
  PowerOff,
  RefreshCw,
  ShieldAlert,
  Trash2,
} from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { Input, Label, Progress, Switch } from "@/components/ui/form-primitives"
import { api, type ChipResponse, type ProfileInfo, type SMSCardMeta } from "@/lib/api"
import type { Messages } from "@/lib/i18n"
import { formatBytes, maskPhone, maskSecret } from "@/lib/utils"

interface Props {
  se: string
  onSelectSE: (se: string) => void
  chip: ChipResponse | null
  profiles: ProfileInfo[]
  cardMeta: Record<string, SMSCardMeta>
  loading: boolean
  hideSensitive: boolean
  t: Messages
  onRefresh: () => Promise<void>
  onToast: (msg: string, isError?: boolean) => void
}

export const EsimPanel = memo(function EsimPanel({
  se,
  onSelectSE,
  chip,
  profiles,
  cardMeta,
  loading,
  hideSensitive,
  t,
  onRefresh,
  onToast,
}: Props) {
  const [busyId, setBusyId] = useState<string | null>(null)
  const [redialing, setRedialing] = useState(false)
  const [copiedEid, setCopiedEid] = useState(false)
  const [eidOverride, setEidOverride] = useState<boolean | null>(null)
  const [iccidOverrides, setIccidOverrides] = useState<Record<string, boolean>>({})
  const [phoneOverrides, setPhoneOverrides] = useState<Record<string, boolean>>({})

  const eidMasked = eidOverride ?? hideSensitive
  const isIccidMasked = (iccid: string) => iccidOverrides[iccid] ?? hideSensitive
  const toggleIccidReveal = (iccid: string) => {
    setIccidOverrides((prev) => ({ ...prev, [iccid]: !(prev[iccid] ?? hideSensitive) }))
  }
  const isPhoneMasked = (iccid: string) => phoneOverrides[iccid] ?? hideSensitive
  const togglePhoneReveal = (iccid: string) => {
    setPhoneOverrides((prev) => ({ ...prev, [iccid]: !(prev[iccid] ?? hideSensitive) }))
  }

  // Download dialog state
  const [dlOpen, setDlOpen] = useState(false)
  const [dlMode, setDlMode] = useState<"lpa" | "manual">("lpa")
  const [activationCode, setActivationCode] = useState("")
  const [smdp, setSmdp] = useState("")
  const [matchingId, setMatchingId] = useState("")
  const [confirmCode, setConfirmCode] = useState("")
  const [imei, setImei] = useState("")
  const [insecureTls, setInsecureTls] = useState(true)
  const [dlRunning, setDlRunning] = useState(false)
  const [dlPercent, setDlPercent] = useState(0)
  const [dlStage, setDlStage] = useState("")

  // Edit dialog state (Nickname + Phone/MSISDN)
  const [renameTarget, setRenameTarget] = useState<ProfileInfo | null>(null)
  const [nicknameDraft, setNicknameDraft] = useState("")
  const [msisdnDraft, setMsisdnDraft] = useState("")

  // Delete confirmation state
  const [deleteTarget, setDeleteTarget] = useState<ProfileInfo | null>(null)

  const copyEid = async () => {
    if (!chip?.eid) return
    await navigator.clipboard?.writeText(chip.eid)
    setCopiedEid(true)
    setTimeout(() => setCopiedEid(false), 1500)
  }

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

  const handleToggle = async (p: ProfileInfo, enable: boolean) => {
    setBusyId(p.iccid)
    try {
      const label = p.profileNickname || p.profileName || p.iccid
      if (enable) {
        const res = await api.enableProfile(p.iccid, se, true)
        if (!res.ok) throw new Error(`eUICC returned status code ${res.code}`)
        if (res.redialErr) {
          onToast(`${t.toastEnabled(label)} (${res.redialErr})`, true)
        } else {
          onToast(t.toastEnabledRedialed(label))
        }
      } else {
        const res = await api.disableProfile(p.iccid, se)
        if (!res.ok) throw new Error(`eUICC returned status code ${res.code}`)
        onToast(t.toastDisabled(label))
      }
      await onRefresh()
    } catch (e) {
      onToast((e as Error).message, true)
    } finally {
      setBusyId(null)
    }
  }

  const handleDelete = async () => {
    if (!deleteTarget) return
    setBusyId(deleteTarget.iccid)
    try {
      const res = await api.deleteProfile(deleteTarget.iccid, se)
      if (!res.ok) throw new Error(`Delete returned status code ${res.code}`)
      const label = deleteTarget.profileNickname || deleteTarget.profileName || deleteTarget.iccid
      onToast(t.toastDeleted(label))
      setDeleteTarget(null)
      await onRefresh()
    } catch (e) {
      onToast((e as Error).message, true)
    } finally {
      setBusyId(null)
    }
  }

  const handleRename = async () => {
    if (!renameTarget) return
    setBusyId(renameTarget.iccid)
    try {
      const prevNick = renameTarget.profileNickname || ""
      const prevMsisdn = cardMeta[renameTarget.iccid]?.msisdn || ""
      if (nicknameDraft !== prevNick) {
        const res = await api.setNickname(renameTarget.iccid, nicknameDraft, se)
        if (!res.ok) throw new Error(`SetNickname returned code ${res.code}`)
      }
      if (msisdnDraft.trim() !== prevMsisdn) {
        await api.setCardMsisdn(renameTarget.iccid, msisdnDraft.trim())
      }
      onToast(t.toastCardUpdated)
      setRenameTarget(null)
      await onRefresh()
    } catch (e) {
      onToast((e as Error).message, true)
    } finally {
      setBusyId(null)
    }
  }

  const canDownload =
    dlMode === "lpa" ? activationCode.trim().length > 0 : smdp.trim().length > 0

  const handleSmdpInput = (val: string) => {
    const trimmed = val.trim()
    // Auto-parse if user pastes a full LPA:1$... string into the SM-DP+ box
    if (trimmed.toUpperCase().startsWith("LPA:1$") || trimmed.startsWith("1$")) {
      const parts = trimmed.replace(/^LPA:/i, "").split("$")
      if (parts[1]) setSmdp(parts[1].trim())
      if (parts[2] !== undefined) setMatchingId(parts[2].trim())
      return
    }
    setSmdp(val)
  }

  const handleDownload = async () => {
    if (!canDownload) return
    setDlRunning(true)
    setDlPercent(5)
    setDlStage(t.startingSession)
    try {
      await api.downloadProfile(
        {
          activationCode: dlMode === "lpa" ? activationCode.trim() : undefined,
          smdp: dlMode === "manual" ? smdp.trim() : undefined,
          matchingId: dlMode === "manual" ? matchingId.trim() || undefined : undefined,
          confirmationCode: confirmCode.trim() || undefined,
          imei: imei.trim() || undefined,
          se,
          insecureTls,
        },
        (ev) => {
          if (typeof ev.percent === "number") setDlPercent(ev.percent)
          if (ev.stage) {
            setDlStage(ev.detail ? `${ev.stage} (${ev.detail})` : ev.stage)
          }
        }
      )
      setDlPercent(100)
      setDlStage(t.installedSuccess)
      onToast(t.installedToast)
      setActivationCode("")
      setSmdp("")
      setMatchingId("")
      setConfirmCode("")
      setTimeout(() => {
        setDlOpen(false)
        setDlRunning(false)
      }, 800)
      await onRefresh()
    } catch (e) {
      onToast((e as Error).message, true)
      setDlRunning(false)
    }
  }

  const freeNvm = chip?.euiccInfo2?.extCardResource?.freeNonVolatileMemory ?? 0

  return (
    <div className="space-y-4">
      {/* eUICC Hardware Status & Controls Bar */}
      <Card className="gap-3">
        <CardContent className="flex flex-col gap-3 p-4">
          <div className="space-y-1.5">
            <div className="flex flex-wrap items-center gap-1.5">
              <Cpu className="size-4 text-sky-400" />
              <span className="text-xs font-semibold uppercase tracking-widest text-zinc-300">
                {t.euiccHardware}
              </span>
              {chip?.euiccInfo2?.svn && (
                <Badge variant="secondary" className="font-mono">
                  SGP.22 v{chip.euiccInfo2.svn}
                </Badge>
              )}
              {chip?.euiccInfo2?.euiccFirmwareVer && (
                <Badge variant="outline" className="font-mono">
                  FW {chip.euiccInfo2.euiccFirmwareVer}
                </Badge>
              )}
              <Badge variant="info" className="font-mono">
                {t.freeNvmBadge(formatBytes(freeNvm))}
              </Badge>
            </div>
            <div className="flex items-center gap-1.5 font-mono text-xs text-zinc-400">
              <span>EID:</span>
              <span className="truncate text-zinc-100">
                {chip?.eid ? (eidMasked ? maskSecret(chip.eid, 4, 4) : chip.eid) : t.loading}
              </span>
              {chip?.eid && (
                <>
                  <button
                    onClick={() => setEidOverride(!eidMasked)}
                    className="rounded p-1 text-zinc-400 hover:bg-white/10 hover:text-white cursor-pointer shrink-0"
                    title={eidMasked ? t.showEid : t.hideEid}
                  >
                    {eidMasked ? <Eye className="size-3.5" /> : <EyeOff className="size-3.5" />}
                  </button>
                  <button
                    onClick={copyEid}
                    className="rounded p-1 text-zinc-400 hover:bg-white/10 hover:text-white cursor-pointer shrink-0"
                    title={t.copyEid}
                  >
                    {copiedEid ? <Check className="size-3.5 text-emerald-400" /> : <Copy className="size-3.5" />}
                  </button>
                </>
              )}
            </div>
          </div>

          <div className="flex flex-col gap-2 pt-2 border-t border-white/8 sm:flex-row sm:flex-wrap sm:items-center sm:justify-between">
            {/* eSTK Multi-SE target switcher */}
            <div className="grid w-full grid-cols-3 items-center rounded-md border border-white/12 bg-black/40 p-0.5 text-xs sm:inline-flex sm:w-auto">
              {[
                { key: "default", label: t.defaultSlot },
                { key: "se0", label: "eSTK SE0" },
                { key: "se1", label: "eSTK SE1" },
              ].map((slot) => (
                <button
                  key={slot.key}
                  onClick={() => onSelectSE(slot.key)}
                  className={`rounded px-2 py-1.5 text-center font-mono transition cursor-pointer sm:px-2.5 sm:py-1 ${
                    se === slot.key
                      ? "bg-white text-zinc-950 font-semibold"
                      : "text-zinc-400 hover:text-white"
                  }`}
                >
                  {slot.label}
                </button>
              ))}
            </div>

            <div className="grid grid-cols-2 gap-1.5 sm:flex sm:flex-wrap sm:items-center">
              <Button variant="outline" size="sm" className="w-full sm:w-auto" onClick={handleRedial} disabled={redialing || busyId !== null}>
                <RefreshCw className={`size-3.5 ${redialing ? "animate-spin" : ""}`} />
                {redialing ? t.redialingWan : t.redialWan}
              </Button>
              <Button variant="outline" size="sm" className="w-full sm:w-auto" onClick={onRefresh} disabled={loading}>
                <RefreshCw className={`size-3.5 ${loading ? "animate-spin" : ""}`} />
                {t.refresh}
              </Button>

              <Dialog open={dlOpen} onOpenChange={(o) => !dlRunning && setDlOpen(o)}>
              <DialogTrigger asChild>
                <Button size="sm" className="col-span-2 w-full sm:w-auto">
                  <Download className="size-3.5" />
                  {t.installEsim}
                </Button>
              </DialogTrigger>
              <DialogContent>
                <DialogHeader>
                  <DialogTitle>{t.installDialogTitle}</DialogTitle>
                  <DialogDescription>{t.installDialogDesc}</DialogDescription>
                </DialogHeader>

                <div className="min-w-0 space-y-3 py-1">
                  {/* Input Mode Switcher: Full LPA vs Manual SM-DP+ Domain + Matching ID */}
                  <div className="grid grid-cols-2 rounded-lg border border-white/12 bg-black/40 p-1 text-xs">
                    <button
                      type="button"
                      disabled={dlRunning}
                      onClick={() => setDlMode("lpa")}
                      className={`rounded-md py-1.5 font-medium transition cursor-pointer ${
                        dlMode === "lpa"
                          ? "bg-white text-zinc-950 shadow-sm"
                          : "text-zinc-400 hover:text-zinc-200"
                      }`}
                    >
                      {t.installModeLpa}
                    </button>
                    <button
                      type="button"
                      disabled={dlRunning}
                      onClick={() => setDlMode("manual")}
                      className={`rounded-md py-1.5 font-medium transition cursor-pointer ${
                        dlMode === "manual"
                          ? "bg-white text-zinc-950 shadow-sm"
                          : "text-zinc-400 hover:text-zinc-200"
                      }`}
                    >
                      {t.installModeManual}
                    </button>
                  </div>

                  {dlMode === "lpa" ? (
                    <div className="space-y-1.5">
                      <Label htmlFor="ac-input">{t.activationCodeLabel}</Label>
                      <Input
                        id="ac-input"
                        placeholder="LPA:1$rsp.truphone.com$QRF-BETTERROAMING-..."
                        value={activationCode}
                        onChange={(e) => setActivationCode(e.target.value)}
                        disabled={dlRunning}
                        className="font-mono text-xs"
                      />
                    </div>
                  ) : (
                    <div className="space-y-3">
                      <div className="space-y-1.5">
                        <Label htmlFor="smdp-input">{t.smdpLabel}</Label>
                        <Input
                          id="smdp-input"
                          placeholder={t.smdpPlaceholder}
                          value={smdp}
                          onChange={(e) => handleSmdpInput(e.target.value)}
                          disabled={dlRunning}
                          className="font-mono text-xs"
                        />
                      </div>
                      <div className="space-y-1.5">
                        <Label htmlFor="mid-input">{t.matchingIdLabel}</Label>
                        <Input
                          id="mid-input"
                          placeholder={t.matchingIdPlaceholder}
                          value={matchingId}
                          onChange={(e) => setMatchingId(e.target.value)}
                          disabled={dlRunning}
                          className="font-mono text-xs"
                        />
                      </div>
                    </div>
                  )}
                  <div className="grid grid-cols-2 gap-3">
                    <div className="space-y-1.5">
                      <Label htmlFor="cc-input">{t.confirmCodeLabel}</Label>
                      <Input
                        id="cc-input"
                        placeholder={t.confirmCodePlaceholder}
                        value={confirmCode}
                        onChange={(e) => setConfirmCode(e.target.value)}
                        disabled={dlRunning}
                      />
                    </div>
                    <div className="space-y-1.5">
                      <Label htmlFor="imei-input">{t.imeiLabel}</Label>
                      <Input
                        id="imei-input"
                        placeholder={t.imeiPlaceholder}
                        value={imei}
                        onChange={(e) => setImei(e.target.value)}
                        disabled={dlRunning}
                        className="font-mono text-xs"
                      />
                    </div>
                  </div>

                  <div className="flex items-center justify-between rounded-lg border border-white/10 bg-white/[0.02] px-3 py-2">
                    <div>
                      <div className="text-xs font-medium text-zinc-200">{t.skipTlsTitle}</div>
                      <div className="text-[11px] text-zinc-400">{t.skipTlsDesc}</div>
                    </div>
                    <Switch checked={insecureTls} onCheckedChange={setInsecureTls} disabled={dlRunning} />
                  </div>

                  {dlRunning && (
                    <div className="min-w-0 space-y-2 rounded-lg border border-sky-500/20 bg-sky-500/5 p-3">
                      <div className="flex min-w-0 items-center justify-between gap-3 font-mono text-xs">
                        <span className="min-w-0 flex-1 truncate text-sky-300" title={dlStage}>
                          {dlStage}
                        </span>
                        <span className="shrink-0 text-zinc-300 tabular-nums">{dlPercent}%</span>
                      </div>
                      <Progress value={dlPercent} />
                    </div>
                  )}
                </div>

                <DialogFooter>
                  <Button variant="outline" onClick={() => setDlOpen(false)} disabled={dlRunning}>
                    {t.cancel}
                  </Button>
                  <Button onClick={handleDownload} disabled={dlRunning || !canDownload}>
                    {dlRunning ? t.installing : t.downloadInstall}
                  </Button>
                </DialogFooter>
              </DialogContent>
            </Dialog>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Installed eSIM Profiles List (tuned for right-side control dock) */}
      <div className="grid grid-cols-1 gap-3">
        {profiles.map((p) => {
          const isEnabled = p.profileState === "enabled"
          const isBusy = busyId === p.iccid
          return (
            <Card
              key={p.iccid}
              className={`transition-all ${
                isEnabled
                  ? "border-emerald-500/40 bg-gradient-to-b from-emerald-500/[0.07] to-[#0B0F17]"
                  : "hover:border-white/20"
              }`}
            >
              <CardHeader className="pb-2">
                <div className="flex items-start justify-between gap-3">
                  <div className="flex items-center gap-3 min-w-0">
                    {p.icon && (p.iconType === "png" || p.iconType === "jpeg") ? (
                      <img
                        src={`data:image/${p.iconType};base64,${p.icon}`}
                        alt=""
                        className="size-10 rounded-lg border border-white/15 bg-white/95 object-contain p-1 shrink-0"
                      />
                    ) : (
                      <div className="flex size-10 items-center justify-center rounded-lg border border-white/10 bg-white/[0.04] font-mono text-xs font-bold text-zinc-300 shrink-0">
                        SIM
                      </div>
                    )}
                    <div className="min-w-0">
                      <CardTitle className="truncate text-base text-white">
                        {p.profileNickname || p.profileName || t.unnamedProfile}
                      </CardTitle>
                      <CardDescription className="truncate">
                        {p.serviceProviderName || t.unknownProvider}
                        {p.profileNickname && p.profileName ? ` · ${p.profileName}` : ""}
                      </CardDescription>
                    </div>
                  </div>
                  <Badge variant={isEnabled ? "success" : "secondary"}>
                    {isEnabled ? t.active : t.disabled}
                  </Badge>
                </div>
              </CardHeader>

              <CardContent className="space-y-4">
                <div className="space-y-1.5 rounded-lg border border-white/8 bg-black/30 p-2.5 font-mono text-[11px] text-zinc-400">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-zinc-500">{t.phoneRowLabel}</span>
                    {cardMeta[p.iccid]?.msisdn ? (
                      <div className="flex items-center gap-1 min-w-0">
                        <span className="rounded border border-white/10 bg-white/5 px-1 py-0 text-[9px] text-zinc-400 shrink-0">
                          {cardMeta[p.iccid]?.msisdnSource === "manual"
                            ? t.phoneSourceManual
                            : t.phoneSourceSim}
                        </span>
                        <span className="truncate text-sky-300">
                          {isPhoneMasked(p.iccid)
                            ? maskPhone(cardMeta[p.iccid].msisdn)
                            : cardMeta[p.iccid].msisdn}
                        </span>
                        <button
                          type="button"
                          onClick={() => togglePhoneReveal(p.iccid)}
                          className="rounded p-0.5 text-zinc-400 hover:bg-white/10 hover:text-white cursor-pointer shrink-0"
                          title={isPhoneMasked(p.iccid) ? t.showPhone : t.hidePhone}
                        >
                          {isPhoneMasked(p.iccid) ? (
                            <Eye className="size-3" />
                          ) : (
                            <EyeOff className="size-3" />
                          )}
                        </button>
                        <button
                          type="button"
                          onClick={() => {
                            navigator.clipboard?.writeText(cardMeta[p.iccid].msisdn!).catch(() => {})
                            onToast(t.copiedPhone)
                          }}
                          className="rounded p-0.5 text-zinc-400 hover:bg-white/10 hover:text-white cursor-pointer shrink-0"
                          title={t.copyPhone}
                        >
                          <Copy className="size-3" />
                        </button>
                      </div>
                    ) : (
                      <button
                        type="button"
                        onClick={() => {
                          setRenameTarget(p)
                          setNicknameDraft(p.profileNickname || "")
                          setMsisdnDraft("")
                        }}
                        className="text-[11px] text-zinc-500 hover:text-sky-300 transition-colors cursor-pointer"
                      >
                        {t.phoneAddPrompt}
                      </button>
                    )}
                  </div>
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-zinc-500">ICCID</span>
                    <div className="flex items-center gap-1.5 min-w-0">
                      <span className="truncate text-zinc-200">
                        {isIccidMasked(p.iccid) ? maskSecret(p.iccid, 4, 4) : p.iccid}
                      </span>
                      <button
                        onClick={() => toggleIccidReveal(p.iccid)}
                        className="rounded p-0.5 text-zinc-400 hover:bg-white/10 hover:text-white cursor-pointer shrink-0"
                        title={isIccidMasked(p.iccid) ? t.showIccid : t.hideIccid}
                      >
                        {isIccidMasked(p.iccid) ? (
                          <Eye className="size-3" />
                        ) : (
                          <EyeOff className="size-3" />
                        )}
                      </button>
                    </div>
                  </div>
                  <div className="flex justify-between gap-2">
                    <span className="text-zinc-500">CLASS</span>
                    <span className="uppercase text-zinc-300">{p.profileClass || "operational"}</span>
                  </div>
                </div>

                <div className="flex items-center gap-2">
                  {isEnabled ? (
                    <Button
                      variant="outline"
                      size="sm"
                      className="flex-1"
                      disabled={isBusy}
                      onClick={() => handleToggle(p, false)}
                    >
                      <PowerOff className="size-3.5" />
                      {t.disable}
                    </Button>
                  ) : (
                    <Button
                      size="sm"
                      className="flex-1"
                      disabled={isBusy || redialing}
                      onClick={() => handleToggle(p, true)}
                    >
                      <Power className="size-3.5" />
                      {isBusy ? t.enablingRedial : t.enable}
                    </Button>
                  )}

                  <Button
                    variant="outline"
                    size="icon"
                    className="size-8"
                    disabled={isBusy}
                    title={t.editNickname}
                    onClick={() => {
                      setRenameTarget(p)
                      setNicknameDraft(p.profileNickname || "")
                      setMsisdnDraft(cardMeta[p.iccid]?.msisdn || "")
                    }}
                  >
                    <Pencil className="size-3.5" />
                  </Button>

                  <Button
                    variant="outline"
                    size="icon"
                    className="size-8 text-rose-400 hover:border-rose-500/40 hover:bg-rose-500/10 hover:text-rose-300"
                    disabled={isBusy || isEnabled}
                    title={isEnabled ? t.disableBeforeDelete : t.deleteProfile}
                    onClick={() => setDeleteTarget(p)}
                  >
                    <Trash2 className="size-3.5" />
                  </Button>
                </div>
              </CardContent>
            </Card>
          )
        })}
      </div>

      {/* Edit Card Dialog (Nickname + Phone Number) */}
      <Dialog open={Boolean(renameTarget)} onOpenChange={(o) => !o && setRenameTarget(null)}>
        <DialogContent className="w-[calc(100vw-2rem)] max-w-md">
          <DialogHeader>
            <DialogTitle>{t.editNicknameTitle}</DialogTitle>
            <DialogDescription className="font-mono">
              {hideSensitive ? maskSecret(renameTarget?.iccid, 4, 4) : renameTarget?.iccid}
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-3 py-1">
            <div className="space-y-1.5">
              <Label htmlFor="edit-nickname">{t.nicknameLabel}</Label>
              <Input
                id="edit-nickname"
                value={nicknameDraft}
                onChange={(e) => setNicknameDraft(e.target.value)}
                placeholder={t.nicknamePlaceholder}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="edit-msisdn">{t.phoneLabel}</Label>
              <Input
                id="edit-msisdn"
                value={msisdnDraft}
                onChange={(e) => setMsisdnDraft(e.target.value)}
                placeholder={t.phonePlaceholder}
                className="font-mono"
              />
              <p className="text-[11px] text-zinc-500">{t.phoneHint}</p>
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setRenameTarget(null)}>{t.cancel}</Button>
            <Button onClick={handleRename} disabled={busyId !== null}>{t.save}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Delete Confirmation Dialog */}
      <Dialog open={Boolean(deleteTarget)} onOpenChange={(o) => !o && setDeleteTarget(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2 text-rose-400">
              <ShieldAlert className="size-5" /> {t.deleteConfirmTitle}
            </DialogTitle>
            <DialogDescription>
              {t.deleteConfirmDesc(
                deleteTarget?.profileNickname || deleteTarget?.profileName || deleteTarget?.iccid || ""
              )}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDeleteTarget(null)}>{t.cancel}</Button>
            <Button variant="destructive" onClick={handleDelete} disabled={busyId !== null}>
              {t.confirmDelete}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
})
