import { memo, useCallback, useEffect, useMemo, useState } from "react"
import {
  Check,
  Copy,
  CreditCard,
  Eye,
  EyeOff,
  Loader2,
  Mail,
  MailOpen,
  MessageSquareText,
  RefreshCw,
  Send,
  Tag,
  Trash2,
} from "lucide-react"
import {
  api,
  type ProfileInfo,
  type SMSCardMeta,
  type SMSListResponse,
  type SMSMessage,
} from "@/lib/api"
import type { Messages } from "@/lib/i18n"
import { cn, maskPhone } from "@/lib/utils"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input, Label } from "@/components/ui/form-primitives"

interface Props {
  profiles: ProfileInfo[]
  hideSensitive: boolean
  smsUnreadHint?: number
  t: Messages
  onToast: (msg: string, isErr?: boolean) => void
}

const CARD_BADGE_STYLES = [
  "border-sky-500/35 bg-sky-500/15 text-sky-300",
  "border-emerald-500/35 bg-emerald-500/15 text-emerald-300",
  "border-violet-500/35 bg-violet-500/15 text-violet-300",
  "border-amber-500/35 bg-amber-500/15 text-amber-300",
  "border-cyan-500/35 bg-cyan-500/15 text-cyan-300",
  "border-rose-500/35 bg-rose-500/15 text-rose-300",
]

function cardBadgeClass(iccid: string): string {
  let h = 0
  for (let i = 0; i < iccid.length; i++) {
    h = (h * 31 + iccid.charCodeAt(i)) >>> 0
  }
  return CARD_BADGE_STYLES[h % CARD_BADGE_STYLES.length]
}

function shortTime(scts: string, received: number): string {
  if (scts && scts.length >= 16) {
    // "2026-12-21 15:04:05" -> "12-21 15:04"
    return scts.slice(5, 16)
  }
  if (received > 0) {
    const d = new Date(received * 1000)
    const pad = (n: number) => String(n).padStart(2, "0")
    return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
  }
  return scts || "--"
}

