import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button, Checkbox, Descriptions, Form, Input, InputNumber, Modal, QRCode, Space, Spin, Switch, Typography, message } from 'antd';
import { ReloadOutlined } from '@ant-design/icons';

import { SizeFormatter } from '@/utils';

import { GB, call, type Client, type Me } from './api';

type Tr = (persian: string, english: string) => string;

const randomName = () => Array.from(crypto.getRandomValues(new Uint8Array(10)), (n) => 'abcdefghijklmnopqrstuvwxyz0123456789'[n % 36]).join('');

const inboundOptions = (me: Me) => me.inbounds.map((i) => ({ value: i.id, label: `${i.remark || 'inbound'} : ${i.port}` }));

function expiryText(ms: number, tr: Tr) {
  if (ms === 0) return '∞';
  if (ms < 0) return `${Math.round(-ms / 86_400_000)} ${tr('روز بعد از اولین اتصال', 'days after first use')}`;
  return new Date(ms).toLocaleDateString(tr('fa-IR', 'en-GB'));
}

interface Values {
  name: string;
  quota: number | null;
  days: number | null;
  delayed: boolean;
  comment: string;
  enable: boolean;
  inbounds: number[];
}

export function ClientModal({ me, client, onClose, reload, tr }: {
  me: Me;
  client: Client | null;
  onClose: () => void;
  reload: () => void;
  tr: Tr;
}) {
  const { t } = useTranslation();
  const [form] = Form.useForm<Values>();
  const [messageApi, context] = message.useMessage();
  const [saving, setSaving] = useState(false);
  const allowed = me.inbounds.map((i) => i.id);

  const save = async () => {
    const values = await form.validateFields();
    setSaving(true);
    const shared = {
      totalBytes: Math.round((values.quota || 0) * GB),
      comment: values.comment || '',
      delayed: values.delayed,
      inbounds: values.inbounds,
    };
    const reply = client
      ? await call(`clients/update/${client.id}`, { ...shared, days: values.days, enable: values.enable })
      : await call('clients/add', { ...shared, name: values.name.trim(), days: values.days || 0 });
    setSaving(false);
    if (!reply.success) {
      messageApi.error(reply.msg);
      return;
    }
    reload();
    onClose();
  };

  return (
    <Modal
      open
      title={client ? `${t('edit')} ${client.email}` : t('pages.clients.addClients')}
      okText={t('save')}
      cancelText={t('cancel')}
      confirmLoading={saving}
      onOk={save}
      onCancel={onClose}
    >
      {context}
      <Form
        form={form}
        layout="vertical"
        initialValues={client
          ? {
            quota: client.totalBytes / GB,
            days: null,
            delayed: client.expiryMs < 0,
            comment: client.comment,
            enable: client.enable,
            inbounds: (client.inboundIds || []).filter((id) => allowed.includes(id)),
          }
          : { name: randomName(), quota: 0, days: 30, delayed: false, comment: '', inbounds: allowed }}
      >
        {!client && (
          <Form.Item label={tr('نام کاربر (انگلیسی)', 'Client name (Latin letters)')} required>
            <Space.Compact block>
              <Form.Item name="name" noStyle rules={[{ required: true }]}>
                <Input dir="ltr" autoComplete="off" />
              </Form.Item>
              <Button icon={<ReloadOutlined />} onClick={() => form.setFieldValue('name', randomName())} />
            </Space.Compact>
          </Form.Item>
        )}
        <Form.Item name="quota" label={tr('حجم به گیگ (۰ = نامحدود)', 'Traffic in GB (0 = unlimited)')}>
          <InputNumber min={0} style={{ width: '100%' }} />
        </Form.Item>
        <Form.Item
          name="days"
          label={tr('اعتبار به روز (۰ = بدون انقضا)', 'Valid for days (0 = no expiry)')}
          extra={client ? `${tr('خالی = بدون تغییر. انقضای فعلی:', 'Empty = unchanged. Now:')} ${expiryText(client.expiryMs, tr)}` : undefined}
        >
          <InputNumber min={0} max={3650} precision={0} style={{ width: '100%' }} />
        </Form.Item>
        <Form.Item name="delayed" valuePropName="checked">
          <Checkbox>{tr('شروع از اولین اتصال', 'Start after first use')}</Checkbox>
        </Form.Item>
        <Form.Item name="comment" label={tr('توضیحات', 'Comment')}>
          <Input maxLength={100} />
        </Form.Item>
        <Form.Item name="inbounds" label={tr('اینباندها', 'Inbounds')} rules={[{ required: true }]}>
          <Checkbox.Group options={inboundOptions(me)} />
        </Form.Item>
        {client && (
          <Form.Item name="enable" label={t('enabled')} valuePropName="checked">
            <Switch />
          </Form.Item>
        )}
      </Form>
    </Modal>
  );
}

