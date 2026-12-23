import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import {
  ApiOutlined,
  ArrowDownOutlined,
  ArrowUpOutlined,
  ClockCircleOutlined,
  DatabaseOutlined,
  EyeInvisibleOutlined,
  EyeOutlined,
  GlobalOutlined,
  SwapOutlined,
} from '@ant-design/icons';

import type { Status } from '@/models/status';
import { CPUFormatter, SizeFormatter, TimeFormatter } from '@/utils';
import './ServerOverview.css';

interface ServerOverviewProps {
  status: Status;
  showIp: boolean;
  onToggleIp: () => void;
}

const SEGMENTS = 28;

function Meter({ name, percent, detail }: { name: string; percent: number; detail: string }) {
  const lit = Math.ceil((Math.min(percent, 100) / 100) * SEGMENTS);
  const level = percent >= 90 ? 'is-critical' : percent >= 75 ? 'is-warm' : '';
  return (
    <div className={`vs-meter ${level}`}>
      <div className="vs-meter-head">
        <span>{name}</span>
        <strong dir="ltr">{Math.round(percent)}%</strong>
      </div>
      <div className="vs-meter-bar" dir="ltr" role="meter" aria-label={name} aria-valuenow={Math.round(percent)}>
        {Array.from({ length: SEGMENTS }, (_, i) => (
          <i key={i} className={i < lit ? 'on' : undefined} />
        ))}
      </div>
      <div className="vs-meter-detail" dir="ltr">{detail}</div>
    </div>
  );
}

function Tile({ icon, label, rows, action }: {
  icon: ReactNode;
  label: string;
  rows: [string, string | number][];
  action?: ReactNode;
}) {
  return (
    <section className="vs-tile">
      <header>
        <span className="vs-tile-icon">{icon}</span>
        <span>{label}</span>
        {action}
      </header>
      <dl>
        {rows.map(([name, value]) => (
          <div key={name}>
            <dt>{name}</dt>
            <dd dir="ltr">{value}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

export default function ServerOverview({ status, showIp, onToggleIp }: ServerOverviewProps) {
  const { t } = useTranslation();
  const size = SizeFormatter.sizeFormat;
  const pair = (current: number, total: number) => `${size(current)} / ${size(total)}`;

  return (
    <div className="vs-overview">
      <section className="vs-hero">
        <div className="vs-hero-top">
          <div className="vs-hero-title">
            <span className={`vs-dot is-${status.xray.state}`} />
            <span>Void Security 13</span>
          </div>
          <div className="vs-hero-speed">
            <span><ArrowUpOutlined /> <bdi dir="ltr">{size(status.netIO.up)}/s</bdi></span>
            <span><ArrowDownOutlined /> <bdi dir="ltr">{size(status.netIO.down)}/s</bdi></span>
          </div>
        </div>
        <div className="vs-meters">
          <Meter
            name={t('pages.index.cpu')}
            percent={status.cpu.percent}
            detail={`${CPUFormatter.cpuCoreFormat(status.cpuCores)} · ${status.logicalPro} thr · ${CPUFormatter.cpuSpeedFormat(status.cpuSpeedMhz)}`}
          />
          <Meter name={t('pages.index.memory')} percent={status.mem.percent} detail={pair(status.mem.current, status.mem.total)} />
          <Meter name={t('pages.index.swap')} percent={status.swap.percent} detail={pair(status.swap.current, status.swap.total)} />
          <Meter name={t('pages.index.storage')} percent={status.disk.percent} detail={pair(status.disk.current, status.disk.total)} />
        </div>
        <div className="vs-loads" dir="ltr">
          LOAD {status.loads.map((load) => load.toFixed(2)).join('  ·  ')}
        </div>
      </section>

      <div className="vs-tiles">
        <Tile
          icon={<ClockCircleOutlined />}
          label={t('pages.index.operationHours')}
          rows={[
            ['Xray', TimeFormatter.formatSecond(status.appStats.uptime)],
            ['OS', TimeFormatter.formatSecond(status.uptime)],
          ]}
        />
        <Tile
          icon={<SwapOutlined />}
          label={t('pages.index.totalData')}
          rows={[
            [t('pages.index.sent'), size(status.netTraffic.sent)],
            [t('pages.index.received'), size(status.netTraffic.recv)],
          ]}
        />
        <Tile
          icon={<ApiOutlined />}
          label={t('pages.index.connectionCount')}
          rows={[['TCP', status.tcpCount], ['UDP', status.udpCount]]}
        />
        <Tile
          icon={<DatabaseOutlined />}
          label={t('usage')}
          rows={[
            [t('pages.index.memory'), size(status.appStats.mem)],
            [t('pages.index.threads'), status.appStats.threads],
          ]}
        />
        <Tile
          icon={<GlobalOutlined />}
          label={t('pages.index.ipAddresses')}
          action={(
            <button type="button" className="vs-eye" aria-label={t('pages.index.toggleIpVisibility')} onClick={onToggleIp}>
              {showIp ? <EyeOutlined /> : <EyeInvisibleOutlined />}
            </button>
          )}
          rows={[
            ['IPv4', showIp ? status.publicIP.ipv4 : '••••••'],
            ['IPv6', showIp ? status.publicIP.ipv6 : '••••••'],
          ]}
        />
      </div>
    </div>
  );
}
