export interface ServingCell {
  rat: "LTE" | "NR"
  band: number
  arfcn: number
  pci: number
  rsrp?: number
  rsrq?: number
  sinr?: number
  bw?: string
  nodeId?: string
  cellId?: string
  tac?: string
  ca?: string
  dlMcs?: number
  ulMcs?: number
  dlBler?: number
  ulBler?: number
}

export interface NeighborCell {
  rat: "lte" | "nr"
  band: number
  arfcn: number
  pci: number
  rsrp: number
  rsrq: number
  sinr?: number
}

export interface OperatorInfo {
  name: string
  plmn: string
  act: number
  actName: string
  roaming: boolean
}

export interface NetworkOperatorOption {
  status: number
  statusName: string
  longName: string
  shortName: string
  plmn: string
  act: number
  actName: string
}

export interface ThroughputStats {
  interface: string
  ipv4?: string[]
  ipv6?: string[]
  rxBytes: number
  txBytes: number
  rxBps: number
  txBps: number
  up: boolean
}

export interface ThermalReading {
  zone: string
  tempC: number
}

export interface SystemStats {
  cpuPercent: number
  memTotalKb: number
  memAvailKb: number
  uptimeSeconds: number
  thermals?: ThermalReading[]
}

export interface EgressInfo {
  ip: string
  ipv6?: string
  country?: string
  countryName?: string
  city?: string
  org?: string
  updatedAt: number
}

export interface ConnectedClient {
  hostname: string
  ip: string
  mac: string
  connection: "usb" | "wifi" | "lan"
  interface?: string
  state?: string
  deviceType: "phone" | "laptop" | "tablet" | "device"
  signalDbm?: number
  active: boolean
}

export interface LANInfo {
  bridge: string
  ip: string
  ssid?: string
  channel?: number
  clients: ConnectedClient[]
}

export interface TelemetrySnapshot {
  timestamp: number
  mode: string
  cfun: number
  registered: boolean
  operator?: OperatorInfo
  lte?: ServingCell
  nr?: ServingCell
  neighbors: NeighborCell[]
  link: ThroughputStats
  egress?: EgressInfo
  lan?: LANInfo
  system: SystemStats
  quality: number
  smsUnread?: number
}

export interface EUICCInfo2 {
  profileVersion?: string
  svn?: string
  euiccFirmwareVer?: string
  extCardResource: {
    installedApplication: number
    freeNonVolatileMemory: number
    freeVolatileMemory: number
  }
  uiccCapability?: string[]
  ts102241Version?: string
  globalplatformVersion?: string
  rspCapability?: string[]
  euiccCiPKIdListForVerification?: string[]
  euiccCiPKIdListForSigning?: string[]
  euiccCategory?: string
  sasAcreditationNumber?: string
}

export interface ChipResponse {
  eid: string
  se: string
  configuredAddresses?: {
    defaultDpAddress?: string
    rootDsAddress?: string
  }
  euiccInfo2: EUICCInfo2
}

export interface ProfileInfo {
  iccid: string
  isdpAid: string
  profileState: "enabled" | "disabled" | "unknown" | null
  profileClass: "test" | "provisioning" | "operational" | "unknown" | null
  profileNickname?: string
  serviceProviderName?: string
  profileName?: string
  iconType: "jpeg" | "png" | "unknown" | null
  icon?: string
}

export interface NotificationMetadata {
  seqNumber: number
  profileManagementOperation: "install" | "enable" | "disable" | "delete" | "unknown" | null
  notificationAddress: string
  iccid?: string
}

export interface HealthResponse {
  status: string
  version: string
  demo: boolean
  atDir: string
}

export interface SMSCardMeta {
  iccid: string
  nickname?: string
  provider?: string
  profileName?: string
  label: string
  msisdn?: string
  msisdnSource?: "sim" | "manual" | string
  updatedAt?: number
}

export interface SMSMessage {
  id: string
  dir: "mt" | "mo"
  status: "unread" | "read" | "sent" | string
  peer: string
  scts: string
  received: number
  coding?: string
  fingerprint?: string
  incomplete?: string
  body: string
  otpCode?: string
  cardIccid?: string
  cardLabel?: string
  cardProvider?: string
  cardMsisdn?: string
  cardSource?: "live" | "sent" | "manual" | "historical" | string
}

export interface SMSStorageInfo {
  store?: string
  used: number
  total: number
  updatedAt?: number
}

export interface SMSListResponse {
  messages: SMSMessage[]
  unreadCount: number
  totalCount: number
  activeCard?: SMSCardMeta
  knownCards: SMSCardMeta[]
  storage?: SMSStorageInfo
}

async function apiJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    ...init,
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
  })
  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    throw new Error((data as { error?: string }).error || `HTTP ${res.status}`)
  }
  return data as T
}

export interface EsimOverviewResponse {
  chip: ChipResponse
  profiles: ProfileInfo[]
  notifications: NotificationMetadata[]
  cardMeta?: Record<string, SMSCardMeta>
}