export const SmsPanel = memo(function SmsPanel({ profiles, hideSensitive, smsUnreadHint, t, onToast }: Props) {
  const [data, setData] = useState<SMSListResponse | null>(null)
  const [loading, setLoading] = useState(true)
  const [syncing, setSyncing] = useState(false)
  const [filterCard, setFilterCard] = useState<string>("")
  const [expandedId, setExpandedId] = useState<string | null>(null)
  const [peerOverrides, setPeerOverrides] = useState<Record<string, boolean>>({})
  const [assigningId, setAssigningId] = useState<string | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<SMSMessage | null>(null)
  const [busyId, setBusyId] = useState<string | null>(null)

  const [sendOpen, setSendOpen] = useState(false)
  const [recipient, setRecipient] = useState("")
  const [sendText, setSendText] = useState("")
  const [sending, setSending] = useState(false)

  const loadSMS = useCallback(async () => {
    try {
      const res = await api.smsList()
      setData(res)
    } catch (e) {
      onToast(e instanceof Error ? e.message : String(e), true)
    } finally {
      setLoading(false)
    }
  }, [onToast])

  useEffect(() => {
    void loadSMS()
  }, [loadSMS])

  // Auto-refresh whenever SSE reports a change in unread SMS count.
  useEffect(() => {
    if (smsUnreadHint === undefined) return
    if (data && smsUnreadHint !== data.unreadCount) {
      void loadSMS()
    }
  }, [smsUnreadHint, data, loadSMS])

  // Merge known cards from backend SMS metadata + currently loaded eSIM profiles.
  const allCards = useMemo<SMSCardMeta[]>(() => {
    const map = new Map<string, SMSCardMeta>()
    for (const c of data?.knownCards ?? []) {
      map.set(c.iccid, c)
    }
    for (const p of profiles) {
      if (!p.iccid) continue
      const label = p.profileNickname || p.profileName || p.serviceProviderName || `SIM ••••${p.iccid.slice(-4)}`
      map.set(p.iccid, {
        iccid: p.iccid,
        nickname: p.profileNickname,
        provider: p.serviceProviderName,
        profileName: p.profileName,
        label,
      })
    }
    return Array.from(map.values())
  }, [data?.knownCards, profiles])

  const cardCounts = useMemo(() => {
    const counts = new Map<string, number>()
    let untagged = 0
    for (const m of data?.messages ?? []) {
      if (m.cardIccid) {
        counts.set(m.cardIccid, (counts.get(m.cardIccid) ?? 0) + 1)
      } else {
        untagged++
      }
    }
    return { counts, untagged }
  }, [data?.messages])

  const visibleMessages = useMemo(() => {
    const list = data?.messages ?? []
    if (!filterCard) return list
    if (filterCard === "untagged") return list.filter((m) => !m.cardIccid)
    return list.filter((m) => m.cardIccid === filterCard)
  }, [data?.messages, filterCard])

  const activeCardLabel = useMemo(() => {
    if (data?.activeCard?.label) {
      const num = data.activeCard.msisdn
      if (num) {
        return `${data.activeCard.label} · ${hideSensitive ? maskPhone(num) : num}`
      }
      return data.activeCard.label
    }
    const enabled = profiles.find((p) => p.profileState === "enabled")
    return enabled?.profileNickname || enabled?.profileName || enabled?.serviceProviderName || t.none
  }, [data?.activeCard, profiles, hideSensitive, t.none])

  const handleSync = async () => {
    setSyncing(true)
    try {
      const res = await api.smsSync()
      setData(res)
      onToast(t.smsSyncedToast(res.totalCount))
    } catch (e) {
      onToast(e instanceof Error ? e.message : String(e), true)
    } finally {
      setSyncing(false)
    }
  }

  const handleToggleExpand = async (msg: SMSMessage) => {
    const next = expandedId === msg.id ? null : msg.id
    setExpandedId(next)
    setAssigningId(null)
    if (next && msg.dir === "mt" && msg.status === "unread") {
      try {
        await api.smsMarkRead(msg.id, true)
        setData((prev) =>
          prev
            ? {
                ...prev,
                unreadCount: Math.max(0, prev.unreadCount - 1),
                messages: prev.messages.map((m) => (m.id === msg.id ? { ...m, status: "read" } : m)),
              }
            : prev
        )
      } catch {
        // non-fatal
      }
    }
  }

  const handleMarkRead = async (msg: SMSMessage, read: boolean) => {
    setBusyId(msg.id)
    try {
      await api.smsMarkRead(msg.id, read)
      await loadSMS()
    } catch (e) {
      onToast(e instanceof Error ? e.message : String(e), true)
    } finally {
      setBusyId(null)
    }
  }

  const handleAssignCard = async (msg: SMSMessage, iccid: string) => {
    setBusyId(msg.id)
    try {
      await api.smsAssignCard(msg.id, iccid)
      setAssigningId(null)
      onToast(t.smsCardAssignedToast)
      await loadSMS()
    } catch (e) {
      onToast(e instanceof Error ? e.message : String(e), true)
    } finally {
      setBusyId(null)
    }
  }

  const handleDelete = async () => {
    if (!deleteTarget) return
    const target = deleteTarget
    setDeleteTarget(null)
    setBusyId(target.id)
    try {
      await api.smsDelete(target.id)
      onToast(t.smsDeletedToast)
      await loadSMS()
    } catch (e) {
      onToast(e instanceof Error ? e.message : String(e), true)
    } finally {
      setBusyId(null)
    }
  }

  const handleSend = async () => {
    if (!recipient.trim() || !sendText.trim()) return
    setSending(true)
    try {
      await api.smsSend(recipient.trim(), sendText.trim())
      setSendOpen(false)
      setRecipient("")
      setSendText("")
      onToast(t.smsSentToast)
      await loadSMS()
    } catch (e) {
      onToast(e instanceof Error ? e.message : String(e), true)
    } finally {
      setSending(false)
    }
  }

  const copyText = (text: string, toastMsg: string) => {
    navigator.clipboard?.writeText(text).catch(() => {})
    onToast(toastMsg)
  }

  const isPeerMasked = (id: string) => peerOverrides[id] ?? hideSensitive
  const togglePeerReveal = (id: string) =>
    setPeerOverrides((prev) => ({ ...prev, [id]: !(prev[id] ?? hideSensitive) }))

  const filterableCards = allCards.filter((c) => (cardCounts.counts.get(c.iccid) ?? 0) > 0)

  return (
    <div className="space-y-3">
      {/* Header + Actions */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="min-w-0">
          <div className="flex items-center gap-1.5">
            <MessageSquareText className="size-4 text-sky-400 shrink-0" />
            <h2 className="text-sm font-semibold text-white truncate">{t.smsTitle}</h2>
          </div>
          <p className="mt-0.5 text-[11px] text-zinc-400 truncate">
            {t.smsReceivingOn(activeCardLabel)}
          </p>
        </div>

        <div className="flex items-center gap-1.5">
          <Button
            variant="outline"
            size="sm"
            className="h-7 px-2 text-xs"
            onClick={handleSync}
            disabled={syncing}
          >
            <RefreshCw className={cn("size-3", syncing && "animate-spin")} />
            {syncing ? t.smsSyncing : t.smsSync}
          </Button>
          <Button
            size="sm"
            className="h-7 px-2.5 text-xs"
            onClick={() => setSendOpen(true)}
          >
            <Send className="size-3" />
            {t.smsSendBtn}
          </Button>
        </div>
      </div>

      {/* Card Filter Chips */}
      {(data?.totalCount ?? 0) > 0 && (
        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={() => setFilterCard("")}
            className={cn(
              "rounded-full border px-2.5 py-0.5 text-[11px] font-medium transition-colors",
              filterCard === ""
                ? "border-white/30 bg-white text-zinc-950"
                : "border-white/10 bg-white/5 text-zinc-400 hover:text-white"
            )}
          >
            {t.smsAllCards(data?.totalCount ?? 0)}
          </button>

          {filterableCards.map((c) => {
            const count = cardCounts.counts.get(c.iccid) ?? 0
            const selected = filterCard === c.iccid
            return (
              <button
                key={c.iccid}
                type="button"
                onClick={() => setFilterCard(selected ? "" : c.iccid)}
                className={cn(
                  "inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] font-medium transition-colors max-w-[165px]",
                  selected
                    ? "border-sky-400 bg-sky-500/25 text-sky-200"
                    : cardBadgeClass(c.iccid)
                )}
              >
                <CreditCard className="size-3 shrink-0" />
                <span className="truncate">{c.label}</span>
                <span className="opacity-75">({count})</span>
              </button>
            )
          })}

          {cardCounts.untagged > 0 && (
            <button
              type="button"
              onClick={() => setFilterCard(filterCard === "untagged" ? "" : "untagged")}
              className={cn(
                "rounded-full border px-2.5 py-0.5 text-[11px] font-medium transition-colors",
                filterCard === "untagged"
                  ? "border-zinc-400 bg-zinc-700 text-white"
                  : "border-white/10 bg-white/5 text-zinc-400 hover:text-zinc-200"
              )}
            >
              {t.smsUntaggedFilter(cardCounts.untagged)}
            </button>
          )}
        </div>
      )}

      {/* Messages List */}
      {loading ? (
        <div className="flex items-center justify-center py-10 text-xs text-zinc-400">
          <Loader2 className="mr-2 size-4 animate-spin" />
          {t.loading}
        </div>
      ) : visibleMessages.length === 0 ? (
        <Card className="border-dashed">
          <CardContent className="p-6 text-center text-xs text-zinc-500">
            {t.smsEmpty}
          </CardContent>
        </Card>
      ) : (
        <div className="space-y-2">
          {visibleMessages.map((msg) => {
            const expanded = expandedId === msg.id
            const isUnread = msg.dir === "mt" && msg.status === "unread"
            const isBusy = busyId === msg.id
            const maskedPeer = isPeerMasked(msg.id)
            const displayPeer = maskedPeer ? maskPhone(msg.peer) : msg.peer
            const peerIsNumeric = /^\+?[0-9]{7,}$/.test(msg.peer.trim())
            const cardLabel =
              msg.cardLabel ||
              (msg.cardIccid
                ? allCards.find((c) => c.iccid === msg.cardIccid)?.label ||
                  `SIM ••••${msg.cardIccid.slice(-4)}`
                : "")

            return (
              <Card
                key={msg.id}
                className={cn(
                  "gap-0 overflow-hidden transition-colors",
                  isUnread
                    ? "border-sky-500/35 bg-sky-500/[0.06]"
                    : "border-white/10 bg-white/[0.02] hover:border-white/15"
                )}
              >
                <CardContent className="p-3">
                  {/* Top row: Card attribution badge + timestamp */}
                  <div className="flex items-center justify-between gap-2 mb-1.5">
                    <div className="flex items-center gap-1.5 min-w-0">
                      {msg.cardIccid ? (
                        <span
                          title={
                            hideSensitive
                              ? `${cardLabel}${msg.cardMsisdn ? ` (${maskPhone(msg.cardMsisdn)})` : ""}`
                              : `${cardLabel}${msg.cardMsisdn ? ` (${msg.cardMsisdn})` : ""} · ${msg.cardIccid}`
                          }
                          className={cn(
                            "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10px] font-medium max-w-[205px]",
                            cardBadgeClass(msg.cardIccid)
                          )}
                        >
                          <CreditCard className="size-2.5 shrink-0" />
                          <span className="truncate">{cardLabel}</span>
                          {msg.cardMsisdn ? (
                            <span className="font-mono text-[9px] opacity-80 shrink-0">
                              · {hideSensitive ? maskPhone(msg.cardMsisdn) : msg.cardMsisdn}
                            </span>
                          ) : (
                            !hideSensitive && (
                              <span className="font-mono text-[9px] opacity-70 shrink-0">
                                ·{msg.cardIccid.slice(-4)}
                              </span>
                            )
                          )}
                        </span>
                      ) : (
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation()
                            setExpandedId(msg.id)
                            setAssigningId(assigningId === msg.id ? null : msg.id)
                          }}
                          className="inline-flex items-center gap-1 rounded-full border border-dashed border-zinc-600 bg-zinc-900/70 px-2 py-0.5 text-[10px] text-zinc-400 hover:border-sky-400/50 hover:text-sky-300 transition-colors"
                          title={t.smsAssignCard}
                        >
                          <Tag className="size-2.5" />
                          <span>{t.smsHistoricalTag}</span>
                        </button>
                      )}

                      <Badge
                        variant="outline"
                        className={cn(
                          "h-4 px-1.5 text-[9px] font-mono",
                          msg.dir === "mo"
                            ? "border-emerald-500/30 text-emerald-300"
                            : "border-white/15 text-zinc-400"
                        )}
                      >
                        {msg.dir === "mo" ? t.smsSentDir : t.smsReceivedDir}
                      </Badge>
                    </div>

                    <span className="font-mono text-[10px] text-zinc-500 shrink-0">
                      {shortTime(msg.scts, msg.received)}
                    </span>
                  </div>

                  {/* Clickable main message row */}
                  <div
                    role="button"
                    tabIndex={0}
                    onClick={() => void handleToggleExpand(msg)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter" || e.key === " ") {
                        e.preventDefault()
                        void handleToggleExpand(msg)
                      }
                    }}
                    className="cursor-pointer select-text"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-1.5 min-w-0">
                        {isUnread && (
                          <span className="size-2 rounded-full bg-sky-400 shadow-[0_0_8px_#38bdf8] shrink-0" />
                        )}
                        <span className="truncate font-mono text-xs font-semibold text-white">
                          {displayPeer}
                        </span>
                        {peerIsNumeric && (
                          <button
                            type="button"
                            onClick={(e) => {
                              e.stopPropagation()
                              togglePeerReveal(msg.id)
                            }}
                            className="text-zinc-500 hover:text-zinc-200 transition-colors"
                          >
                            {maskedPeer ? <Eye className="size-3" /> : <EyeOff className="size-3" />}
                          </button>
                        )}
                      </div>

                      {msg.otpCode && (
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation()
                            copyText(msg.otpCode!, t.smsCopiedOtp(msg.otpCode!))
                          }}
                          className="inline-flex items-center gap-1 rounded-md border border-emerald-500/40 bg-emerald-500/15 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-emerald-300 hover:bg-emerald-500/25 transition-colors shrink-0"
                          title={t.smsCopyOtp(msg.otpCode)}
                        >
                          <Copy className="size-2.5" />
                          {msg.otpCode}
                        </button>
                      )}
                    </div>

                    <p
                      className={cn(
                        "mt-1.5 text-xs leading-relaxed text-zinc-300 break-words whitespace-pre-wrap",
                        !expanded && "line-clamp-2 text-zinc-400"
                      )}
                    >
                      {msg.body}
                    </p>
                  </div>

                  {/* Expanded footer actions & card assignment */}
                  {expanded && (
                    <div className="mt-2.5 space-y-2 border-t border-white/10 pt-2">
                      {assigningId === msg.id && (
                        <div className="rounded-lg border border-white/10 bg-black/40 p-2 space-y-1.5">
                          <div className="text-[10px] uppercase tracking-wider text-zinc-400">
                            {t.smsAssignCard}
                          </div>
                          <div className="flex flex-wrap gap-1.5">
                            {allCards.map((c) => {
                              const current = msg.cardIccid === c.iccid
                              return (
                                <button
                                  key={c.iccid}
                                  type="button"
                                  disabled={isBusy}
                                  onClick={() => void handleAssignCard(msg, c.iccid)}
                                  className={cn(
                                    "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] transition-colors",
                                    current
                                      ? "border-sky-400 bg-sky-500/25 text-white"
                                      : cardBadgeClass(c.iccid)
                                  )}
                                >
                                  {current && <Check className="size-3" />}
                                  <span>{c.label}</span>
                                </button>
                              )
                            })}
                            {msg.cardIccid && (
                              <button
                                type="button"
                                disabled={isBusy}
                                onClick={() => void handleAssignCard(msg, "")}
                                className="rounded-full border border-white/15 bg-white/5 px-2 py-0.5 text-[11px] text-zinc-400 hover:text-white"
                              >
                                {t.smsClearCardTag}
                              </button>
                            )}
                          </div>
                        </div>
                      )}

                      <div className="flex flex-wrap items-center justify-between gap-1.5">
                        <div className="flex items-center gap-1">
                          <Button
                            variant="outline"
                            size="sm"
                            className="h-6 px-2 text-[11px]"
                            onClick={() => copyText(msg.body, t.smsCopiedText)}
                          >
                            <Copy className="size-3" />
                            Copy
                          </Button>
                          <Button
                            variant="outline"
                            size="sm"
                            className="h-6 px-2 text-[11px]"
                            onClick={() => setAssigningId(assigningId === msg.id ? null : msg.id)}
                          >
                            <Tag className="size-3" />
                            {t.smsAssignCard}
                          </Button>
                        </div>

                        <div className="flex items-center gap-1">
                          {msg.dir === "mt" && (
                            <Button
                              variant="ghost"
                              size="sm"
                              className="h-6 px-2 text-[11px] text-zinc-400"
                              disabled={isBusy}
                              onClick={() => void handleMarkRead(msg, msg.status === "unread")}
                            >
                              {msg.status === "unread" ? (
                                <>
                                  <MailOpen className="size-3" />
                                  {t.smsMarkRead}
                                </>
                              ) : (
                                <>
                                  <Mail className="size-3" />
                                  {t.smsMarkUnread}
                                </>
                              )}
                            </Button>
                          )}
                          <Button
                            variant="ghost"
                            size="sm"
                            className="h-6 px-1.5 text-[11px] text-rose-400 hover:text-rose-300"
                            disabled={isBusy}
                            onClick={() => setDeleteTarget(msg)}
                          >
                            <Trash2 className="size-3" />
                          </Button>
                        </div>
                      </div>
                    </div>
                  )}
                </CardContent>
              </Card>
            )
          })}
        </div>
      )}

      {/* Send SMS Dialog */}
      <Dialog open={sendOpen} onOpenChange={setSendOpen}>
        <DialogContent className="flex flex-col w-[calc(100vw-2rem)] max-w-md overflow-hidden">
          <DialogHeader>
            <DialogTitle>{t.smsSendDialogTitle}</DialogTitle>
            <DialogDescription>{t.smsSendDialogDesc(activeCardLabel)}</DialogDescription>
          </DialogHeader>
          <div className="space-y-3 py-1">
            <div className="space-y-1.5">
              <Label htmlFor="sms-recipient">{t.smsRecipientLabel}</Label>
              <Input
                id="sms-recipient"
                value={recipient}
                onChange={(e) => setRecipient(e.target.value)}
                placeholder={t.smsRecipientPlaceholder}
                disabled={sending}
                className="font-mono"
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="sms-text">{t.smsMessageLabel}</Label>
              <textarea
                id="sms-text"
                rows={4}
                value={sendText}
                onChange={(e) => setSendText(e.target.value)}
                placeholder={t.smsMessagePlaceholder}
                disabled={sending}
                className="w-full rounded-md border border-white/15 bg-black/40 px-3 py-2 text-xs text-white placeholder:text-zinc-500 focus:border-sky-400 focus:outline-none"
              />
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setSendOpen(false)} disabled={sending}>
              {t.cancel}
            </Button>
            <Button
              onClick={handleSend}
              disabled={sending || !recipient.trim() || !sendText.trim()}
            >
              {sending && <Loader2 className="size-3.5 animate-spin" />}
              {sending ? t.smsSending : t.smsSendConfirm}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Delete Confirm Dialog */}
      <Dialog open={!!deleteTarget} onOpenChange={(o) => !o && setDeleteTarget(null)}>
        <DialogContent className="w-[calc(100vw-2rem)] max-w-sm">
          <DialogHeader>
            <DialogTitle>{t.smsDeleteConfirmTitle}</DialogTitle>
            <DialogDescription>{t.smsDeleteConfirmDesc}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDeleteTarget(null)}>
              {t.cancel}
            </Button>
            <Button variant="destructive" onClick={handleDelete}>
              {t.confirmDelete}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
})
