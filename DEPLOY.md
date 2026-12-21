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
بیلد سنگین است؛ حدود ۲ گیگ رم یا بیشتر در نظر بگیر.

```bash
curl -fsSL https://get.docker.com | sh
git clone https://github.com/USERNAME/void-security-13.git
cd void-security-13
docker compose up -d --build
```

پنل: `http://SERVER_IP:2053`
ورود پیش‌فرض `admin` / `admin` است. **همان لحظه‌ی اول عوضش کن.**

پورت هر اینباندی که می‌سازی باید در بخش `ports` فایل `docker-compose.yml` هم اضافه شود.

## ۳. اگر خطا داد

```bash
docker compose logs --tail 100
```

خروجی را برای من بفرست. اگر خود بیلد شکست خورد، آخرین خط‌های خروجی بیلد را بفرست.