export const api = {
  health: () => apiJSON<HealthResponse>("/api/health"),
  telemetry: () => apiJSON<TelemetrySnapshot>("/api/telemetry"),
  overview: (se = "default") =>
    apiJSON<EsimOverviewResponse>(`/api/esim/overview?se=${encodeURIComponent(se)}`),
  chip: (se = "default") => apiJSON<ChipResponse>(`/api/esim/chip?se=${encodeURIComponent(se)}`),
  profiles: (se = "default") =>
    apiJSON<{ profiles: ProfileInfo[] }>(`/api/esim/profiles?se=${encodeURIComponent(se)}`),
  enableProfile: (id: string, se = "default", redial = true) =>
    apiJSON<{ ok: boolean; code: number; redialed?: boolean; redialErr?: string }>(
      `/api/esim/profiles/${encodeURIComponent(id)}/enable?se=${encodeURIComponent(se)}`,
      { method: "POST", body: JSON.stringify({ refresh: true, redial }) }
    ),
  disableProfile: (id: string, se = "default") =>
    apiJSON<{ ok: boolean; code: number }>(
      `/api/esim/profiles/${encodeURIComponent(id)}/disable?se=${encodeURIComponent(se)}`,
      { method: "POST", body: JSON.stringify({ refresh: true }) }
    ),
  deleteProfile: (id: string, se = "default") =>
    apiJSON<{ ok: boolean; code: number }>(
      `/api/esim/profiles/${encodeURIComponent(id)}?se=${encodeURIComponent(se)}`,
      { method: "DELETE" }
    ),
  setNickname: (id: string, nickname: string, se = "default") =>
    apiJSON<{ ok: boolean; code: number }>(
      `/api/esim/profiles/${encodeURIComponent(id)}/nickname?se=${encodeURIComponent(se)}`,
      { method: "PATCH", body: JSON.stringify({ nickname }) }
    ),
  setCardMsisdn: (id: string, msisdn: string) =>
    apiJSON<{ ok: boolean }>(
      `/api/esim/profiles/${encodeURIComponent(id)}/msisdn`,
      { method: "PATCH", body: JSON.stringify({ msisdn }) }
    ),
  notifications: (se = "default") =>
    apiJSON<{ notifications: NotificationMetadata[] }>(
      `/api/esim/notifications?se=${encodeURIComponent(se)}`
    ),
  processNotification: (seq: number, remove = true, se = "default") =>
    apiJSON<{ ok: boolean }>(
      `/api/esim/notifications/${seq}/process?se=${encodeURIComponent(se)}`,
      { method: "POST", body: JSON.stringify({ remove }) }
    ),
  removeNotification: (seq: number, se = "default") =>
    apiJSON<{ ok: boolean }>(
      `/api/esim/notifications/${seq}?se=${encodeURIComponent(se)}`,
      { method: "DELETE" }
    ),
  scanOperators: () =>
    apiJSON<{ operators: NetworkOperatorOption[] }>("/api/network/scan", { method: "POST" }),
  selectOperator: (payload: { auto?: boolean; plmn?: string; act?: number }) =>
    apiJSON<{ ok: boolean }>("/api/network/select", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  redialNetwork: () =>
    apiJSON<{ ok: boolean }>("/api/network/redial", { method: "POST" }),

  smsList: (card = "") =>
    apiJSON<SMSListResponse>(card ? `/api/sms?card=${encodeURIComponent(card)}` : "/api/sms"),
  smsSync: () => apiJSON<SMSListResponse>("/api/sms/sync", { method: "POST" }),
  smsSend: (number: string, text: string) =>
    apiJSON<{ ok: boolean }>("/api/sms/send", {
      method: "POST",
      body: JSON.stringify({ number, text }),
    }),
  smsMarkRead: (id: string, read: boolean) =>
    apiJSON<{ ok: boolean }>(`/api/sms/${encodeURIComponent(id)}/read`, {
      method: "POST",
      body: JSON.stringify({ read }),
    }),
  smsAssignCard: (id: string, iccid: string) =>
    apiJSON<{ ok: boolean }>(`/api/sms/${encodeURIComponent(id)}/card`, {
      method: "PATCH",
      body: JSON.stringify({ iccid }),
    }),
  smsDelete: (id: string) =>
    apiJSON<{ ok: boolean }>(`/api/sms/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),

  async downloadProfile(
    req: {
      activationCode?: string
      smdp?: string
      matchingId?: string
      confirmationCode?: string
      imei?: string
      se?: string
      insecureTls?: boolean
    },
    onEvent: (ev: { type: string; stage?: string; detail?: string; percent?: number; error?: string }) => void
  ): Promise<void> {
    const res = await fetch("/api/esim/download", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(req),
    })
    if (!res.ok || !res.body) {
      throw new Error(`Download request failed (HTTP ${res.status})`)
    }
    const reader = res.body.getReader()
    const decoder = new TextDecoder()
    let buffer = ""
    while (true) {
      const { value, done } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true })
      const lines = buffer.split("\n")
      buffer = lines.pop() ?? ""
      for (const line of lines) {
        const trimmed = line.trim()
        if (!trimmed) continue
        const ev = JSON.parse(trimmed)
        onEvent(ev)
        if (ev.type === "error") {
          throw new Error(ev.error || "Profile download failed")
        }
      }
    }
  },
}
