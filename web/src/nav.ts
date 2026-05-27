// 导航与页面元数据。集中定义所有"页面"的标题、图标、统计 mock，让 AppShell
// 与 PlaceholderView 共用。真实接通的模块（services / logs）走自己的 view；
// 其他 14 个仍在 prototype 阶段的模块走 /page/:pageId + PlaceholderView。

import type { Component } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import {
  ArchiveRestore,
  Box,
  CalendarClock,
  Cpu,
  Database,
  Folder,
  Globe,
  LayoutDashboard,
  Package,
  ScrollText,
  Server,
  Settings2,
  ShieldAlert,
  ShieldCheck,
  SquareTerminal,
  Wrench,
} from 'lucide-vue-next'

export interface QuickStat {
  label: string
  value: string
  note: string
}

export interface PageMeta {
  id: string
  title: string
  section: string
  description: string
  icon: Component
  to: RouteLocationRaw
  /** 是否已经接到真实后端 API；否则只渲染 mock 卡片。 */
  live: boolean
  stats: QuickStat[]
  actions: string[]
  feed: string[]
}

export const pages: PageMeta[] = [
  {
    id: 'dashboard',
    title: '仪表盘',
    section: '总览',
    description: '聚合节点状态、告警和近期任务。',
    icon: LayoutDashboard,
    to: { name: 'dashboard' },
    live: false,
    stats: [
      { label: '在线节点', value: '12', note: '全部受控' },
      { label: '待处理告警', value: '3', note: '1 高危' },
      { label: '今日任务', value: '18', note: '4 已完成' },
    ],
    actions: ['刷新概览', '查看告警', '进入终端'],
    feed: ['系统资源曲线稳定', '一台主机触发包更新提示', '最近备份成功'],
  },
  {
    id: 'services',
    title: '系统服务',
    section: '服务管理',
    description: '查看 systemd 单元、状态与单元文件路径。',
    icon: Server,
    to: { name: 'services' },
    live: true,
    stats: [],
    actions: [],
    feed: [],
  },
  {
    id: 'docker',
    title: 'Docker 容器',
    section: '服务管理',
    description: '管理容器生命周期、日志和资源限制。',
    icon: Box,
    to: { name: 'docker' },
    live: true,
    stats: [],
    actions: [],
    feed: [],
  },
  {
    id: 'process',
    title: '进程管理',
    section: '服务管理',
    description: '追踪系统进程与常驻应用。',
    icon: Cpu,
    to: { name: 'placeholder', params: { pageId: 'process' } },
    live: false,
    stats: [
      { label: '活跃进程', value: '214', note: '8 个高负载' },
      { label: 'PM2 应用', value: '6', note: '均在线' },
      { label: '僵尸进程', value: '0', note: '无异常' },
    ],
    actions: ['排序 CPU', '排序内存', '结束进程'],
    feed: ['backup-worker 正在压缩归档', 'pm2 dashboard 进程运行正常', '无长时间阻塞任务'],
  },
  {
    id: 'appstore',
    title: '应用商店',
    section: '应用',
    description: '安装常见服务并自动挂载反代与证书。',
    icon: Package,
    to: { name: 'placeholder', params: { pageId: 'appstore' } },
    live: false,
    stats: [
      { label: '可安装应用', value: '24', note: '8 个推荐' },
      { label: '已安装应用', value: '11', note: '6 个在线' },
      { label: '更新提醒', value: '2', note: '需维护' },
    ],
    actions: ['查看模板', '安装应用', '同步索引'],
    feed: ['WordPress 模板已更新', 'PostgreSQL 版本有新包', '应用索引 2 分钟前刷新'],
  },
  {
    id: 'nginx',
    title: 'Nginx 管理',
    section: '应用',
    description: '管理站点、反向代理与配置重载。',
    icon: Globe,
    to: { name: 'nginx' },
    live: true,
    stats: [],
    actions: [],
    feed: [],
  },
  {
    id: 'database',
    title: '数据库',
    section: '应用',
    description: '查看数据库实例、库和账户状态。',
    icon: Database,
    to: { name: 'placeholder', params: { pageId: 'database' } },
    live: false,
    stats: [
      { label: '实例', value: '5', note: 'MySQL / PG / Redis' },
      { label: '数据库', value: '38', note: '2 个只读' },
      { label: '用户', value: '16', note: '权限已分配' },
    ],
    actions: ['刷新实例', '创建用户', '进入 SQL'],
    feed: ['MySQL 备份上次执行成功', 'Redis 实例使用率 34%', 'PostgreSQL 复制延迟正常'],
  },
  {
    id: 'ssl',
    title: 'SSL 证书',
    section: '应用',
    description: '集中管理签发、续期和站点绑定。',
    icon: ShieldCheck,
    to: { name: 'placeholder', params: { pageId: 'ssl' } },
    live: false,
    stats: [
      { label: '证书总数', value: '13', note: '2 需续期' },
      { label: '自动续期', value: '10', note: '已启用' },
      { label: '绑定站点', value: '8', note: '覆盖主域' },
    ],
    actions: ['申请证书', '批量续期', '绑定站点'],
    feed: ['*.example.com 证书将于 9 天后到期', '签发队列里有 1 个任务', "Let's Encrypt 连接正常"],
  },
  {
    id: 'packages',
    title: '软件包',
    section: '系统工具',
    description: '检查 apt / yum / dnf 更新并批量维护。',
    icon: Wrench,
    to: { name: 'placeholder', params: { pageId: 'packages' } },
    live: false,
    stats: [
      { label: '可升级包', value: '3', note: '1 安全更新' },
      { label: '锁定包', value: '2', note: '避免回退' },
      { label: '最近检查', value: '7m', note: '自动刷新' },
    ],
    actions: ['全部更新', '查看安全包', '清理缓存'],
    feed: ['openssl、curl、nodejs 可升级', '安全源同步成功', '包缓存占用 128 MB'],
  },
  {
    id: 'files',
    title: '文件管理',
    section: '系统工具',
    description: '浏览目录、编辑和上传文件。',
    icon: Folder,
    to: { name: 'placeholder', params: { pageId: 'files' } },
    live: false,
    stats: [
      { label: '已打开目录', value: '4', note: '当前在 /etc' },
      { label: '最近编辑', value: '6', note: '配置文件为主' },
      { label: '上传队列', value: '1', note: '待完成' },
    ],
    actions: ['新建文件', '上传', '刷新目录'],
    feed: ['nginx.conf 已改动', '有 1 个上传等待校验', '/var/log 占用 2.3 GB'],
  },
  {
    id: 'cron',
    title: '定时任务',
    section: '系统工具',
    description: '管理周期任务与执行状态。',
    icon: CalendarClock,
    to: { name: 'placeholder', params: { pageId: 'cron' } },
    live: false,
    stats: [
      { label: '任务数量', value: '14', note: '3 条禁用' },
      { label: '最近运行', value: '2m', note: '成功' },
      { label: '失败任务', value: '1', note: '需要检查' },
    ],
    actions: ['新增任务', '执行一次', '查看历史'],
    feed: ['数据库备份任务 02:00 执行成功', '日志轮转任务已完成', '系统清理任务下次运行于 23:30'],
  },
  {
    id: 'firewall',
    title: '防火墙',
    section: '系统工具',
    description: '维护规则、端口和访问白名单。',
    icon: ShieldAlert,
    to: { name: 'placeholder', params: { pageId: 'firewall' } },
    live: false,
    stats: [
      { label: '活动规则', value: '18', note: '2 条拒绝' },
      { label: '开放端口', value: '4', note: 'SSH 已保护' },
      { label: '阻止 IP', value: '7', note: '自动记录' },
    ],
    actions: ['新增规则', '启用防火墙', '导出配置'],
    feed: ['22 端口仅对白名单开放', '最近封禁 1 个异常地址', 'UFW 规则同步完成'],
  },
  {
    id: 'backup',
    title: '备份与恢复',
    section: '安全与运维',
    description: '管理本地与远程备份策略。',
    icon: ArchiveRestore,
    to: { name: 'placeholder', params: { pageId: 'backup' } },
    live: false,
    stats: [
      { label: '备份计划', value: '5', note: '每日 3 条' },
      { label: '最近备份', value: '42m', note: '成功' },
      { label: '保留周期', value: '14d', note: '远程同步' },
    ],
    actions: ['立即备份', '恢复检查', '查看存储'],
    feed: ['MySQL 备份 128 MB 已上传', '站点快照保留策略正常', '恢复演练待安排'],
  },
  {
    id: 'logs',
    title: '审计日志',
    section: '安全与运维',
    description: '查看面板审计事件，追溯谁在何时做了什么。',
    icon: ScrollText,
    to: { name: 'audit' },
    live: true,
    stats: [],
    actions: [],
    feed: [],
  },
  {
    id: 'terminal',
    title: '终端',
    section: '其他',
    description: '打开浏览器中的受控终端会话。',
    icon: SquareTerminal,
    to: { name: 'placeholder', params: { pageId: 'terminal' } },
    live: false,
    stats: [
      { label: '活动会话', value: '2', note: '1 root' },
      { label: '历史命令', value: '28', note: '可回看' },
      { label: '剪贴板', value: '启用', note: '受限模式' },
    ],
    actions: ['新建会话', '发送命令', '结束会话'],
    feed: ['会话 1 处于空闲状态', '最近一条命令是 systemctl status nginx', '终端连接稳定'],
  },
  {
    id: 'settings',
    title: '面板设置',
    section: '其他',
    description: '调整安全、通知和外观偏好。',
    icon: Settings2,
    to: { name: 'placeholder', params: { pageId: 'settings' } },
    live: false,
    stats: [
      { label: '安全策略', value: '标准', note: '已启用确认' },
      { label: '通知通道', value: '3', note: '邮件 / Webhook' },
      { label: '主题', value: '暗色', note: '跟随系统' },
    ],
    actions: ['保存设置', '导出配置', '重置外观'],
    feed: ['API 前缀保持 /api/v1', '通知 webhook 已联通', '本地主题同步成功'],
  },
]

export const sectionOrder = ['总览', '服务管理', '应用', '系统工具', '安全与运维', '其他']

export function getPageByRouteId(pageId: string | undefined): PageMeta | undefined {
  if (!pageId) return undefined
  return pages.find((page) => page.id === pageId)
}
