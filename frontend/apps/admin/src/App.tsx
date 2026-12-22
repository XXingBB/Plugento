import { useEffect, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import type {
  Agent,
  AgentTemplate,
  PageResult,
  Skill as SkillView,
  SkillTemplate,
  User,
} from '@plugento/core';
import { GatewayAdminPanel, GatewayClient, GatewayClientProvider } from '@plugento/gateway-admin';
import { McpGatewayPanel } from './McpGatewayPanel';
import {
  apiLogin,
  apiRequest,
  uploadForm,
} from '@plugento/core';
import {
  AgentIcon,
  Alert,
  App as AntApp,
  ApiOutlined,
  AppstoreOutlined,
  Avatar,
  Badge,
  BarChartOutlined,
  Button,
  Card,
  CheckOutlined,
  ClockCircleOutlined,
  Col,
  DEFAULT_PAGE_SIZE,
  DeploymentUnitOutlined,
  Descriptions,
  Drawer,
  EditOutlined,
  Empty,
  FileTextOutlined,
  Flex,
  Form,
  HistoryOutlined,
  Input,
  Layout,
  List,
  LockOutlined,
  LoginShell,
  LogoutOutlined,
  Menu,
  Modal,
  ModalForm,
  PAGE_SIZE_OPTIONS,
  PagedTable,
  Pagination,
  PlusOutlined,
  Popconfirm,
  ProFormDependency,
  ProFormDigit,
  ProFormSelect,
  ProFormSwitch,
  ProFormText,
  ProFormTextArea,
  ReloadOutlined,
  RobotOutlined,
  Row,
  Select,
  Space,
  Spin,
  StarOutlined,
  Steps,
  Switch,
  Tabs,
  Tag,
  TeamOutlined,
  ThunderboltOutlined,
  Timeline,
  Tooltip,
  Typography,
  Upload,
  UploadOutlined,
  UserOutlined,
  type MenuProps,
  type ProColumns,
} from '@plugento/ui';

type ExtensionView = {
  id: string;
  name: string;
  version: string;
  kind: string;
  description: string;
  trustLevel: string;
  enabled: boolean;
  runtimeState: string;
  builtin: boolean;
  serverRef?: string | null;
  removable?: boolean;
};

type GatewayServerOption = {
  ref: string;
  name: string;
  transport: string;
  enabled: boolean;
  tools: { name: string; description?: string }[];
};

type GatewayPluginForm = {
  id: string;
  name: string;
  description?: string;
  serverRef: string;
  tools?: string[];
  trustLevel?: string;
};

type SlotView = {
  slot: string;
  label: string;
  description: string;
  currentExtensionId: string | null;
  options: { extensionId: string; name: string }[];
};

type AgentProfileView = Agent;

type LlmProfileView = {
  id: number;
  name: string;
  providerKind: string;
  baseUrl: string;
  model: string;
  contextWindow: number;
  isDefault: boolean;
  enabled: boolean;
  hasApiKey: boolean;
};

type MemberView = { id: number; username: string; displayName: string; role: string; workspaceId: number };

type RunAdminView = {
  id: number;
  sessionId: number;
  status: string;
  promptTokens: number | null;
  completionTokens: number | null;
  errorMessage: string | null;
  startedAt: string | null;
  finishedAt: string | null;
};

type AuditLogView = {
  id: number;
  actorId: number | null;
  actorUsername: string | null;
  actorDisplayName: string | null;
  actorRole: string | null;
  action: string;
  description: string;
  httpMethod: string | null;
  path: string | null;
  targetType: string | null;
  targetId: string | null;
  statusCode: number | null;
  success: boolean;
  errorMessage: string | null;
  requestJson: string | null;
  changesJson: string | null;
  ip: string | null;
  userAgent: string | null;
  createdAt: string;
};

type ExtensionConfigField = {
  key: string;
  label: string;
  type: string;
  secret: boolean;
  required: boolean;
  description: string;
  defaultValue: string | null;
  options: string[];
};

type ExtensionConfigView = {
  extensionId: string;
  fields: ExtensionConfigField[];
  values: Record<string, string>;
  configuredSecrets: string[];
};

type ExtensionLogView = {
  extensionId: string;
  runtimeState: string;
  enabled: boolean;
  connected: boolean;
  lastError: string | null;
  lines: string[];
};

type ExtensionVersionView = {
  id: number;
  version: string;
  active: boolean;
  manifestJson: string;
  packagePath: string;
  installedAt: string;
};

type SkillAdminView = {
  id: number | null;
  key: string;
  name: string;
  description: string;
  promptMd: string;
  enabled: boolean;
  builtin: boolean;
  createdAt: string | null;
};

type SkillForm = { key: string; name: string; description?: string; promptMd: string; enabled?: boolean };
type ExternalAgentView = {
  id: number;
  runtimeKey: string;
  name: string;
  icon: string;
  category: string;
  description: string;
  protocol: string;
  command: string[];
  sandboxMode: string;
  sandboxImage: string | null;
  permissionMode: string;
  env: Record<string, string>;
  secretKeys: string[];
  enabled: boolean;
  createdAt: string;
  updatedAt: string;
};
type ExternalAgentTemplate = {
  key: string;
  name: string;
  icon: string;
  category: string;
  description: string;
  protocol: string;
  command: string[];
  sandboxMode: string;
  sandboxImage: string | null;
  permissionMode: string;
  env: Record<string, string>;
};
type ExternalAgentStatus = {
  enabled: boolean;
  sandboxModes: string[];
  permissionModes: string[];
  defaultSandboxMode: string;
  dockerNetwork: string;
};
type CapabilitiesView = {
  capabilities: string[];
  modules: { id: string; name: string; description: string; capabilities: string[]; adminMenus: string[] }[];
};
type ExternalAgentForm = {
  runtimeKey: string;
  name: string;
  icon?: string;
  category?: string;
  description?: string;
  command: string;
  sandboxMode: string;
  sandboxImage?: string;
  permissionMode: string;
  env?: string;
  secretEnv?: string;
  enabled?: boolean;
};
type UsageSummary = { requests: number; promptTokens: number; completionTokens: number; avgLatencyMs: number };
type UsageRecordView = {
  id: number;
  runId: number | null;
  model: string;
  promptTokens: number;
  completionTokens: number;
  latencyMs: number;
  createdAt: string;
};
type RunStepView = {
  id: number;
  seq: number;
  type: string;
  toolName: string | null;
  requestJson: string | null;
  responseJson: string | null;
  status: string;
  errorMessage: string | null;
  startedAt: string | null;
  finishedAt: string | null;
};

type TraceEventView = {
  id: number;
  eventId: string;
  runId: number | null;
  traceId: string;
  spanId: string | null;
  seq: number | null;
  type: string;
  name: string | null;
  status: string | null;
  payloadJson: string | null;
  createdAt: string;
};

type RunTraceView = {
  traceId: string;
  run: RunAdminView;
  steps: RunStepView[];
  events: TraceEventView[];
  auditLogs: AuditLogView[];
};

type Tab = 'extensions' | 'slots' | 'models' | 'gateway' | 'mcp-gateway' | 'agents' | 'skills' | 'external' | 'members' | 'runs' | 'scheduled' | 'webhooks' | 'usage' | 'logs';
type LoginValues = { username: string; password: string };
type LlmForm = {
  name: string;
  baseUrl: string;
  model: string;
  contextWindow?: number;
  apiKey?: string;
  isDefault?: boolean;
};
type AgentForm = {
  name: string;
  description?: string;
  systemPrompt: string;
  icon?: string;
  category?: string;
  skillKeys?: string[];
  pluginKeys?: string[];
  isDefault?: boolean;
  enabled?: boolean;
  runtimeKind?: string;
};
type MemberForm = { username: string; password: string; displayName: string; role: string };
type ScheduledTaskView = {
  id: number;
  sessionId: number;
  name: string;
  cronExpression: string;
  prompt: string;
  enabled: boolean;
  createdBy: number;
  lastRunAt: string | null;
  lastError: string | null;
  nextRunAt: string | null;
  createdAt: string;
  updatedAt: string;
};
type ScheduledTaskForm = { name: string; sessionId: number; cronExpression: string; prompt: string; enabled?: boolean };
type WebhookTriggerView = {
  id: number;
  name: string;
  tokenPrefix: string;
  sessionId: number;
  prompt: string;
  enabled: boolean;
  createdBy: number;
  lastTriggeredAt: string | null;
  lastError: string | null;
  createdAt: string;
  updatedAt: string;
};
type WebhookTriggerForm = { name: string; sessionId: number; prompt: string; enabled?: boolean };

type LogFilters = { keyword?: string; action?: string; success?: string };
type PagedData<T> = { data: T[]; total: number; success: boolean };

const TAB_TITLES: Record<Tab, string> = {
  extensions: '插件管理',
  slots: '槽位绑定',
  models: '模型配置',
  gateway: '路由网关',
  'mcp-gateway': 'MCP 网关',
  agents: 'Agent 市场',
  skills: '技能市场',
  external: '运行底座',
  members: '成员管理',
  runs: '运行记录',
  scheduled: '定时任务',
  webhooks: 'Webhook 触发器',
  usage: '用量统计',
  logs: '操作日志',
};

const TAB_SUBTITLES: Record<Tab, string> = {
  extensions: '给 Agent 增加能力的工具包，启用后可在「Agent 市场」的技能组合中使用',
  slots: '查看平台基础设施与 Agent 运行能力的实现绑定',
  models: '配置可用的模型服务与默认模型',
  gateway: '模型路由网关：Provider / Key、模型路由、客户端 Key 与实时流转图',
  'mcp-gateway': 'MCP Server 登记与工具代理：远程 HTTP / 网关托管 stdio、凭据注入与调用日志',
  agents: '管理多 Agent：每个 Agent 可组合多个技能并绑定到会话',
  skills: '管理插件技能与自定义技能，可从模板市场快速安装',
  external: '管理 Agent 可选的运行底座（Claude Code / Codex / Pi），在 Docker 云端沙箱中执行',
  members: '管理当前工作区的成员与角色',
  runs: '查看 Agent 运行记录与步骤时间线',
  scheduled: '按 cron 表达式定时向会话发起 Run',
  webhooks: '用 URL token 触发会话 Run 的事件入口',
  usage: '统计模型调用次数、Token 用量与平均耗时',
  logs: '统一审计登录与所有写操作',
};

const MENU_ITEMS: MenuProps['items'] = [
  {
    type: 'group',
    label: '智能体',
    children: [
      { key: 'agents', label: 'Agent 市场', icon: <RobotOutlined /> },
      { key: 'skills', label: '技能市场', icon: <AppstoreOutlined /> },
    ],
  },
  {
    type: 'group',
    label: '能力接入',
    children: [
      { key: 'models', label: '模型配置', icon: <ThunderboltOutlined /> },
      { key: 'slots', label: '槽位绑定', icon: <ApiOutlined /> },
      { key: 'extensions', label: '插件管理', icon: <AppstoreOutlined /> },
    ],
  },
  {
    type: 'group',
    label: '运行治理',
    children: [
      { key: 'runs', label: '运行记录', icon: <HistoryOutlined /> },
      { key: 'scheduled', label: '定时任务', icon: <ClockCircleOutlined /> },
      { key: 'webhooks', label: 'Webhook 触发器', icon: <ApiOutlined /> },
      { key: 'usage', label: '用量统计', icon: <BarChartOutlined /> },
      { key: 'logs', label: '操作日志', icon: <FileTextOutlined /> },
    ],
  },
  {
    type: 'group',
    label: '组织管理',
    children: [{ key: 'members', label: '成员管理', icon: <TeamOutlined /> }],
  },
];

function menuItemsWithCapabilities(
  externalEnabled: boolean,
  gatewayEnabled: boolean,
  mcpGatewayEnabled: boolean,
): MenuProps['items'] {
  const items = MENU_ITEMS ?? [];
  if (!externalEnabled && !gatewayEnabled && !mcpGatewayEnabled) {
    return items;
  }
  return items.map((group) => {
    if (group && 'label' in group && group.label === '能力接入' && 'children' in group) {
      const extra: NonNullable<MenuProps['items']> = [];
      if (gatewayEnabled) {
        extra.push({ key: 'gateway', label: '路由网关', icon: <DeploymentUnitOutlined /> });
      }
      if (mcpGatewayEnabled) {
        extra.push({ key: 'mcp-gateway', label: 'MCP 网关', icon: <ApiOutlined /> });
      }
      if (externalEnabled) {
        extra.push({ key: 'external', label: '运行底座', icon: <DeploymentUnitOutlined /> });
      }
      return { ...group, children: [...(group.children ?? []), ...extra] };
    }
    return group;
  });
}

const EXTERNAL_PERMISSION_OPTIONS = [
  { value: 'READ_ONLY', label: 'READ_ONLY 只读' },
  { value: 'WORKSPACE_WRITE', label: 'WORKSPACE_WRITE 工作区可写' },
  { value: 'FULL_AUTO', label: 'FULL_AUTO 自动执行' },
];

const EXTERNAL_SANDBOX_OPTIONS = [
  { value: 'DOCKER', label: 'DOCKER（云端容器沙箱）' },
];

const AGENT_CATEGORIES = ['通用', '办公', '财务', '研发', '数据分析', '客服'];

const TRUST_LEVEL_META: Record<string, { label: string; color: string; hint: string }> = {
  builtin: { label: '官方内置', color: 'green', hint: '随平台内置提供，受信任' },
  verified: { label: '已验证', color: 'blue', hint: '只读工具可直接执行，写操作仍需确认' },
  community: { label: '社区', color: 'gold', hint: '所有工具调用前都需要人工确认' },
};

const SLOT_GROUPS: { title: string; hint: string; slots: string[] }[] = [
  {
    title: 'Agent 运行能力',
    hint: '作用于自建（NATIVE）Agent 的运行链路',
    slots: ['HARNESS', 'CONTEXT', 'POLICY', 'TRIGGER'],
  },
  {
    title: '平台基础设施',
    hint: '全平台共用一份实现，与具体 Agent 无关',
    slots: [
      'MODEL_PROVIDER',
      'TOOL_PROVIDER',
      'MCP_HOST',
      'CHANNEL',
      'EXECUTOR',
      'FILE_STORAGE',
      'IDENTITY',
      'EXTENSION_SOURCE',
      'UI',
      'TELEMETRY',
    ],
  },
];

const AUDIT_ACTION_OPTIONS = [
  { value: 'auth.login', label: '用户登录' },
  { value: 'auth.login.failed', label: '用户登录失败' },
  { value: 'auth.refresh', label: '刷新登录令牌' },
  { value: 'auth.refresh.failed', label: '刷新令牌失败' },
  { value: 'auth.logout', label: '退出登录' },
  { value: 'extension.update', label: '修改扩展启停状态' },
  { value: 'extension.install', label: '安装扩展插件' },
  { value: 'extension.config.update', label: '更新扩展配置' },
  { value: 'extension.rollback', label: '回滚扩展版本' },
  { value: 'slot.bind', label: '切换槽位绑定' },
  { value: 'llm.create', label: '新增模型配置' },
  { value: 'llm.update', label: '修改模型配置' },
  { value: 'llm.delete', label: '删除模型配置' },
  { value: 'llm.models.fetch', label: '拉取模型列表' },
  { value: 'agent.create', label: '新增 Agent' },
  { value: 'agent.update', label: '修改 Agent' },
  { value: 'agent.delete', label: '删除 Agent' },
  { value: 'agent.icon.upload', label: '上传 Agent 图标' },
  { value: 'member.create', label: '新增成员' },
  { value: 'member.delete', label: '移除成员' },
  { value: 'session.create', label: '新建会话' },
  { value: 'session.delete', label: '删除会话' },
  { value: 'run.start', label: '发起 Agent 运行' },
  { value: 'run.confirm', label: '确认工具执行' },
  { value: 'run.cancel', label: '取消 Agent 运行' },
  { value: 'file.upload', label: '上传文件' },
  { value: 'skill.create', label: '新增技能' },
  { value: 'skill.update', label: '修改技能' },
  { value: 'skill.delete', label: '删除技能' },
  { value: 'gateway.config', label: '修改模型路由网关配置' },
  { value: 'external.install', label: '安装运行底座模板' },
  { value: 'external.create', label: '新增运行底座' },
  { value: 'external.update', label: '修改运行底座' },
  { value: 'external.delete', label: '删除运行底座' },
];

function formatTime(value?: string | null): string {
  if (!value) return '—';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString('zh-CN', { hour12: false });
}

function prettyJson(value?: string | null): string {
  if (!value) return '';
  try {
    return JSON.stringify(JSON.parse(value), null, 2);
  } catch {
    return value;
  }
}

function diffMs(start?: string | null, end?: string | null): number {
  if (!start || !end) return 0;
  const a = new Date(start).getTime();
  const b = new Date(end).getTime();
  if (Number.isNaN(a) || Number.isNaN(b)) return 0;
  return Math.max(0, b - a);
}

function computeWaterfall(run: RunAdminView, steps: RunStepView[]) {
  const starts = steps
    .map((step) => (step.startedAt ? new Date(step.startedAt).getTime() : NaN))
    .filter((value) => Number.isFinite(value));
  const ends = steps
    .map((step) => (step.finishedAt ? new Date(step.finishedAt).getTime() : NaN))
    .filter((value) => Number.isFinite(value));
  const rawStart = run.startedAt ? new Date(run.startedAt).getTime() : NaN;
  const rawEnd = run.finishedAt ? new Date(run.finishedAt).getTime() : NaN;
  const start = Number.isFinite(rawStart)
    ? rawStart
    : starts.length > 0
      ? Math.min(...starts)
      : Date.now();
  const end = Number.isFinite(rawEnd)
    ? rawEnd
    : ends.length > 0
      ? Math.max(...ends)
      : start + 1;
  return { start, total: Math.max(1, end - start) };
}

function formatNumber(value?: number | null): string {
  return (value ?? 0).toLocaleString('zh-CN');
}

function parseEnvLines(text?: string): Record<string, string> {
  const out: Record<string, string> = {};
  if (!text) return out;
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.trim();
    if (!line || line.startsWith('#')) continue;
    const index = line.indexOf('=');
    if (index <= 0) continue;
    const key = line.slice(0, index).trim();
    const value = line.slice(index + 1).trim();
    if (key && value) out[key] = value;
  }
  return out;
}

