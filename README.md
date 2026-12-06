# Blink

Minimal, odak çalmayan Windows masaüstü göz kırpma ve 20-20-20 hatırlatıcısı.  
Pure Go + Win32 API + GDI+ ile harici bağımlılık olmadan tek bir `blink.exe` olarak derlenir.

## Özellikler

- **Transparent, Always-on-Top, Click-Through Overlay**: Ekranın sağ üst köşesinde belirir (`WS_EX_LAYERED | WS_EX_TOPMOST | WS_EX_TRANSPARENT | WS_EX_NOACTIVATE`), tıklamaları engellemez ve odak çalmaz.
- **Blink Reminder**: Varsayılan olarak her 30 saniyede animasyonlu göz kırpma hatırlatıcısı (`Blink slowly · 3×`).
- **20-20-20 Reminder**: Varsayılan olarak her 20 dakikada 20 saniye uzağa bakma sayacı (`Look 6m away · 20s`).
- **System Tray**: Sağ/sol tık menüsüyle anlık tetikleme, duraklatma (30 dk / 1 saat / süresiz), süre ayarları ve çıkış.
- **Idle Detection**: `GetLastInputInfo` ile kullanıcı bilgisayar başında değilken hatırlatmaları duraklatır, döndüğünde sayaçları sıfırlar.
- **Windows Startup**: Tray menüsünden tek tıkla Windows başlangıcına eklenip çıkarılabilir (`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`).
- **Opsiyonel ESP32 Humidity Monitor**: Yerel ağdaki ESP32 HTTP endpoint'inden oda nemini okuyup overlay sağında (`40%`) ve tray menüsünde gösterir. Örnek kod `esp32/humidity_server.ino` içindedir.

## Derleme

```powershell
go test ./...
go build -ldflags="-H windowsgui -s -w" -o blink.exe .
```

## Yapılandırma

İlk çalıştırmada `%APPDATA%\Blink\config.json` otomatik oluşturulur ve dosyada yapılan değişiklikler uygulama yeniden başlatılmadan ~2 saniye içinde otomatik uygulanır:

```json
{
  "blink_interval_sec": 30,
  "blink_duration_ms": 4200,
  "blink_count": 3,
  "twenty_twenty_enabled": true,
  "twenty_interval_min": 20,
  "twenty_duration_sec": 20,
  "idle_threshold_sec": 60,
  "opacity": 235,
  "corner": "top-right",
  "margin_x": 20,
  "margin_y": 20,
  "humidity_enabled": false,
  "humidity_url": "http://192.168.1.50/humidity",
  "humidity_poll_sec": 30,
  "humidity_low_threshold": 35
}
```
