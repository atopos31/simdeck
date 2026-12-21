export type Lang = "zh" | "en"

export function detectInitialLang(): Lang {
  try {
    const saved = localStorage.getItem("simdeck.lang")
    if (saved === "zh" || saved === "en") return saved
  } catch {
    // ignore storage errors
  }
  if (typeof navigator !== "undefined" && navigator.language?.toLowerCase().startsWith("zh")) {
    return "zh"
  }
  return "en"
}

export interface Messages {
  // Header
  subtitle: string
  demoMode: string
  uptime: string
  temp: string
  traffic: string
  privacyHidden: string
  privacyShown: string
  privacyTitleHidden: string
  privacyTitleShown: string

  // KPI cards
  activeEsim: string
  none: string
  installedCount: (n: number) => string
  servingCarrier: string
  searching: string
  thermalSoc: string
  pendingAlerts: string
  notificationsCount: (n: number) => string
  freeNvm: (s: string) => string
  loadingEuicc: string

  // Tabs
  tabEsim: (n: number) => string
  tabSms: string
  tabRadio: string
  tabNotifications: string

  // Starlink Link Viz
  online: string
  linking: string
  roaming: string
  band: string
  quality: string
  servingCellFallback: string
  scanning: string
  terminalLabel: string
  downlink: string
  uplink: string
  noWanIp: string
  neighborsCount: (n: number) => string
  clientsCount: (n: number) => string
  noClients: string
  legendDl: string
  legendUl: string

  // eSIM Panel
  euiccHardware: string
  freeNvmBadge: (s: string) => string
  loading: string
  showEid: string
  hideEid: string
  copyEid: string
  defaultSlot: string
  refresh: string
  installEsim: string
  installDialogTitle: string
  installDialogDesc: string
  installModeLpa: string
  installModeManual: string
  activationCodeLabel: string
  smdpLabel: string
  smdpPlaceholder: string
  matchingIdLabel: string
  matchingIdPlaceholder: string
  confirmCodeLabel: string
  confirmCodePlaceholder: string
  imeiLabel: string
  imeiPlaceholder: string
  skipTlsTitle: string
  skipTlsDesc: string
  cancel: string
  installing: string
  downloadInstall: string
  startingSession: string
  installedSuccess: string
  installedToast: string
  unnamedProfile: string
  unknownProvider: string
  active: string
  disabled: string
  enable: string
  enablingRedial: string
  disable: string
  redialWan: string
  redialingWan: string
  toastRedialDone: string
  toastEnabledRedialed: (name: string) => string
  editNickname: string
  disableBeforeDelete: string
  deleteProfile: string
  showIccid: string
  hideIccid: string
  editNicknameTitle: string
  nicknameLabel: string
  nicknamePlaceholder: string
  phoneLabel: string
  phonePlaceholder: string
  phoneHint: string
  phoneRowLabel: string
  phoneAddPrompt: string
  phoneSourceSim: string
  phoneSourceManual: string
  showPhone: string
  hidePhone: string
  copyPhone: string
  copiedPhone: string
  toastCardUpdated: string
  save: string
  deleteConfirmTitle: string
  deleteConfirmDesc: (name: string) => string
  confirmDelete: string
  toastEnabled: (name: string) => string
  toastDisabled: (name: string) => string
  toastDeleted: (name: string) => string
  toastNicknameUpdated: string
  toastEuiccErr: (msg: string) => string

  // Notifications Panel
  notifTitle: string
  notifDesc: string
  reportingProgress: (p: string) => string
  processCleanAll: (n: number) => string
  noNotifications: string
  reportAndClean: string
  removeWithoutReport: string
  toastNotifProcessed: (seq: number) => string
  toastNotifRemoved: (seq: number) => string
  toastNotifAllDone: (n: number) => string
  toastNotifPartial: (ok: number, total: number, firstErr: string) => string

  // Carrier Panel
  nrServingCell: string
  lteServingCell: string
  notCamped: string
  hideCellIds: string
  showCellIds: string
  bandwidth: string
  nodeCell: string
  neighborStations: (n: number) => string
  neighborStationsDesc: string
  noNeighbors: string
  carrierTitle: string
  carrierDesc: string
  autoSelect: string
  scanPlmns: string
  scanningPlmns: (sec: number) => string
  scanHint: string
  scanRunningHint: (sec: number) => string
  quickSwitchLabel: string
  switching: string
  connected: string
  select: string
  toastFoundPlmns: (n: number) => string
  toastSwitchedAuto: string
  toastSwitchedPlmn: (plmn: string) => string
  opStatus: Record<string, string>

