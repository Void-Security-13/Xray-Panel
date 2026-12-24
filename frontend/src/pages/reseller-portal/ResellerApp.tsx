import { useCallback, useEffect, useState } from 'react';
import type { ReactNode } from 'react';
import { createHashRouter, RouterProvider } from 'react-router-dom';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { Button, Card, Col, ConfigProvider, Form, Input, Layout, Progress, Row, Space, Spin, Statistic, Tag, message } from 'antd';

import { keys } from '@/api/queryKeys';
import { useTheme } from '@/hooks/useTheme';
import AppSidebar, { LanguageSelect } from '@/layouts/AppSidebar';
import ClientsPage from '@/pages/clients/ClientsPage';
import GroupsPage from '@/pages/groups/GroupsPage';
import { HttpUtil } from '@/utils';

import ApiDocs from './ApiDocs';
import { GB, call, type Me } from './api';

const REFRESH_MS = 20_000;

type Tr = (persian: string, english: string) => string;

function useTr(): Tr {
  const { i18n } = useTranslation();
  const fa = i18n.language === 'fa-IR';
  return useCallback((persian: string, english: string) => (fa ? persian : english), [fa]);
}

function useMe() {
  return useQuery({
    queryKey: ['reseller', 'me'],
    queryFn: async () => {
      const reply = await call<Me>('me');
      if (reply.success && reply.obj) return reply.obj;
      if (reply.status === 401) return null;
      throw new Error(reply.msg);
    },
    refetchInterval: (query) => (query.state.data ? REFRESH_MS : false),
  });
}

// The same frame the admin pages use.
function Page({ children }: { children: ReactNode }) {
  const { isDark, isUltra, antdThemeConfig } = useTheme();
  const classes = ['groups-page', isDark ? 'is-dark' : '', isUltra ? 'is-ultra' : ''].filter(Boolean).join(' ');
  return (
    <ConfigProvider theme={antdThemeConfig}>
      <Layout className={classes}>
        <AppSidebar />
        <Layout className="content-shell">
          <Layout.Content className="content-area">{children}</Layout.Content>
        </Layout>
      </Layout>
    </ConfigProvider>
  );
}

function Dashboard() {
  const tr = useTr();
  const { data: me } = useMe();
  const clients = useQuery({
    queryKey: keys.clients.all(),
    queryFn: async () => {
      const msg = await HttpUtil.get<{ enable?: boolean }[]>('/panel/api/clients/list', undefined, { silent: true });
      if (!msg?.success) throw new Error(msg?.msg);
      return msg.obj || [];
    },
    refetchInterval: REFRESH_MS,
  }).data || [];
  if (!me) return null;
  const { account } = me;
  const left = account.quotaBytes ? Math.max(account.quotaBytes - account.usedBytes, 0) : null;
  const stats: [string, string | number][] = [
    [tr('حجم کل', 'Total'), account.quotaBytes ? `${(account.quotaBytes / GB).toFixed(1)} GB` : '∞'],
    [tr('مصرف شده', 'Used'), `${(account.usedBytes / GB).toFixed(2)} GB`],
    [tr('باقی مانده', 'Remaining'), left === null ? '∞' : `${(left / GB).toFixed(2)} GB`],
    [tr('انقضا', 'Expires'), account.expiryMs ? new Date(account.expiryMs).toLocaleDateString(tr('fa-IR', 'en-GB')) : '∞'],
    [tr('کاربرها', 'Clients'), clients.length],
    [tr('کاربرهای فعال', 'Active clients'), clients.filter((c) => c.enable).length],
  ];
  return (
    <Page>
      <Space orientation="vertical" size="middle" style={{ width: '100%' }}>
        <Card title={account.username} extra={<Tag color={me.active ? 'green' : 'red'}>{me.active ? tr('فعال', 'Active') : tr('تمام شده', 'Used up')}</Tag>}>
          <div style={{ textAlign: 'center' }}>
            <Progress
              type="dashboard"
              percent={account.quotaBytes ? Math.min(Math.round((account.usedBytes / account.quotaBytes) * 100), 100) : 0}
            />
          </div>
        </Card>
        <Card>
          <Row gutter={[16, 16]}>
            {stats.map(([title, value]) => (
              <Col span={12} key={title}><Statistic title={title} value={value} /></Col>
            ))}
          </Row>
        </Card>
      </Space>
    </Page>
  );
}

function ApiPage() {
  const tr = useTr();
  const { data: me, refetch } = useMe();
  if (!me) return null;
  return (
    <Page>
      <ApiDocs me={me} reload={() => { refetch(); }} tr={tr} />
    </Page>
  );
}

// A hash router, so a reload never asks the server for an unknown path.
const router = createHashRouter([
  { path: '/', element: <Dashboard /> },
  { path: '/clients', element: <ClientsPage /> },
  { path: '/groups', element: <GroupsPage /> },
  { path: '/api-docs', element: <ApiPage /> },
]);

function Login() {
  const tr = useTr();
  const { antdThemeConfig } = useTheme();
  const [messageApi, context] = message.useMessage();

  const login = async (values: { username: string; password: string }) => {
    const reply = await call('login', values);
    if (!reply.success) {
      messageApi.error(tr('نام کاربری یا رمز اشتباه است', 'Wrong username or password'));
      return;
    }
    // A full reload starts with the new session and no cached data.
    window.location.reload();
  };

  return (
    <ConfigProvider theme={antdThemeConfig}>
      {context}
      <Card title="Void Security 13" style={{ maxWidth: 360, margin: '10vh auto' }}>
        <Form layout="vertical" onFinish={login}>
          <Form.Item name="username" label={tr('نام کاربری', 'Username')} rules={[{ required: true }]}>
            <Input dir="ltr" autoComplete="username" />
          </Form.Item>
          <Form.Item name="password" label={tr('رمز عبور', 'Password')} rules={[{ required: true }]}>
            <Input.Password dir="ltr" autoComplete="current-password" />
          </Form.Item>
          <Space orientation="vertical" style={{ width: '100%' }}>
            <Button type="primary" htmlType="submit" block>{tr('ورود', 'Log In')}</Button>
            <LanguageSelect />
          </Space>
        </Form>
      </Card>
    </ConfigProvider>
  );
}

export default function ResellerApp() {
  const { data: me, isLoading } = useMe();
  const queryClient = useQueryClient();

  // The admin pages update over a socket; here the client data is polled.
  const signedIn = !!me;
  useEffect(() => {
    if (!signedIn) return undefined;
    const timer = setInterval(() => {
      queryClient.invalidateQueries({ queryKey: keys.clients.root() });
    }, REFRESH_MS);
    return () => clearInterval(timer);
  }, [signedIn, queryClient]);

  if (isLoading) return <Spin size="large" />;
  if (!me) return <Login />;
  return <RouterProvider router={router} />;
}
