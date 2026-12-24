import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button, Card, Col, ConfigProvider, Drawer, Form, Input, Layout, Menu, Progress, Row, Select, Space, Spin, Statistic, Tag, message } from 'antd';
import { ApiOutlined, DashboardOutlined, LogoutOutlined, MenuOutlined, TeamOutlined } from '@ant-design/icons';

import { setDatepicker } from '@/hooks/useDatepicker';
import { pauseAnimationsUntilLeave, useTheme } from '@/hooks/useTheme';
import { DonateButton, ThemeCycleButton, WalletButton } from '@/layouts/AppSidebar';
import { LanguageManager } from '@/utils';
import '@/layouts/AppSidebar.css';
import '@/styles/page-shell.css';

import ApiDocs from './ApiDocs';
import Clients from './Clients';
import { GB, call, type Client, type Me } from './api';

type Page = 'dashboard' | 'clients' | 'api';

function pageFromHash(): Page {
  const hash = window.location.hash.slice(1);
  return hash === 'clients' || hash === 'api' ? hash : 'dashboard';
}

export default function ResellerApp() {
  const { isDark, isUltra, toggleTheme, toggleUltra, antdThemeConfig } = useTheme();
  const { i18n } = useTranslation();
  const fa = i18n.language === 'fa-IR';
  const tr = useCallback((persian: string, english: string) => (fa ? persian : english), [fa]);

  const [messageApi, messageContext] = message.useMessage();
  const [loading, setLoading] = useState(true);
  const [me, setMe] = useState<Me | null>(null);
  const [clients, setClients] = useState<Client[]>([]);
  const [page, setPage] = useState<Page>(pageFromHash);
  const [drawer, setDrawer] = useState(false);

  const load = useCallback(async () => {
    const account = await call<Me>('me');
    if (account.success && account.obj) {
      // Set here so the date picker never asks the admin API for it.
      setDatepicker(account.obj.calendar || 'gregorian');
      setMe(account.obj);
      const list = await call<Client[]>('clients');
      if (list.success) setClients(list.obj || []);
    } else if (account.status === 401) {
      setMe(null);
    }
    setLoading(false);
  }, []);

  // Refreshed while open, so online state and traffic stay current.
  const signedIn = me !== null;
  useEffect(() => {
    load();
    if (!signedIn) return undefined;
    const timer = setInterval(load, 10_000);
    return () => clearInterval(timer);
  }, [load, signedIn]);

  const login = async (values: { username: string; password: string }) => {
    const reply = await call('login', values);
    if (!reply.success) {
      messageApi.error(tr('نام کاربری یا رمز اشتباه است', 'Wrong username or password'));
      return;
    }
    load();
  };

  const go = async (key: string) => {
    setDrawer(false);
    if (key === 'logout') {
      await call('logout', {});
      setMe(null);
      return;
    }
    window.location.hash = key;
    setPage(key as Page);
  };

  const cycleTheme = (id: string) => {
    pauseAnimationsUntilLeave(id);
    if (!isDark) {
      toggleTheme();
      if (isUltra) toggleUltra();
    } else if (!isUltra) {
      toggleUltra();
    } else {
      toggleUltra();
      toggleTheme();
    }
  };

  const language = (
    <Select
      value={i18n.language}
      style={{ width: '100%' }}
      onChange={(value) => LanguageManager.setLanguage(value)}
      options={LanguageManager.supportedLanguages.filter((l) => l.value === 'fa-IR' || l.value === 'en-US').map((l) => ({ value: l.value, label: l.name }))}
    />
  );

  const theme = isDark ? 'dark' : 'light';
  const classes = [page === 'clients' ? 'clients-page' : 'groups-page', isDark ? 'is-dark' : '', isUltra ? 'is-ultra' : ''].filter(Boolean).join(' ');

  const brand = (id: string) => (
    <div className="sider-brand">
      <div className="brand-block"><span className="brand-text">Void Security 13</span></div>
      <div className="brand-actions">
        <DonateButton ariaLabel="Telegram: VoidSecurity13" />
        <ThemeCycleButton id={id} isDark={isDark} isUltra={isUltra} onCycle={() => cycleTheme(id)} ariaLabel={tr('تم', 'Theme')} />
      </div>
    </div>
  );

  const menu = (
    <>
      <Menu
        theme={theme}
        mode="inline"
        className="sider-nav drawer-menu"
        selectedKeys={[page]}
        onClick={({ key }) => go(key)}
        items={[
          { key: 'dashboard', icon: <DashboardOutlined />, label: tr('داشبورد', 'Overview') },
          { key: 'clients', icon: <TeamOutlined />, label: tr('کاربرها', 'Clients') },
          { key: 'api', icon: <ApiOutlined />, label: tr('مستندات API', 'API Docs') },
          { key: 'logout', icon: <LogoutOutlined />, label: tr('خروج', 'Log Out') },
        ]}
      />
      <div className="sider-footer">
        {language}
        <WalletButton />
      </div>
    </>
  );

  const account = me?.account;
  const left = account && account.quotaBytes ? Math.max(account.quotaBytes - account.usedBytes, 0) : null;

  return (
    <ConfigProvider theme={antdThemeConfig} direction={fa ? 'rtl' : 'ltr'}>
      {messageContext}
      <Layout className={classes} dir={fa ? 'rtl' : 'ltr'}>
        {me && (
          <div className="ant-sidebar">
            <Layout.Sider theme={theme} width={220} breakpoint="md" collapsedWidth={0} trigger={null}>
              {brand('theme-cycle')}
              {menu}
            </Layout.Sider>
            <Drawer
              placement={fa ? 'right' : 'left'}
              closable={false}
              open={drawer}
              rootClassName={theme}
              size="min(82vw, 320px)"
              styles={{ body: { padding: 0, display: 'flex', flexDirection: 'column' } }}
              onClose={() => setDrawer(false)}
            >
              {brand('theme-cycle-drawer')}
              {menu}
            </Drawer>
            {!drawer && (
              <button className="drawer-handle" type="button" aria-label="menu" onClick={() => setDrawer(true)}>
                <MenuOutlined />
              </button>
            )}
          </div>
        )}
        <Layout className="content-shell">
          <Layout.Content className="content-area">
            {loading ? <Spin size="large" /> : !me ? (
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
                    {language}
                  </Space>
                </Form>
              </Card>
            ) : page === 'clients' ? (
              <Clients me={me} clients={clients} reload={load} tr={tr} />
            ) : page === 'api' ? (
              <ApiDocs me={me} reload={load} tr={tr} />
            ) : account && (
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
                    <Col span={12}>
                      <Statistic title={tr('حجم کل', 'Total')} value={account.quotaBytes ? `${(account.quotaBytes / GB).toFixed(1)} GB` : '∞'} />
                    </Col>
                    <Col span={12}>
                      <Statistic title={tr('مصرف شده', 'Used')} value={`${(account.usedBytes / GB).toFixed(2)} GB`} />
                    </Col>
                    <Col span={12}>
                      <Statistic title={tr('باقی مانده', 'Remaining')} value={left === null ? '∞' : `${(left / GB).toFixed(2)} GB`} />
                    </Col>
                    <Col span={12}>
                      <Statistic title={tr('انقضا', 'Expires')} value={account.expiryMs ? new Date(account.expiryMs).toLocaleDateString(tr('fa-IR', 'en-GB')) : '∞'} />
                    </Col>
                    <Col span={12}>
                      <Statistic title={tr('کاربرها', 'Clients')} value={clients.length} />
                    </Col>
                    <Col span={12}>
                      <Statistic title={tr('کاربرهای فعال', 'Active clients')} value={clients.filter((c) => c.enable).length} />
                    </Col>
                  </Row>
                </Card>
              </Space>
            )}
          </Layout.Content>
        </Layout>
      </Layout>
    </ConfigProvider>
  );
}