  // SMS Panel
  smsTitle: string
  smsReceivingOn: (label: string) => string
  smsSync: string
  smsSyncing: string
  smsSendBtn: string
  smsAllCards: (n: number) => string
  smsUntaggedFilter: (n: number) => string
  smsEmpty: string
  smsReceivedDir: string
  smsSentDir: string
  smsHistoricalTag: string
  smsAssignCard: string
  smsClearCardTag: string
  smsAutoTagHint: string
  smsCopyOtp: (code: string) => string
  smsCopiedOtp: (code: string) => string
  smsCopiedText: string
  smsMarkRead: string
  smsMarkUnread: string
  smsDelete: string
  smsDeletedToast: string
  smsSyncedToast: (n: number) => string
  smsCardAssignedToast: string
  smsSendDialogTitle: string
  smsSendDialogDesc: (cardLabel: string) => string
  smsRecipientLabel: string
  smsRecipientPlaceholder: string
  smsMessageLabel: string
  smsMessagePlaceholder: string
  smsSending: string
  smsSendConfirm: string
  smsSentToast: string
  smsDeleteConfirmTitle: string
  smsDeleteConfirmDesc: string
}

export const MESSAGES: Record<Lang, Messages> = {
  zh: {
    subtitle: "纯 Go SGP.22 eSIM 管理与蜂窝链路遥测",
    demoMode: "演示模式",
    uptime: "运行时间",
    temp: "温度",
    traffic: "总流量",
    privacyHidden: "隐私隐藏中",
    privacyShown: "已显示明文",
    privacyTitleHidden: "当前已隐藏敏感信息，点击全部显示",
    privacyTitleShown: "当前显示明文，点击隐藏敏感信息",

    activeEsim: "当前启用 eSIM",
    none: "未启用",
    installedCount: (n) => `已安装 ${n} 张`,
    servingCarrier: "当前运营商",
    searching: "搜网中...",
    thermalSoc: "芯片温度 / 负载",
    pendingAlerts: "待处理通知",
    notificationsCount: (n) => `${n} 条通知`,
    freeNvm: (s) => `剩余 ${s} NVM`,
    loadingEuicc: "读取芯片中...",

    tabEsim: (n) => `eSIM (${n})`,
    tabSms: "短信",
    tabRadio: "选网",
    tabNotifications: "通知",

    online: "在线",
    linking: "连接中",
    roaming: "漫游",
    band: "频段",
    quality: "质量",
    servingCellFallback: "服务基站",
    scanning: "搜索中",
    terminalLabel: "SIMDECK 终端",
    downlink: "下行速率",
    uplink: "上行速率",
    noWanIp: "无 WAN IP",
    neighborsCount: (n) => `${n} 个邻区`,
    clientsCount: (n) => `${n} 台连接设备`,
    noClients: "暂无客户端接入",
    legendDl: "下行 DL",
    legendUl: "上行 UL",

    euiccHardware: "eUICC 芯片状态",
    freeNvmBadge: (s) => `剩余 ${s}`,
    loading: "读取中...",
    showEid: "显示完整 EID",
    hideEid: "隐藏 EID",
    copyEid: "复制 EID",
    defaultSlot: "默认",
    refresh: "刷新",
    installEsim: "下载 eSIM",
    installDialogTitle: "下载并安装 eSIM（SGP.22）",
    installDialogDesc: "支持粘贴完整 LPA 激活码，或手动输入 SM-DP+ 域名与激活码（Matching ID），由纯 Go pkg/euicc 原生执行。",
    installModeLpa: "LPA 激活码",
    installModeManual: "域名 + 激活码",
    activationCodeLabel: "完整 LPA 码（Activation Code）",
    smdpLabel: "SM-DP+ 服务器域名",
    smdpPlaceholder: "例如：rsp.truphone.com / smdp.io",
    matchingIdLabel: "激活码 / Matching ID（可选）",
    matchingIdPlaceholder: "例如：QRF-BETTERROAMING-...",
    confirmCodeLabel: "确认码（可选）",
    confirmCodePlaceholder: "运营商要求时填写",
    imeiLabel: "自定义 IMEI（可选）",
    imeiPlaceholder: "15 位 IMEI",
    skipTlsTitle: "跳过 WebPKI TLS 证书校验",
    skipTlsDesc: "GSMA SM-DP+ 默认使用 GSMA CI 证书，保持开启即可",
    cancel: "取消",
    installing: "安装中...",
    downloadInstall: "下载并安装",
    startingSession: "正在建立 SGP.22 会话...",
    installedSuccess: "eSIM 配置文件安装成功",
    installedToast: "eSIM 安装完成！如运营商需要，请在通知队列中上报通知。",
    unnamedProfile: "未命名配置",
    unknownProvider: "未知运营商",
    active: "已启用",
    disabled: "已停用",
    enable: "启用",
    enablingRedial: "切卡重拨中...",
    disable: "停用",
    redialWan: "重置射频并重拨",
    redialingWan: "重拨中...",
    toastRedialDone: "射频已重置，WAN 正在用当前 eSIM 重新拨号",
    toastEnabledRedialed: (name) => `已启用 ${name}，并已重置射频重新拨号`,
    editNickname: "修改备注名",
    disableBeforeDelete: "请先停用后再删除",
    deleteProfile: "删除配置",
    showIccid: "显示 ICCID",
    hideIccid: "隐藏 ICCID",
    editNicknameTitle: "编辑卡片信息",
    nicknameLabel: "卡片备注名（写入 eUICC）",
    nicknamePlaceholder: "例如：英国漫游 / 备用新加坡",
    phoneLabel: "本卡手机号（可选，留空则尝试自动读取 SIM）",
    phonePlaceholder: "例如 +447700900101",
    phoneHint: "激活过的卡会自动读取 EF_MSISDN 并记住；未写号卡可在此手动填写。",
    phoneRowLabel: "PHONE",
    phoneAddPrompt: "+ 添加手机号",
    phoneSourceSim: "SIM",
    phoneSourceManual: "手动",
    showPhone: "显示手机号",
    hidePhone: "隐藏手机号",
    copyPhone: "复制手机号",
    copiedPhone: "已复制手机号",
    toastCardUpdated: "卡片信息已更新",
    save: "保存",
    deleteConfirmTitle: "确认删除此 eSIM？",
    deleteConfirmDesc: (name) =>
      `将从 eUICC 芯片永久擦除「${name}」，并生成一条删除通知等待上报给运营商。`,
    confirmDelete: "确认删除",
    toastEnabled: (name) => `已启用 ${name}`,
    toastDisabled: (name) => `已停用 ${name}`,
    toastDeleted: (name) => `已删除 ${name}`,
    toastNicknameUpdated: "备注名已更新",
    toastEuiccErr: (msg) => `eUICC 读取失败：${msg}`,

    notifTitle: "SGP.22 通知队列",
    notifDesc: "待通过 ES9+ 上报给运营商的安装/启用/停用/删除回执。",
    reportingProgress: (p) => `正在上报 ${p}...`,
    processCleanAll: (n) => `一键上报并清理全部 (${n})`,
    noNotifications: "暂无待处理的 eUICC 通知。",
    reportAndClean: "上报并清理",
    removeWithoutReport: "仅从卡内删除（不上报）",
    toastNotifProcessed: (seq) => `通知 #${seq} 已上报并清理`,
    toastNotifRemoved: (seq) => `通知 #${seq} 已从本地移除`,
    toastNotifAllDone: (n) => `已全部上报并清理 ${n} 条通知`,
    toastNotifPartial: (ok, total, err) => `成功 ${ok}/${total} 条，失败：${err}`,

    nrServingCell: "5G NR 服务小区",
    lteServingCell: "4G LTE 服务小区",
    notCamped: "当前未驻留该制式",
    hideCellIds: "隐藏基站 ID / TAC",
    showCellIds: "显示基站 ID / TAC",
    bandwidth: "带宽",
    nodeCell: "基站 / 小区",
    neighborStations: (n) => `周边邻区基站 (${n})`,
    neighborStationsDesc: "F50 实时扫描到的周边 4G/5G 扇区",
    noNeighbors: "当前采样周期基带未上报邻区信息。",
    carrierTitle: "运营商与漫游选网",
    carrierDesc: "扫描附近可用 PLMN（AT+COPS=?）并手动锁网",
    autoSelect: "自动选网",
    scanPlmns: "扫描运营商",
    scanningPlmns: (sec) => `扫描中 ${sec}s`,
    scanHint: "点击「扫描运营商」搜索周边 4G/5G 网络（全频段约需 50-70 秒），或直接点击上方快捷锁网。",
    scanRunningHint: (sec) => `正在进行全频段 4G/5G 基站搜网（已耗时 ${sec}s，通常需 50-70 秒）...`,
    quickSwitchLabel: "快捷锁网",
    switching: "切换中...",
    connected: "当前网络",
    select: "切换",
    toastFoundPlmns: (n) => `扫描完成，发现 ${n} 个可用网络`,
    toastSwitchedAuto: "已切换为自动选网模式",
    toastSwitchedPlmn: (plmn) => `已切换到网络 PLMN ${plmn}`,
    opStatus: {
      current: "当前",
      available: "可用",
      forbidden: "禁止",
      unknown: "未知",
    },

    smsTitle: "短信收件箱",
    smsReceivingOn: (label) => `当前收信卡：${label}`,
    smsSync: "同步",
    smsSyncing: "同步中...",
    smsSendBtn: "发短信",
    smsAllCards: (n) => `全部 (${n})`,
    smsUntaggedFilter: (n) => `历史未标记 (${n})`,
    smsEmpty: "暂无短信记录。新收到的短信会自动标记所属 eSIM 卡并显示在这里。",
    smsReceivedDir: "收件",
    smsSentDir: "已发",
    smsHistoricalTag: "历史未标记",
    smsAssignCard: "归属到卡",
    smsClearCardTag: "清除卡标记",
    smsAutoTagHint: "实时按当前激活卡自动标记",
    smsCopyOtp: (code) => `复制验证码 ${code}`,
    smsCopiedOtp: (code) => `已复制验证码 ${code}`,
    smsCopiedText: "已复制短信正文",
    smsMarkRead: "标为已读",
    smsMarkUnread: "标为未读",
    smsDelete: "删除",
    smsDeletedToast: "已删除短信",
    smsSyncedToast: (n) => `短信同步完成，当前共 ${n} 条`,
    smsCardAssignedToast: "已更新短信所属卡标记",
    smsSendDialogTitle: "发送短信",
    smsSendDialogDesc: (cardLabel) => `将通过当前激活卡「${cardLabel}」发送短信。`,
    smsRecipientLabel: "收件人号码",
    smsRecipientPlaceholder: "例如 +447700900123 或 10010",
    smsMessageLabel: "短信内容",
    smsMessagePlaceholder: "输入要发送的短信内容（单条中文最多 70 字 / 英文 160 字）",
    smsSending: "发送中...",
    smsSendConfirm: "发送",
    smsSentToast: "短信已发送",
    smsDeleteConfirmTitle: "删除这条短信？",
    smsDeleteConfirmDesc: "删除后将从本地短信池移除，不会再重新导入。",
  },
  en: {
    subtitle: "Pure-Go SGP.22 eSIM & Cellular Link Telemetry",
    demoMode: "DEMO MODE",
    uptime: "UPTIME",
    temp: "TEMP",
    traffic: "TRAFFIC",
    privacyHidden: "Privacy On",
    privacyShown: "Visible",
    privacyTitleHidden: "Sensitive fields hidden — click to reveal all",
    privacyTitleShown: "Sensitive fields visible — click to hide all",

    activeEsim: "Active eSIM",
    none: "None",
    installedCount: (n) => `${n} installed`,
    servingCarrier: "Serving Carrier",
    searching: "Searching...",
    thermalSoc: "Thermal / SoC",
    pendingAlerts: "Pending Alerts",
    notificationsCount: (n) => `${n} notifications`,
    freeNvm: (s) => `${s} free NVM`,
    loadingEuicc: "Loading eUICC...",

    tabEsim: (n) => `eSIM (${n})`,
    tabSms: "SMS",
    tabRadio: "Radio",
    tabNotifications: "Alerts",

    online: "ONLINE",
    linking: "LINKING",
    roaming: "ROAMING",
    band: "BAND",
    quality: "QUALITY",
    servingCellFallback: "SERVING CELL",
    scanning: "SCANNING",
    terminalLabel: "SIMDECK TERMINAL",
    downlink: "Downlink",
    uplink: "Uplink",
    noWanIp: "No WAN IP",
    neighborsCount: (n) => `${n} neighbors`,
    clientsCount: (n) => `${n} clients`,
    noClients: "No clients attached",
    legendDl: "Downlink",
    legendUl: "Uplink",

    euiccHardware: "eUICC Hardware",
    freeNvmBadge: (s) => `${s} Free NVM`,
    loading: "Loading...",
    showEid: "Reveal full EID",
    hideEid: "Mask EID",
    copyEid: "Copy EID",
    defaultSlot: "Default",
    refresh: "Refresh",
    installEsim: "Install eSIM",
    installDialogTitle: "Install eSIM Profile (SGP.22)",
    installDialogDesc:
      "Paste a full GSMA LPA string or enter SM-DP+ domain and Matching ID manually. Executed natively by Go pkg/euicc.",
    installModeLpa: "LPA Code",
    installModeManual: "SM-DP+ & Code",
    activationCodeLabel: "Full LPA Activation Code",
    smdpLabel: "SM-DP+ Server Domain",
    smdpPlaceholder: "e.g. rsp.truphone.com / smdp.io",
    matchingIdLabel: "Activation Code / Matching ID (optional)",
    matchingIdPlaceholder: "e.g. QRF-BETTERROAMING-...",
    confirmCodeLabel: "Confirmation Code (optional)",
    confirmCodePlaceholder: "If required by carrier",
    imeiLabel: "IMEI Override (optional)",
    imeiPlaceholder: "15-digit IMEI",
    skipTlsTitle: "Skip WebPKI TLS Verification",
    skipTlsDesc: "GSMA SM-DP+ uses GSMA RSP CI roots; leave enabled for carrier servers",
    cancel: "Cancel",
    installing: "Installing...",
    downloadInstall: "Download & Install",
    startingSession: "Starting SGP.22 session...",
    installedSuccess: "Profile installed successfully",
    installedToast: "eSIM profile installed! Process pending notifications if required.",
    unnamedProfile: "Unnamed Profile",
    unknownProvider: "Unknown Provider",
    active: "ACTIVE",
    disabled: "DISABLED",
    enable: "Enable",
    enablingRedial: "Switching & Redialing...",
    disable: "Disable",
    redialWan: "Cycle Radio & Redial",
    redialingWan: "Redialing...",
    toastRedialDone: "Radio cycled & WAN redialed for active eSIM",
    toastEnabledRedialed: (name) => `Enabled ${name} & redialed WAN`,
    editNickname: "Edit Nickname",
    disableBeforeDelete: "Disable profile before deleting",
    deleteProfile: "Delete profile",
    showIccid: "Reveal ICCID",
    hideIccid: "Mask ICCID",
    editNicknameTitle: "Edit Card Details",
    nicknameLabel: "Profile Nickname (stored on eUICC)",
    nicknamePlaceholder: "e.g. Travel UK / Backup SG",
    phoneLabel: "Phone Number / MSISDN (optional, leave empty to auto-read SIM)",
    phonePlaceholder: "e.g. +447700900101",
    phoneHint: "Auto-read from SIM EF_MSISDN when active and cached across card switches.",
    phoneRowLabel: "PHONE",
    phoneAddPrompt: "+ Add number",
    phoneSourceSim: "SIM",
    phoneSourceManual: "Manual",
    showPhone: "Reveal phone number",
    hidePhone: "Mask phone number",
    copyPhone: "Copy phone number",
    copiedPhone: "Copied phone number",
    toastCardUpdated: "Card details updated",
    save: "Save",
    deleteConfirmTitle: "Delete eSIM Profile?",
    deleteConfirmDesc: (name) =>
      `This permanently erases "${name}" from the eUICC. A delete notification will be queued for carrier reporting.`,
    confirmDelete: "Confirm Delete",
    toastEnabled: (name) => `Enabled ${name}`,
    toastDisabled: (name) => `Disabled ${name}`,
    toastDeleted: (name) => `Deleted ${name}`,
    toastNicknameUpdated: "Nickname updated",
    toastEuiccErr: (msg) => `eUICC load error: ${msg}`,

    notifTitle: "SGP.22 Notification Queue",
    notifDesc: "Pending install/enable/disable/delete receipts awaiting ES9+ carrier delivery.",
    reportingProgress: (p) => `Reporting ${p}...`,
    processCleanAll: (n) => `Process & Clean All (${n})`,
    noNotifications: "No pending eUICC notifications.",
    reportAndClean: "Report & Clean",
    removeWithoutReport: "Remove without reporting",
    toastNotifProcessed: (seq) => `Notification #${seq} reported & cleared`,
    toastNotifRemoved: (seq) => `Notification #${seq} removed locally`,
    toastNotifAllDone: (n) => `Processed & cleaned all ${n} notifications`,
    toastNotifPartial: (ok, total, err) => `Reported ${ok}/${total}; failed: ${err}`,

    nrServingCell: "5G NR Serving Cell",
    lteServingCell: "4G LTE Serving Cell",
    notCamped: "Not currently camped on this RAT",
    hideCellIds: "Mask Node / Cell ID & TAC",
    showCellIds: "Reveal Node / Cell ID & TAC",
    bandwidth: "Bandwidth",
    nodeCell: "Node / Cell",
    neighborStations: (n) => `Neighbor Base Stations (${n})`,
    neighborStationsDesc: "Real-time RF sectors visible around the F50",
    noNeighbors: "No neighbor cells reported by modem in this frame.",
    carrierTitle: "Carrier & Roaming Network",
    carrierDesc: "Scan nearby PLMNs (AT+COPS=?) and lock roaming carrier",
    autoSelect: "Auto",
    scanPlmns: "Scan PLMNs",
    scanningPlmns: (sec) => `Scanning ${sec}s`,
    scanHint: "Click Scan PLMNs for a full 4G/5G band search (~50-70s on F50), or use quick presets above.",
    scanRunningHint: (sec) => `Scanning all 4G/5G bands (${sec}s elapsed, typically 50-70s)...`,
    quickSwitchLabel: "Quick Lock",
    switching: "Switching...",
    connected: "Connected",
    select: "Select",
    toastFoundPlmns: (n) => `Found ${n} PLMNs`,
    toastSwitchedAuto: "Switched to Automatic PLMN selection",
    toastSwitchedPlmn: (plmn) => `Switched to PLMN ${plmn}`,
    opStatus: {
      current: "current",
      available: "available",
      forbidden: "forbidden",
      unknown: "unknown",
    },

    smsTitle: "SMS Inbox",
    smsReceivingOn: (label) => `Receiving on: ${label}`,
    smsSync: "Sync",
    smsSyncing: "Syncing...",
    smsSendBtn: "Send",
    smsAllCards: (n) => `All (${n})`,
    smsUntaggedFilter: (n) => `Historical (${n})`,
    smsEmpty: "No SMS messages yet. Newly received messages are automatically tagged with the active eSIM card.",
    smsReceivedDir: "IN",
    smsSentDir: "OUT",
    smsHistoricalTag: "Historical",
    smsAssignCard: "Assign card",
    smsClearCardTag: "Clear card tag",
    smsAutoTagHint: "Auto-tagged by active eSIM",
    smsCopyOtp: (code) => `Copy OTP ${code}`,
    smsCopiedOtp: (code) => `Copied OTP ${code}`,
    smsCopiedText: "Copied SMS text",
    smsMarkRead: "Mark read",
    smsMarkUnread: "Mark unread",
    smsDelete: "Delete",
    smsDeletedToast: "SMS deleted",
    smsSyncedToast: (n) => `SMS synced (${n} total)`,
    smsCardAssignedToast: "Updated SMS card attribution",
    smsSendDialogTitle: "Send SMS",
    smsSendDialogDesc: (cardLabel) => `Sending via currently active card: ${cardLabel}`,
    smsRecipientLabel: "Recipient Number",
    smsRecipientPlaceholder: "e.g. +447700900123",
    smsMessageLabel: "Message",
    smsMessagePlaceholder: "Enter SMS text (up to 160 GSM or 70 Unicode chars)",
    smsSending: "Sending...",
    smsSendConfirm: "Send SMS",
    smsSentToast: "SMS sent",
    smsDeleteConfirmTitle: "Delete this SMS?",
    smsDeleteConfirmDesc: "This permanently removes the message from the local pool.",
  },
}
