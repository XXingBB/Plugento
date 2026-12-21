import { useEffect, useMemo, useState } from 'react';
import { apiRequest } from '@plugento/core';
import {
  Alert,
  App as AntApp,
  Badge,
  Button,
  Card,
  Col,
  EditOutlined,
  Empty,
  Flex,
  Form,
  Input,
  InputNumber,
  Modal,
  PagedTable,
  PlusOutlined,
  Popconfirm,
  Row,
  Select,
  Space,
  Spin,
  Switch,
  Tag,
  Typography,
  type ProColumns,
} from '@plugento/ui';

type McpToolView = {
  name: string;
  description: string;
  readOnly?: boolean;
  destructive?: boolean;
};

type McpServerView = {
  id: number;
  ref: string;
  name: string;
  transport: 'http' | 'stdio';
  url: string;
  headers: Record<string, string>;
  secretHeaderKeys: string[];
  command: string[];
  cwd: string;
  env: Record<string, string>;
  secretEnvKeys: string[];
  timeoutSeconds: number;
  enabled: boolean;
  tools: McpToolView[];
  toolCount: number;
  toolsFetchedAt: string | null;
  lastError: string;
  lastCheckedAt: string | null;
  createdAt: string;
  updatedAt: string;
};

type McpCallLog = {
  id: string;
  ts: string;
  workspaceId: number;
  runId: string;
  sessionId: string;
  toolCallId: string;
  serverRef: string;
  serverName: string;
  toolName: string;
  status: string;
  durationMs: number;
  errorMessage: string;
  requestSummary: string;
  responseSummary: string;
  artifacts: string[];
};

type PageData<T> = { items: T[]; total: number; page: number; size: number };

type ServerFormValues = {
  ref: string;
  name: string;
  transport: 'http' | 'stdio';
  url?: string;
  headers?: string;
  secretHeaders?: string;
  command?: string;
  cwd?: string;
  env?: string;
  secretEnv?: string;
  timeoutSeconds?: number;
  enabled?: boolean;
};

function parseJsonObject(raw: string | undefined, label: string): Record<string, string> | undefined {
  const text = (raw ?? '').trim();
  if (!text) return undefined;
  try {
    const parsed = JSON.parse(text);
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      throw new Error('必须是 JSON 对象');
    }
    const out: Record<string, string> = {};
    for (const [key, value] of Object.entries(parsed)) {
      out[key] = String(value);
    }
    return out;
  } catch (e) {
    throw new Error(`${label} 不是合法的 JSON 对象：${e instanceof Error ? e.message : '解析失败'}`);
  }
}

function formatTime(value?: string | null): string {
  if (!value) return '—';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString('zh-CN', { hour12: false });
}