function formatEnvLines(env?: Record<string, string> | null): string {
  if (!env) return '';
  return Object.entries(env).map(([key, value]) => `${key}=${value}`).join('\n');
}

function permissionLabel(value?: string | null): string {
  return EXTERNAL_PERMISSION_OPTIONS.find((option) => option.value === value)?.label.split(' ')[0] ?? value ?? '—';
}

/** 列表页统一白底面板：标题/说明 + 右侧主操作 + 可选筛选行 + 表格。 */
function ListPanel({
  title,
  hint,
  extra,
  filters,
  children,
}: {
  title: string;
  hint?: string;
  extra?: ReactNode;
  filters?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="plugento-list-panel">
      <div className="plugento-list-panel-head">
        <div className="plugento-list-panel-heading">
          <span className="plugento-list-panel-title">{title}</span>
          {hint && <span className="plugento-list-panel-hint">{hint}</span>}
        </div>
        {extra && <div className="plugento-list-panel-actions">{extra}</div>}
      </div>
      {filters && <div className="plugento-list-filters">{filters}</div>}
      {children}
    </section>
  );
}

/** 卡片区块标题行：标题 + 说明 + 右侧操作。 */
function SectionHead({ title, hint, extra }: { title: ReactNode; hint?: ReactNode; extra?: ReactNode }) {
  return (
    <div className="plugento-section-head">
      <div className="plugento-section-heading">
        <span className="plugento-section-title">{title}</span>
        {hint && <span className="plugento-section-hint">{hint}</span>}
      </div>
      {extra && <div className="plugento-section-extra">{extra}</div>}
    </div>
  );
}

function AgentIconUpload({
  value,
  onChange,
  token,
}: {
  value?: string;
  onChange?: (value: string) => void;
  token: string | null;
}) {
  const { message } = AntApp.useApp();
  const [uploading, setUploading] = useState(false);

  async function upload(file: File) {
    if (!token) return;
    if (!file.type.startsWith('image/')) {
      message.error('请选择 PNG / JPG / WebP / GIF 图片');
      return;
    }
    if (file.size > 1024 * 1024) {
      message.error('图标不能超过 1MB');
      return;
    }
    setUploading(true);
    try {
      const form = new FormData();
      form.append('file', file);
      const result = await uploadForm<{ url: string }>('/api/v1/agent-profiles/icon', token, form);
      onChange?.(result.url);
      message.success('图标已上传');
    } catch (e) {
      message.error(e instanceof Error ? e.message : '图标上传失败');
    } finally {
      setUploading(false);
    }
  }

  return (
    <Flex align="center" gap={14}>
      <AgentIcon icon={value} size={48} />
      <Flex vertical gap={6}>
        <Space>
          <Upload
            accept="image/png,image/jpeg,image/webp,image/gif"
            showUploadList={false}
            beforeUpload={(file) => {
              void upload(file as File);
              return false;
            }}
          >
            <Button icon={<UploadOutlined />} loading={uploading}>
              上传图标
            </Button>
          </Upload>
          {value && value !== '🤖' && <Button onClick={() => onChange?.('🤖')}>恢复默认</Button>}
        </Space>
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          支持 PNG / JPG / WebP / GIF，建议正方形，不超过 1MB
        </Typography.Text>
      </Flex>
    </Flex>
  );
}

const NO_PLUGINS: ExtensionView[] = [];
const AGENT_WIZARD_STEPS = ['基本信息', '能力配置', '确认发布'];
const AGENT_WIZARD_FIELDS: (keyof AgentForm)[][] = [
  ['icon', 'name', 'runtimeKind', 'category', 'description'],
  ['skillKeys', 'systemPrompt'],
  ['isDefault', 'enabled'],
];

/** 新建/编辑 Agent 的右侧抽屉向导：基本信息 → 能力配置 → 确认发布。 */
function AgentWizardDrawer({
  open,
  editingAgent,
  token,
  externalRuntimes,
  agentSkills,
  toolPlugins,
  skillName,
  onClose,
  onSave,
}: {
  open: boolean;
  editingAgent: AgentProfileView | null;
  token: string | null;
  externalRuntimes: ExternalAgentView[];
  agentSkills: SkillAdminView[];
  toolPlugins: ExtensionView[];
  skillName: (key: string) => string;
  onClose: () => void;
  onSave: (values: AgentForm) => Promise<void>;
}) {
  const { message } = AntApp.useApp();
  const [form] = Form.useForm<AgentForm>();
  const [step, setStep] = useState(0);
  const [saving, setSaving] = useState(false);
  const initialValues: AgentForm = useMemo(
    () =>
      editingAgent
        ? {
            name: editingAgent.name,
            description: editingAgent.description,
            systemPrompt: editingAgent.systemPrompt,
            icon: editingAgent.icon,
            category: editingAgent.category,
            skillKeys: editingAgent.skillKeys,
            pluginKeys: editingAgent.pluginKeys ?? toolPlugins.filter((plugin) => plugin.enabled).map((plugin) => plugin.id),
            isDefault: editingAgent.isDefault,
            enabled: editingAgent.enabled,
            runtimeKind: editingAgent.runtimeKind ?? 'NATIVE',
          }
        : {
            name: '',
            systemPrompt: '',
            icon: '🤖',
            category: '通用',
            skillKeys: [],
            pluginKeys: toolPlugins.filter((plugin) => plugin.enabled).map((plugin) => plugin.id),
            enabled: true,
            isDefault: false,
            runtimeKind: 'NATIVE',
          },
    [editingAgent, toolPlugins],
  );
  const [runtimeKind, setRuntimeKind] = useState(initialValues.runtimeKind ?? 'NATIVE');

  const runtimeOptions = useMemo(
    () => [
      { value: 'NATIVE', label: '自建（Plugento 内置 Harness）' },
      ...externalRuntimes
        .filter((base) => base.enabled)
        .map((base) => ({ value: base.runtimeKey, label: `${base.name}（Docker 云端）` })),
      ...(editingAgent?.runtimeKind &&
      editingAgent.runtimeKind !== 'NATIVE' &&
      !externalRuntimes.some((base) => base.enabled && base.runtimeKey === editingAgent.runtimeKind)
        ? [{ value: editingAgent.runtimeKind, label: `${editingAgent.runtimeKind}（未启用）` }]
        : []),
    ],
    [externalRuntimes, editingAgent],
  );

  useEffect(() => {
    if (!open) return;
    setStep(0);
    setSaving(false);
    setRuntimeKind(initialValues.runtimeKind ?? 'NATIVE');
    form.resetFields();
  }, [open, form, initialValues]);

  async function goNext() {
    const fields = step === 1 && runtimeKind !== 'NATIVE' ? [] : AGENT_WIZARD_FIELDS[step];
    if (fields.length > 0) {
      try {
        await form.validateFields(fields);
      } catch {
        return;
      }
    }
    setStep(step + 1);
  }

  async function submit() {
    try {
      const fields =
        runtimeKind === 'NATIVE' ? [...AGENT_WIZARD_FIELDS[0], ...AGENT_WIZARD_FIELDS[1]] : AGENT_WIZARD_FIELDS[0];
      await form.validateFields(fields);
      setSaving(true);
      const values = form.getFieldsValue(true) as AgentForm;
      await onSave({ ...values, systemPrompt: values.systemPrompt ?? '' });
      message.success(editingAgent ? 'Agent 已更新' : 'Agent 已创建');
      onClose();
    } catch (e) {
      if (e instanceof Error) message.error(e.message);
    } finally {
      setSaving(false);
    }
  }

  const summary = step === 2 ? (form.getFieldsValue() as AgentForm) : null;
  const isNative = runtimeKind === 'NATIVE';
  const stepHint = [
    '设置图标、名称与运行底座，确定 Agent 的身份。',
    isNative
      ? '选择需要组合的技能与可用插件，并编写 Agent 的系统提示词。'
      : '外部运行底座由 Docker 云端沙箱执行，无需技能与提示词。',
    editingAgent ? '确认需要修改的内容后保存。' : '确认以上信息后创建 Agent。',
  ][step];

  return (
    <Drawer
      open={open}
      title={editingAgent ? '编辑 Agent' : '新建 Agent'}
      width={640}
      onClose={onClose}
      destroyOnHidden
      footer={
        <Flex justify="flex-end" gap={8}>
          <Button onClick={onClose} disabled={saving}>
            取消
          </Button>
          {step > 0 && (
            <Button onClick={() => setStep(step - 1)} disabled={saving}>
              上一步
            </Button>
          )}
          {step < 2 ? (
            <Button type="primary" onClick={() => void goNext()}>
              下一步
            </Button>
          ) : (
            <Button type="primary" loading={saving} onClick={() => void submit()}>
              {editingAgent ? '保存修改' : '创建 Agent'}
            </Button>
          )}
        </Flex>
      }
    >
      <Steps
        current={step}
        size="small"
        className="plugento-agent-wizard-steps"
        items={AGENT_WIZARD_STEPS.map((title) => ({ title }))}
        onChange={(next) => {
          if (next < step) setStep(next);
        }}
      />
      <Typography.Text type="secondary" className="plugento-agent-wizard-hint">
        {stepHint}
      </Typography.Text>
      <Form<AgentForm>
        form={form}
        layout="vertical"
        initialValues={initialValues}
        className="plugento-agent-wizard"
        onValuesChange={(changed) => {
          if ('runtimeKind' in changed) setRuntimeKind(changed.runtimeKind ?? 'NATIVE');
        }}
      >
        <div hidden={step !== 0}>
          <Form.Item name="icon" label="图标">
            <AgentIconUpload token={token} />
          </Form.Item>
          <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入 Agent 名称' }]}>
            <Input placeholder="例如：研发助手" />
          </Form.Item>
          <Flex gap={16} wrap>
            <Form.Item
              name="category"
              label="分类"
              style={{ flex: 1, minWidth: 180 }}
              rules={[{ required: true, message: '请选择分类' }]}
            >
              <Select options={AGENT_CATEGORIES.map((category) => ({ value: category, label: category }))} />
            </Form.Item>
            <Form.Item
              name="runtimeKind"
              label="运行底座"
              style={{ flex: 1, minWidth: 240 }}
              rules={[{ required: true, message: '请选择运行底座' }]}
            >
              <Select options={runtimeOptions} />
            </Form.Item>
          </Flex>
          <Form.Item name="description" label="简介">
            <Input.TextArea rows={3} placeholder="一句话说明这个 Agent 的用途（可选）" />
          </Form.Item>
        </div>

        <div hidden={step !== 1}>
          {isNative ? (
            <>
              <Form.Item name="skillKeys" label="组合技能">
                <Select
                  mode="multiple"
                  allowClear
                  optionFilterProp="label"
                  placeholder="选择这个 Agent 可用的技能（可选）"
                  options={agentSkills.map((skill) => ({
                    value: skill.key,
                    label: `${skill.name}（${skill.key}）`,
                  }))}
                />
              </Form.Item>
              <Form.Item
                name="pluginKeys"
                label="可用插件"
                extra="仅所选插件的工具可被该 Agent 调用；不选表示不授予任何插件工具"
              >
                <Select
                  mode="multiple"
                  allowClear
                  optionFilterProp="label"
                  placeholder="选择这个 Agent 可用的工具插件"
                  options={toolPlugins.map((plugin) => ({
                    value: plugin.id,
                    label: `${plugin.name}${plugin.enabled ? '' : '（已停用）'}（${plugin.id}）`,
                  }))}
                />
              </Form.Item>
              <Form.Item
                name="systemPrompt"
                label="系统提示词"
                rules={[{ required: true, message: '请输入系统提示词' }]}
              >
                <Input.TextArea rows={7} placeholder="描述这个 Agent 的角色、能力边界与回复风格" />
              </Form.Item>
            </>
          ) : (
            <Alert
              type="info"
              showIcon
              message="外部运行底座：该 Agent 将在 Docker 云端沙箱中运行对应底座，不使用技能组合与系统提示词。"
            />
          )}
        </div>

        <div hidden={step !== 2}>
          {summary && (
            <div className="plugento-agent-wizard-summary">
              <Flex align="center" gap={12}>
                <AgentIcon icon={summary.icon} size={44} />
                <div style={{ minWidth: 0 }}>
                  <Typography.Text strong style={{ fontSize: 15 }}>
                    {summary.name}
                  </Typography.Text>
                  <div style={{ marginTop: 4 }}>
                    <Space size={6} wrap>
                      <Tag>{summary.category}</Tag>
                      <Tag color={isNative ? 'blue' : 'purple'}>
                        {runtimeOptions.find((option) => option.value === summary.runtimeKind)?.label ??
                          summary.runtimeKind}
                      </Tag>
                    </Space>
                  </div>
                </div>
              </Flex>
              {summary.description && (
                <Typography.Paragraph style={{ margin: '12px 0 0' }}>{summary.description}</Typography.Paragraph>
              )}
              {isNative && (
                <>
                  <div className="plugento-agent-wizard-summary-row">
                    <span className="plugento-agent-wizard-summary-label">技能组合</span>
                    {summary.skillKeys && summary.skillKeys.length > 0 ? (
                      <Space wrap size={4}>
                        {summary.skillKeys.map((key) => (
                          <Tag key={key} color="cyan">
                            {skillName(key)}
                          </Tag>
                        ))}
                      </Space>
                    ) : (
                      <span className="plugento-muted">未绑定技能</span>
                    )}
                  </div>
                  <div className="plugento-agent-wizard-summary-row">
                    <span className="plugento-agent-wizard-summary-label">可用插件</span>
                    {summary.pluginKeys && summary.pluginKeys.length > 0 ? (
                      <Space wrap size={4}>
                        {summary.pluginKeys.map((key) => (
                          <Tag key={key} color="purple">
                            {toolPlugins.find((plugin) => plugin.id === key)?.name ?? key}
                          </Tag>
                        ))}
                      </Space>
                    ) : (
                      <span className="plugento-muted">未选择插件（不授予插件工具）</span>
                    )}
                  </div>
                  <div className="plugento-agent-wizard-summary-row">
                    <span className="plugento-agent-wizard-summary-label">系统提示词</span>
                    <div className="plugento-agent-wizard-prompt">{summary.systemPrompt}</div>
                  </div>
                </>
              )}
            </div>
          )}
          <Flex gap={24}>
            <Form.Item name="isDefault" label="设为默认 Agent" valuePropName="checked">
              <Switch />
            </Form.Item>
            <Form.Item name="enabled" label="启用" valuePropName="checked">
              <Switch />
            </Form.Item>
          </Flex>
        </div>
      </Form>
    </Drawer>
  );
}

