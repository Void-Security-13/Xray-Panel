import glob, pathlib, re

def edit(path, old, new, count=1):
    p = pathlib.Path(path)
    s = p.read_text(encoding='utf-8')
    if new in s:
        return
    assert s.count(old) == count, f'{path}: expected {count} x {old!r}, found {s.count(old)}'
    p.write_text(s.replace(old, new), encoding='utf-8')

side = 'frontend/src/layouts/AppSidebar.tsx'

component = '''const WALLET_ADDRESS = 'TD4APpTtda8uSoUEc6cHurnmoAZ6f1g29k';

function WalletButton() {
  const { t, i18n } = useTranslation();
  const [open, setOpen] = useState(false);
  const fa = i18n.language === 'fa-IR';
  const label = t('menu.donate');
  return (
    <>
      <button
        type="button"
        className="sidebar-wallet"
        aria-label={label}
        title={label}
        onClick={() => setOpen(true)}
      >
        <WalletOutlined aria-hidden />
      </button>
      <Modal open={open} title={label} footer={null} onCancel={() => setOpen(false)}>
        <p>{fa ? 'ارز: ترون (TRX)' : 'Coin: TRON (TRX)'}</p>
        <p>{fa ? 'شبکه: TRC20 (ترون)' : 'Network: TRC20 (TRON)'}</p>
        <Typography.Paragraph copyable code dir="ltr">
          {WALLET_ADDRESS}
        </Typography.Paragraph>
        <Typography.Text type="danger">
          {fa
            ? 'فقط روی شبکه‌ی TRC20 واریز کنید. واریز روی شبکه‌ی دیگر ممکن است برگشت‌پذیر نباشد.'
            : 'Send only on the TRC20 network. Funds sent on another network may be lost.'}
        </Typography.Text>
      </Modal>
    </>
  );
}

function DocsButton('''

edit(side, 'function DocsButton(', component)
edit(side, "import { Drawer, Layout, Menu, Tooltip } from 'antd';",
     "import { Drawer, Layout, Menu, Modal, Tooltip, Typography } from 'antd';")
edit(side, '  WechatOutlined,\n}', '  WalletOutlined,\n  WechatOutlined,\n}')
edit(side, '          <VersionBadge version={panelVersion} collapsed={railCollapsed} />\n',
     '          <VersionBadge version={panelVersion} collapsed={railCollapsed} />\n          <WalletButton />\n')
edit(side, '          <VersionBadge version={panelVersion} />\n',
     '          <VersionBadge version={panelVersion} />\n          <WalletButton />\n')

css = pathlib.Path('frontend/src/layouts/AppSidebar.css')
s = css.read_text(encoding='utf-8')
if '.sidebar-wallet' not in s:
    css.write_text(s + '''
.sidebar-wallet {
  border: none;
  background: transparent;
  color: var(--ant-color-primary);
  font-size: 18px;
  cursor: pointer;
  padding: 6px;
}
''', encoding='utf-8')

for f in glob.glob('internal/web/translation/*.json'):
    p = pathlib.Path(f)
    s = p.read_text(encoding='utf-8')
    if '"donate":' not in s:
        value = 'حمایت مالی' if f.endswith('fa-IR.json') else 'Donate'
        s, n = re.subn(r'(\n( +)"sponsors": )', lambda m: f'\n{m[2]}"donate": "{value}",{m[1]}', s, count=1)
        assert n == 1, f
        p.write_text(s, encoding='utf-8')
print('OK')
