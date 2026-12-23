import { useState } from 'react';
import { Button, Card, Checkbox, Form, Input, InputNumber, Modal, Popconfirm, Space, Switch, Tag, Typography, message } from 'antd';

import { GB, call, type Client, type Me } from './api';

interface Props {
  me: Me;
  clients: Client[];
  reload: () => void;
  tr: (persian: string, english: string) => string;
}

interface Values {
  name: string;
  quota: number | null;
  days: number | null;
  enable: boolean;
  inbounds: number[];
}

export default function Clients({ me, clients, reload, tr }: Props) {
  const [form] = Form.useForm<Values>();
  const [messageApi, context] = message.useMessage();
  const [editing, setEditing] = useState<Client | 'new' | null>(null);
  const [links, setLinks] = useState<string[] | null>(null);
  const [search, setSearch] = useState('');
  const current = editing === 'new' ? null : editing;

  const open = (client: Client | 'new') => {
    setEditing(client);
    form.setFieldsValue(client === 'new'
      ? { name: '', quota: 0, days: 30, enable: true, inbounds: me.inbounds.map((i) => i.id) }
      : { quota: client.totalBytes / GB, days: null, enable: client.enable });
  };

  const done = (reply: { success: boolean; msg?: string }) => {
    if (!reply.success) messageApi.error(reply.msg);
    reload();
    return reply.success;
  };

  const save = async () => {
    const values = await form.validateFields();
    const totalBytes = Math.round((values.quota || 0) * GB);
    const reply = current
      ? await call(`clients/update/${current.id}`, { totalBytes, days: values.days, enable: values.enable })
      : await call('clients/add', { name: values.name.trim(), totalBytes, days: values.days || 0, inbounds: values.inbounds });
    if (done(reply)) setEditing(null);
  };

  const showLinks = async (client: Client) => {
    const reply = await call<{ subscription: string; links: string[] }>(`clients/links/${client.id}`);
    if (!reply.success || !reply.obj) {
      messageApi.error(reply.msg);
      return;
    }
    setLinks([reply.obj.subscription, ...(reply.obj.links || [])].filter(Boolean));
  };

  return (
    <Space orientation="vertical" size="middle" style={{ width: '100%' }}>
      {context}
      <Space.Compact style={{ width: '100%' }}>
        <Button type="primary" disabled={!me.active} onClick={() => open('new')}>{tr('کاربر جدید', 'Add client')}</Button>
        <Input allowClear value={search} onChange={(e) => setSearch(e.target.value)} placeholder={tr('جستجو', 'Search')} />
      </Space.Compact>

      {clients.filter((c) => c.email.toLowerCase().includes(search.toLowerCase())).map((c) => (
        <Card
          key={c.id}
          size="small"
          title={<span dir="ltr">{c.email}</span>}
          extra={<Tag color={c.enable ? 'green' : 'red'}>{c.enable ? tr('فعال', 'Enabled') : tr('قطع', 'Disabled')}</Tag>}
        >
          <p dir="ltr">
            {(c.usedBytes / GB).toFixed(2)} / {c.totalBytes ? `${(c.totalBytes / GB).toFixed(1)} GB` : '∞'}
          </p>
          <p>
            {tr('انقضا: ', 'Expires: ')}
            {c.expiryMs > 0 ? new Date(c.expiryMs).toLocaleDateString(tr('fa-IR', 'en-GB')) : '∞'}
          </p>
          <Space wrap>
            <Button type="primary" onClick={() => showLinks(c)}>{tr('لینک‌ها', 'Links')}</Button>
            <Button onClick={() => open(c)}>{tr('ویرایش', 'Edit')}</Button>
            <Popconfirm title={`${tr('حذف', 'Delete')} ${c.email}?`} onConfirm={async () => { done(await call(`clients/del/${c.id}`, {})); }}>
              <Button danger>{tr('حذف', 'Delete')}</Button>
            </Popconfirm>
          </Space>
        </Card>
      ))}

      <Modal
        open={editing !== null}
        title={current ? `${tr('ویرایش', 'Edit')} ${current.email}` : tr('کاربر جدید', 'Add client')}
        okText={tr('ذخیره', 'Save')}
        cancelText={tr('انصراف', 'Cancel')}
        onOk={save}
        onCancel={() => setEditing(null)}
        forceRender
      >
        <Form form={form} layout="vertical">
          {!current && (
            <Form.Item name="name" label={tr('نام کاربر (انگلیسی)', 'User name (Latin letters)')} rules={[{ required: true }]}>
              <Input dir="ltr" autoComplete="off" />
            </Form.Item>
          )}
          <Form.Item name="quota" label={tr('حجم به گیگ (۰ = نامحدود)', 'Traffic in GB (0 = unlimited)')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item
            name="days"
            label={tr('اعتبار به روز (۰ = بدون انقضا)', 'Valid for days (0 = no expiry)')}
            extra={current ? tr('خالی = بدون تغییر', 'Empty = unchanged') : undefined}
          >
            <InputNumber min={0} max={3650} precision={0} style={{ width: '100%' }} />
          </Form.Item>
          {current ? (
            <Form.Item name="enable" label={tr('فعال', 'Enabled')} valuePropName="checked">
              <Switch />
            </Form.Item>
          ) : (
            <Form.Item name="inbounds" label={tr('اینباندها', 'Inbounds')} rules={[{ required: true }]}>
              <Checkbox.Group options={me.inbounds.map((i) => ({ value: i.id, label: `${i.remark || 'inbound'} : ${i.port}` }))} />
            </Form.Item>
          )}
        </Form>
      </Modal>

      <Modal open={links !== null} title={tr('لینک‌ها', 'Links')} footer={null} onCancel={() => setLinks(null)}>
        {links?.map((link) => (
          <Typography.Paragraph key={link} copyable code dir="ltr" style={{ wordBreak: 'break-all' }}>
            {link}
          </Typography.Paragraph>
        ))}
      </Modal>
    </Space>
  );
}