function LlmModelPickerField({ token }: { token: string | null }) {
  const form = Form.useFormInstance();
  const { message } = AntApp.useApp();
  const [loading, setLoading] = useState(false);
  const [open, setOpen] = useState(false);
  const [options, setOptions] = useState<string[]>([]);
  const [keyword, setKeyword] = useState('');

  async function fetchModels(baseUrl?: string, apiKey?: string) {
    if (!token) return;
    if (!baseUrl?.trim()) {
      message.warning('请先填写 Base URL');
      return;
    }
    if (!apiKey?.trim()) {
      message.warning('请先填写 API Key');
      return;
    }
    setLoading(true);
    try {
      const list = await apiRequest<string[]>('/api/v1/llm-profiles/models', token, {
        method: 'POST',
        body: JSON.stringify({ baseUrl: baseUrl.trim(), apiKey: apiKey.trim() }),
      });
      setOptions(list);
      setKeyword('');
      setOpen(true);
      if (list.length === 0) {
        message.info('未获取到可用模型');
      }
    } catch (e) {
      message.error(e instanceof Error ? e.message : '获取模型列表失败');
    } finally {
      setLoading(false);
    }
  }

  const filtered = options.filter((model) => model.toLowerCase().includes(keyword.trim().toLowerCase()));

  return (
    <>
      <ProFormDependency name={['baseUrl', 'apiKey']}>
        {({ baseUrl, apiKey }) => (
          <ProFormText
            name="model"
            label="模型"
            placeholder="输入模型名称，或点击右侧按钮从模型列表选择"
            rules={[{ required: true, message: '请输入模型名称' }]}
            fieldProps={{
              addonAfter: (
                <Button
                  type="link"
                  size="small"
                  loading={loading}
                  style={{ paddingInline: 4, height: 'auto' }}
                  onClick={() => void fetchModels(baseUrl as string | undefined, apiKey as string | undefined)}
                >
                  获取模型
                </Button>
              ),
            }}
          />
        )}
      </ProFormDependency>
      <Modal
        open={open}
        title="选择模型"
        footer={null}
        width={520}
        onCancel={() => setOpen(false)}
        destroyOnHidden
      >
        <Flex vertical gap={12}>
          <Input.Search
            allowClear
            placeholder="搜索模型"
            value={keyword}
            onChange={(event) => setKeyword(event.target.value)}
          />
          <div style={{ maxHeight: 360, overflowY: 'auto' }}>
            {filtered.length === 0 ? (
              <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="没有匹配的模型" />
            ) : (
              <List
                size="small"
                dataSource={filtered}
                renderItem={(item) => (
                  <List.Item
                    style={{ cursor: 'pointer', padding: '8px 6px' }}
                    onClick={() => {
                      form.setFieldValue('model', item);
                      setOpen(false);
                      message.success(`已选择模型：${item}`);
                    }}
                  >
                    <Typography.Text code>{item}</Typography.Text>
                  </List.Item>
                )}
              />
            )}
          </div>
        </Flex>
      </Modal>
    </>
  );
}