export function BulkAddModal({ me, onClose, reload, tr }: { me: Me; onClose: () => void; reload: () => void; tr: Tr }) {
  const { t } = useTranslation();
  const [form] = Form.useForm<{ prefix: string; count: number; quota: number; days: number; inbounds: number[] }>();
  const [messageApi, context] = message.useMessage();
  const [saving, setSaving] = useState(false);

  const save = async () => {
    const values = await form.validateFields();
    setSaving(true);
    let failure = '';
    for (let i = 1; i <= values.count; i++) {
      const reply = await call('clients/add', {
        name: `${values.prefix}${randomName().slice(0, 5)}`,
        totalBytes: Math.round((values.quota || 0) * GB),
        days: values.days || 0,
        inbounds: values.inbounds,
      });
      if (!reply.success) {
        failure = reply.msg || '';
        break;
      }
    }
    setSaving(false);
    reload();
    if (failure) messageApi.error(failure);
    else onClose();
  };

  return (
    <Modal open title={t('pages.clients.bulk')} okText={t('save')} cancelText={t('cancel')} confirmLoading={saving} onOk={save} onCancel={onClose}>
      {context}
      <Form form={form} layout="vertical" initialValues={{ prefix: '', count: 5, quota: 0, days: 30, inbounds: me.inbounds.map((i) => i.id) }}>
        <Form.Item name="prefix" label={tr('پیشوند نام', 'Name prefix')} rules={[{ pattern: /^[A-Za-z0-9_.-]{0,20}$/ }]}>
          <Input dir="ltr" />
        </Form.Item>
        <Form.Item name="count" label={tr('تعداد', 'How many')} rules={[{ required: true }]}>
          <InputNumber min={1} max={50} precision={0} style={{ width: '100%' }} />
        </Form.Item>
        <Form.Item name="quota" label={tr('حجم به گیگ (۰ = نامحدود)', 'Traffic in GB (0 = unlimited)')}>
          <InputNumber min={0} style={{ width: '100%' }} />
        </Form.Item>
        <Form.Item name="days" label={tr('اعتبار به روز (۰ = بدون انقضا)', 'Valid for days (0 = no expiry)')}>
          <InputNumber min={0} max={3650} precision={0} style={{ width: '100%' }} />
        </Form.Item>
        <Form.Item name="inbounds" label={tr('اینباندها', 'Inbounds')} rules={[{ required: true }]}>
          <Checkbox.Group options={inboundOptions(me)} />
        </Form.Item>
      </Form>
    </Modal>
  );
}

