import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Badge, Button, Card, Checkbox, Col, Dropdown, Input, Modal, Pagination, Row, Select, Space, Statistic, Switch, Tag, message,
} from 'antd';
import {
  ClockCircleOutlined, DeleteOutlined, EditOutlined, FilterOutlined, InfoCircleOutlined, LinkOutlined, MoreOutlined,
  PlusOutlined, QrcodeOutlined, RestOutlined, RetweetOutlined, SearchOutlined, SortAscendingOutlined, TeamOutlined,
  UsergroupAddOutlined,
} from '@ant-design/icons';

import ClientTrafficCell from '@/components/clients/ClientTrafficCell';
import '@/pages/clients/ClientsPage.css';

import ClientForm from './ClientForm';
import { AdjustModal, BulkAddModal, InfoModal, LinksModal } from './ClientModals';
import { GB, call, type Client, type Me } from './api';

interface Props {
  me: Me;
  clients: Client[];
  reload: () => void;
  tr: (persian: string, english: string) => string;
}

export type Bucket = 'active' | 'deactive' | 'depleted' | 'expiring';

const DAY = 86_400_000;

function bucketOf(c: Client): Bucket {
  const used = c.up + c.down;
  if ((c.totalBytes > 0 && used >= c.totalBytes) || (c.expiryMs > 0 && c.expiryMs <= Date.now())) return 'depleted';
  if (!c.enable) return 'deactive';
  if ((c.expiryMs > 0 && c.expiryMs - Date.now() < 3 * DAY) || (c.totalBytes > 0 && c.totalBytes - used < GB)) return 'expiring';
  return 'active';
}

const BADGE = { active: 'success', deactive: 'default', depleted: 'error', expiring: 'warning' } as const;

