// 后端 API 响应类型。形状对齐 internal/api/response.go 与 internal/api/catalog.go。

export interface Page {
  cursor: string
  has_more: boolean
}

export interface SuccessResponse<T> {
  data: T
  page?: Page
}

export interface ApiErrorBody {
  code: string
  message: string
  details?: unknown
}

export interface ErrorResponse {
  error: ApiErrorBody
}

// SessionView 是 /auth/login 与 /auth/me 返回的会话信息。
export interface SessionView {
  host_info: string
  is_local: boolean
  expires_at: string
}

export interface LoginResponse {
  session: SessionView
}

// HostKeyChallenge 在首次连接远程主机时由后端返回（HTTP 409），
// 用于前端向用户呈现 TOFU 指纹确认弹窗。
export interface HostKeyChallenge {
  host: string
  port: number
  key_type: string
  fingerprint: string
}

export interface HostKeyChallengeResponse {
  host_key_challenge: HostKeyChallenge
}

// HostView 是主机簿条目（仅非敏感字段）。
export interface HostView {
  id: string
  name: string
  host: string
  port: number
  username: string
  remark?: string
}

export type LocalModeStatus = { enabled: boolean }

export interface ServiceSummary {
  name: string
  description?: string
  load_state: string
  active_state: string
  sub_state: string
}

export interface ServiceDetail extends ServiceSummary {
  unit_file_state?: string
  fragment_path?: string
  main_pid?: number
  started_at?: string
  doc_urls?: string[]
  triggers?: string[]
}

export type ServicesStateFilter = 'all' | 'running' | 'failed' | 'inactive'

export type AuditAction =
  | 'auth.login'
  | 'auth.logout'
  | 'auth.throttled'
  | 'host_key.trust'
  | 'host_key.mismatch'
  | 'host.create'
  | 'host.update'
  | 'host.delete'

export type AuditResult = 'success' | 'failure'

export interface AuditEvent {
  id: string
  occurred_at: string
  actor_id?: string
  actor_username?: string
  action: AuditAction
  target_type?: string
  target_id?: string
  result: AuditResult
  metadata?: Record<string, unknown>
  remote_addr?: string
  user_agent?: string
}

export interface DockerPort {
  ip: string
  private_port: number
  public_port: number
  type: string
}

export interface DockerContainer {
  id: string
  names: string[]
  image: string
  state: string
  status: string
  ports: DockerPort[]
  ip_address: string
  created: number
}

export interface DockerMount {
  source: string
  destination: string
  mode: string
}

export interface DockerContainerDetail {
  id: string
  names: string[]
  image: string
  state: string
  status: string
  ports: DockerPort[] | null
  ip_address: string
  created: number
  command: string
  started_at: string
  finished_at: string
  restart_count: number
  oom_killed: boolean
  mounts: DockerMount[]
  env?: string[]
}
