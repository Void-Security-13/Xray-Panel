# Void Security 13: آپلود و تست

## ۱. آپلود روی گیت‌هاب (روی کامپیوتر خودت)

اول یک ریپوی **خالی** به اسم `void-security-13` بساز.

```bash
unzip void-security-13.zip
cd void-security-13
git init
git add .
git commit -m "Void Security 13: branding and red/black theme"
git branch -M main
git remote add origin https://github.com/USERNAME/void-security-13.git
git push -u origin main
```

## ۲. اجرا روی سرور

از یک **سرور تست** استفاده کن، نه سروری که ربات‌ها یا مشتری‌ها روی آن هستند.
نصب با یک دستور (با کاربر root):

```bash
curl -fsSL https://raw.githubusercontent.com/Void-Security-13/Xray-Panel/v3.3.1-void/docker-install.sh | sh
```

موقع نصب پورت پنل پرسیده می‌شود؛ با زدن Enter پورت پیش‌فرض `2053` (یا پورت فعلی) می‌ماند.
در نصب اول، آدرس پنل (با مسیر مخفی)، یوزرنیم و پسورد تصادفی چاپ می‌شود.

کانتینر از شبکه‌ی خود سرور استفاده می‌کند، پس پورت اینباندها خودبه‌خود در دسترس است و باز و بسته کردنشان با فایروال سرور (مثلاً `ufw`) انجام می‌شود.

## ۳. اگر خطا داد

```bash
docker compose logs --tail 100
```

خروجی را برای من بفرست. اگر خود بیلد شکست خورد، آخرین خط‌های خروجی بیلد را بفرست.
