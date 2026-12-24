import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Button, Card, Checkbox, Col, ConfigProvider, Empty, Flex, Form, Input, InputNumber, Layout,
  Modal, Popconfirm, Progress, Row, Segmented, Space, Statistic, Switch, Tag, Typography, message,
} from 'antd';
import {
  CopyOutlined, DeleteOutlined, EditOutlined, LinkOutlined, PlusOutlined, ReloadOutlined,
  SearchOutlined, TeamOutlined,
} from '@ant-design/icons';

import { useTheme } from '@/hooks/useTheme';
import { usePageTitle } from '@/hooks/usePageTitle';
import AppSidebar from '@/layouts/AppSidebar';
import { ClipboardManager, HttpUtil, RandomUtil } from '@/utils';
import { setMessageInstance } from '@/utils/messageBus';

const API = '/reseller/admin/api';
const JSON_HEADERS = { headers: { 'Content-Type': 'application/json' } } as const;
const GB = 1024 ** 3;
const DAY = 86400000;
const REFRESH_MS = 20_000;
const QUOTA_PRESETS = [10, 50, 100, 500];
const DAY_PRESETS = [30, 60, 90, 180];

interface Reseller {
  id: number;
  username: string;
  enable: boolean;
  quotaBytes: number;
  usedBytes: number;
  expiryMs: number;
  allowedInbounds: number[] | null;
  clients: number;
  activeClients: number;
  onlineClients: number;
  allocatedBytes: number;
  password: string;
}

interface Share {
  username: string;
  password: string;
}

interface Inbound {
  id: number;
  remark: string;
  port: number;
  protocol?: string;
}

interface Values {
  username: string;
  password: string;
  quota: number | null;
  days: number | null;
  enable: boolean;
  resetUsage: boolean;
  allowedInbounds: number[];
}

type State = 'active' | 'disabled' | 'expired' | 'usedUp';
type Filter = 'all' | 'active' | 'inactive';

const EMPTY: Values = {
  username: '', password: '', quota: 0, days: 0, enable: true, resetUsage: false, allowedInbounds: [],
};

function stateOf(row: Reseller, now: number): State {
  if (!row.enable) return 'disabled';
  if (row.expiryMs > 0 && now >= row.expiryMs) return 'expired';
  if (row.quotaBytes > 0 && row.usedBytes >= row.quotaBytes) return 'usedUp';
  return 'active';
}

const size = (bytes: number) => `${(bytes / GB).toFixed(bytes >= 100 * GB ? 0 : 2)} GB`;