export default function Clients({ me, clients, reload, tr }: Props) {
  const { t } = useTranslation();
  const [messageApi, messageContext] = message.useMessage();
  const [modal, modalContext] = Modal.useModal();

  const [search, setSearch] = useState('');
  const [bucket, setBucket] = useState<Bucket | 'online' | 'all'>('all');
  const [sort, setSort] = useState('oldest');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(25);
  const [picked, setPicked] = useState<number[]>([]);
  const [busy, setBusy] = useState<number | null>(null);

  const [form, setForm] = useState<Client | 'new' | null>(null);
  const [info, setInfo] = useState<number | null>(null);
  const [links, setLinks] = useState<Client[] | null>(null);
  const [bulkAdd, setBulkAdd] = useState(false);
  const [adjust, setAdjust] = useState(false);

  // Picks of clients that no longer exist are ignored.
  const selected = clients.filter((c) => picked.includes(c.id));
  const count = (b: Bucket) => clients.filter((c) => bucketOf(c) === b).length;

  const needle = search.trim().toLowerCase();
  const filtered = clients
    .filter((c) => !needle || c.email.toLowerCase().includes(needle) || c.comment.toLowerCase().includes(needle))
    .filter((c) => bucket === 'all' || (bucket === 'online' ? c.online : bucketOf(c) === bucket))
    .sort((a, b) => {
      switch (sort) {
        case 'newest': return b.id - a.id;
        case 'name': return a.email.localeCompare(b.email);
        case 'traffic': return b.up + b.down - (a.up + a.down);
        case 'expiry': return (a.expiryMs > 0 ? a.expiryMs : Infinity) - (b.expiryMs > 0 ? b.expiryMs : Infinity);
        default: return a.id - b.id;
      }
    });
  const current = Math.min(page, Math.max(1, Math.ceil(filtered.length / pageSize)));
  const shown = filtered.slice((current - 1) * pageSize, current * pageSize);

  // One request per client; the first failure is shown.
  const each = async (rows: Client[], path: (c: Client) => string, body: (c: Client) => object) => {
    let failure = '';
    for (const row of rows) {
      const reply = await call(path(row), body(row));
      if (!reply.success) failure ||= reply.msg || '';
    }
    if (failure) messageApi.error(failure);
    else if (rows.length) messageApi.success(tr('انجام شد', 'Done'));
    reload();
  };

  const confirm = (title: string, run: () => Promise<void>) => {
    modal.confirm({ title, okText: t('confirm'), cancelText: t('cancel'), okButtonProps: { danger: true }, onOk: run });
  };

  const remove = (rows: Client[]) => confirm(
    `${t('delete')} ${rows.length === 1 ? rows[0].email : rows.length}?`,
    async () => {
      await each(rows, (c) => `clients/del/${c.id}`, () => ({}));
      setPicked([]);
    },
  );
  const reset = (rows: Client[]) => confirm(
    `${t('pages.inbounds.resetTraffic')}: ${rows.length === 1 ? rows[0].email : rows.length}`,
    () => each(rows, (c) => `clients/reset/${c.id}`, () => ({})),
  );

  const toggle = async (row: Client, enable: boolean) => {
    setBusy(row.id);
    const reply = await call(`clients/update/${row.id}`, { enable });
    if (!reply.success) messageApi.error(reply.msg);
    reload();
    setBusy(null);
  };

  const stat = (title: string, value: number, dot: string) => (
    <Col xs={12} sm={8} md={4}>
      <Statistic title={title} value={String(value)} prefix={<span className={`dot dot-${dot}`} />} />
    </Col>
  );

  const all = filtered.length > 0 && filtered.every((c) => picked.includes(c.id));

  return (
    <Row gutter={[8, 8]}>
      {messageContext}
      {modalContext}
      <Col span={24}>
        <Card size="small" className="summary-card">
          <Row gutter={[16, 12]}>
            <Col xs={12} sm={8} md={4}>
              <Statistic title={t('clients')} value={String(clients.length)} prefix={<TeamOutlined />} />
            </Col>
            {stat(t('online'), clients.filter((c) => c.online).length, 'blue')}
            {stat(t('depleted'), count('depleted'), 'red')}
            {stat(t('depletingSoon'), count('expiring'), 'orange')}
            {stat(t('disabled'), count('deactive'), 'gray')}
            {stat(t('subscription.active'), count('active'), 'green')}
          </Row>
        </Card>
      </Col>

      <Col span={24}>
        <Card
          size="small"
          title={(
            <div className="card-toolbar">
              {selected.length === 0 ? (
                <Button type="primary" icon={<PlusOutlined />} disabled={!me.active} onClick={() => setForm('new')} aria-label={t('pages.clients.addClients')} />
              ) : (
                <>
                  <Tag color="blue" closable onClose={() => setPicked([])}>
                    {t('pages.clients.selectedCount', { count: selected.length })}
                  </Tag>
                  <Button onClick={() => each(selected, (c) => `clients/update/${c.id}`, () => ({ enable: true }))}>{tr('فعال', 'Enable')}</Button>
                  <Button onClick={() => each(selected, (c) => `clients/update/${c.id}`, () => ({ enable: false }))}>{tr('غیرفعال', 'Disable')}</Button>
                </>
              )}
              <Dropdown
                trigger={['click']}
                menu={{
                  items: selected.length
                    ? [
                      { key: 'adjust', icon: <ClockCircleOutlined />, label: t('pages.clients.adjust'), onClick: () => setAdjust(true) },
                      { key: 'links', icon: <LinkOutlined />, label: t('pages.clients.subLinks'), onClick: () => setLinks(selected) },
                      { key: 'reset', icon: <RetweetOutlined />, label: t('pages.inbounds.resetTraffic'), onClick: () => reset(selected) },
                      { key: 'delete', icon: <DeleteOutlined />, label: t('delete'), danger: true, onClick: () => remove(selected) },
                    ]
                    : [
                      { key: 'bulk', icon: <UsergroupAddOutlined />, label: t('pages.clients.bulk'), disabled: !me.active, onClick: () => setBulkAdd(true) },
                      { key: 'resetAll', icon: <RetweetOutlined />, label: t('pages.clients.resetAllTraffics'), onClick: () => reset(clients) },
                      {
                        key: 'delDepleted', icon: <RestOutlined />, label: t('pages.clients.delDepleted'), danger: true,
                        onClick: () => remove(clients.filter((c) => bucketOf(c) === 'depleted')),
                        disabled: count('depleted') === 0,
                      },
                    ],
                }}
              >
                <Button icon={<MoreOutlined />} aria-label={t('more')} />
              </Dropdown>
            </div>
          )}
        >
          <div className="filter-bar">
            <Input
              value={search}
              onChange={(e) => { setSearch(e.target.value); setPage(1); }}
              placeholder={t('search')}
              allowClear
              prefix={<SearchOutlined />}
              style={{ maxWidth: 320 }}
            />
            <Select
              value={bucket}
              suffixIcon={<FilterOutlined />}
              style={{ minWidth: 140 }}
              onChange={(value) => { setBucket(value); setPage(1); }}
              options={[
                { value: 'all', label: tr('همه', 'All') },
                { value: 'active', label: t('subscription.active') },
                { value: 'online', label: t('online') },
                { value: 'expiring', label: t('depletingSoon') },
                { value: 'depleted', label: t('depleted') },
                { value: 'deactive', label: t('disabled') },
              ]}
            />
            <Select
              value={sort}
              suffixIcon={<SortAscendingOutlined />}
              style={{ minWidth: 160 }}
              onChange={setSort}
              options={[
                { value: 'oldest', label: tr('قدیمی‌ترین', 'Oldest first') },
                { value: 'newest', label: tr('جدیدترین', 'Newest first') },
                { value: 'name', label: tr('نام', 'Name') },
                { value: 'traffic', label: tr('بیشترین مصرف', 'Most traffic') },
                { value: 'expiry', label: tr('نزدیک‌ترین انقضا', 'Expiring soonest') },
              ]}
            />
          </div>

          <div className="client-cards">
            {filtered.length === 0 ? (
              <div className="card-empty">
                <TeamOutlined style={{ fontSize: 28, opacity: 0.5 }} />
                <div>{t('noData')}</div>
              </div>
            ) : (
              <div className="card-bulk-bar">
                <Checkbox
                  checked={all}
                  indeterminate={!all && selected.length > 0}
                  onChange={(e) => setPicked(e.target.checked ? filtered.map((c) => c.id) : [])}
                >
                  {t('pages.clients.selectAll')}
                </Checkbox>
                {selected.length > 0 && <span className="bulk-count">{selected.length}</span>}
              </div>
            )}
            {shown.map((row) => {
              const state = bucketOf(row);
              return (
                <div key={row.id} className={`client-card${picked.includes(row.id) ? ' is-selected' : ''}`}>
                  <div className="card-head">
                    <Checkbox
                      checked={picked.includes(row.id)}
                      onChange={(e) => setPicked((ids) => (e.target.checked ? [...ids, row.id] : ids.filter((id) => id !== row.id)))}
                    />
                    {row.online && row.enable && state !== 'depleted'
                      ? <span className="online-dot" />
                      : <Badge status={BADGE[state]} />}
                    <span className="tag-name" dir="ltr">{row.email}</span>
                    {state === 'depleted' && <Tag color="red" className="status-tag">{t('depleted')}</Tag>}
                    {state === 'expiring' && <Tag color="orange" className="status-tag">{t('depletingSoon')}</Tag>}
                    <div className="card-actions">
                      <InfoCircleOutlined className="row-action-trigger" aria-label={t('pages.clients.clientInfo')} onClick={() => setInfo(row.id)} />
                      <Switch size="small" checked={row.enable} loading={busy === row.id} onChange={(next) => toggle(row, next)} />
                      <Dropdown
                        trigger={['click']}
                        placement="bottomRight"
                        menu={{
                          items: [
                            { key: 'qr', icon: <QrcodeOutlined />, label: t('pages.clients.qrCode'), onClick: () => setLinks([row]) },
                            { key: 'reset', icon: <RetweetOutlined />, label: t('pages.inbounds.resetTraffic'), onClick: () => reset([row]) },
                            { key: 'edit', icon: <EditOutlined />, label: t('edit'), onClick: () => setForm(row) },
                            { key: 'delete', icon: <DeleteOutlined />, label: t('delete'), danger: true, onClick: () => remove([row]) },
                          ],
                        }}
                      >
                        <MoreOutlined className="row-action-trigger" />
                      </Dropdown>
                    </div>
                  </div>
                  <ClientTrafficCell compact up={row.up} down={row.down} total={row.totalBytes} enabled={row.enable} />
                </div>
              );
            })}
            {filtered.length > pageSize && (
              <Space className="card-pagination">
                <Pagination
                  size="small"
                  current={current}
                  pageSize={pageSize}
                  total={filtered.length}
                  onChange={(p, s) => { setPage(p); setPageSize(s); }}
                />
              </Space>
            )}
          </div>
        </Card>
      </Col>

      {form !== null && (
        <ClientForm
          me={me}
          client={form === 'new' ? null : form}
          groups={[...new Set(clients.map((c) => c.group).filter(Boolean))]}
          onClose={() => setForm(null)}
          reload={reload}
        />
      )}
      {bulkAdd && <BulkAddModal me={me} onClose={() => setBulkAdd(false)} reload={reload} tr={tr} />}
      {adjust && (
        <AdjustModal
          count={selected.length}
          tr={tr}
          onClose={() => setAdjust(false)}
          apply={(addDays, addGB) => each(selected, (c) => `clients/update/${c.id}`, (c) => ({
            addDays,
            // An unlimited client stays unlimited.
            ...(c.totalBytes > 0 && addGB ? { totalBytes: Math.max(c.totalBytes + Math.round(addGB * GB), 1) } : {}),
          }))}
        />
      )}
      {info !== null && clients.some((c) => c.id === info) && (
        <InfoModal me={me} client={clients.find((c) => c.id === info)!} onClose={() => setInfo(null)} tr={tr} />
      )}
      {links !== null && <LinksModal clients={links} onClose={() => setLinks(null)} />}
    </Row>
  );
}