export function AdjustModal({ count, onClose, apply, tr }: {
  count: number;
  onClose: () => void;
  apply: (addDays: number, addGB: number) => Promise<void>;
  tr: Tr;
}) {
  const { t } = useTranslation();
  const [days, setDays] = useState(0);
  const [gb, setGb] = useState(0);
  return (
    <Modal
      open
      title={`${t('pages.clients.adjust')} (${count})`}
      okText={t('save')}
      cancelText={t('cancel')}
      onCancel={onClose}
      onOk={async () => { await apply(days, gb); onClose(); }}
    >
      <Form layout="vertical">
        <Form.Item label={tr('اضافه کردن روز (منفی = کم کردن)', 'Add days (negative removes)')}>
          <InputNumber min={-3650} max={3650} precision={0} value={days} onChange={(v) => setDays(v || 0)} style={{ width: '100%' }} />
        </Form.Item>
        <Form.Item label={tr('اضافه کردن حجم به گیگ', 'Add traffic in GB')}>
          <InputNumber value={gb} onChange={(v) => setGb(v || 0)} style={{ width: '100%' }} />
        </Form.Item>
      </Form>
    </Modal>
  );
}

interface Links { subscription: string; links: string[] }

async function fetchLinks(client: Client) {
  const reply = await call<Links>(`clients/links/${client.id}`);
  return reply.success ? reply.obj : undefined;
}

function LinkRow({ link, qr }: { link: string; qr: boolean }) {
  return (
    <div style={{ textAlign: 'center' }}>
      {/* A very long link does not fit in a QR code. */}
      {qr && link.length <= 2000 && <QRCode value={link} size={220} bordered={false} color="#000" bgColor="#fff" style={{ margin: '0 auto' }} />}
      <Typography.Paragraph copyable={{ text: link }} code dir="ltr" style={{ wordBreak: 'break-all' }}>{link}</Typography.Paragraph>
    </div>
  );
}

// One client shows QR codes; several show their links to copy.
export function LinksModal({ clients, onClose }: { clients: Client[]; onClose: () => void }) {
  const { t } = useTranslation();
  const [rows, setRows] = useState<{ email: string; links: string[] }[] | null>(null);
  const ids = clients.map((c) => c.id).join();

  useEffect(() => {
    let stale = false;
    Promise.all(clients.map(async (client) => {
      const got = await fetchLinks(client);
      return { email: client.email, links: [got?.subscription, ...(got?.links || [])].filter((l): l is string => !!l) };
    })).then((next) => { if (!stale) setRows(next); });
    return () => { stale = true; };
    // The list refreshes on a timer; only a different selection refetches.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ids]);

  return (
    <Modal open title={t('pages.clients.qrCode')} footer={null} onCancel={onClose}>
      {!rows ? <Spin /> : rows.map((row) => (
        <div key={row.email}>
          <Typography.Title level={5} dir="ltr">{row.email}</Typography.Title>
          {row.links.map((link) => <LinkRow key={link} link={link} qr={clients.length === 1} />)}
        </div>
      ))}
    </Modal>
  );
}

export function InfoModal({ me, client, onClose, tr }: { me: Me; client: Client; onClose: () => void; tr: Tr }) {
  const { t } = useTranslation();
  const size = SizeFormatter.sizeFormat;
  const names = me.inbounds.filter((i) => client.inboundIds?.includes(i.id)).map((i) => i.remark || String(i.port));
  const items = [
    [t('online'), client.online ? '●' : '—'],
    [t('enabled'), client.enable ? '✓' : '✗'],
    ['↑ / ↓', `${size(client.up)} / ${size(client.down)}`],
    [tr('حجم کل', 'Total'), client.totalBytes ? size(client.totalBytes) : '∞'],
    [t('remained'), client.totalBytes ? size(Math.max(client.totalBytes - client.up - client.down, 0)) : '∞'],
    [tr('انقضا', 'Expiry'), expiryText(client.expiryMs, tr)],
    [tr('اینباندها', 'Inbounds'), names.join(', ') || '—'],
    [tr('توضیحات', 'Comment'), client.comment || '—'],
  ];
  return (
    <Modal open title={client.email} footer={null} onCancel={onClose}>
      <Descriptions column={1} size="small" bordered items={items.map(([label, children]) => ({ key: label, label, children }))} />
    </Modal>
  );
}
