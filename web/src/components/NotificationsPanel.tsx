import { memo, useState } from "react"
import { Bell, Eye, EyeOff, Send, Trash2 } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { api, type NotificationMetadata } from "@/lib/api"
import type { Messages } from "@/lib/i18n"
import { maskSecret } from "@/lib/utils"

interface Props {
  se: string
  notifications: NotificationMetadata[]
  hideSensitive: boolean
  t: Messages
  onRefresh: () => Promise<void>
  onToast: (msg: string, isError?: boolean) => void
}

export const NotificationsPanel = memo(function NotificationsPanel({
  se,
  notifications,
  hideSensitive,
  t,
  onRefresh,
  onToast,
}: Props) {
  const [busySeq, setBusySeq] = useState<number | "all" | null>(null)
  const [batchProgress, setBatchProgress] = useState("")
  const [overrides, setOverrides] = useState<Record<number, boolean>>({})

  const isMasked = (seq: number) => overrides[seq] ?? hideSensitive

  const handleProcess = async (seq: number) => {
    setBusySeq(seq)
    try {
      await api.processNotification(seq, true, se)
      onToast(t.toastNotifProcessed(seq))
      await onRefresh()
    } catch (e) {
      onToast((e as Error).message, true)
    } finally {
      setBusySeq(null)
    }
  }

  const handleRemove = async (seq: number) => {
    setBusySeq(seq)
    try {
      await api.removeNotification(seq, se)
      onToast(t.toastNotifRemoved(seq))
      await onRefresh()
    } catch (e) {
      onToast((e as Error).message, true)
    } finally {
      setBusySeq(null)
    }
  }

  const handleProcessAll = async () => {
    setBusySeq("all")
    let okCount = 0
    const failed: string[] = []
    try {
      for (let i = 0; i < notifications.length; i++) {
        const n = notifications[i]
        setBatchProgress(`${i + 1}/${notifications.length}`)
        try {
          await api.processNotification(n.seqNumber, true, se)
          okCount++
        } catch (e) {
          failed.push(`#${n.seqNumber}: ${(e as Error).message}`)
        }
      }
      if (failed.length === 0) {
        onToast(t.toastNotifAllDone(okCount))
      } else {
        onToast(t.toastNotifPartial(okCount, notifications.length, failed[0]), true)
      }
      await onRefresh()
    } finally {
      setBatchProgress("")
      setBusySeq(null)
    }
  }

  return (
    <Card>
      <CardHeader className="flex flex-wrap flex-row items-center justify-between gap-2.5">
        <div className="min-w-0">
          <CardTitle className="flex items-center gap-2 text-sm">
            <Bell className="size-4 text-sky-400 shrink-0" />
            {t.notifTitle}
          </CardTitle>
          <CardDescription className="mt-1">{t.notifDesc}</CardDescription>
        </div>
        {notifications.length > 0 && (
          <Button size="sm" onClick={handleProcessAll} disabled={busySeq !== null}>
            <Send className="size-3.5" />
            {busySeq === "all"
              ? t.reportingProgress(batchProgress)
              : t.processCleanAll(notifications.length)}
          </Button>
        )}
      </CardHeader>

      <CardContent>
        {notifications.length === 0 ? (
          <div className="rounded-lg border border-dashed border-white/10 py-10 text-center text-xs text-zinc-500">
            {t.noNotifications}
          </div>
        ) : (
          <div className="divide-y divide-white/8 rounded-lg border border-white/10 bg-black/25">
            {notifications.map((n) => {
              const busy = busySeq === n.seqNumber || busySeq === "all"
              const masked = isMasked(n.seqNumber)
              return (
                <div
                  key={n.seqNumber}
                  className="flex flex-col gap-3 p-3.5 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="space-y-1 min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="font-mono text-xs font-semibold text-white">
                        #{n.seqNumber}
                      </span>
                      <Badge
                        variant={
                          n.profileManagementOperation === "delete"
                            ? "destructive"
                            : n.profileManagementOperation === "install"
                              ? "info"
                              : "secondary"
                        }
                      >
                        {(n.profileManagementOperation || "unknown").toUpperCase()}
                      </Badge>
                      {n.iccid && (
                        <span className="inline-flex items-center gap-1 font-mono text-xs text-zinc-400">
                          <span>{masked ? maskSecret(n.iccid, 4, 4) : n.iccid}</span>
                          <button
                            onClick={() =>
                              setOverrides((prev) => ({
                                ...prev,
                                [n.seqNumber]: !masked,
                              }))
                            }
                            className="rounded p-0.5 text-zinc-500 hover:bg-white/10 hover:text-white cursor-pointer"
                            title={masked ? t.showIccid : t.hideIccid}
                          >
                            {masked ? <Eye className="size-3" /> : <EyeOff className="size-3" />}
                          </button>
                        </span>
                      )}
                    </div>
                    <div className="truncate font-mono text-[11px] text-zinc-500">
                      → {n.notificationAddress}
                    </div>
                  </div>
                  <div className="flex items-center gap-2 shrink-0">
                    <Button size="sm" variant="outline" disabled={busy} onClick={() => handleProcess(n.seqNumber)}>
                      <Send className="size-3.5" />
                      {t.reportAndClean}
                    </Button>
                    <Button
                      size="icon"
                      variant="ghost"
                      className="size-8 text-zinc-400 hover:text-rose-400"
                      disabled={busy}
                      title={t.removeWithoutReport}
                      onClick={() => handleRemove(n.seqNumber)}
                    >
                      <Trash2 className="size-3.5" />
                    </Button>
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </CardContent>
    </Card>
  )
})