export default function ResellerPage() {
  const { isDark, isUltra, antdThemeConfig } = useTheme();
  const { i18n } = useTranslation();
  const fa = i18n.language === 'fa-IR';
  const tr = (persian: string, english: string) => (fa ? persian : english);
  usePageTitle();

  const [messageApi, messageContext] = message.useMessage();
  useEffect(() => setMessageInstance(messageApi), [messageApi]);

  const [form] = Form.useForm<Values>();
  const [resellers, setResellers] = useState<Reseller[]>([]);
  const [inbounds, setInbounds] = useState<Inbound[]>([]);
  const [loadedAt, setLoadedAt] = useState(0);
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState<Reseller | null>(null);
  const [saving, setSaving] = useState(false);
  const [share, setShare] = useState<Share | null>(null);
  const [search, setSearch] = useState('');
  const [filter, setFilter] = useState<Filter>('all');

  const load = useCallback(async () => {
    const msg = await HttpUtil.get<{ resellers: Reseller[]; inbounds: Inbound[] }>(`${API}/list`, undefined, { silent: true });
    if (msg.success && msg.obj) {
      setResellers(msg.obj.resellers || []);
      setInbounds(msg.obj.inbounds || []);
      setLoadedAt(Date.now());
    }
  }, []);

  useEffect(() => {
    load();
    const timer = window.setInterval(load, REFRESH_MS);
    return () => window.clearInterval(timer);
  }, [load]);

  const panelLink = new URL(`${window.X_UI_BASE_PATH || '/'}reseller/`, window.location.origin).href;

  const shareRows = (details: Share): [string, string][] => [
    [tr('لینک پنل', 'Panel link'), panelLink],
    [tr('نام کاربری', 'Username'), details.username],
    [tr('رمز عبور', 'Password'), details.password],
  ];

  const copy = async (text: string) => {
    if (await ClipboardManager.copyText(text)) messageApi.success(tr('کپی شد', 'Copied'));
  };

  const copyAll = (details: Share) => copy(
    shareRows(details).filter(([, value]) => value).map(([title, value]) => `${title}: ${value}`).join('\n'),
  );

  const create = () => {
    setEditing(null);
    form.setFieldsValue(EMPTY);
    setOpen(true);
  };

  const edit = (row: Reseller) => {
    setEditing(row);
    form.setFieldsValue({
      username: row.username, password: '', quota: row.quotaBytes / GB, days: null,
      enable: row.enable, resetUsage: false, allowedInbounds: row.allowedInbounds || [],
    });
    setOpen(true);
  };

  const save = (id: number | null, body: object) =>
    HttpUtil.post(id === null ? `${API}/add` : `${API}/update/${id}`, body, JSON_HEADERS);

  const submit = async (values: Values) => {
    let expiryMs = editing ? editing.expiryMs : 0;
    if (values.days !== null && values.days !== undefined) {
      expiryMs = values.days > 0 ? Date.now() + values.days * DAY : 0;
    }
    const username = values.username.trim();
    setSaving(true);
    const msg = await save(editing ? editing.id : null, {
      username,
      password: values.password || '',
      enable: values.enable,
      resetUsage: values.resetUsage,
      quotaBytes: Math.round((values.quota || 0) * GB),
      expiryMs: Math.round(expiryMs),
      allowedInbounds: values.allowedInbounds,
    });
    setSaving(false);
    if (!msg.success) return;
    messageApi.success(tr('ذخیره شد', 'Saved'));
    setOpen(false);
    // The password is only known now, so this is the moment to hand it over.
    if (!editing || values.password) setShare({ username, password: values.password });
    load();
  };

  const toggle = async (row: Reseller, enable: boolean) => {
    const msg = await save(row.id, {
      username: row.username,
      password: '',
      enable,
      resetUsage: false,
      quotaBytes: row.quotaBytes,
      expiryMs: row.expiryMs,
      allowedInbounds: row.allowedInbounds || [],
    });
    if (msg.success) load();
  };

  const remove = async (row: Reseller) => {
    const msg = await HttpUtil.post(`${API}/del/${row.id}`);
    if (msg.success) load();
  };

  const badge: Record<State, [string, string]> = {
    active: ['green', tr('فعال', 'Active')],
    disabled: ['default', tr('غیرفعال', 'Disabled')],
    expired: ['orange', tr('منقضی', 'Expired')],
    usedUp: ['red', tr('حجم تمام شده', 'Used up')],
  };

  const expiryText = (row: Reseller) => {
    if (!row.expiryMs) return tr('بدون انقضا', 'No expiry');
    const date = new Date(row.expiryMs).toLocaleDateString(tr('fa-IR', 'en-GB'));
    const days = Math.ceil((row.expiryMs - loadedAt) / DAY);
    return days > 0 ? `${date} (${days} ${tr('روز', 'days')})` : date;
  };

  const inboundName = (id: number) => {
    const found = inbounds.find((i) => i.id === id);
    return found ? `${found.remark || 'inbound'} : ${found.port}` : `#${id}`;
  };

  const word = search.trim().toLowerCase();
  const shown = resellers.filter((row) => {
    if (word && !row.username.toLowerCase().includes(word)) return false;
    if (filter === 'all') return true;
    return (stateOf(row, loadedAt) === 'active') === (filter === 'active');
  });

  const sum = (pick: (row: Reseller) => number) => resellers.reduce((total, row) => total + pick(row), 0);
  const totals: [string, string][] = [
    [tr('نماینده‌ها (فعال / کل)', 'Resellers (active / all)'), `${resellers.filter((r) => stateOf(r, loadedAt) === 'active').length} / ${resellers.length}`],
    [tr('کاربرها (آنلاین / کل)', 'Clients (online / all)'), `${sum((r) => r.onlineClients)} / ${sum((r) => r.clients)}`],
    [tr('حجم فروخته شده', 'Quota handed out'), size(sum((r) => r.quotaBytes))],
    [tr('مصرف کل', 'Total used'), size(sum((r) => r.usedBytes))],
  ];

  const classes = ['groups-page', isDark ? 'is-dark' : '', isUltra ? 'is-ultra' : ''].filter(Boolean).join(' ');

  return (
    <ConfigProvider theme={antdThemeConfig}>
      {messageContext}
      <Layout className={classes}>
        <AppSidebar />
        <Layout className="content-shell">
          <Layout.Content id="content-layout" className="content-area">
            <Space orientation="vertical" size="middle" style={{ width: '100%' }}>
              <Card>
                <Row gutter={[16, 16]}>
                  {totals.map(([title, value]) => (
                    <Col xs={12} lg={6} key={title}>
                      <Statistic title={title} value={value} styles={{ content: { direction: 'ltr', textAlign: fa ? 'right' : 'left' } }} />
                    </Col>
                  ))}
                </Row>
              </Card>

              <Card>
                <Flex gap="small" wrap justify="space-between" align="center">
                  <Button type="primary" icon={<PlusOutlined />} onClick={create}>{tr('نماینده‌ی جدید', 'New reseller')}</Button>
                  <Segmented<Filter>
                    value={filter}
                    onChange={setFilter}
                    options={[
                      { value: 'all', label: tr('همه', 'All') },
                      { value: 'active', label: tr('فعال', 'Active') },
                      { value: 'inactive', label: tr('متوقف', 'Stopped') },
                    ]}
                  />
                  <Input
                    allowClear
                    prefix={<SearchOutlined />}
                    placeholder={tr('جستجوی نام', 'Search name')}
                    value={search}
                    onChange={(e) => setSearch(e.target.value)}
                    style={{ maxWidth: 260 }}
                  />
                </Flex>
              </Card>

              {shown.length === 0 && (
                <Card><Empty description={tr('نماینده‌ای نیست', 'No resellers')} /></Card>
              )}

              <Row gutter={[16, 16]}>
                {shown.map((row) => {
                  const state = stateOf(row, loadedAt);
                  const percent = row.quotaBytes ? Math.min(Math.round((row.usedBytes / row.quotaBytes) * 100), 100) : 0;
                  const facts: [string, string][] = [
                    [tr('باقی مانده', 'Remaining'), row.quotaBytes ? size(Math.max(row.quotaBytes - row.usedBytes, 0)) : '∞'],
                    [tr('انقضا', 'Expires'), expiryText(row)],
                    [tr('کاربرها (فعال / کل)', 'Clients (active / all)'), `${row.activeClients} / ${row.clients}`],
                    [tr('کاربر آنلاین', 'Online clients'), String(row.onlineClients)],
                    [tr('حجم داده شده به کاربرها', 'Given to clients'), size(row.allocatedBytes)],
                  ];
                  return (
                    <Col xs={24} xl={12} key={row.id}>
                      <Card
                        title={(
                          <Space>
                            <TeamOutlined />
                            {row.username}
                            <Tag color={badge[state][0]}>{badge[state][1]}</Tag>
                          </Space>
                        )}
                        extra={<Switch checked={row.enable} onChange={(on) => toggle(row, on)} />}
                        actions={[
                          <Button key="link" type="text" icon={<LinkOutlined />} onClick={() => setShare({ username: row.username, password: row.password })}>
                            {tr('لینک', 'Link')}
                          </Button>,
                          <Button key="edit" type="text" icon={<EditOutlined />} onClick={() => edit(row)}>
                            {tr('ویرایش', 'Edit')}
                          </Button>,
                          <Popconfirm
                            key="del"
                            title={`${tr('حذف', 'Delete')} ${row.username}?`}
                            description={tr('کاربرهایش غیرفعال می‌شوند.', 'Their clients are switched off.')}
                            onConfirm={() => remove(row)}
                          >
                            <Button type="text" danger icon={<DeleteOutlined />}>{tr('حذف', 'Delete')}</Button>
                          </Popconfirm>,
                        ]}
                      >
                        <Flex justify="space-between">
                          <Typography.Text type="secondary">{tr('مصرف', 'Used')}</Typography.Text>
                          <span dir="ltr">{size(row.usedBytes)} / {row.quotaBytes ? size(row.quotaBytes) : '∞'}</span>
                        </Flex>
                        <Progress
                          percent={percent}
                          showInfo={row.quotaBytes > 0}
                          status={percent >= 90 ? 'exception' : 'normal'}
                        />
                        {facts.map(([title, value]) => (
                          <Flex justify="space-between" gap="small" key={title} style={{ padding: '3px 0' }}>
                            <Typography.Text type="secondary">{title}</Typography.Text>
                            <span>{value}</span>
                          </Flex>
                        ))}
                        <Flex wrap gap={4} style={{ marginTop: 8 }}>
                          {(row.allowedInbounds || []).map((id) => <Tag key={id}>{inboundName(id)}</Tag>)}
                          {!row.allowedInbounds?.length && <Tag color="warning">{tr('بدون اینباند', 'No inbounds')}</Tag>}
                        </Flex>
                      </Card>
                    </Col>
                  );
                })}
              </Row>
            </Space>

            <Modal
              open={open}
              forceRender
              title={editing ? `${tr('ویرایش', 'Edit')} ${editing.username}` : tr('نماینده‌ی جدید', 'New reseller')}
              okText={tr('ذخیره', 'Save')}
              cancelText={tr('انصراف', 'Cancel')}
              confirmLoading={saving}
              onOk={() => form.submit()}
              onCancel={() => setOpen(false)}
            >
              <Form form={form} layout="vertical" initialValues={EMPTY} onFinish={submit}>
                <Form.Item name="username" label={tr('نام کاربری', 'Username')} rules={[{ required: true }]}>
                  <Input dir="ltr" autoComplete="off" />
                </Form.Item>
                <Form.Item
                  label={tr('رمز', 'Password')}
                  required={!editing}
                  extra={editing ? tr('خالی = بدون تغییر', 'Empty = unchanged') : undefined}
                >
                  <Space.Compact block>
                    <Form.Item name="password" noStyle rules={[{ required: !editing, message: tr('رمز را وارد کنید', 'Enter a password') }]}>
                      <Input dir="ltr" autoComplete="off" />
                    </Form.Item>
                    <Button icon={<ReloadOutlined />} onClick={() => form.setFieldValue('password', RandomUtil.randomLowerAndNum(12))} />
                  </Space.Compact>
                </Form.Item>
                <Form.Item label={tr('حجم به گیگ (۰ = نامحدود)', 'Quota in GB (0 = unlimited)')}>
                  <Form.Item name="quota" noStyle>
                    <InputNumber min={0} style={{ width: '100%' }} />
                  </Form.Item>
                  <Flex wrap gap={4} style={{ marginTop: 6 }}>
                    {QUOTA_PRESETS.map((n) => (
                      <Button key={n} size="small" onClick={() => form.setFieldValue('quota', n)}>{n} GB</Button>
                    ))}
                  </Flex>
                </Form.Item>
                <Form.Item
                  label={tr('اعتبار به روز (۰ = بدون انقضا)', 'Valid for days (0 = no expiry)')}
                  extra={editing ? tr('خالی = بدون تغییر', 'Empty = unchanged') : undefined}
                >
                  <Form.Item name="days" noStyle>
                    <InputNumber min={0} precision={0} style={{ width: '100%' }} />
                  </Form.Item>
                  <Flex wrap gap={4} style={{ marginTop: 6 }}>
                    {DAY_PRESETS.map((n) => (
                      <Button key={n} size="small" onClick={() => form.setFieldValue('days', n)}>{n} {tr('روز', 'days')}</Button>
                    ))}
                  </Flex>
                </Form.Item>
                <Form.Item label={tr('اینباندهای مجاز', 'Allowed inbounds')}>
                  <Flex gap={4} style={{ marginBottom: 6 }}>
                    <Button size="small" onClick={() => form.setFieldValue('allowedInbounds', inbounds.map((i) => i.id))}>
                      {tr('انتخاب همه', 'Select all')}
                    </Button>
                    <Button size="small" onClick={() => form.setFieldValue('allowedInbounds', [])}>{tr('هیچ‌کدام', 'None')}</Button>
                  </Flex>
                  <Form.Item name="allowedInbounds" noStyle>
                    <Checkbox.Group
                      style={{ flexDirection: 'column', gap: 6 }}
                      options={inbounds.map((i) => ({
                        value: i.id,
                        label: `${i.remark || 'inbound'} : ${i.port}${i.protocol ? ` (${i.protocol})` : ''}`,
                      }))}
                    />
                  </Form.Item>
                </Form.Item>
                <Form.Item name="enable" label={tr('فعال', 'Enabled')} valuePropName="checked">
                  <Switch />
                </Form.Item>
                {editing && (
                  <Form.Item name="resetUsage" valuePropName="checked">
                    <Checkbox>{tr('صفر کردن مصرف (تمدید)', 'Reset usage (renew)')}</Checkbox>
                  </Form.Item>
                )}
              </Form>
            </Modal>

            <Modal
              open={share !== null}
              title={tr('مشخصات ورود نماینده', 'Reseller sign-in details')}
              onCancel={() => setShare(null)}
              footer={share && (
                <Button type="primary" block size="large" icon={<CopyOutlined />} onClick={() => copyAll(share)}>
                  {tr('کپی همه', 'Copy all')}
                </Button>
              )}
            >
              {share && (
                <Space orientation="vertical" size="small" style={{ width: '100%' }}>
                  {shareRows(share).map(([title, value]) => (
                    <Card size="small" key={title}>
                      <Flex justify="space-between" align="center" gap="small">
                        <div style={{ minWidth: 0 }}>
                          <Typography.Text type="secondary">{title}</Typography.Text>
                          <div dir="ltr" style={{ wordBreak: 'break-all', textAlign: fa ? 'right' : 'left' }}>{value || '—'}</div>
                        </div>
                        <Button icon={<CopyOutlined />} disabled={!value} onClick={() => copy(value)} />
                      </Flex>
                    </Card>
                  ))}
                  {!share.password && (
                    <Typography.Text type="warning">
                      {tr('رمز این نماینده ذخیره نشده. یک بار از «ویرایش» رمز جدید بگذارید.', 'This password was not kept. Set a new one once under Edit.')}
                    </Typography.Text>
                  )}
                </Space>
              )}
            </Modal>
          </Layout.Content>
        </Layout>
      </Layout>
    </ConfigProvider>
  );
}