/** 管理端「MCP 网关」基础管理页：MCP Server 登记与工具刷新、最近调用日志。 */
export function McpGatewayPanel({ token, reloadKey }: { token: string | null; reloadKey: number }) {
  const { message } = AntApp.useApp();
  const [form] = Form.useForm<ServerFormValues>();
  const [servers, setServers] = useState<McpServerView[] | null>(null);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<McpServerView | null>(null);
  const [saving, setSaving] = useState(false);
  const [refreshingRef, setRefreshingRef] = useState<string | null>(null);
  const [transport, setTransport] = useState<'http' | 'stdio'>('stdio');
  const reloadParams = useMemo(() => ({ reload: reloadKey }), [reloadKey]);

  function loadServers() {
    if (!token) return;
    apiRequest<{ items: McpServerView[]; total: number }>('/api/v1/admin/mcp-gateway/servers', token)
      .then((data) => setServers(data.items))
      .catch((e) => {
        setServers([]);
        message.error(e instanceof Error ? e.message : '加载 MCP Server 失败');
      });
  }

  useEffect(() => {
    loadServers();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token, reloadKey]);

  function openCreate() {
    setEditing(null);
    setTransport('stdio');
    form.resetFields();
    form.setFieldsValue({ transport: 'stdio', timeoutSeconds: 60, enabled: true, cwd: '' });
    setModalOpen(true);
  }

  function openEdit(server: McpServerView) {
    setEditing(server);
    setTransport(server.transport);
    form.resetFields();
    form.setFieldsValue({
      ref: server.ref,
      name: server.name,
      transport: server.transport,
      url: server.url,
      headers: JSON.stringify(server.headers ?? {}, null, 2),
      command: (server.command ?? []).join('\n'),
      cwd: server.cwd,
      env: JSON.stringify(server.env ?? {}, null, 2),
      timeoutSeconds: server.timeoutSeconds,
      enabled: server.enabled,
      secretHeaders: '',
      secretEnv: '',
    });
    setModalOpen(true);
  }

  async function saveServer() {
    if (!token) return;
    let values: ServerFormValues;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    setSaving(true);
    try {
      const payload: Record<string, unknown> = {
        ref: values.ref.trim(),
        name: values.name.trim(),
        transport: values.transport,
        timeoutSeconds: Number(values.timeoutSeconds ?? 60),
        enabled: values.enabled !== false,
      };
      if (values.transport === 'http') {
        payload.url = (values.url ?? '').trim();
        payload.headers = parseJsonObject(values.headers, '请求头') ?? {};
        const secretHeaders = parseJsonObject(values.secretHeaders, '密钥请求头');
        if (secretHeaders !== undefined) payload.secretHeaders = secretHeaders;
      } else {
        payload.command = (values.command ?? '')
          .split(/\r?\n/)
          .map((line) => line.trim())
          .filter(Boolean);
        payload.cwd = (values.cwd ?? '').trim();
        payload.env = parseJsonObject(values.env, '环境变量') ?? {};
        const secretEnv = parseJsonObject(values.secretEnv, '密钥环境变量');
        if (secretEnv !== undefined) payload.secretEnv = secretEnv;
      }
      if (editing) {
        await apiRequest(`/api/v1/admin/mcp-gateway/servers/${editing.ref}`, token, {
          method: 'PATCH',
          body: JSON.stringify(payload),
        });
        message.success('MCP Server 已更新');
      } else {
        await apiRequest('/api/v1/admin/mcp-gateway/servers', token, {
          method: 'POST',
          body: JSON.stringify(payload),
        });
        message.success('MCP Server 已登记');
      }
      setModalOpen(false);
      setEditing(null);
      loadServers();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '保存失败');
    } finally {
      setSaving(false);
    }
  }

  async function refreshTools(server: McpServerView) {
    if (!token) return;
    setRefreshingRef(server.ref);
    try {
      await apiRequest(`/api/v1/admin/mcp-gateway/servers/${server.ref}/refresh`, token, { method: 'POST' });
      message.success(`已刷新「${server.name}」的工具清单`);
      loadServers();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '刷新工具失败');
      loadServers();
    } finally {
      setRefreshingRef(null);
    }
  }

  async function deleteServer(server: McpServerView) {
    if (!token) return;
    try {
      await apiRequest(`/api/v1/admin/mcp-gateway/servers/${server.ref}`, token, { method: 'DELETE' });
      message.success('MCP Server 已删除');
      loadServers();
    } catch (e) {
      message.error(e instanceof Error ? e.message : '删除失败');
    }
  }

  const callColumns: ProColumns<McpCallLog>[] = [
    { title: '时间', dataIndex: 'ts', width: 170, render: (_, record) => formatTime(record.ts) },
    {
      title: 'MCP Server',
      dataIndex: 'serverRef',
      width: 160,
      render: (_, record) => (
        <Space size={4}>
          <Typography.Text strong>{record.serverName || record.serverRef}</Typography.Text>
          <Tag>{record.serverRef}</Tag>
        </Space>
      ),
    },
    {
      title: '工具',
      dataIndex: 'toolName',
      width: 180,
      render: (_, record) => <Typography.Text code>{record.toolName}</Typography.Text>,
    },
    {
      title: '状态',
      dataIndex: 'status',
      width: 100,
      render: (_, record) => (
        <Badge status={record.status === 'SUCCESS' ? 'success' : 'error'} text={record.status === 'SUCCESS' ? '成功' : '失败'} />
      ),
    },
    { title: '耗时', dataIndex: 'durationMs', width: 90, align: 'right', render: (_, record) => `${record.durationMs} ms` },
    {
      title: '错误信息',
      dataIndex: 'errorMessage',
      ellipsis: true,
      render: (_, record) => record.errorMessage || '—',
    },
  ];

  return (
    <Flex vertical gap={24}>
      <section>
        <div className="plugento-section-head">
          <div className="plugento-section-heading">
            <span className="plugento-section-title">
              MCP Server <span className="plugento-count-pill">{servers?.length ?? 0}</span>
            </span>
            <span className="plugento-section-hint">
              登记远程 HTTP 或网关托管 stdio 的 MCP Server；凭据加密保管，工具调用统一经网关代理
            </span>
          </div>
          <div className="plugento-section-extra">
            <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
              登记 MCP Server
            </Button>
          </div>
        </div>
        {servers === null ? (
          <Flex justify="center" style={{ padding: 40 }}>
            <Spin />
          </Flex>
        ) : servers.length === 0 ? (
          <Card className="plugento-empty-card">
            <Empty description="还没有登记 MCP Server，点击右上角「登记 MCP Server」开始" />
          </Card>
        ) : (
          <Row gutter={[16, 16]} align="stretch">
            {servers.map((server) => (
              <Col key={server.ref} xs={24} lg={12} xl={8}>
                <Card
                  size="small"
                  className="plugento-market-card"
                  title={
                    <Space size={8} className="plugento-market-title">
                      <span className="plugento-market-name" title={server.name}>
                        {server.name}
                      </span>
                      <Tag>{server.transport}</Tag>
                    </Space>
                  }
                  extra={<Badge status={server.enabled ? 'success' : 'default'} text={server.enabled ? '已启用' : '已停用'} />}
                >
                  <div className="plugento-market-body">
                    <div className="plugento-market-desc" title={server.transport === 'http' ? server.url : server.command.join(' ')}>
                      {server.transport === 'http' ? server.url : server.command.join(' ')}
                    </div>
                    <div className="plugento-market-meta">
                      <span className="plugento-market-label">serverRef</span>
                      <Typography.Text code>{server.ref}</Typography.Text>
                      <span className="plugento-market-label">超时</span>
                      <span>{server.timeoutSeconds}s</span>
                    </div>
                    <div className="plugento-market-meta">
                      <span className="plugento-market-label">工具</span>
                      {server.toolCount > 0 ? (
                        <Space wrap size={4}>
                          {server.tools.map((tool) => (
                            <Tag key={tool.name} color={tool.readOnly ? 'blue' : tool.destructive ? 'gold' : 'default'}>
                              {tool.name}
                            </Tag>
                          ))}
                        </Space>
                      ) : (
                        <span className="plugento-muted">尚未拉取工具清单</span>
                      )}
                    </div>
                    {(server.secretEnvKeys.length > 0 || server.secretHeaderKeys.length > 0) && (
                      <div className="plugento-market-meta">
                        <span className="plugento-market-label">密钥</span>
                        {[...server.secretHeaderKeys, ...server.secretEnvKeys].map((key) => (
                          <Tag key={key} color="purple">
                            {key}
                          </Tag>
                        ))}
                      </div>
                    )}
                    {server.lastError && (
                      <Typography.Text type="danger" style={{ fontSize: 12 }} ellipsis={{ tooltip: server.lastError }}>
                        最近错误：{server.lastError}
                      </Typography.Text>
                    )}
                    <div className="plugento-market-footer">
                      <Button
                        size="small"
                        loading={refreshingRef === server.ref}
                        onClick={() => void refreshTools(server)}
                      >
                        刷新工具
                      </Button>
                      <Space size={4}>
                        <Button size="small" icon={<EditOutlined />} onClick={() => openEdit(server)}>
                          编辑
                        </Button>
                        <Popconfirm title="确认删除这个 MCP Server？" onConfirm={() => void deleteServer(server)}>
                          <Button size="small" danger type="link">
                            删除
                          </Button>
                        </Popconfirm>
                      </Space>
                    </div>
                  </div>
                </Card>
              </Col>
            ))}
          </Row>
        )}
      </section>

      <section>
        <div className="plugento-section-head">
          <div className="plugento-section-heading">
            <span className="plugento-section-title">工具调用日志</span>
            <span className="plugento-section-hint">记录最近经网关代理的 tools/call 元数据、耗时与错误</span>
          </div>
        </div>
        <div className="plugento-list-panel" style={{ padding: 0 }}>
          <PagedTable<McpCallLog>
            rowKey="id"
            columns={callColumns}
            search={false}
            options={false}
            params={reloadParams}
            request={async (params) => {
              if (!token) return { data: [], total: 0, success: false };
              try {
                const page = params.current ?? 1;
                const size = params.pageSize ?? 10;
                const data = await apiRequest<PageData<McpCallLog>>(
                  `/api/v1/admin/mcp-gateway/calls?page=${page}&size=${size}`,
                  token,
                );
                return { data: data.items, total: data.total, success: true };
              } catch (e) {
                message.error(e instanceof Error ? e.message : '加载调用日志失败');
                return { data: [], total: 0, success: false };
              }
            }}
            scroll={{ x: 860 }}
          />
        </div>
      </section>

      <Modal
        open={modalOpen}
        title={editing ? `编辑 MCP Server：${editing.ref}` : '登记 MCP Server'}
        width={640}
        okText={editing ? '保存修改' : '登记'}
        cancelText="取消"
        confirmLoading={saving}
        onOk={() => void saveServer()}
        onCancel={() => {
          if (!saving) {
            setModalOpen(false);
            setEditing(null);
          }
        }}
        destroyOnHidden
      >
        <Form<ServerFormValues>
          form={form}
          layout="vertical"
          onValuesChange={(changed) => {
            if ('transport' in changed && changed.transport) setTransport(changed.transport);
          }}
        >
          <Flex gap={16} wrap>
            <Form.Item
              name="ref"
              label="serverRef"
              style={{ flex: 1, minWidth: 180 }}
              rules={[
                { required: true, message: '请输入 serverRef' },
                { pattern: /^[a-z0-9][a-z0-9-]*$/, message: '仅支持小写字母、数字和连字符' },
              ]}
            >
              <Input placeholder="例如 excel-mcp" disabled={Boolean(editing)} />
            </Form.Item>
            <Form.Item
              name="name"
              label="名称"
              style={{ flex: 1, minWidth: 180 }}
              rules={[{ required: true, message: '请输入名称' }]}
            >
              <Input placeholder="例如 Excel 表格" />
            </Form.Item>
          </Flex>
          <Flex gap={16} wrap>
            <Form.Item name="transport" label="传输方式" style={{ flex: 1, minWidth: 160 }} rules={[{ required: true }]}>
              <Select
                options={[
                  { value: 'stdio', label: 'stdio（网关托管子进程）' },
                  { value: 'http', label: 'HTTP（远程 Streamable HTTP）' },
                ]}
              />
            </Form.Item>
            <Form.Item name="timeoutSeconds" label="超时（秒）" style={{ width: 140 }}>
              <InputNumber min={1} max={3600} style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item name="enabled" label="启用" valuePropName="checked">
              <Switch />
            </Form.Item>
          </Flex>
          {transport === 'http' ? (
            <>
              <Form.Item name="url" label="MCP 端点 URL" rules={[{ required: true, message: '请输入 http(s) URL' }]}>
                <Input placeholder="https://example.com/mcp" />
              </Form.Item>
              <Form.Item name="headers" label="请求头（JSON 对象）">
                <Input.TextArea rows={2} placeholder='{"X-Tenant": "demo"}' />
              </Form.Item>
              <Form.Item
                name="secretHeaders"
                label="密钥请求头（JSON 对象，只写不回显）"
                extra={editing && editing.secretHeaderKeys.length > 0 ? `已配置：${editing.secretHeaderKeys.join('、')}；留空保持原值` : '加密保存，接口不回显明文'}
              >
                <Input.TextArea rows={2} placeholder='{"Authorization": "Bearer ..."}' autoComplete="off" />
              </Form.Item>
            </>
          ) : (
            <>
              <Form.Item
                name="command"
                label="启动命令（每行一个参数）"
                rules={[{ required: true, message: '请输入启动命令' }]}
              >
                <Input.TextArea rows={3} placeholder={'python\nserver.py'} />
              </Form.Item>
              <Form.Item name="cwd" label="工作目录" extra="留空使用网关数据目录；相对路径相对网关数据目录解析">
                <Input placeholder="例如 plugins/excel" />
              </Form.Item>
              <Form.Item name="env" label="环境变量（JSON 对象）">
                <Input.TextArea rows={2} placeholder='{"KEY": "value"}' />
              </Form.Item>
              <Form.Item
                name="secretEnv"
                label="密钥环境变量（JSON 对象，只写不回显）"
                extra={editing && editing.secretEnvKeys.length > 0 ? `已配置：${editing.secretEnvKeys.join('、')}；留空保持原值` : '加密保存，注入子进程环境，不落日志'}
              >
                <Input.TextArea rows={2} placeholder='{"API_TOKEN": "..."}' autoComplete="off" />
              </Form.Item>
            </>
          )}
        </Form>
      </Modal>
    </Flex>
  );
}
