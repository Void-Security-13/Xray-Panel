import { useState } from 'react';
import { Button, Card, Popconfirm, Space, Typography, message } from 'antd';

import { call, resellerURL, type Me } from './api';

interface Props {
  me: Me;
  reload: () => void;
  tr: (persian: string, english: string) => string;
}

export default function ApiDocs({ me, reload, tr }: Props) {
  const [token, setToken] = useState('');
  const [messageApi, context] = message.useMessage();
  const url = resellerURL();

  const create = async () => {
    const reply = await call<string>('token', {});
    if (reply.success && reply.obj) setToken(reply.obj);
    else messageApi.error(reply.msg);
    reload();
  };

  const revoke = async () => {
    const reply = await call('token/revoke', {});
    if (!reply.success) messageApi.error(reply.msg);
    setToken('');
    reload();
  };

  const endpoints: [string, string, string, string][] = [
    ['GET', 'me', '', tr('حجم، مصرف و اینباندهای مجاز', 'Quota, usage and allowed inbounds')],
    ['GET', 'clients', '', tr('فهرست کاربرها', 'List clients')],
    ['POST', 'clients/add', '{"name":"ali","totalBytes":10737418240,"days":30,"inbounds":[1]}', tr('ساخت کاربر', 'Add a client')],
    ['POST', 'clients/update/{id}', '{"totalBytes":21474836480,"days":30,"enable":true}', tr('ویرایش؛ بدون days انقضا تغییر نمی‌کند', 'Edit; without days the expiry is kept')],
    ['POST', 'clients/reset/{id}', '', tr('صفر کردن مصرف کاربر', 'Reset a client\'s traffic')],
    ['POST', 'clients/del/{id}', '', tr('حذف کاربر', 'Delete a client')],
    ['GET', 'clients/links/{id}', '', tr('لینک ساب و کانفیگ‌ها', 'Subscription and config links')],
  ];

  return (
    <Space orientation="vertical" size="middle" style={{ width: '100%' }}>
      {context}
      <Card title={tr('توکن API', 'API token')}>
        {token && (
          <>
            <Typography.Paragraph type="danger">
              {tr('همین حالا کپی کنید؛ دوباره نشان داده نمی‌شود.', 'Copy it now; it is not shown again.')}
            </Typography.Paragraph>
            <Typography.Paragraph copyable code dir="ltr" style={{ wordBreak: 'break-all' }}>{token}</Typography.Paragraph>
          </>
        )}
        <Space wrap>
          <Popconfirm title={tr('توکن قبلی از کار می‌افتد. ادامه؟', 'The old token stops working. Continue?')} onConfirm={create}>
            <Button type="primary">{tr('ساخت توکن جدید', 'New token')}</Button>
          </Popconfirm>
          {me.hasToken && <Button danger onClick={revoke}>{tr('باطل کردن توکن', 'Revoke token')}</Button>}
        </Space>
      </Card>

      {endpoints.map(([method, path, body, about]) => (
        <Card key={path} size="small" title={about}>
          <Typography.Paragraph copyable code dir="ltr" style={{ whiteSpace: 'pre-wrap', wordBreak: 'break-all', margin: 0 }}>
            {`curl -H "Authorization: Bearer TOKEN"${method === 'POST' ? ' -H "Content-Type: application/json" -X POST' : ''}${body ? ` -d '${body}'` : ''} ${url}${path}`}
          </Typography.Paragraph>
        </Card>
      ))}
    </Space>
  );
}
