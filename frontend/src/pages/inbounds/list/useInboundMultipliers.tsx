import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { InputNumber, Modal, Tag, Typography } from 'antd';

import { HttpUtil } from '@/utils';

const URL = '/reseller/admin/api/multipliers';

interface Factor {
  id: number;
  percent: number;
}

export function useInboundMultipliers(inboundCount: number) {
  const { t } = useTranslation();
  const [percents, setPercents] = useState<Map<number, number>>(new Map());
  const [editingId, setEditingId] = useState<number | null>(null);
  const [value, setValue] = useState<number | null>(1);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    const msg = await HttpUtil.get<Factor[]>(URL, undefined, { silent: true });
    if (msg.success) setPercents(new Map((msg.obj || []).map((f) => [f.id, f.percent])));
  }, []);

  useEffect(() => {
    load();
  }, [load, inboundCount]);

  // Inbounds that can't be multiplied (node or unsupported protocol) get no tag.
  const tag = useCallback((id: number) => {
    const percent = percents.get(id);
    if (percent === undefined) return null;
    return (
      <Tag
        color={percent === 100 ? 'default' : 'red'}
        role="button"
        tabIndex={0}
        aria-label={t('pages.inbounds.multiplier')}
        style={{ cursor: 'pointer', margin: 0 }}
        onClick={() => {
          setValue(percent / 100);
          setEditingId(id);
        }}
      >
        <span dir="ltr">×{percent / 100}</span>
      </Tag>
    );
  }, [percents, t]);

  const save = async () => {
    if (editingId === null || value === null) return;
    setSaving(true);
    const msg = await HttpUtil.post(
      URL,
      { inboundId: editingId, percent: Math.round(value * 100) },
      { headers: { 'Content-Type': 'application/json' } },
    );
    setSaving(false);
    if (msg.success) {
      setEditingId(null);
      load();
    }
  };

  const modal = (
    <Modal
      open={editingId !== null}
      title={t('pages.inbounds.multiplier')}
      okText={t('save')}
      cancelText={t('cancel')}
      okButtonProps={{ disabled: value === null }}
      confirmLoading={saving}
      onOk={save}
      onCancel={() => setEditingId(null)}
    >
      <Typography.Paragraph>{t('pages.inbounds.multiplierHint')}</Typography.Paragraph>
      <InputNumber
        value={value}
        onChange={setValue}
        min={0.01}
        max={10000}
        precision={2}
        style={{ width: '100%' }}
      />
    </Modal>
  );

  return { multiplierTag: tag, multiplierModal: modal };
}
