import { useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Button, Form, Space, Tag } from 'antd';
import { ApiOutlined } from '@ant-design/icons';

import { HttpUtil } from '@/utils';

interface Probe {
  feasible: boolean;
  ip: string;
  latencyMs: number;
  tls13: boolean;
  tlsVersion: string;
  h2: boolean;
  alpn: string;
  x25519: boolean;
  curveID: string;
  certValid: boolean;
  certSubject: string;
  certIssuer: string;
  notAfter: string;
  reason: string;
}

// Tests the SNI against the target from the server, again whenever either changes.
export default function RealityProbe() {
  const { i18n } = useTranslation();
  const fa = i18n.language === 'fa-IR';
  const form = Form.useFormInstance();
  const target: string = Form.useWatch(['streamSettings', 'realitySettings', 'target'], form) || '';
  const serverNames: string[] | undefined = Form.useWatch(['streamSettings', 'realitySettings', 'serverNames'], form);
  const xver: number = Form.useWatch(['streamSettings', 'realitySettings', 'xver'], form) || 0;
  // The last one added is the one being tried out.
  const sni = serverNames?.[serverNames.length - 1] || '';

  const [probe, setProbe] = useState<Probe | null>(null);
  const [busy, setBusy] = useState(false);
  const latest = useRef(0);

  const run = useCallback(async () => {
    const id = ++latest.current;
    const host = target || (sni ? `${sni}:443` : '');
    if (!host) return;
    setBusy(true);
    const msg = await HttpUtil.post<Probe>('/panel/api/server/scanRealityTarget', { target: host, sni, xver });
    // A slower answer for an earlier SNI must not replace a newer one.
    if (id !== latest.current) return;
    setBusy(false);
    setProbe(msg?.success && msg.obj ? msg.obj : null);
  }, [target, sni, xver]);

  useEffect(() => {
    setProbe(null);
    setBusy(false);
    latest.current++;
    if (!sni) return undefined;
    const timer = setTimeout(run, 800);
    return () => clearTimeout(timer);
  }, [run, sni]);

  const check = (ok: boolean, label: string) => <Tag color={ok ? 'green' : 'red'}>{ok ? '✓' : '✗'} {label}</Tag>;

  return (
    <Form.Item label={fa ? 'تست SNI' : 'SNI test'}>
      <Space orientation="vertical" style={{ width: '100%' }}>
        <Button icon={<ApiOutlined />} loading={busy} disabled={!target && !sni} onClick={run}>
          {fa ? 'پینگ و مشخصات' : 'Ping and details'}
        </Button>
        {probe && (
          <Alert
            type={probe.feasible ? 'success' : 'warning'}
            title={
              probe.feasible
                ? `${fa ? 'مناسب برای REALITY' : 'Good for REALITY'} · ${probe.latencyMs} ms`
                : `${fa ? 'مناسب نیست' : 'Not suitable'}${probe.latencyMs ? ` · ${probe.latencyMs} ms` : ''}`
            }
            description={
              <div dir="ltr">
                <div>
                  {check(probe.tls13, `TLS ${probe.tlsVersion || '?'}`)}
                  {check(probe.h2, probe.alpn || 'h2')}
                  {check(probe.x25519, probe.curveID || 'X25519')}
                  {check(probe.certValid, fa ? 'گواهی' : 'certificate')}
                </div>
                {probe.ip && <div>IP: {probe.ip}</div>}
                {probe.certSubject && <div>{probe.certSubject} — {probe.certIssuer}</div>}
                {probe.notAfter && <div>{fa ? 'اعتبار تا' : 'valid until'} {probe.notAfter.slice(0, 10)}</div>}
                {probe.reason && <div style={{ wordBreak: 'break-word' }}>{probe.reason}</div>}
              </div>
            }
          />
        )}
      </Space>
    </Form.Item>
  );
}
