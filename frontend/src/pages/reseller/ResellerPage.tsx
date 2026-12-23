import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Button, Card, Checkbox, ConfigProvider, Form, Input, InputNumber, Layout,
  Popconfirm, Space, Switch, Typography, message,
} from 'antd';

import { useTheme } from '@/hooks/useTheme';
import { usePageTitle } from '@/hooks/usePageTitle';
import AppSidebar from '@/layouts/AppSidebar';
import { HttpUtil } from '@/utils';
import { setMessageInstance } from '@/utils/messageBus';

const API = '/reseller/admin/api';
const JSON_HEADERS = { headers: { 'Content-Type': 'application/json' } } as const;
const GB = 1024 ** 3;
const DAY = 86400000;

interface Reseller {
  id: number;
  username: string;
  enable: boolean;
  quotaBytes: number;
  usedBytes: number;
  expiryMs: number;
  allowedInbounds: number[];
}

interface Inbound {
  id: number;
  remark: string;
  port: number;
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

const EMPTY: Values = {
  username: '', password: '', quota: 0, days: null, enable: true, resetUsage: false, allowedInbounds: [],
};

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
  const [editing, setEditing] = useState<Reseller | null>(null);
  const [share, setShare] = useState('');
  const [unbind, setUnbind] = useState('');