export default function App() {
  const { message } = AntApp.useApp();
  const [token, setToken] = useState<string | null>(null);
  const [user, setUser] = useState<User | null>(null);
  const [checking, setChecking] = useState(true);
  const [loggingIn, setLoggingIn] = useState(false);
  const [tab, setTab] = useState<Tab>('agents');
  const [error, setError] = useState('');
const [reloadKey, setReloadKey] = useState(0);
const [newWebhookToken, setNewWebhookToken] = useState<string | null>(null);
  const [slots, setSlots] = useState<SlotView[]>([]);
  const [pluginExtensions, setPluginExtensions] = useState<ExtensionView[] | null>(null);
  const [gatewayPluginOpen, setGatewayPluginOpen] = useState(false);
  const [gatewayPluginServers, setGatewayPluginServers] = useState<GatewayServerOption[] | null>(null);
  const [gatewayPluginSaving, setGatewayPluginSaving] = useState(false);
  const [gatewayPluginServerRef, setGatewayPluginServerRef] = useState('');
  const [gatewayPluginForm] = Form.useForm<GatewayPluginForm>();
  const [agents, setAgents] = useState<AgentProfileView[]>([]);
  const [agentTemplates, setAgentTemplates] = useState<AgentTemplate[]>([]);
  const [agentSkills, setAgentSkills] = useState<SkillAdminView[]>([]);
  const [agentWizardOpen, setAgentWizardOpen] = useState(false);
  const [editingAgent, setEditingAgent] = useState<AgentProfileView | null>(null);
  const [skillTemplates, setSkillTemplates] = useState<SkillTemplate[]>([]);
  const [skillPageData, setSkillPageData] = useState<PageResult<SkillAdminView> | null>(null);
  const [skillPage, setSkillPage] = useState(1);
  const [skillPageSize, setSkillPageSize] = useState(DEFAULT_PAGE_SIZE);
  const [logFilters, setLogFilters] = useState<LogFilters>({});
  const [configExt, setConfigExt] = useState<ExtensionView | null>(null);
  const [configData, setConfigData] = useState<ExtensionConfigView | null>(null);
  const [configValues, setConfigValues] = useState<Record<string, string>>({});
  const [configOpen, setConfigOpen] = useState(false);
  const [configSaving, setConfigSaving] = useState(false);
  const [logsExt, setLogsExt] = useState<ExtensionView | null>(null);
  const [logsData, setLogsData] = useState<ExtensionLogView | null>(null);
  const [logsOpen, setLogsOpen] = useState(false);
  const [versionsExt, setVersionsExt] = useState<ExtensionView | null>(null);
  const [versions, setVersions] = useState<ExtensionVersionView[]>([]);
  const [versionsOpen, setVersionsOpen] = useState(false);
  const [skillModalOpen, setSkillModalOpen] = useState(false);
  const [editingSkill, setEditingSkill] = useState<SkillAdminView | null>(null);
  const [usageSummary, setUsageSummary] = useState<UsageSummary | null>(null);
  const [runDetailOpen, setRunDetailOpen] = useState(false);
  const [runDetailLoading, setRunDetailLoading] = useState(false);
  const [runDetailId, setRunDetailId] = useState<number | null>(null);
  const [runDetailRun, setRunDetailRun] = useState<RunAdminView | null>(null);
  const [runTrace, setRunTrace] = useState<RunTraceView | null>(null);
  const [auditDetail, setAuditDetail] = useState<AuditLogView | null>(null);
  const [externalEnabled, setExternalEnabled] = useState(false);
  const [gatewayEnabled, setGatewayEnabled] = useState(false);
  const [mcpGatewayEnabled, setMcpGatewayEnabled] = useState(false);
  const [externalStatus, setExternalStatus] = useState<ExternalAgentStatus | null>(null);
  const [externalRuntimes, setExternalRuntimes] = useState<ExternalAgentView[]>([]);
  const [externalModalOpen, setExternalModalOpen] = useState(false);
  const [editingRuntime, setEditingRuntime] = useState<ExternalAgentView | null>(null);

  const gatewayClient = useMemo(
    () =>
      token
        ? new GatewayClient({
            baseUrl: '/api/v1/admin/gateway',
            getToken: () => '',
            onUnauthorized: () => {
              setToken(null);
              setUser(null);
            },
          })
        : null,
    [token],
  );
  const reloadParams = useMemo(() => ({ reload: reloadKey }), [reloadKey]);
  const logParams = useMemo(() => ({ ...logFilters, reload: reloadKey }), [logFilters, reloadKey]);

  useEffect(() => {
    apiRequest<User>('/api/v1/auth/me', null)
      .then((me) => {
        if (me.role !== 'ADMIN') {
          throw new Error('需要管理员账号');
        }
        setUser(me);
        setToken('session');
      })
      .catch((e) => {
        setToken(null);
        setUser(null);
        setError(e instanceof Error ? e.message : '登录失效');
      })
      .finally(() => setChecking(false));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (tab !== 'usage' || !token) return;
    apiRequest<UsageSummary>('/api/v1/admin/usage/summary', token)
      .then(setUsageSummary)
      .catch((e) => message.error(e instanceof Error ? e.message : '加载用量统计失败'));
  }, [tab, token, reloadKey, message]);

  useEffect(() => {
    if (!token || !user) return;
    let active = true;
    apiRequest<CapabilitiesView>('/api/v1/capabilities', token)
      .then((caps) => {
        if (!active) return;
        const enabled = caps.capabilities.includes('external-agents');
        setExternalEnabled(enabled);
        setGatewayEnabled(caps.capabilities.includes('model-gateway'));
        setMcpGatewayEnabled(caps.capabilities.includes('mcp-gateway'));
        if (enabled) {
          apiRequest<ExternalAgentStatus>('/api/v1/admin/external-agents/status', token)
            .then((status) => {
              if (active) setExternalStatus(status);
            })
            .catch(() => {
              if (active) setExternalStatus(null);
            });
        } else {
          setExternalStatus(null);
        }
      })
      .catch(() => {
        if (!active) return;
        setExternalEnabled(false);
        setGatewayEnabled(false);
        setMcpGatewayEnabled(false);
        setExternalStatus(null);
      });
    return () => {
      active = false;
    };
  }, [token, user]);

  useEffect(() => {
    if (!token || !externalEnabled) return;
    let active = true;
    apiRequest<PageResult<ExternalAgentView>>('/api/v1/admin/external-agents?page=1&size=100', token)
      .then((page) => {
        if (active) setExternalRuntimes(page.items);
      })
      .catch(() => {
        if (active) setExternalRuntimes([]);
      });
    return () => {
      active = false;
    };
  }, [token, reloadKey, externalEnabled]);

  useEffect(() => {
    if (tab !== 'slots' || !token) return;
    apiRequest<SlotView[]>('/api/v1/slots', token)
      .then(setSlots)
      .catch((e) => message.error(e instanceof Error ? e.message : '加载槽位失败'));
  }, [tab, token, reloadKey, message]);

  useEffect(() => {
    if ((tab !== 'extensions' && tab !== 'agents') || !token) return;
    let active = true;
    apiRequest<PageResult<ExtensionView>>('/api/v1/extensions?page=1&size=100', token)
      .then((page) => {
        if (active) {
          setPluginExtensions(page.items.filter((ext) => !ext.builtin && ext.kind === 'TOOL_PLUGIN'));
        }
      })
      .catch((e) => {
        if (!active) return;
        setPluginExtensions([]);
        message.error(e instanceof Error ? e.message : '加载插件失败');
      });
    return () => {
      active = false;
    };
  }, [tab, token, reloadKey, message]);

  useEffect(() => {
    if (tab !== 'agents' || !token) return;
    Promise.all([
      apiRequest<PageResult<AgentProfileView>>('/api/v1/agent-profiles?page=1&size=100', token),
      apiRequest<AgentTemplate[]>('/api/v1/agent-profiles/templates', token),
      apiRequest<PageResult<SkillAdminView>>('/api/v1/admin/skills?page=1&size=100', token),
    ])
      .then(([agentPage, templates, skillPageResult]) => {
        setAgents(agentPage.items);
        setAgentTemplates(templates);
        setAgentSkills(skillPageResult.items);
      })
      .catch((e) => message.error(e instanceof Error ? e.message : '加载 Agent 市场失败'));
  }, [tab, token, reloadKey, message]);

  useEffect(() => {
    if (tab !== 'skills' || !token) return;
    Promise.all([
      apiRequest<PageResult<SkillAdminView>>(
        `/api/v1/admin/skills?page=${skillPage}&size=${skillPageSize}`,
        token,
      ),
      apiRequest<SkillTemplate[]>('/api/v1/admin/skills/templates', token),
    ])
      .then(([pageData, templates]) => {
        setSkillPageData(pageData);
        setSkillTemplates(templates);
      })
      .catch((e) => message.error(e instanceof Error ? e.message : '加载技能市场失败'));
  }, [tab, token, reloadKey, skillPage, skillPageSize, message]);

  function reload() {
    setReloadKey((key) => key + 1);
  }

  async function fetchPage<T>(
    path: string,
    params: { current?: number; pageSize?: number } & Record<string, unknown>,
    extraKeys: string[] = [],
  ): Promise<PagedData<T>> {
    if (!token) return { data: [], total: 0, success: false };
    const page = params.current ?? 1;
    const size = params.pageSize ?? DEFAULT_PAGE_SIZE;
    const query = new URLSearchParams({ page: String(page), size: String(size) });
    for (const key of extraKeys) {
      const value = params[key];
      if (value !== undefined && value !== null && value !== '') {
        query.set(key, String(value));
      }
    }
    try {
      setError('');
      const result = await apiRequest<PageResult<T>>(`${path}?${query.toString()}`, token);
      return { data: result.items, total: result.total, success: true };
    } catch (e) {
      setError(e instanceof Error ? e.message : '加载失败');
      return { data: [], total: 0, success: false };
    }
  }

  async function fetchClientPage<T>(
    path: string,
    params: { current?: number; pageSize?: number },
  ): Promise<PagedData<T>> {
    if (!token) return { data: [], total: 0, success: false };
    const page = params.current ?? 1;
    const size = params.pageSize ?? DEFAULT_PAGE_SIZE;
    try {
      setError('');
      const all = await apiRequest<T[]>(path, token);
      const start = (page - 1) * size;
      return { data: all.slice(start, start + size), total: all.length, success: true };
    } catch (e) {
      setError(e instanceof Error ? e.message : '加载失败');
      return { data: [], total: 0, success: false };
    }
  }

  async function handleLogin(values: LoginValues) {
    setError('');
    setLoggingIn(true);
    try {
      const result = await apiLogin(values.username, values.password);
      if (result.user.role !== 'ADMIN') {
        throw new Error('该账号不是管理员');
      }
      setToken('session');
      setUser(result.user);
      reload();
    } catch (e) {
      setError(e instanceof Error ? e.message : '登录失败');
    } finally {
      setLoggingIn(false);
    }
  }

  async function toggleExtension(ext: ExtensionView) {
    if (!token) return;
    try {
      await apiRequest(`/api/v1/extensions/${ext.id}`, token, {
        method: 'PATCH',
        body: JSON.stringify({ enabled: !ext.enabled }),
      });
      message.success(ext.enabled ? '插件已停用' : '插件已启用');
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '操作失败');
    }
  }

  async function toggleScheduledTask(task: ScheduledTaskView, enabled: boolean) {
    if (!token) return;
    try {
      await apiRequest(`/api/v1/admin/scheduled-tasks/${task.id}`, token, {
        method: 'PATCH',
        body: JSON.stringify({ enabled }),
      });
      message.success(enabled ? '定时任务已启用' : '定时任务已停用');
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '操作失败');
    }
  }

  async function deleteScheduledTask(id: number) {
    if (!token) return;
    try {
      await apiRequest(`/api/v1/admin/scheduled-tasks/${id}`, token, { method: 'DELETE' });
      message.success('定时任务已删除');
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '删除失败');
    }
  }

  async function toggleWebhookTrigger(trigger: WebhookTriggerView, enabled: boolean) {
    if (!token) return;
    try {
      await apiRequest(`/api/v1/admin/webhook-triggers/${trigger.id}`, token, {
        method: 'PATCH',
        body: JSON.stringify({ enabled }),
      });
      message.success(enabled ? 'Webhook 已启用' : 'Webhook 已停用');
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '操作失败');
    }
  }

  async function deleteWebhookTrigger(id: number) {
    if (!token) return;
    try {
      await apiRequest(`/api/v1/admin/webhook-triggers/${id}`, token, { method: 'DELETE' });
      message.success('Webhook 已删除');
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '删除失败');
    }
  }

  async function installExtension(file: File) {
    if (!token) return;
    try {
      const form = new FormData();
      form.append('file', file);
      await uploadForm<unknown>('/api/v1/extensions/install', token, form);
      message.success('插件已安装');
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '安装失败');
    }
  }

  async function openGatewayPluginModal() {
    if (!token) return;
    gatewayPluginForm.resetFields();
    gatewayPluginForm.setFieldsValue({ trustLevel: 'community', tools: [] });
    setGatewayPluginServerRef('');
    setGatewayPluginServers(null);
    setGatewayPluginOpen(true);
    try {
      const data = await apiRequest<{ items: GatewayServerOption[] }>('/api/v1/admin/mcp-gateway/servers', token);
      setGatewayPluginServers(data.items);
    } catch (e) {
      setGatewayPluginServers([]);
      message.error(e instanceof Error ? e.message : '加载 MCP Server 列表失败');
    }
  }

  async function submitGatewayPlugin() {
    if (!token) return;
    let values: GatewayPluginForm;
    try {
      values = await gatewayPluginForm.validateFields();
    } catch {
      return;
    }
    setGatewayPluginSaving(true);
    try {
      await apiRequest('/api/v1/extensions/gateway', token, {
        method: 'POST',
        body: JSON.stringify({
          id: values.id.trim(),
          name: values.name.trim(),
          description: (values.description ?? '').trim(),
          serverRef: values.serverRef,
          tools: values.tools ?? [],
          trustLevel: values.trustLevel ?? 'community',
        }),
      });
      message.success('已从 MCP 网关接入插件');
      setGatewayPluginOpen(false);
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '接入失败');
    } finally {
      setGatewayPluginSaving(false);
    }
  }

  async function uninstallExtension(ext: ExtensionView) {
    if (!token) return;
    try {
      await apiRequest(`/api/v1/extensions/${ext.id}`, token, { method: 'DELETE' });
      message.success('插件已卸载');
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '卸载失败');
    }
  }

  async function bindSlot(slot: SlotView, extensionId: string) {
    if (!token) return;
    try {
      await apiRequest<SlotView[]>(`/api/v1/slots/${slot.slot}/binding`, token, {
        method: 'PUT',
        body: JSON.stringify({ extensionId }),
      });
      message.success(`已将「${slot.label || slot.slot}」切换到 ${extensionId}`);
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '绑定失败');
    }
  }

  async function installAgentTemplate(template: AgentTemplate) {
    if (!token) return;
    try {
      await apiRequest(`/api/v1/agent-profiles/templates/${template.key}/install`, token, {
        method: 'POST',
      });
      message.success(`已安装「${template.name}」`);
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '安装失败');
    }
  }

  async function setDefaultAgent(agent: AgentProfileView) {
    if (!token) return;
    try {
      await apiRequest(`/api/v1/agent-profiles/${agent.id}`, token, {
        method: 'PATCH',
        body: JSON.stringify({ isDefault: true }),
      });
      message.success(`已将「${agent.name}」设为默认 Agent`);
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '设置失败');
    }
  }

  async function installSkillTemplate(template: SkillTemplate) {
    if (!token) return;
    try {
      await apiRequest(`/api/v1/admin/skills/templates/${template.key}/install`, token, {
        method: 'POST',
      });
      message.success(`已安装技能「${template.name}」`);
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '安装失败');
    }
  }

  async function openExtensionConfig(ext: ExtensionView) {
    if (!token) return;
    try {
      const data = await apiRequest<ExtensionConfigView>(`/api/v1/extensions/${ext.id}/config`, token);
      setConfigExt(ext);
      setConfigData(data);
      setConfigValues({ ...data.values });
      setConfigOpen(true);
    } catch (e) {
      message.error(e instanceof Error ? e.message : '加载插件配置失败');
    }
  }

  async function saveExtensionConfig() {
    if (!token || !configExt) return;
    setConfigSaving(true);
    try {
      const data = await apiRequest<ExtensionConfigView>(`/api/v1/extensions/${configExt.id}/config`, token, {
        method: 'PUT',
        body: JSON.stringify({ values: configValues }),
      });
      setConfigData(data);
      message.success('插件配置已保存');
      setConfigOpen(false);
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '保存插件配置失败');
    } finally {
      setConfigSaving(false);
    }
  }

  async function openExtensionLogs(ext: ExtensionView) {
    if (!token) return;
    try {
      const data = await apiRequest<ExtensionLogView>(`/api/v1/extensions/${ext.id}/logs?tail=200`, token);
      setLogsExt(ext);
      setLogsData(data);
      setLogsOpen(true);
    } catch (e) {
      message.error(e instanceof Error ? e.message : '加载插件日志失败');
    }
  }

  async function openExtensionVersions(ext: ExtensionView) {
    if (!token) return;
    try {
      const data = await apiRequest<ExtensionVersionView[]>(`/api/v1/extensions/${ext.id}/versions`, token);
      setVersionsExt(ext);
      setVersions(data);
      setVersionsOpen(true);
    } catch (e) {
      message.error(e instanceof Error ? e.message : '加载版本历史失败');
    }
  }

  async function rollbackVersion(version: string) {
    if (!token || !versionsExt) return;
    try {
      await apiRequest<ExtensionView>(
        `/api/v1/extensions/${versionsExt.id}/versions/${encodeURIComponent(version)}/rollback`,
        token,
        { method: 'POST' },
      );
      message.success(`已回滚到版本 ${version}`);
      setVersionsOpen(false);
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '回滚失败');
    }
  }

  async function saveSkill(values: SkillForm) {
    if (!token) throw new Error('未登录');
    if (editingSkill?.id) {
      await apiRequest(`/api/v1/admin/skills/${editingSkill.id}`, token, {
        method: 'PATCH',
        body: JSON.stringify(values),
      });
    } else {
      await apiRequest('/api/v1/admin/skills', token, {
        method: 'POST',
        body: JSON.stringify(values),
      });
    }
    reload();
  }

  async function deleteSkill(id: number) {
    if (!token) return;
    try {
      await apiRequest(`/api/v1/admin/skills/${id}`, token, { method: 'DELETE' });
      message.success('技能已删除');
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '删除失败');
    }
  }

  async function loadRunTrace(runId: number, initialRun?: RunAdminView | null) {
    if (!token) return;
    setRunDetailId(runId);
    if (initialRun) {
      setRunDetailRun(initialRun);
    } else {
      setRunDetailRun((prev) => (prev?.id === runId ? prev : null));
    }
    setRunTrace(null);
    setRunDetailOpen(true);
    setRunDetailLoading(true);
    try {
      const trace = await apiRequest<RunTraceView>(`/api/v1/admin/runs/${runId}/trace`, token);
      setRunTrace(trace);
      setRunDetailRun(trace.run);
    } catch (e) {
      message.error(e instanceof Error ? e.message : '加载运行追踪失败');
    } finally {
      setRunDetailLoading(false);
    }
  }

  async function openRunDetail(run: RunAdminView) {
    await loadRunTrace(run.id, run);
  }

  async function openRunDetailById(runId: number) {
    await loadRunTrace(runId);
  }

  async function createLlm(values: LlmForm) {
    if (!token) throw new Error('未登录');
    await apiRequest('/api/v1/llm-profiles', token, {
      method: 'POST',
      body: JSON.stringify({ ...values, apiKey: values.apiKey ?? '' }),
    });
    reload();
  }

  async function deleteLlm(id: number) {
    if (!token) return;
    try {
      await apiRequest(`/api/v1/llm-profiles/${id}`, token, { method: 'DELETE' });
      message.success('模型配置已删除');
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '删除失败');
    }
  }

  async function saveAgent(values: AgentForm) {
    if (!token) throw new Error('未登录');
    if (editingAgent) {
      await apiRequest(`/api/v1/agent-profiles/${editingAgent.id}`, token, {
        method: 'PATCH',
        body: JSON.stringify(values),
      });
    } else {
      await apiRequest('/api/v1/agent-profiles', token, {
        method: 'POST',
        body: JSON.stringify(values),
      });
    }
    reload();
  }

  async function deleteAgent(id: number) {
    if (!token) return;
    try {
      await apiRequest(`/api/v1/agent-profiles/${id}`, token, { method: 'DELETE' });
      message.success('Agent 已删除');
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '删除失败');
    }
  }

  async function createMember(values: MemberForm) {
    if (!token) throw new Error('未登录');
    await apiRequest('/api/v1/members', token, {
      method: 'POST',
      body: JSON.stringify(values),
    });
    reload();
  }

  async function deleteMember(id: number) {
    if (!token) return;
    try {
      await apiRequest(`/api/v1/members/${id}`, token, { method: 'DELETE' });
      message.success('成员已移除');
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '删除失败');
    }
  }

  async function saveExternalRuntime(values: ExternalAgentForm) {
    if (!token) return;
    const payload = {
      runtimeKey: values.runtimeKey?.trim(),
      name: values.name?.trim(),
      icon: values.icon?.trim() || '🤖',
      category: values.category?.trim() || '编程',
      description: values.description?.trim() || '',
      protocol: 'ACP',
      command: (values.command ?? '').trim().split(/\s+/).filter(Boolean),
      sandboxMode: values.sandboxMode,
      sandboxImage: values.sandboxImage?.trim() || null,
      permissionMode: values.permissionMode,
      env: parseEnvLines(values.env),
      secretEnv: parseEnvLines(values.secretEnv),
      enabled: Boolean(values.enabled),
    };
    if (editingRuntime) {
      await apiRequest<ExternalAgentView>(`/api/v1/admin/external-agents/${editingRuntime.id}`, token, {
        method: 'PATCH',
        body: JSON.stringify(payload),
      });
    } else {
      await apiRequest<ExternalAgentView>('/api/v1/admin/external-agents', token, {
        method: 'POST',
        body: JSON.stringify(payload),
      });
    }
    reload();
  }

  async function deleteExternalRuntime(item: ExternalAgentView) {
    if (!token) return;
    try {
      await apiRequest<void>(`/api/v1/admin/external-agents/${item.id}`, token, { method: 'DELETE' });
      message.success('运行底座已删除');
      reload();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '删除失败');
    }
  }

  function logout() {
    if (token) {
      void apiRequest<void>('/api/v1/auth/logout', token, {
        method: 'POST',
      }).catch(() => undefined);
    }
    setToken(null);
    setUser(null);
    setExternalEnabled(false);
    setGatewayEnabled(false);
    setExternalStatus(null);
    setExternalRuntimes([]);
  }

  if (checking) {
    return <Flex align="center" justify="center" style={{ height: '100%', color: '#64748b' }}>加载中…</Flex>;
  }

  if (!token || !user) {
    return (
      <LoginShell
        eyebrow="PLUGENTO · ADMIN CONSOLE"
        pill="企业 Agent 工作台 · 管理与配置"
        heroTitle={
          <>
            把模型、Agent 与扩展，
            <br />
            收进一个控制台
          </>
        }
        heroDescription="配置模型与运行底座、管理 Agent 与技能市场、安装扩展并追踪每一次运行与操作审计。"
        features={[
          {
            icon: <ThunderboltOutlined />,
            title: '模型与 Agent 配置',
            description: '模型服务、上下文窗口、Agent 与技能组合统一管理',
          },
          {
            icon: <DeploymentUnitOutlined />,
            title: '扩展与运行底座',
            description: '插件生命周期、槽位绑定与外部运行底座按需开启',
          },
          {
            icon: <HistoryOutlined />,
            title: '运行追踪与审计',
            description: '步骤瀑布图、Token 用量与管理员操作日志集中查看',
          },
        ]}
        footnote="Plugento Admin · 微内核 + 14 槽位"
        title="管理员登录"
        subtitle="进入 Plugento 管理端"
        copyright="Plugento · 管理与配置"
      >
        <Form<LoginValues>
          layout="vertical"
          initialValues={{ username: 'admin' }}
          onFinish={(values) => void handleLogin(values)}
          requiredMark={false}
        >
          <Form.Item name="username" label="用户名" rules={[{ required: true, message: '请输入用户名' }]}>
            <Input size="large" prefix={<UserOutlined />} placeholder="请输入用户名" autoComplete="username" />
          </Form.Item>
          <Form.Item name="password" label="密码" rules={[{ required: true, message: '请输入密码' }]}>
            <Input.Password
              size="large"
              prefix={<LockOutlined />}
              placeholder="请输入密码"
              autoComplete="current-password"
            />
          </Form.Item>
          {error && (
            <Form.Item>
              <Alert type="error" showIcon message={error} />
            </Form.Item>
          )}
          <Button type="primary" htmlType="submit" block size="large" loading={loggingIn}>
            进入管理端
          </Button>
        </Form>
      </LoginShell>
    );
  }

  const llmColumns: ProColumns<LlmProfileView>[] = [
    { title: '名称', dataIndex: 'name', width: 160, ellipsis: true },
    {
      title: 'Base URL',
      dataIndex: 'baseUrl',
      render: (_, record) => (
        <Typography.Text
          code
          ellipsis={{ tooltip: record.baseUrl }}
          style={{ maxWidth: 320, display: 'inline-block', verticalAlign: 'bottom', fontSize: 12 }}
        >
          {record.baseUrl}
        </Typography.Text>
      ),
    },
    { title: '模型', dataIndex: 'model', width: 170, ellipsis: true },
    {
      title: '上下文窗口',
      dataIndex: 'contextWindow',
      width: 140,
      render: (_, record) => (
        <span>{record.contextWindow ? `${record.contextWindow.toLocaleString()} tokens` : '—'}</span>
      ),
    },
    {
      title: 'API Key',
      dataIndex: 'hasApiKey',
      width: 110,
      render: (_, record) => (
        <Tag color={record.hasApiKey ? 'green' : 'default'}>{record.hasApiKey ? '已配置' : '未配置'}</Tag>
      ),
    },
    {
      title: '默认',
      dataIndex: 'isDefault',
      width: 90,
      render: (_, record) => (record.isDefault ? <Tag color="blue">默认</Tag> : '—'),
    },
    {
      title: '操作',
      valueType: 'option',
      width: 90,
      render: (_, record) => (
        <Popconfirm title="确认删除这个模型配置？" onConfirm={() => void deleteLlm(record.id)}>
          <Button size="small" danger type="link">
            删除
          </Button>
        </Popconfirm>
      ),
    },
  ];

  const agentColumns: ProColumns<AgentProfileView>[] = [
    { title: '名称', dataIndex: 'name' },
    {
      title: '系统提示词',
      dataIndex: 'systemPrompt',
      render: (_, record) => (
        <Typography.Text ellipsis={{ tooltip: true }} style={{ maxWidth: 360 }}>
          {record.systemPrompt}
        </Typography.Text>
      ),
    },
    {
      title: '默认',
      dataIndex: 'isDefault',
      render: (_, record) => (record.isDefault ? <Tag color="blue">默认</Tag> : '—'),
    },
    {
      title: '操作',
      valueType: 'option',
      render: (_, record) => (
        <Popconfirm title="确认删除这个助手？" onConfirm={() => void deleteAgent(record.id)}>
          <Button size="small" danger type="link">
            删除
          </Button>
        </Popconfirm>
      ),
    },
  ];

  const skillColumns: ProColumns<SkillAdminView>[] = [
    { title: 'Key', dataIndex: 'key', render: (_, record) => <Typography.Text code>{record.key}</Typography.Text> },
    { title: '名称', dataIndex: 'name' },
    { title: '说明', dataIndex: 'description' },
    {
      title: '来源',
      dataIndex: 'builtin',
      width: 100,
      render: (_, record) => (record.builtin ? <Tag color="blue">插件</Tag> : <Tag>自定义</Tag>),
    },
    {
      title: '状态',
      dataIndex: 'enabled',
      width: 100,
      render: (_, record) => <Badge status={record.enabled ? 'success' : 'default'} text={record.enabled ? '启用' : '停用'} />,
    },
    {
      title: '操作',
      valueType: 'option',
      render: (_, record) =>
        record.id == null ? (
          '—'
        ) : (
          <Space>
            <Button
              size="small"
              type="link"
              onClick={() => {
                setEditingSkill(record);
                setSkillModalOpen(true);
              }}
            >
              编辑
            </Button>
            <Popconfirm title="确认删除这个技能？" onConfirm={() => void deleteSkill(record.id as number)}>
              <Button size="small" danger type="link">
                删除
              </Button>
            </Popconfirm>
          </Space>
        ),
    },
  ];

  const usageColumns: ProColumns<UsageRecordView>[] = [
    { title: '时间', dataIndex: 'createdAt', width: 190, render: (_, record) => formatTime(record.createdAt) },
    { title: '模型', dataIndex: 'model', width: 180, ellipsis: true, render: (_, record) => <Tag>{record.model}</Tag> },
    { title: 'Run', dataIndex: 'runId', width: 90, render: (_, record) => record.runId ?? '—' },
    {
      title: 'Prompt tokens',
      dataIndex: 'promptTokens',
      width: 140,
      align: 'right',
      render: (_, record) => formatNumber(record.promptTokens),
    },
    {
      title: 'Completion tokens',
      dataIndex: 'completionTokens',
      width: 170,
      align: 'right',
      render: (_, record) => formatNumber(record.completionTokens),
    },
    {
      title: '总 tokens',
      dataIndex: 'total',
      width: 120,
      align: 'right',
      render: (_, record) => formatNumber(record.promptTokens + record.completionTokens),
    },
    { title: '耗时 (ms)', dataIndex: 'latencyMs', width: 110, align: 'right' },
  ];

  const memberColumns: ProColumns<MemberView>[] = [
    { title: 'ID', dataIndex: 'id', width: 80 },
    { title: '用户名', dataIndex: 'username', width: 180, ellipsis: true },
    { title: '显示名', dataIndex: 'displayName', ellipsis: true },
    {
      title: '角色',
      dataIndex: 'role',
      width: 120,
      render: (_, record) => <Tag color={record.role === 'ADMIN' ? 'blue' : 'default'}>{record.role}</Tag>,
    },
    {
      title: '操作',
      valueType: 'option',
      width: 100,
      render: (_, record) => (
        <Popconfirm title="确认移除这个成员？" onConfirm={() => void deleteMember(record.id)}>
          <Button size="small" danger type="link">
            移除
          </Button>
        </Popconfirm>
      ),
    },
  ];

  const runColumns: ProColumns<RunAdminView>[] = [
    { title: 'Run', dataIndex: 'id', width: 80 },
    { title: '会话', dataIndex: 'sessionId', width: 80 },
    {
      title: '状态',
      dataIndex: 'status',
      width: 130,
      render: (_, record) => (
        <Tag color={record.status === 'COMPLETED' ? 'green' : record.status === 'FAILED' ? 'red' : 'blue'}>{record.status}</Tag>
      ),
    },
    {
      title: 'Prompt tokens',
      dataIndex: 'promptTokens',
      width: 130,
      align: 'right',
      render: (_, record) => (record.promptTokens == null ? '—' : formatNumber(record.promptTokens)),
    },
    {
      title: 'Completion tokens',
      dataIndex: 'completionTokens',
      width: 160,
      align: 'right',
      render: (_, record) => (record.completionTokens == null ? '—' : formatNumber(record.completionTokens)),
    },
    { title: '开始时间', dataIndex: 'startedAt', width: 190, render: (_, record) => formatTime(record.startedAt) },
    {
      title: '错误',
      dataIndex: 'errorMessage',
      ellipsis: true,
      render: (_, record) => (
        <Typography.Text type={record.errorMessage ? 'danger' : undefined} ellipsis={{ tooltip: true }} style={{ maxWidth: 260 }}>
          {record.errorMessage ?? ''}
        </Typography.Text>
      ),
    },
    {
      title: '操作',
      valueType: 'option',
      width: 80,
      render: (_, record) => (
        <Button size="small" type="link" onClick={() => void openRunDetail(record)}>
          详情
        </Button>
      ),
    },
  ];

  const scheduledColumns: ProColumns<ScheduledTaskView>[] = [
    { title: 'ID', dataIndex: 'id', width: 70 },
    { title: '名称', dataIndex: 'name', width: 160, ellipsis: true },
    { title: '会话', dataIndex: 'sessionId', width: 80 },
    {
      title: 'Cron（UTC）',
      dataIndex: 'cronExpression',
      width: 150,
      render: (_, record) => <Typography.Text code>{record.cronExpression}</Typography.Text>,
    },
    {
      title: '状态',
      dataIndex: 'enabled',
      width: 90,
      render: (_, record) => (
        <Switch checked={record.enabled} onChange={(checked) => void toggleScheduledTask(record, checked)} />
      ),
    },
    { title: '下次执行', dataIndex: 'nextRunAt', width: 190, render: (_, record) => formatTime(record.nextRunAt) },
    { title: '上次执行', dataIndex: 'lastRunAt', width: 190, render: (_, record) => formatTime(record.lastRunAt) },
    { title: '最近错误', dataIndex: 'lastError', ellipsis: true, render: (_, record) => record.lastError || '—' },
    {
      title: '操作',
      valueType: 'option',
      width: 150,
      render: (_, record) => (
        <Space size={4}>
          <ModalForm<ScheduledTaskForm>
            title={`编辑定时任务：${record.name}`}
            width={560}
            initialValues={{
              name: record.name,
              sessionId: record.sessionId,
              cronExpression: record.cronExpression,
              prompt: record.prompt,
              enabled: record.enabled,
            }}
            trigger={
              <Button size="small" type="link">
                编辑
              </Button>
            }
            onFinish={async (values) => {
              try {
                await apiRequest(`/api/v1/admin/scheduled-tasks/${record.id}`, token, {
                  method: 'PATCH',
                  body: JSON.stringify({ ...values, sessionId: Number(values.sessionId) }),
                });
                message.success('定时任务已更新');
                reload();
                return true;
              } catch (e) {
                message.error(e instanceof Error ? e.message : '更新失败');
                return false;
              }
            }}
          >
            <ProFormText name="name" label="名称" rules={[{ required: true, message: '请输入名称' }]} />
            <ProFormDigit name="sessionId" label="会话 ID" rules={[{ required: true, message: '请输入会话 ID' }]} />
            <ProFormText
              name="cronExpression"
              label="cron 表达式（UTC，6 段）"
              rules={[{ required: true, message: '请输入 cron 表达式' }]}
            />
            <ProFormTextArea name="prompt" label="提示词" rules={[{ required: true, message: '请输入提示词' }]} />
            <ProFormSwitch name="enabled" label="启用" />
          </ModalForm>
          <Popconfirm title="确认删除这个定时任务？" onConfirm={() => void deleteScheduledTask(record.id)}>
            <Button size="small" danger type="link">
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  const webhookColumns: ProColumns<WebhookTriggerView>[] = [
    { title: 'ID', dataIndex: 'id', width: 70 },
    { title: '名称', dataIndex: 'name', width: 160, ellipsis: true },
    { title: 'Token 前缀', dataIndex: 'tokenPrefix', width: 140, render: (_, record) => <Typography.Text code>{record.tokenPrefix}…</Typography.Text> },
    { title: '会话', dataIndex: 'sessionId', width: 80 },
    {
      title: '状态',
      dataIndex: 'enabled',
      width: 90,
      render: (_, record) => (
        <Switch checked={record.enabled} onChange={(checked) => void toggleWebhookTrigger(record, checked)} />
      ),
    },
    { title: '最近触发', dataIndex: 'lastTriggeredAt', width: 190, render: (_, record) => formatTime(record.lastTriggeredAt) },
    { title: '最近错误', dataIndex: 'lastError', ellipsis: true, render: (_, record) => record.lastError || '—' },
    {
      title: '操作',
      valueType: 'option',
      width: 150,
      render: (_, record) => (
        <Space size={4}>
          <ModalForm<WebhookTriggerForm>
            title={`编辑 Webhook 触发器：${record.name}`}
            width={560}
            initialValues={{ name: record.name, sessionId: record.sessionId, prompt: record.prompt, enabled: record.enabled }}
            trigger={<Button size="small" type="link">编辑</Button>}
            onFinish={async (values) => {
              try {
                await apiRequest(`/api/v1/admin/webhook-triggers/${record.id}`, token, {
                  method: 'PATCH',
                  body: JSON.stringify({ ...values, sessionId: Number(values.sessionId) }),
                });
                message.success('Webhook 已更新');
                reload();
                return true;
              } catch (e) {
                message.error(e instanceof Error ? e.message : '更新失败');
                return false;
              }
            }}
          >
            <ProFormText name="name" label="名称" rules={[{ required: true, message: '请输入名称' }]} />
            <ProFormDigit name="sessionId" label="会话 ID" rules={[{ required: true, message: '请输入会话 ID' }]} />
            <ProFormTextArea name="prompt" label="提示词" rules={[{ required: true, message: '请输入提示词' }]} />
            <ProFormSwitch name="enabled" label="启用" />
          </ModalForm>
          <Popconfirm title="确认删除这个 Webhook 触发器？" onConfirm={() => void deleteWebhookTrigger(record.id)}>
            <Button size="small" danger type="link">删除</Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  const logColumns: ProColumns<AuditLogView>[] = [
    {
      title: '时间',
      dataIndex: 'createdAt',
      width: 165,
      render: (_, record) => <Typography.Text style={{ fontSize: 12 }}>{formatTime(record.createdAt)}</Typography.Text>,
    },
    {
      title: '操作人',
      dataIndex: 'actorUsername',
      width: 130,
      render: (_, record) => (
        <Space direction="vertical" size={0}>
          <Typography.Text>{record.actorDisplayName || record.actorUsername || '—'}</Typography.Text>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {record.actorUsername ?? `#${record.actorId ?? '-'}`} · {record.actorRole ?? '—'}
          </Typography.Text>
        </Space>
      ),
    },
    {
      title: '操作',
      dataIndex: 'description',
      render: (_, record) => (
        <Space direction="vertical" size={2}>
          <Typography.Text>{record.description}</Typography.Text>
          <Tag style={{ width: 'fit-content', marginInlineEnd: 0 }}>{record.action}</Tag>
        </Space>
      ),
    },
    {
      title: '目标',
      dataIndex: 'targetType',
      width: 130,
      ellipsis: true,
      render: (_, record) =>
        record.targetType ? (
          <Typography.Text code>
            {record.targetType}
            {record.targetId ? ` #${record.targetId}` : ''}
          </Typography.Text>
        ) : (
          '—'
        ),
    },
    {
      title: '请求',
      dataIndex: 'path',
      width: 230,
      render: (_, record) => (
        <Typography.Text
          code
          ellipsis={{ tooltip: `${record.httpMethod ?? ''} ${record.path ?? ''}` }}
          style={{ display: 'inline-block', verticalAlign: 'bottom', maxWidth: 220, fontSize: 12 }}
        >
          {record.httpMethod} {record.path}
        </Typography.Text>
      ),
    },
    {
      title: '结果',
      dataIndex: 'success',
      width: 105,
      render: (_, record) => (
        <Tag color={record.success ? 'green' : 'red'}>
          {record.success ? '成功' : '失败'}
          {record.statusCode ? ` ${record.statusCode}` : ''}
        </Tag>
      ),
    },
    { title: 'IP', dataIndex: 'ip', width: 125, ellipsis: true, render: (_, record) => record.ip ?? '—' },
    {
      title: '错误信息',
      dataIndex: 'errorMessage',
      ellipsis: true,
      render: (_, record) =>
        record.errorMessage ? (
          <Typography.Text type="danger" ellipsis={{ tooltip: record.errorMessage }} style={{ maxWidth: 200 }}>
            {record.errorMessage}
          </Typography.Text>
        ) : (
          '—'
        ),
    },
    {
      title: '详情',
      valueType: 'option',
      width: 68,
      render: (_, record) => (
        <Button size="small" type="link" onClick={() => setAuditDetail(record)}>
          查看
        </Button>
      ),
    },
  ];

  const externalColumns: ProColumns<ExternalAgentView>[] = [
    {
      title: '运行底座',
      dataIndex: 'name',
      width: 230,
      render: (_, record) => (
        <Space size={8}>
          <AgentIcon icon={record.icon} size={30} />
          <div style={{ minWidth: 0 }}>
            <Typography.Text strong>{record.name}</Typography.Text>
            <div>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {record.runtimeKey}
              </Typography.Text>
            </div>
          </div>
        </Space>
      ),
    },
    {
      title: '运行方式',
      dataIndex: 'protocol',
      width: 170,
      render: (_, record) => (
        <Space size={4} wrap>
          <Tag color="blue">{record.protocol}</Tag>
          <Tag color={record.sandboxMode === 'DOCKER' ? 'purple' : 'default'}>{record.sandboxMode}</Tag>
        </Space>
      ),
    },
    {
      title: '权限档',
      dataIndex: 'permissionMode',
      width: 150,
      render: (_, record) => <Tag>{permissionLabel(record.permissionMode)}</Tag>,
    },
    {
      title: '命令 / 镜像',
      dataIndex: 'command',
      ellipsis: true,
      render: (_, record) => {
        const text = `${record.command.join(' ')}${record.sandboxMode === 'DOCKER' && record.sandboxImage ? ` · ${record.sandboxImage}` : ''}`;
        return (
          <Typography.Text code ellipsis={{ tooltip: text }} style={{ display: 'inline-block', verticalAlign: 'bottom', maxWidth: 300, fontSize: 12 }}>
            {text}
          </Typography.Text>
        );
      },
    },
    {
      title: '状态',
      dataIndex: 'enabled',
      width: 100,
      render: (_, record) => (
        <Badge status={record.enabled ? 'success' : 'default'} text={record.enabled ? '已启用' : '未启用'} />
      ),
    },
    {
      title: '操作',
      valueType: 'option',
      width: 130,
      render: (_, record) => (
        <Space size={4}>
          <Button
            size="small"
            type="link"
            onClick={() => {
              setEditingRuntime(record);
              setExternalModalOpen(true);
            }}
          >
            编辑
          </Button>
          <Popconfirm title="确认删除这个外部 Agent 连接器？" onConfirm={() => void deleteExternalRuntime(record)}>
            <Button size="small" danger type="link">
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  const skillName = (key: string) =>
    agentSkills.find((skill) => skill.key === key)?.name ?? key;
  const waterfall = runTrace ? computeWaterfall(runTrace.run, runTrace.steps) : null;
  const gatewayPluginChosenServer =
    gatewayPluginServers?.find((server) => server.ref === gatewayPluginServerRef) ?? null;

  return (
    <Layout className="plugento-admin-shell">
      <Layout.Sider
        width={228}
        theme="light"
        className="plugento-admin-sider"
        breakpoint="lg"
        collapsedWidth={64}
      >
        <div className="plugento-admin-logo">
          <Avatar shape="square" size={30} style={{ background: 'linear-gradient(135deg, #3b82f6, #1d4ed8)' }}>
            P
          </Avatar>
          <span>Plugento 管理端</span>
        </div>
        <Menu
          mode="inline"
          selectedKeys={[tab]}
          items={menuItemsWithCapabilities(externalEnabled, gatewayEnabled, mcpGatewayEnabled)}
          onClick={({ key }) => {
            setError('');
            setTab(key as Tab);
          }}
          style={{ borderInlineEnd: 'none', padding: '4px 8px 16px' }}
        />
      </Layout.Sider>
      <Layout style={{ minWidth: 0 }}>
        <Layout.Header className="plugento-admin-header">
          <div className="plugento-admin-header-inner">
            <div className="plugento-admin-heading">
              <Typography.Title level={4} style={{ margin: 0 }}>
                {TAB_TITLES[tab]}
              </Typography.Title>
              <Typography.Text type="secondary" className="plugento-admin-subtitle">
                {TAB_SUBTITLES[tab]}
              </Typography.Text>
            </div>
            <Flex align="center" gap={8} className="plugento-admin-header-actions">
              <div className="plugento-admin-user" title={`${user.displayName} · ${user.role}`}>
                <Avatar size={28} icon={<UserOutlined />} />
                <div className="plugento-admin-user-text">
                  <Typography.Text strong ellipsis>
                    {user.displayName}
                  </Typography.Text>
                  <Typography.Text type="secondary">{user.username} · {user.role}</Typography.Text>
                </div>
              </div>
              <Button icon={<ReloadOutlined />} onClick={reload}>
                刷新
              </Button>
              <Button icon={<LogoutOutlined />} onClick={logout}>
                退出
              </Button>
            </Flex>
          </div>
        </Layout.Header>
        <Layout.Content className="plugento-admin-content">
          <div className="plugento-admin-page">
            {error && <Alert type="error" showIcon message={error} style={{ marginBottom: 16 }} />}

        {tab === 'extensions' && (
          <section>
            <SectionHead
              title={
                <>
                  已安装插件 <span className="plugento-count-pill">{pluginExtensions?.length ?? 0}</span>
                </>
              }
              hint="给 Agent 增加能力的工具包，启用后可在「Agent 市场」的技能组合中使用"
              extra={
                <Space>
                  {mcpGatewayEnabled && (
                    <Button icon={<ApiOutlined />} onClick={() => void openGatewayPluginModal()}>
                      从 MCP 网关接入
                    </Button>
                  )}
                  <Upload
                    accept=".zip"
                    showUploadList={false}
                    beforeUpload={(file) => {
                      void installExtension(file);
                      return false;
                    }}
                  >
                    <Button icon={<UploadOutlined />}>上传插件包 zip</Button>
                  </Upload>
                </Space>
              }
            />
            {pluginExtensions === null ? (
              <Flex justify="center" style={{ padding: 40 }}>
                <Spin />
              </Flex>
            ) : pluginExtensions.length === 0 ? (
              <Card className="plugento-empty-card">
                <Empty description="还没有安装插件，上传插件包 zip 即可安装" />
              </Card>
            ) : (
              <Row gutter={[16, 16]} align="stretch">
                {pluginExtensions.map((ext) => {
                  const trust = TRUST_LEVEL_META[ext.trustLevel] ?? {
                    label: ext.trustLevel,
                    color: 'default',
                    hint: '',
                  };
                  return (
                    <Col key={ext.id} xs={24} md={12} xl={8}>
                      <Card
                        size="small"
                        className="plugento-market-card"
                        title={
                          <Space size={10} className="plugento-market-title">
                            <Avatar
                              shape="square"
                              size={36}
                              style={{ background: '#eff4ff', color: '#2563eb', flex: '0 0 auto' }}
                              icon={<AppstoreOutlined />}
                            />
                            <span className="plugento-market-name" title={ext.name}>
                              {ext.name}
                            </span>
                          </Space>
                        }
                        extra={
                          <Space size={6}>
                            <Tag>v{ext.version}</Tag>
                            <Badge
                              status={ext.enabled ? 'success' : 'default'}
                              text={ext.enabled ? '已启用' : '已停用'}
                            />
                          </Space>
                        }
                      >
                        <div className="plugento-market-body">
                          <div className="plugento-market-desc">{ext.description || '暂无说明'}</div>
                          <div className="plugento-market-meta">
                            <span className="plugento-market-label">接入方式</span>
                            {ext.serverRef ? (
                              <Tag color="purple">网关接入 · {ext.serverRef}</Tag>
                            ) : (
                              <Tag>本地进程</Tag>
                            )}
                          </div>
                          <div className="plugento-market-meta">
                            <span className="plugento-market-label">可信等级</span>
                            <Tooltip title={trust.hint || undefined}>
                              <Tag color={trust.color}>{trust.label}</Tag>
                            </Tooltip>
                          </div>
                          <div className="plugento-market-footer">
                            <Space size={4} wrap>
                              <Button size="small" onClick={() => void openExtensionConfig(ext)}>
                                配置
                              </Button>
                              <Button size="small" onClick={() => void openExtensionLogs(ext)}>
                                日志
                              </Button>
                              <Button size="small" onClick={() => void openExtensionVersions(ext)}>
                                版本
                              </Button>
                              {ext.removable && (
                                <Popconfirm title="确认卸载这个插件？" onConfirm={() => void uninstallExtension(ext)}>
                                  <Button size="small" danger type="link">
                                    卸载
                                  </Button>
                                </Popconfirm>
                              )}
                            </Space>
                            <Button
                              size="small"
                              type={ext.enabled ? 'default' : 'primary'}
                              danger={ext.enabled}
                              onClick={() => void toggleExtension(ext)}
                            >
                              {ext.enabled ? '停用' : '启用'}
                            </Button>
                          </div>
                        </div>
                      </Card>
                    </Col>
                  );
                })}
              </Row>
            )}
          </section>
        )}

        {tab === 'slots' && (
          <Flex vertical gap={24}>
            <Alert
              type="info"
              showIcon
              message="槽位决定平台使用哪套能力实现：只有登记了多个实现的槽位可在此切换，切换立即对全平台生效（重启服务后恢复默认实现）；Agent 的运行底座、技能与提示词在「Agent 市场」按 Agent 配置。"
            />
            {SLOT_GROUPS.map((group) => (
              <section key={group.title}>
                <SectionHead title={group.title} hint={`${group.slots.length} 个槽位 · ${group.hint}`} />
                <Row gutter={[16, 16]} align="stretch">
                  {slots
                    .filter((slot) => group.slots.includes(slot.slot))
                    .map((slot) => {
                      const current = slot.options.find((option) => option.extensionId === slot.currentExtensionId);
                      const switchable = slot.options.length > 1;
                      return (
                        <Col key={slot.slot} xs={24} lg={12} xl={8}>
                          <Card size="small" className="plugento-slot-card">
                            <Flex vertical gap={10}>
                              <div>
                                <Flex align="center" gap={8} wrap>
                                  <Typography.Text strong>{slot.label || slot.slot}</Typography.Text>
                                  <Tag>{slot.slot}</Tag>
                                  <Tag color={switchable ? 'blue' : 'default'}>
                                    {switchable ? '可切换' : '仅内置实现'}
                                  </Tag>
                                </Flex>
                                <Typography.Paragraph type="secondary" style={{ fontSize: 12, margin: '4px 0 0' }}>
                                  {slot.description}
                                </Typography.Paragraph>
                              </div>
                              <div className="plugento-slot-current">
                                <span className="plugento-slot-label">当前实现</span>
                                <Flex align="center" gap={8} wrap>
                                  <Tag color="blue">{current?.name ?? slot.currentExtensionId ?? '未绑定'}</Tag>
                                  {slot.currentExtensionId && (
                                    <Typography.Text code style={{ fontSize: 12 }}>
                                      {slot.currentExtensionId}
                                    </Typography.Text>
                                  )}
                                </Flex>
                              </div>
                              {switchable && (
                                <div className="plugento-slot-switch">
                                  <span className="plugento-slot-label">切换为</span>
                                  <Flex wrap gap={6}>
                                    {slot.options.map((option) => {
                                      const active = option.extensionId === slot.currentExtensionId;
                                      return (
                                        <button
                                          key={option.extensionId}
                                          type="button"
                                          disabled={active}
                                          className={`plugento-slot-option${active ? ' is-active' : ''}`}
                                          onClick={() => {
                                            if (!active) void bindSlot(slot, option.extensionId);
                                          }}
                                        >
                                          {active && <CheckOutlined />}
                                          <span>{option.name}</span>
                                        </button>
                                      );
                                    })}
                                  </Flex>
                                </div>
                              )}
                            </Flex>
                          </Card>
                        </Col>
                      );
                    })}
                </Row>
              </section>
            ))}
            {slots.length === 0 && <Empty description="暂无槽位信息" />}
          </Flex>
        )}

        {tab === 'gateway' && gatewayClient && (
          <GatewayClientProvider client={gatewayClient}>
            <GatewayAdminPanel />
          </GatewayClientProvider>
        )}

        {tab === 'mcp-gateway' && (
          <McpGatewayPanel
            token={token}
            reloadKey={reloadKey}
            onOpenRun={(runId) => {
              const id = Number(runId);
              if (Number.isFinite(id) && id > 0) {
                setTab('runs');
                void openRunDetailById(id);
              }
            }}
          />
        )}

        {tab === 'models' && (
          <ListPanel
            title="模型列表"
            hint="支持 OpenAI 兼容接口；API Key 只写不回显"
            extra={
              <ModalForm<LlmForm>
                title="新增模型"
                width={520}
                trigger={
                  <Button type="primary" icon={<PlusOutlined />}>
                    新增模型
                  </Button>
                }
                onFinish={async (values) => {
                  try {
                    await createLlm(values);
                    message.success('模型已新增');
                    return true;
                  } catch (e) {
                    message.error(e instanceof Error ? e.message : '创建失败');
                    return false;
                  }
                }}
              >
                <ProFormText name="name" label="名称" rules={[{ required: true, message: '请输入名称' }]} />
                <ProFormText
                  name="baseUrl"
                  label="Base URL"
                  placeholder="https://api.deepseek.com/v1"
                  rules={[{ required: true, message: '请输入 Base URL' }]}
                />
                <LlmModelPickerField token={token} />
                <ProFormDigit
                  name="contextWindow"
                  label="上下文窗口（tokens）"
                  initialValue={128000}
                  min={1024}
                  max={10000000}
                  fieldProps={{ precision: 0, style: { width: '100%' } }}
                  rules={[{ required: true, message: '请输入上下文窗口' }]}
                  extra="模型单次可接收的最大上下文 tokens，默认 128,000"
                />
                <ProFormText.Password name="apiKey" label="API Key" placeholder="只写不回显" />
                <ProFormSwitch name="isDefault" label="设为默认" />
              </ModalForm>
            }
          >
            <PagedTable<LlmProfileView>
              rowKey="id"
              columns={llmColumns}
              search={false}
              options={false}
              params={reloadParams}
              request={(params) => fetchPage<LlmProfileView>('/api/v1/llm-profiles', params)}
              scroll={{ x: 1100 }}
            />
          </ListPanel>
        )}

        {tab === 'agents' && (
          <Flex vertical gap={24}>
            <section>
              <SectionHead
                title={<>工作区 Agent <span className="plugento-count-pill">{agents.length}</span></>}
                hint="会话创建时绑定所选 Agent，运行时合并其技能组合"
                extra={
                  <Button
                    type="primary"
                    icon={<PlusOutlined />}
                    onClick={() => {
                      setEditingAgent(null);
                      setAgentWizardOpen(true);
                    }}
                  >
                    新建 Agent
                  </Button>
                }
              />
              {agents.length === 0 ? (
                <Card className="plugento-empty-card">
                  <Empty description="工作区还没有 Agent，可从下方模板市场安装一个" />
                </Card>
              ) : (
                <Row gutter={[16, 16]} align="stretch">
                  {agents.map((agent) => (
                    <Col key={agent.id} xs={24} md={12} xl={8}>
                      <Card
                        size="small"
                        className="plugento-market-card"
                        title={
                          <Space size={10} className="plugento-market-title">
                            <AgentIcon icon={agent.icon} size={36} />
                            <span className="plugento-market-name" title={agent.name}>
                              {agent.name}
                            </span>
                          </Space>
                        }
                        extra={
                          <Space size={4}>
                            {agent.isDefault && <Tag color="blue">默认</Tag>}
                            <Tag>{agent.category}</Tag>
                            {agent.runtimeKind && agent.runtimeKind !== 'NATIVE' && (
                              <Tag color="purple">外部 · {agent.runtimeKind}</Tag>
                            )}
                          </Space>
                        }
                      >
                        <div className="plugento-market-body">
                          <div className="plugento-market-desc">{agent.description || '暂无简介'}</div>
                          <div className="plugento-market-meta">
                            <span className="plugento-market-label">技能组合</span>
                            {agent.skillKeys.length > 0 ? (
                              <Space wrap size={4}>
                                {agent.skillKeys.map((key) => (
                                  <Tag key={key} color="cyan">
                                    {skillName(key)}
                                  </Tag>
                                ))}
                              </Space>
                            ) : (
                              <span className="plugento-muted">未绑定技能</span>
                            )}
                          </div>
                          <div className="plugento-market-meta">
                            <span className="plugento-market-label">可用插件</span>
                            {agent.pluginKeys == null ? (
                              <span className="plugento-muted">全部已启用插件</span>
                            ) : agent.pluginKeys.length > 0 ? (
                              <Space wrap size={4}>
                                {agent.pluginKeys.map((key) => (
                                  <Tag key={key} color="purple">
                                    {pluginExtensions?.find((plugin) => plugin.id === key)?.name ?? key}
                                  </Tag>
                                ))}
                              </Space>
                            ) : (
                              <span className="plugento-muted">未绑定插件</span>
                            )}
                          </div>
                          <div
                            className="plugento-market-prompt"
                            title={agent.runtimeKind && agent.runtimeKind !== 'NATIVE' ? `运行底座：${agent.runtimeKind}` : agent.systemPrompt}
                          >
                            {agent.runtimeKind && agent.runtimeKind !== 'NATIVE'
                              ? `运行底座：${agent.runtimeKind}（Docker 云端沙箱）`
                              : `提示词：${agent.systemPrompt}`}
                          </div>
                          <div className="plugento-market-footer">
                            <Space wrap size={6}>
                              <Button
                                size="small"
                                icon={<EditOutlined />}
                                onClick={() => {
                                  setEditingAgent(agent);
                                  setAgentWizardOpen(true);
                                }}
                              >
                                编辑
                              </Button>
                              {!agent.isDefault && (
                                <Button size="small" icon={<StarOutlined />} onClick={() => void setDefaultAgent(agent)}>
                                  设为默认
                                </Button>
                              )}
                            </Space>
                            <Popconfirm title="确认删除这个 Agent？" onConfirm={() => void deleteAgent(agent.id)}>
                              <Button size="small" danger type="link">
                                删除
                              </Button>
                            </Popconfirm>
                          </div>
                        </div>
                      </Card>
                    </Col>
                  ))}
                </Row>
              )}
            </section>

            <section>
              <SectionHead
                title="Agent 模板市场"
                hint={`${agentTemplates.length} 个官方模板，一键安装到工作区`}
              />
              <Row gutter={[16, 16]} align="stretch">
                {agentTemplates.map((template) => {
                  const installed = agents.some((agent) => agent.name === template.name);
                  return (
                    <Col key={template.key} xs={24} md={12} xl={8}>
                      <Card
                        size="small"
                        className="plugento-market-card"
                        title={
                          <Space size={10} className="plugento-market-title">
                            <AgentIcon icon={template.icon} size={36} />
                            <span className="plugento-market-name" title={template.name}>
                              {template.name}
                            </span>
                          </Space>
                        }
                        extra={<Tag>{template.category}</Tag>}
                      >
                        <div className="plugento-market-body">
                          <div className="plugento-market-desc">{template.description}</div>
                          <div className="plugento-market-meta">
                            <span className="plugento-market-label">技能组合</span>
                            {template.skillKeys.length > 0 ? (
                              <Space wrap size={4}>
                                {template.skillKeys.map((key) => (
                                  <Tag key={key} color="cyan">
                                    {skillName(key)}
                                  </Tag>
                                ))}
                              </Space>
                            ) : (
                              <span className="plugento-muted">无需额外技能</span>
                            )}
                          </div>
                          <div className="plugento-market-footer plugento-market-footer-single">
                            <Button
                              type={installed ? 'default' : 'primary'}
                              block
                              disabled={installed}
                              onClick={() => void installAgentTemplate(template)}
                            >
                              {installed ? '已安装到工作区' : '安装到工作区'}
                            </Button>
                          </div>
                        </div>
                      </Card>
                    </Col>
                  );
                })}
              </Row>
            </section>
          </Flex>
        )}

        {tab === 'skills' && (
          <Flex vertical gap={24}>
            <section>
              <SectionHead
                title={<>工作区技能 <span className="plugento-count-pill">{skillPageData?.total ?? 0}</span></>}
                hint="插件技能随扩展加载，自定义技能可编辑或停用"
                extra={
                  <Button
                    type="primary"
                    icon={<PlusOutlined />}
                    onClick={() => {
                      setEditingSkill(null);
                      setSkillModalOpen(true);
                    }}
                  >
                    新增技能
                  </Button>
                }
              />
              {skillPageData && skillPageData.items.length > 0 ? (
                <>
                  <Row gutter={[16, 16]} align="stretch">
                    {skillPageData.items.map((skill) => (
                      <Col key={skill.id == null ? `plugin-${skill.key}` : skill.id} xs={24} md={12} xl={8}>
                        <Card
                          size="small"
                          className="plugento-market-card"
                          title={
                            <span className="plugento-market-name" title={skill.name}>
                              {skill.name}
                            </span>
                          }
                          extra={
                            <Space size={4}>
                              <Tag color={skill.builtin ? 'blue' : 'default'}>{skill.builtin ? '插件' : '自定义'}</Tag>
                              <Badge status={skill.enabled ? 'success' : 'default'} text={skill.enabled ? '启用' : '停用'} />
                            </Space>
                          }
                        >
                          <div className="plugento-market-body">
                            <div className="plugento-market-desc">{skill.description || '暂无说明'}</div>
                            <div className="plugento-market-meta">
                              <span className="plugento-market-label">Key</span>
                              <Typography.Text code className="plugento-code-chip" title={skill.key}>
                                {skill.key}
                              </Typography.Text>
                            </div>
                            <div className="plugento-market-prompt" title={skill.promptMd}>
                              {skill.promptMd}
                            </div>
                            <div className="plugento-market-footer">
                              {skill.id != null ? (
                                <>
                                  <Button
                                    size="small"
                                    icon={<EditOutlined />}
                                    onClick={() => {
                                      setEditingSkill(skill);
                                      setSkillModalOpen(true);
                                    }}
                                  >
                                    编辑
                                  </Button>
                                  <Popconfirm
                                    title="确认删除这个技能？"
                                    onConfirm={() => void deleteSkill(skill.id as number)}
                                  >
                                    <Button size="small" danger type="link">
                                      删除
                                    </Button>
                                  </Popconfirm>
                                </>
                              ) : (
                                <span className="plugento-muted">由插件提供，只读</span>
                              )}
                            </div>
                          </div>
                        </Card>
                      </Col>
                    ))}
                  </Row>
                  {(skillPageData?.total ?? 0) > 0 && (
                    <div className="plugento-card-pagination">
                      <Typography.Text type="secondary">共 {skillPageData?.total ?? 0} 个技能</Typography.Text>
                      <Space size={10} wrap>
                        <Select
                          size="small"
                          value={skillPageSize}
                          style={{ width: 100 }}
                          options={PAGE_SIZE_OPTIONS.map((option) => ({ value: option, label: `${option} 条/页` }))}
                          onChange={(size) => {
                            setSkillPage(1);
                            setSkillPageSize(size);
                          }}
                        />
                        <Pagination
                          size="small"
                          current={skillPage}
                          pageSize={skillPageSize}
                          total={skillPageData?.total ?? 0}
                          showSizeChanger={false}
                          onChange={(page) => setSkillPage(page)}
                        />
                      </Space>
                    </div>
                  )}
                </>
              ) : (
                <Card className="plugento-empty-card">
                  <Empty description="暂无技能" />
                </Card>
              )}
            </section>

            <section>
              <SectionHead
                title="技能模板市场"
                hint={`${skillTemplates.length} 个常用模板，一键安装到工作区`}
              />
              <Row gutter={[16, 16]} align="stretch">
                {skillTemplates.map((template) => (
                  <Col key={template.key} xs={24} md={12} xl={8}>
                    <Card
                      size="small"
                      className="plugento-market-card"
                      title={<span className="plugento-market-name">{template.name}</span>}
                      extra={
                        <Tag color={template.installed ? 'green' : 'default'}>
                          {template.installed ? '已安装' : '可安装'}
                        </Tag>
                      }
                    >
                      <div className="plugento-market-body">
                        <div className="plugento-market-desc">{template.description}</div>
                        <div className="plugento-market-meta">
                          <span className="plugento-market-label">Key</span>
                          <Typography.Text code className="plugento-code-chip" title={template.key}>
                            {template.key}
                          </Typography.Text>
                        </div>
                        <div className="plugento-market-footer plugento-market-footer-single">
                          <Button
                            type={template.installed ? 'default' : 'primary'}
                            block
                            disabled={template.installed}
                            onClick={() => void installSkillTemplate(template)}
                          >
                            {template.installed ? '已安装到工作区' : '安装到工作区'}
                          </Button>
                        </div>
                      </div>
                    </Card>
                  </Col>
                ))}
              </Row>
            </section>
          </Flex>
        )}

        {tab === 'external' && (
          <ListPanel
            title="运行底座"
            hint={`新建 Agent 时可选的运行底座（Docker 云端沙箱）；默认沙箱 ${externalStatus?.defaultSandboxMode ?? 'DOCKER'}，Docker 网络 ${externalStatus?.dockerNetwork ?? 'bridge'}`}
            extra={
              <Button
                type="primary"
                icon={<PlusOutlined />}
                onClick={() => {
                  setEditingRuntime(null);
                  setExternalModalOpen(true);
                }}
              >
                新增底座
              </Button>
            }
          >
            <PagedTable<ExternalAgentView>
              rowKey="id"
              columns={externalColumns}
              search={false}
              options={false}
              params={reloadParams}
              request={(params) => fetchPage<ExternalAgentView>('/api/v1/admin/external-agents', params)}
              scroll={{ x: 980 }}
            />
          </ListPanel>
        )}

        {tab === 'members' && (
          <ListPanel
            title="成员列表"
            hint="ADMIN 可访问管理端全部功能，MEMBER 仅使用工作台"
            extra={
              <ModalForm<MemberForm>
                title="新增成员"
                width={480}
                initialValues={{ role: 'MEMBER' }}
                trigger={
                  <Button type="primary" icon={<PlusOutlined />}>
                    新增成员
                  </Button>
                }
                onFinish={async (values) => {
                  try {
                    await createMember(values);
                    message.success('成员已新增');
                    return true;
                  } catch (e) {
                    message.error(e instanceof Error ? e.message : '创建失败');
                    return false;
                  }
                }}
              >
                <ProFormText name="username" label="用户名" rules={[{ required: true, message: '请输入用户名' }]} />
                <ProFormText.Password
                  name="password"
                  label="初始密码"
                  placeholder="至少 8 位"
                  rules={[{ required: true, message: '请输入初始密码' }]}
                />
                <ProFormText name="displayName" label="显示名" rules={[{ required: true, message: '请输入显示名' }]} />
                <ProFormSelect
                  name="role"
                  label="角色"
                  options={[
                    { value: 'MEMBER', label: 'MEMBER' },
                    { value: 'ADMIN', label: 'ADMIN' },
                  ]}
                  rules={[{ required: true, message: '请选择角色' }]}
                />
              </ModalForm>
            }
          >
            <PagedTable<MemberView>
              rowKey="id"
              columns={memberColumns}
              search={false}
              options={false}
              params={reloadParams}
              request={(params) => fetchPage<MemberView>('/api/v1/members', params)}
              scroll={{ x: 760 }}
            />
          </ListPanel>
        )}

        {tab === 'runs' && (
          <ListPanel title="运行列表" hint="点击「详情」查看步骤瀑布、事件与关联审计日志">
            <PagedTable<RunAdminView>
              rowKey="id"
              columns={runColumns}
              search={false}
              options={false}
              params={reloadParams}
              request={(params) => fetchPage<RunAdminView>('/api/v1/admin/runs', params)}
              scroll={{ x: 980 }}
            />
          </ListPanel>
        )}

        {tab === 'scheduled' && (
          <ListPanel
            title="定时任务"
            hint="按 cron（UTC，6 段：秒 分 时 日 月 周）周期向会话发起 Run"
            extra={
              <ModalForm<ScheduledTaskForm>
                title="新建定时任务"
                width={560}
                trigger={
                  <Button type="primary" icon={<PlusOutlined />}>
                    新建定时任务
                  </Button>
                }
                onFinish={async (values) => {
                  try {
                    await apiRequest('/api/v1/admin/scheduled-tasks', token, {
                      method: 'POST',
                      body: JSON.stringify({ ...values, sessionId: Number(values.sessionId) }),
                    });
                    message.success('定时任务已创建');
                    reload();
                    return true;
                  } catch (e) {
                    message.error(e instanceof Error ? e.message : '创建失败');
                    return false;
                  }
                }}
              >
                <ProFormText name="name" label="名称" rules={[{ required: true, message: '请输入名称' }]} />
                <ProFormDigit name="sessionId" label="会话 ID" rules={[{ required: true, message: '请输入会话 ID' }]} />
                <ProFormText
                  name="cronExpression"
                  label="cron 表达式（UTC，6 段）"
                  initialValue="0 9 * * * *"
                  rules={[{ required: true, message: '请输入 cron 表达式' }]}
                />
                <ProFormTextArea name="prompt" label="提示词" rules={[{ required: true, message: '请输入提示词' }]} />
                <ProFormSwitch name="enabled" label="启用" initialValue />
              </ModalForm>
            }
          >
            <PagedTable<ScheduledTaskView>
              rowKey="id"
              columns={scheduledColumns}
              search={false}
              options={false}
              params={reloadParams}
              request={(params) => fetchPage<ScheduledTaskView>('/api/v1/admin/scheduled-tasks', params)}
              scroll={{ x: 1050 }}
            />
          </ListPanel>
        )}

        {tab === 'webhooks' && (
          <ListPanel
            title="Webhook 触发器"
            hint="外部 POST /api/v1/triggers/webhook/{token} 触发绑定会话的 Run；token 仅创建时显示一次"
            extra={
              <ModalForm<WebhookTriggerForm>
                title="新建 Webhook 触发器"
                width={560}
                trigger={
                  <Button type="primary" icon={<PlusOutlined />}>
                    新建 Webhook 触发器
                  </Button>
                }
                onFinish={async (values) => {
                  try {
                    const result = await apiRequest<{ trigger: WebhookTriggerView; token: string }>(
                      '/api/v1/admin/webhook-triggers',
                      token,
                      { method: 'POST', body: JSON.stringify({ ...values, sessionId: Number(values.sessionId) }) },
                    );
                    setNewWebhookToken(result.token);
                    reload();
                    return true;
                  } catch (e) {
                    message.error(e instanceof Error ? e.message : '创建失败');
                    return false;
                  }
                }}
              >
                <ProFormText name="name" label="名称" rules={[{ required: true, message: '请输入名称' }]} />
                <ProFormDigit name="sessionId" label="会话 ID" rules={[{ required: true, message: '请输入会话 ID' }]} />
                <ProFormTextArea name="prompt" label="提示词" rules={[{ required: true, message: '请输入提示词' }]} />
                <ProFormSwitch name="enabled" label="启用" initialValue />
              </ModalForm>
            }
          >
            <PagedTable<WebhookTriggerView>
              rowKey="id"
              columns={webhookColumns}
              search={false}
              options={false}
              params={reloadParams}
              request={(params) => fetchPage<WebhookTriggerView>('/api/v1/admin/webhook-triggers', params)}
              scroll={{ x: 1100 }}
            />
          </ListPanel>
        )}

        {newWebhookToken && (
          <Modal
            open
            title="Webhook 已创建：请立即复制 token（仅显示一次）"
            footer={<Button type="primary" onClick={() => setNewWebhookToken(null)}>我已保存 token</Button>}
            onCancel={() => setNewWebhookToken(null)}
            width={560}
          >
            <Typography.Paragraph copyable code style={{ wordBreak: 'break-all' }}>
              {newWebhookToken}
            </Typography.Paragraph>
            <Typography.Text type="secondary">关闭后将无法再次查看，需删除重建才能获得新 token。</Typography.Text>
          </Modal>
        )}

        {tab === 'usage' && (
          <Flex vertical gap={16}>
            <div className="plugento-stat-grid">
              <div className="plugento-stat-card">
                <span className="plugento-stat-icon"><ThunderboltOutlined /></span>
                <div className="plugento-stat-body">
                  <span className="plugento-stat-label">模型调用次数</span>
                  <span className="plugento-stat-value">{formatNumber(usageSummary?.requests)}</span>
                </div>
              </div>
              <div className="plugento-stat-card">
                <span className="plugento-stat-icon"><FileTextOutlined /></span>
                <div className="plugento-stat-body">
                  <span className="plugento-stat-label">Prompt Tokens</span>
                  <span className="plugento-stat-value">{formatNumber(usageSummary?.promptTokens)}</span>
                </div>
              </div>
              <div className="plugento-stat-card">
                <span className="plugento-stat-icon"><BarChartOutlined /></span>
                <div className="plugento-stat-body">
                  <span className="plugento-stat-label">Completion Tokens</span>
                  <span className="plugento-stat-value">{formatNumber(usageSummary?.completionTokens)}</span>
                </div>
              </div>
              <div className="plugento-stat-card">
                <span className="plugento-stat-icon"><ClockCircleOutlined /></span>
                <div className="plugento-stat-body">
                  <span className="plugento-stat-label">平均耗时</span>
                  <span className="plugento-stat-value">
                    {formatNumber(Math.round(usageSummary?.avgLatencyMs ?? 0))}
                    <span className="plugento-stat-unit">ms</span>
                  </span>
                </div>
              </div>
            </div>
            <ListPanel title="用量明细" hint="每次模型调用记录，按时间倒序">
              <PagedTable<UsageRecordView>
                rowKey="id"
                columns={usageColumns}
                search={false}
                options={false}
                params={reloadParams}
                request={(params) => fetchPage<UsageRecordView>('/api/v1/admin/usage', params)}
                scroll={{ x: 980 }}
              />
            </ListPanel>
          </Flex>
        )}

        {tab === 'logs' && (
          <ListPanel
            title="日志列表"
            hint="登录、令牌刷新、退出与全部管理写操作统一记录，敏感字段自动脱敏"
            filters={
              <>
                <Input.Search
                  allowClear
                  placeholder="搜索操作人 / 描述 / 路径 / 目标"
                  style={{ width: 320 }}
                  onSearch={(value) =>
                    setLogFilters((prev) => ({ ...prev, keyword: value.trim() || undefined }))
                  }
                />
                <Select
                  allowClear
                  placeholder="操作类型"
                  style={{ width: 190 }}
                  value={logFilters.action}
                  onChange={(value: string | undefined) =>
                    setLogFilters((prev) => ({ ...prev, action: value || undefined }))
                  }
                  options={AUDIT_ACTION_OPTIONS}
                />
                <Select
                  allowClear
                  placeholder="执行结果"
                  style={{ width: 130 }}
                  value={logFilters.success}
                  onChange={(value: string | undefined) =>
                    setLogFilters((prev) => ({ ...prev, success: value || undefined }))
                  }
                  options={[
                    { value: 'true', label: '成功' },
                    { value: 'false', label: '失败' },
                  ]}
                />
                <Button onClick={() => setLogFilters({})}>重置筛选</Button>
              </>
            }
          >
            <PagedTable<AuditLogView>
              rowKey="id"
              columns={logColumns}
              search={false}
              options={false}
              params={logParams}
              request={(params) =>
                fetchPage<AuditLogView>('/api/v1/admin/audit-logs', params, ['keyword', 'action', 'success'])
              }
              scroll={{ x: 1240 }}
            />
          </ListPanel>
        )}

        <Modal
          open={configOpen}
          title={`插件配置：${configExt?.name ?? configExt?.id ?? ''}`}
          okText="保存配置"
          cancelText="取消"
          confirmLoading={configSaving}
          onOk={() => void saveExtensionConfig()}
          onCancel={() => setConfigOpen(false)}
          destroyOnHidden
          width={560}
        >
          {configData && configData.fields.length > 0 ? (
            <Form layout="vertical" style={{ marginTop: 12 }}>
              {configData.fields.map((field) => (
                <Form.Item
                  key={field.key}
                  label={field.label}
                  required={field.required}
                  extra={field.description || (field.secret ? '密钥只写不回显，留空表示保持已配置的值不变' : undefined)}
                >
                  {field.type === 'secret' ? (
                    <Input.Password
                      value={configValues[field.key] ?? ''}
                      placeholder={configData.configuredSecrets.includes(field.key) ? '已配置，留空保持不变' : '请输入'}
                      autoComplete="new-password"
                      onChange={(event) =>
                        setConfigValues((prev) => ({ ...prev, [field.key]: event.target.value }))
                      }
                    />
                  ) : field.type === 'select' ? (
                    <Select
                      value={configValues[field.key] ?? field.defaultValue ?? undefined}
                      options={field.options.map((option) => ({ value: option, label: option }))}
                      onChange={(value) => setConfigValues((prev) => ({ ...prev, [field.key]: String(value) }))}
                    />
                  ) : field.type === 'boolean' ? (
                    <Select
                      value={configValues[field.key] ?? field.defaultValue ?? 'false'}
                      options={[
                        { value: 'true', label: '是' },
                        { value: 'false', label: '否' },
                      ]}
                      onChange={(value) => setConfigValues((prev) => ({ ...prev, [field.key]: String(value) }))}
                    />
                  ) : (
                    <Input
                      type={field.type === 'number' ? 'number' : 'text'}
                      value={configValues[field.key] ?? ''}
                      placeholder={field.defaultValue ?? ''}
                      onChange={(event) =>
                        setConfigValues((prev) => ({ ...prev, [field.key]: event.target.value }))
                      }
                    />
                  )}
                </Form.Item>
              ))}
            </Form>
          ) : (
            <Alert type="info" showIcon message="该扩展未声明配置项" />
          )}
        </Modal>

        <Drawer
          open={logsOpen}
          title={`插件日志：${logsExt?.name ?? logsExt?.id ?? ''}`}
          width={760}
          onClose={() => setLogsOpen(false)}
        >
          {logsData && (
            <Flex vertical gap={12}>
              <Space wrap>
                <Badge status={logsData.enabled ? 'success' : 'default'} text={logsData.enabled ? '已启用' : '已停用'} />
                <Tag>运行状态：{logsData.runtimeState}</Tag>
                <Tag color={logsData.connected ? 'blue' : 'default'}>
                  {logsData.connected ? '会话已连接' : '会话未启动'}
                </Tag>
                {logsData.lastError && <Typography.Text type="danger">{logsData.lastError}</Typography.Text>}
              </Space>
              {logsData.lines.length > 0 ? (
                <pre className="plugento-log-view">{logsData.lines.join('\n')}</pre>
              ) : (
                <Empty description="暂无插件日志（插件启动后的 stderr 会记录在这里）" />
              )}
            </Flex>
          )}
        </Drawer>

        <Modal
          open={versionsOpen}
          title={`版本历史：${versionsExt?.name ?? versionsExt?.id ?? ''}`}
          footer={null}
          width={720}
          onCancel={() => setVersionsOpen(false)}
          destroyOnHidden
        >
          <List
            dataSource={versions}
            locale={{ emptyText: '暂无版本记录（只有通过管理端 zip 安装的插件才有版本历史）' }}
            renderItem={(item) => (
              <List.Item
                actions={[
                  <Button
                    key="rollback"
                    size="small"
                    disabled={item.active}
                    onClick={() => void rollbackVersion(item.version)}
                  >
                    {item.active ? '当前版本' : '回滚到此版本'}
                  </Button>,
                ]}
              >
                <List.Item.Meta
                  title={
                    <Space>
                      <Typography.Text code>{item.version}</Typography.Text>
                      {item.active && <Tag color="green">当前</Tag>}
                    </Space>
                  }
                  description={`安装时间：${formatTime(item.installedAt)} · ${item.packagePath}`}
                />
              </List.Item>
            )}
          />
        </Modal>

        <ModalForm<SkillForm>
          key={editingSkill?.id ?? 'new-skill'}
          title={editingSkill ? '编辑技能' : '新增技能'}
          width={560}
          open={skillModalOpen}
          onOpenChange={setSkillModalOpen}
          initialValues={editingSkill ?? { enabled: true }}
          onFinish={async (values) => {
            try {
              await saveSkill(values);
              message.success(editingSkill ? '技能已更新' : '技能已创建');
              setSkillModalOpen(false);
              setEditingSkill(null);
              return true;
            } catch (e) {
              message.error(e instanceof Error ? e.message : '保存失败');
              return false;
            }
          }}
        >
          <ProFormText name="key" label="Key" rules={[{ required: true, message: '请输入技能 Key' }]} />
          <ProFormText name="name" label="名称" rules={[{ required: true, message: '请输入技能名称' }]} />
          <ProFormText name="description" label="说明" />
          <ProFormTextArea
            name="promptMd"
            label="技能提示词（Markdown）"
            fieldProps={{ rows: 6 }}
            rules={[{ required: true, message: '请输入技能提示词' }]}
          />
          <ProFormSwitch name="enabled" label="启用" />
        </ModalForm>

        <Modal
          open={gatewayPluginOpen}
          title="从 MCP 网关接入插件"
          width={560}
          okText="接入"
          cancelText="取消"
          confirmLoading={gatewayPluginSaving}
          onOk={() => void submitGatewayPlugin()}
          onCancel={() => {
            if (!gatewayPluginSaving) setGatewayPluginOpen(false);
          }}
          destroyOnHidden
        >
          <Form<GatewayPluginForm>
            form={gatewayPluginForm}
            layout="vertical"
            onValuesChange={(changed) => {
              if ('serverRef' in changed) {
                const ref = changed.serverRef ?? '';
                setGatewayPluginServerRef(ref);
                const server = gatewayPluginServers?.find((item) => item.ref === ref);
                if (server && !gatewayPluginForm.getFieldValue('name')) {
                  gatewayPluginForm.setFieldValue('name', server.name);
                }
              }
            }}
          >
            <Form.Item
              name="serverRef"
              label="MCP Server"
              rules={[{ required: true, message: '请选择已在网关登记的 MCP Server' }]}
              extra="先到「MCP 网关」页登记并刷新工具清单；此处仅生成插件接入清单，不复制凭据"
            >
              <Select
                loading={gatewayPluginServers === null}
                placeholder="选择网关中的 MCP Server"
                options={(gatewayPluginServers ?? []).map((server) => ({
                  value: server.ref,
                  label: `${server.name}（${server.ref}）${server.enabled ? '' : '（已停用）'}`,
                  disabled: !server.enabled,
                }))}
              />
            </Form.Item>
            <Flex gap={16} wrap>
              <Form.Item
                name="id"
                label="插件 ID"
                style={{ flex: 1, minWidth: 180 }}
                rules={[
                  { required: true, message: '请输入插件 ID' },
                  { pattern: /^[a-z0-9][a-z0-9-]*$/, message: '仅支持小写字母、数字和连字符' },
                ]}
              >
                <Input placeholder="例如 excel-gateway" />
              </Form.Item>
              <Form.Item
                name="name"
                label="名称"
                style={{ flex: 1, minWidth: 180 }}
                rules={[{ required: true, message: '请输入插件名称' }]}
              >
                <Input placeholder="例如 Excel 表格（网关）" />
              </Form.Item>
            </Flex>
            <Form.Item
              name="tools"
              label="开放工具"
              extra={
                gatewayPluginChosenServer && gatewayPluginChosenServer.tools.length === 0
                  ? '该 Server 尚未缓存工具清单，请先到「MCP 网关」页点击「刷新工具」'
                  : '不选表示开放该 MCP Server 的全部工具；选择后仅暴露所选工具'
              }
            >
              <Select
                mode="multiple"
                allowClear
                optionFilterProp="label"
                placeholder="选择允许 Agent 调用的工具（可选）"
                options={(gatewayPluginChosenServer?.tools ?? []).map((tool) => ({
                  value: tool.name,
                  label: tool.name,
                }))}
              />
            </Form.Item>
            <Form.Item name="trustLevel" label="可信等级">
              <Select
                options={[
                  { value: 'community', label: '社区（所有工具调用都需要确认）' },
                  { value: 'verified', label: '已验证（只读工具自动执行，写操作需确认）' },
                ]}
              />
            </Form.Item>
            <Form.Item name="description" label="简介">
              <Input.TextArea rows={2} placeholder="一句话说明这个插件给 Agent 增加什么能力（可选）" />
            </Form.Item>
          </Form>
        </Modal>

        <AgentWizardDrawer
          key={editingAgent?.id ?? 'new-agent'}
          open={agentWizardOpen}
          editingAgent={editingAgent}
          token={token}
          externalRuntimes={externalRuntimes}
          agentSkills={agentSkills}
          toolPlugins={pluginExtensions ?? NO_PLUGINS}
          skillName={skillName}
          onClose={() => {
            setAgentWizardOpen(false);
            setEditingAgent(null);
          }}
          onSave={saveAgent}
        />

        <ModalForm<ExternalAgentForm>
          key={editingRuntime?.id ?? 'new-external-runtime'}
          title={editingRuntime ? '编辑运行底座' : '新增运行底座'}
          width={640}
          open={externalModalOpen}
          onOpenChange={(open) => {
            setExternalModalOpen(open);
            if (!open) setEditingRuntime(null);
          }}
          initialValues={
            editingRuntime
              ? {
                  runtimeKey: editingRuntime.runtimeKey,
                  name: editingRuntime.name,
                  icon: editingRuntime.icon,
                  category: editingRuntime.category,
                  description: editingRuntime.description,
                  command: editingRuntime.command.join(' '),
                  sandboxMode: editingRuntime.sandboxMode,
                  sandboxImage: editingRuntime.sandboxImage ?? '',
                  permissionMode: editingRuntime.permissionMode,
                  env: formatEnvLines(editingRuntime.env),
                  secretEnv: '',
                  enabled: editingRuntime.enabled,
                }
              : {
                  icon: '🤖',
                  category: '编程',
                  sandboxMode: 'DOCKER',
                  permissionMode: 'WORKSPACE_WRITE',
                  enabled: false,
                }
          }
          onFinish={async (values) => {
            try {
              await saveExternalRuntime(values);
              message.success(editingRuntime ? '运行底座已更新' : '运行底座已创建');
              setExternalModalOpen(false);
              setEditingRuntime(null);
              return true;
            } catch (e) {
              message.error(e instanceof Error ? e.message : '保存失败');
              return false;
            }
          }}
        >
          <ProFormText
            name="runtimeKey"
            label="底座 Key"
            disabled={Boolean(editingRuntime)}
            placeholder="例如 claude-code / codex / pi，小写字母、数字与连字符"
            rules={[{ required: true, message: '请输入连接器 Key' }]}
          />
          <ProFormText name="name" label="名称" rules={[{ required: true, message: '请输入名称' }]} />
          <ProFormText name="icon" label="图标（emoji 或图片 URL）" />
          <ProFormText name="category" label="分类" />
          <ProFormText name="description" label="简介" />
          <ProFormTextArea
            name="command"
            label="Docker 容器内启动命令（ACP stdio，空格分隔）"
            fieldProps={{ rows: 2 }}
            placeholder="npx -y @zed-industries/claude-code-acp"
            rules={[{ required: true, message: '请输入启动命令' }]}
          />
          <ProFormSelect
            name="sandboxMode"
            label="沙箱模式"
            options={EXTERNAL_SANDBOX_OPTIONS}
            rules={[{ required: true, message: '请选择沙箱模式' }]}
          />
          <ProFormText
            name="sandboxImage"
            label="Docker 沙箱镜像"
            placeholder="包含对应 Agent CLI 的镜像，例如 node:22-bookworm-slim 或国内镜像地址"
          />
          <ProFormSelect
            name="permissionMode"
            label="权限档（自动答复 ACP 权限请求，沙箱兜底）"
            options={EXTERNAL_PERMISSION_OPTIONS}
            rules={[{ required: true, message: '请选择权限档' }]}
          />
          <ProFormTextArea
            name="env"
            label="环境变量（每行 KEY=VALUE，非密钥）"
            fieldProps={{ rows: 2 }}
            placeholder="例如 LANG=C.UTF-8"
          />
          <ProFormTextArea
            name="secretEnv"
            label="密钥环境变量（每行 KEY=VALUE，只写不回显；留空保持已配置密钥）"
            fieldProps={{ rows: 2 }}
            placeholder={
              editingRuntime && editingRuntime.secretKeys.length > 0
                ? `已配置：${editingRuntime.secretKeys.join('、')}`
                : '例如 ANTHROPIC_API_KEY=...'
            }
          />
          <ProFormSwitch name="enabled" label="启用（启用后可在新建 Agent 时选择该运行底座）" />
        </ModalForm>

        <Drawer
          open={runDetailOpen}
          title={`运行详情：Run #${runDetailId ?? ''}`}
          width={820}
          onClose={() => setRunDetailOpen(false)}
        >
          {runDetailLoading ? (
            <Flex justify="center" style={{ padding: 32 }}>
              <Spin />
            </Flex>
          ) : runTrace ? (
            <Flex vertical gap={16}>
              <Descriptions column={2} size="small" bordered>
                <Descriptions.Item label="状态">
                  <Tag color={runTrace.run.status === 'COMPLETED' ? 'green' : runTrace.run.status === 'FAILED' ? 'red' : 'blue'}>
                    {runTrace.run.status}
                  </Tag>
                </Descriptions.Item>
                <Descriptions.Item label="会话">#{runTrace.run.sessionId}</Descriptions.Item>
                <Descriptions.Item label="Prompt tokens">{runTrace.run.promptTokens ?? '—'}</Descriptions.Item>
                <Descriptions.Item label="Completion tokens">{runTrace.run.completionTokens ?? '—'}</Descriptions.Item>
                <Descriptions.Item label="开始时间">{formatTime(runTrace.run.startedAt)}</Descriptions.Item>
                <Descriptions.Item label="结束时间">{formatTime(runTrace.run.finishedAt)}</Descriptions.Item>
                <Descriptions.Item label="Trace ID" span={2}>
                  <Typography.Text code style={{ fontSize: 12 }}>
                    {runTrace.traceId}
                  </Typography.Text>
                </Descriptions.Item>
                {runTrace.run.errorMessage && (
                  <Descriptions.Item label="错误" span={2}>
                    <Typography.Text type="danger">{runTrace.run.errorMessage}</Typography.Text>
                  </Descriptions.Item>
                )}
              </Descriptions>
              <Tabs
                items={[
                  {
                    key: 'steps',
                    label: `步骤 (${runTrace.steps.length})`,
                    children:
                      runTrace.steps.length === 0 ? (
                        <Empty description="暂无步骤明细（可能被采样或为历史数据）" />
                      ) : (
                        <Flex vertical gap={16}>
                          <div className="plugento-waterfall">
                            {runTrace.steps.map((step) => {
                              const startMs = step.startedAt ? new Date(step.startedAt).getTime() : NaN;
                              const offset = waterfall && Number.isFinite(startMs)
                                ? Math.max(0, Math.min(waterfall.total, startMs - waterfall.start))
                                : 0;
                              const leftPct = waterfall ? Math.min(98, (offset / waterfall.total) * 100) : 0;
                              const durationMs = diffMs(step.startedAt, step.finishedAt);
                              const rawWidth = waterfall ? (durationMs / waterfall.total) * 100 : 2;
                              const widthPct = Math.max(2, Math.min(rawWidth, 100 - leftPct));
                              const color = step.status === 'SUCCESS' ? '#2563eb' : step.status === 'FAILED' ? '#dc2626' : '#d97706';
                              return (
                                <div key={step.id} className="plugento-waterfall-row">
                                  <div className="plugento-waterfall-label">
                                    #{step.seq} {step.type}
                                    {step.toolName ? ` · ${step.toolName}` : ''}
                                  </div>
                                  <div className="plugento-waterfall-track">
                                    <div
                                      className="plugento-waterfall-bar"
                                      style={{ left: `${leftPct}%`, width: `${widthPct}%`, background: color }}
                                    />
                                  </div>
                                  <div className="plugento-waterfall-ms">{durationMs} ms</div>
                                </div>
                              );
                            })}
                          </div>
                          <Timeline
                            items={runTrace.steps.map((step) => ({
                              color: step.status === 'SUCCESS' ? 'green' : step.status === 'FAILED' ? 'red' : 'blue',
                              children: (
                                <Flex vertical gap={4}>
                                  <Space wrap>
                                    <Typography.Text strong>
                                      #{step.seq} {step.type}
                                    </Typography.Text>
                                    {step.toolName && <Typography.Text code>{step.toolName}</Typography.Text>}
                                    <Tag color={step.status === 'SUCCESS' ? 'green' : step.status === 'FAILED' ? 'red' : 'default'}>
                                      {step.status}
                                    </Tag>
                                    <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                                      {formatTime(step.startedAt)} → {formatTime(step.finishedAt)}
                                    </Typography.Text>
                                  </Space>
                                  {step.errorMessage && <Typography.Text type="danger">{step.errorMessage}</Typography.Text>}
                                  {step.requestJson && (
                                    <pre className="plugento-log-view" style={{ maxHeight: 160 }}>{prettyJson(step.requestJson)}</pre>
                                  )}
                                  {step.responseJson && (
                                    <pre className="plugento-log-view" style={{ maxHeight: 160 }}>{prettyJson(step.responseJson)}</pre>
                                  )}
                                </Flex>
                              ),
                            }))}
                          />
                        </Flex>
                      ),
                  },
                  {
                    key: 'events',
                    label: `事件 (${runTrace.events.length})`,
                    children:
                      runTrace.events.length === 0 ? (
                        <Empty description="暂无追踪事件" />
                      ) : (
                        <Timeline
                          items={runTrace.events.map((event) => ({
                            color: event.status === 'FAILED' ? 'red' : event.status === 'COMPLETED' ? 'green' : 'blue',
                            children: (
                              <Flex vertical gap={4}>
                                <Space wrap>
                                  <Tag color="blue">{event.type}</Tag>
                                  {event.status && <Tag>{event.status}</Tag>}
                                  {event.name && <Typography.Text strong>{event.name}</Typography.Text>}
                                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                                    {formatTime(event.createdAt)}
                                  </Typography.Text>
                                </Space>
                                {event.payloadJson && (
                                  <pre className="plugento-log-view" style={{ maxHeight: 140 }}>
                                    {prettyJson(event.payloadJson)}
                                  </pre>
                                )}
                              </Flex>
                            ),
                          }))}
                        />
                      ),
                  },
                  {
                    key: 'audit',
                    label: `审计日志 (${runTrace.auditLogs.length})`,
                    children:
                      runTrace.auditLogs.length === 0 ? (
                        <Empty description="暂无关联操作日志" />
                      ) : (
                        <List
                          dataSource={runTrace.auditLogs}
                          renderItem={(log) => (
                            <List.Item
                              actions={[
                                <Button
                                  key="audit-detail"
                                  size="small"
                                  type="link"
                                  onClick={() => {
                                    setRunDetailOpen(false);
                                    setAuditDetail(log);
                                  }}
                                >
                                  操作详情
                                </Button>,
                              ]}
                            >
                              <List.Item.Meta
                                title={
                                  <Space wrap>
                                    <Tag color={log.success ? 'green' : 'red'}>{log.success ? '成功' : '失败'}</Tag>
                                    <Typography.Text>{log.description}</Typography.Text>
                                    <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                                      {formatTime(log.createdAt)}
                                    </Typography.Text>
                                  </Space>
                                }
                                description={
                                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                                    {log.action} · {log.httpMethod} {log.path} · {log.actorDisplayName || log.actorUsername || '—'}
                                  </Typography.Text>
                                }
                              />
                            </List.Item>
                          )}
                        />
                      ),
                  },
                ]}
              />
            </Flex>
          ) : (
            <Empty description="暂无运行追踪数据" />
          )}
        </Drawer>

        <Drawer
          open={auditDetail != null}
          title={`操作详情：${auditDetail?.description ?? ''}`}
          width={720}
          onClose={() => setAuditDetail(null)}
        >
          {auditDetail && (
            <Flex vertical gap={16}>
              <Descriptions column={2} size="small" bordered>
                <Descriptions.Item label="操作人">
                  {auditDetail.actorDisplayName || auditDetail.actorUsername || '—'}
                </Descriptions.Item>
                <Descriptions.Item label="角色">{auditDetail.actorRole ?? '—'}</Descriptions.Item>
                <Descriptions.Item label="动作">
                  <Space direction="vertical" size={2}>
                    <Typography.Text>{auditDetail.description}</Typography.Text>
                    <Tag style={{ width: 'fit-content' }}>{auditDetail.action}</Tag>
                  </Space>
                </Descriptions.Item>
                <Descriptions.Item label="结果">
                  <Tag color={auditDetail.success ? 'green' : 'red'}>
                    {auditDetail.success ? '成功' : '失败'}
                    {auditDetail.statusCode ? ` ${auditDetail.statusCode}` : ''}
                  </Tag>
                </Descriptions.Item>
                <Descriptions.Item label="目标">
                  {auditDetail.targetType ? `${auditDetail.targetType}${auditDetail.targetId ? ` #${auditDetail.targetId}` : ''}` : '—'}
                </Descriptions.Item>
                <Descriptions.Item label="请求">
                  {auditDetail.httpMethod} {auditDetail.path}
                </Descriptions.Item>
                <Descriptions.Item label="IP">{auditDetail.ip ?? '—'}</Descriptions.Item>
                <Descriptions.Item label="时间">{formatTime(auditDetail.createdAt)}</Descriptions.Item>
                {auditDetail.errorMessage && (
                  <Descriptions.Item label="错误" span={2}>
                    <Typography.Text type="danger">{auditDetail.errorMessage}</Typography.Text>
                  </Descriptions.Item>
                )}
                {auditDetail.userAgent && (
                  <Descriptions.Item label="User-Agent" span={2}>
                    <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                      {auditDetail.userAgent}
                    </Typography.Text>
                  </Descriptions.Item>
                )}
              </Descriptions>
              <div>
                <Typography.Title level={5}>请求参数（已脱敏）</Typography.Title>
                {auditDetail.requestJson ? (
                  <pre className="plugento-log-view">{prettyJson(auditDetail.requestJson)}</pre>
                ) : (
                  <Typography.Text type="secondary">无请求参数</Typography.Text>
                )}
              </div>
              <div>
                <Typography.Title level={5}>变更前后差异</Typography.Title>
                {auditDetail.changesJson ? (
                  <pre className="plugento-log-view">{prettyJson(auditDetail.changesJson)}</pre>
                ) : (
                  <Typography.Text type="secondary">该操作未记录字段级变更</Typography.Text>
                )}
              </div>
              {auditDetail.targetType === 'run' && auditDetail.targetId && /^\d+$/.test(auditDetail.targetId) && (
                <Flex justify="flex-end">
                  <Button
                    type="primary"
                    onClick={() => {
                      const runId = Number(auditDetail.targetId);
                      setAuditDetail(null);
                      void openRunDetailById(runId);
                    }}
                  >
                    查看运行追踪
                  </Button>
                </Flex>
              )}
            </Flex>
          )}
        </Drawer>
          </div>
        </Layout.Content>
      </Layout>
    </Layout>
  );
}
