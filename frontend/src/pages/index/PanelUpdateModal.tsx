import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Button, Modal, Progress, Tag } from 'antd';
import { CloudDownloadOutlined } from '@ant-design/icons';
import axios from 'axios';

import { HttpUtil, PromiseUtil } from '@/utils';
import './PanelUpdateModal.css';

export interface PanelUpdateInfo {
  currentVersion: string;
  latestVersion: string;
  updateAvailable: boolean;
}

interface UpdateStatus {
  currentVersion: string;
  percent: number;
  failed: boolean;
}

// The installer reports a few stages; the bar creeps up to the next one in between.
function ceiling(reported: number): number {
  if (reported >= 95) return 99;
  if (reported >= 75) return 94;
  if (reported >= 25) return 74;
  if (reported >= 15) return 24;
  return 14;
}

interface PanelUpdateModalProps {
  open: boolean;
  info: PanelUpdateInfo;
  onClose: () => void;
}

export default function PanelUpdateModal({ open, info, onClose }: PanelUpdateModalProps) {
  const { t, i18n } = useTranslation();
  const tr = (persian: string, english: string) => (i18n.language === 'fa-IR' ? persian : english);
  const [running, setRunning] = useState(false);
  const [percent, setPercent] = useState(0);
  const [problem, setProblem] = useState<'' | 'failed' | 'slow'>('');
  const [modal, contextHolder] = Modal.useModal();

  async function follow() {
    const deadline = Date.now() + 900_000;
    let reported = 5;
    let shown = 5;
    while (Date.now() < deadline) {
      await PromiseUtil.sleep(2000);
      try {
        const r = await axios.get<{ obj?: UpdateStatus }>('/panel/api/server/updateStatus', { timeout: 4000 });
        const status = r.data?.obj;
        if (status?.failed) {
          setProblem('failed');
          return;
        }
        if (status && (status.percent >= 100 || status.currentVersion !== info.currentVersion)) {
          setPercent(100);
          await PromiseUtil.sleep(1500);
          window.location.reload();
          return;
        }
        reported = Math.max(reported, status?.percent ?? 0);
      } catch {
        /* restarting */
      }
      shown = Math.max(reported, Math.min(shown + 1, ceiling(reported)));
      setPercent(shown);
    }
    setProblem('slow');
  }

  async function start() {
    onClose();
    const result = await HttpUtil.post('/panel/api/server/updatePanel');
    if (!result?.success) return;
    setProblem('');
    setPercent(5);
    setRunning(true);
    await follow();
  }

  function updatePanel() {
    modal.confirm({
      title: t('pages.index.panelUpdateDialog'),
      content: t('pages.index.panelUpdateDialogDesc').replace('#version#', info.latestVersion || ''),
      okText: t('confirm'),
      cancelText: t('cancel'),
      // Not returned: the question closes at once and the progress window takes over.
      onOk: () => { void start(); },
    });
  }

  const stage = () => {
    if (percent >= 100) return tr('تمام شد', 'Done');
    if (percent >= 75) return tr('راه‌اندازی مجدد پنل', 'Restarting the panel');
    if (percent >= 25) return tr('دانلود نسخه‌ی جدید', 'Downloading the new version');
    return tr('آماده‌سازی', 'Preparing');
  };

  return (
    <>
      {contextHolder}
      <Modal
        open={running}
        title={t('pages.index.updatePanel')}
        footer={problem ? <Button onClick={() => window.location.reload()}>{t('close')}</Button> : null}
        closable={false}
        mask={{ closable: false }}
        keyboard={false}
      >
        <Progress
          percent={percent}
          status={problem ? 'exception' : percent >= 100 ? 'success' : 'active'}
        />
        <p>
          {problem === 'failed' && tr('به‌روزرسانی ناموفق بود. دستور نصب را روی سرور اجرا کنید.', 'The update failed. Run the install command on the server.')}
          {problem === 'slow' && tr('بیش از حد طول کشید. صفحه را دوباره باز کنید.', 'This is taking too long. Open the page again.')}
          {!problem && `${stage()} — ${t('pages.index.dontRefresh')}`}
        </p>
      </Modal>
      <Modal
        open={open}
        title={t('pages.index.updatePanel')}
        footer={null}
        onCancel={onClose}
      >
        {info.updateAvailable && (
          <Alert
            type="warning"
            className="mb-12"
            title={t('pages.index.panelUpdateDesc')}
            showIcon
          />
        )}

        <div className="version-list">
          <div className="version-list-item">
            <span>{t('pages.index.currentPanelVersion')}</span>
            <Tag color="green">v{info.currentVersion || '?'}</Tag>
          </div>
          {info.updateAvailable ? (
            <div className="version-list-item">
              <span>{t('pages.index.latestPanelVersion')}</span>
              <Tag color="purple">{info.latestVersion || '-'}</Tag>
            </div>
          ) : (
            <div className="version-list-item">
              <span>{t('pages.index.panelUpToDate')}</span>
              <Tag color="green">{t('pages.index.panelUpToDate')}</Tag>
            </div>
          )}
        </div>

        <div className="actions-row">
          <Button
            type="primary"
            disabled={!info.updateAvailable}
            onClick={updatePanel}
            icon={<CloudDownloadOutlined />}
          >
            {t('pages.index.updatePanel')}
          </Button>
        </div>
      </Modal>
    </>
  );
}