  const load = useCallback(async () => {
    const msg = await HttpUtil.get<{ resellers: Reseller[]; inbounds: Inbound[] }>(`${API}/list`, undefined, { silent: true });
    if (msg.success && msg.obj) {
      setResellers(msg.obj.resellers || []);
      setInbounds(msg.obj.inbounds || []);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const panelLink = new URL(`${window.X_UI_BASE_PATH || '/'}reseller/`, window.location.origin).href;

  const shareText = (username: string, password?: string) => [
    tr('لینک پنل: ', 'Panel link: ') + panelLink,
    tr('نام کاربری: ', 'Username: ') + username,
    ...(password ? [tr('رمز: ', 'Password: ') + password] : []),
  ].join('\n');

  const stop = () => {
    setEditing(null);
    form.resetFields();
  };

  const edit = (row: Reseller) => {
    setEditing(row);
    form.setFieldsValue({
      username: row.username, password: '', quota: row.quotaBytes / GB, days: null,
      enable: row.enable, resetUsage: false, allowedInbounds: row.allowedInbounds,
    });
    window.scrollTo(0, 0);
  };

  const submit = async (values: Values) => {
    let expiryMs = editing ? editing.expiryMs : 0;
    if (values.days !== null && values.days !== undefined) {
      expiryMs = values.days > 0 ? Date.now() + values.days * DAY : 0;
    }
    const username = values.username.trim();
    const msg = await HttpUtil.post(editing ? `${API}/update/${editing.id}` : `${API}/add`, {
      username,
      password: values.password || '',
      enable: values.enable,
      resetUsage: values.resetUsage,
      quotaBytes: Math.round((values.quota || 0) * GB),
      expiryMs: Math.round(expiryMs),
      allowedInbounds: values.allowedInbounds,
    }, JSON_HEADERS);
    if (!msg.success) return;
    setShare(shareText(username, values.password));
    messageApi.success(tr('ذخیره شد', 'Saved'));
    stop();
    load();
    window.scrollTo(0, 0);
  };

  const remove = async (row: Reseller) => {
    const msg = await HttpUtil.post(`${API}/del/${row.id}`);
    if (msg.success) {
      stop();
      load();
    }
  };

  const releaseDevices = async () => {
    const msg = await HttpUtil.post(`${API}/devices/reset`, { email: unbind.trim() }, JSON_HEADERS);
    if (msg.success) messageApi.success(tr('دستگاه‌ها آزاد شدند', 'Devices released'));
  };

  const classes = ['groups-page', isDark ? 'is-dark' : '', isUltra ? 'is-ultra' : ''].filter(Boolean).join(' ');

  return (
    <ConfigProvider theme={antdThemeConfig}>
      {messageContext}
      <Layout className={classes}>
        <AppSidebar />
        <Layout className="content-shell">
          <Layout.Content id="content-layout" className="content-area">
            <Space orientation="vertical" size="middle" style={{ width: '100%', maxWidth: 640 }}>
              {share && (
                <Card title={tr('این‌ها را به نماینده بدهید', 'Send these to the reseller')}>
                  <Typography.Paragraph copyable={{ text: share }} style={{ whiteSpace: 'pre-wrap', wordBreak: 'break-all', margin: 0 }}>
                    {share}
                  </Typography.Paragraph>
                </Card>
              )}

              <Card title={editing ? `${tr('ویرایش', 'Edit')} ${editing.username}` : tr('نماینده‌ی جدید', 'New reseller')}>
                <Form form={form} layout="vertical" initialValues={EMPTY} onFinish={submit}>
                  <Form.Item name="username" label={tr('نام کاربری', 'Username')} rules={[{ required: true }]}>
                    <Input dir="ltr" autoComplete="off" />
                  </Form.Item>
                  <Form.Item
                    name="password"
                    label={tr('رمز', 'Password')}
                    rules={[{ required: !editing }]}
                    extra={editing ? tr('خالی = بدون تغییر', 'Empty = unchanged') : undefined}
                  >
                    <Input.Password dir="ltr" autoComplete="new-password" />
                  </Form.Item>
                  <Form.Item name="quota" label={tr('حجم به گیگ (۰ = نامحدود)', 'Quota in GB (0 = unlimited)')}>
                    <InputNumber min={0} style={{ width: '100%' }} />
                  </Form.Item>
                  <Form.Item
                    name="days"
                    label={tr('اعتبار به روز (۰ = بدون انقضا)', 'Valid for days (0 = no expiry)')}
                    extra={editing ? tr('خالی = بدون تغییر', 'Empty = unchanged') : undefined}
                  >
                    <InputNumber min={0} precision={0} style={{ width: '100%' }} />
                  </Form.Item>
                  <Form.Item name="allowedInbounds" label={tr('اینباندهای مجاز', 'Allowed inbounds')}>
                    <Checkbox.Group
                      style={{ flexDirection: 'column' }}
                      options={inbounds.map((i) => ({ value: i.id, label: `${i.remark || 'inbound'} : ${i.port}` }))}
                    />
                  </Form.Item>
                  <Form.Item name="enable" label={tr('فعال', 'Enabled')} valuePropName="checked">
                    <Switch />
                  </Form.Item>
                  {editing && (
                    <Form.Item name="resetUsage" valuePropName="checked">
                      <Checkbox>{tr('صفر کردن مصرف (تمدید)', 'Reset usage (renew)')}</Checkbox>
                    </Form.Item>
                  )}
                  <Space>
                    <Button type="primary" htmlType="submit">{tr('ذخیره', 'Save')}</Button>
                    {editing && <Button onClick={stop}>{tr('انصراف', 'Cancel')}</Button>}
                  </Space>
                </Form>
              </Card>

              {resellers.map((row) => (
                <Card key={row.id} title={row.username + (row.enable ? '' : tr(' (غیرفعال)', ' (disabled)'))}>
                  <p>
                    {tr('مصرف: ', 'Used: ')}
                    <span dir="ltr">
                      {(row.usedBytes / GB).toFixed(2)} / {row.quotaBytes ? `${(row.quotaBytes / GB).toFixed(1)} GB` : '∞'}
                    </span>
                  </p>
                  <Space wrap>
                    <Button type="primary" onClick={() => { setShare(shareText(row.username)); window.scrollTo(0, 0); }}>
                      {tr('لینک پنل', 'Panel link')}
                    </Button>
                    <Button onClick={() => edit(row)}>{tr('ویرایش', 'Edit')}</Button>
                    <Popconfirm title={`${tr('حذف', 'Delete')} ${row.username}?`} onConfirm={() => remove(row)}>
                      <Button danger>{tr('حذف', 'Delete')}</Button>
                    </Popconfirm>
                  </Space>
                </Card>
              ))}

              <Card title={tr('آزاد کردن دستگاه‌های یک کاربر', 'Release the devices of a user')}>
                <Space.Compact style={{ width: '100%' }}>
                  <Input dir="ltr" value={unbind} onChange={(e) => setUnbind(e.target.value)} placeholder={tr('نام کاربر', 'User name')} />
                  <Button type="primary" disabled={!unbind.trim()} onClick={releaseDevices}>{tr('آزاد کن', 'Release')}</Button>
                </Space.Compact>
              </Card>
            </Space>
          </Layout.Content>
        </Layout>
      </Layout>
    </ConfigProvider>
  );
}
