<div align="center">

# Void Security 13

پنل مدیریت Xray — فورکی از [3x-ui](https://github.com/MHSanaei/3x-ui) (سنایی) با قابلیت‌های بیشتر

An Xray management panel: a fork of [3x-ui](https://github.com/MHSanaei/3x-ui) with extra features.

[تلگرام / Telegram](https://t.me/VoidSecurity13)

</div>

## نصب

با یک دستور، با کاربر root:

```bash
curl -fsSL https://raw.githubusercontent.com/Void-Security-13/Xray-Panel/v3.3.1-void/docker-install.sh | sh
```

موقع نصب می‌پرسد: دیتابیس (SQLite یا PostgreSQL)، پورت پنل (پیش‌فرض `2053`) و گواهی SSL. آخر کار آدرس، نام کاربری، رمز و توکن API را نشان می‌دهد. بعد از نصب با دستور `void` منوی پنل باز می‌شود.

## قابلیت‌های اضافه

- **پنل نمایندگی:** برای هر نماینده حجم، انقضا و اینباندهای مجاز تعیین می‌کنید. نماینده پنل خودش را دارد و کاربر می‌سازد، ویرایش و حذف می‌کند.
- **API مخصوص نماینده:** هر نماینده توکن خودش را می‌سازد و می‌تواند رباتش را وصل کند.
- **ضریب مصرف:** برای هر اینباند ضریب دلخواه (مثلا `1.5`) بگذارید.
- **تست SNI:** در تنظیمات REALITY پینگ، نسخه‌ی TLS، HTTP/2 و گواهی دامنه را ببینید.
- **ظاهر جدید** قرمز و مشکی، فارسی و انگلیسی.
- **به‌روزرسانی از داخل پنل.**

## انتقال از 3x-ui

اگر روی سرور 3x-ui نصب باشد، نصب‌کننده اجازه می‌گیرد و دیتابیس آن را منتقل می‌کند: کاربرها، اینباندها، آدرس پنل، ساب و توکن‌های API.

- فایل‌های پنل قبلی پاک نمی‌شوند و اگر پنل جدید یا Xray بالا نیاید، پنل قبلی برمی‌گردد.
- قابلیت‌هایی که فقط در نسخه‌های جدیدتر 3x-ui هستند (مثلا اینباندهای TUIC، AmneziaWG و MASQUE) اینجا کار نمی‌کنند.
- محدودیت تعداد دستگاه/IP اعمال نمی‌شود.
- دیتابیس PostgreSQL به صورت خودکار منتقل نمی‌شود.
- قبل از انتقال بکاپ بگیرید.

## English

Install as root with the command above. The installer asks for the database (SQLite or PostgreSQL), the panel port (default `2053`) and an SSL certificate. Type `void` for the menu.

Added on top of 3x-ui: a reseller panel with per-reseller quota, expiry, allowed inbounds and API token; a traffic multiplier per inbound; an SNI test for REALITY targets; a new red and black look in Persian and English; updates from inside the panel.

An existing 3x-ui with SQLite can be moved over, keeping its users, inbounds, address, subscription and API tokens. Features found only in newer 3x-ui versions will not work, and device/IP limits are not enforced. Back up first.

## License

[GPL-3.0](LICENSE). Based on [3x-ui](https://github.com/MHSanaei/3x-ui) by MHSanaei and contributors.
