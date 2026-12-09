# İşaretle İletişim — Türk İşaret Dili Veri ve Doğrulama Portalı

Kitle kaynaklı (crowdsourced) Türk İşaret Dili (TİD) görsel veri toplama, yerel yapay zeka (Vision LLM - Ollama) ön kalite denetimi ve uzman heyeti doğrulama sistemi.

## Mimari ve Teknoloji Yığını

- **Backend:** Go (`1.27+`), `net/http`, `pgx/v5` (`pgxpool`), JWT (`HS256`), `bcrypt`
- **Veritabanı:** PostgreSQL / Supabase (Otomatik şema göçü ve yönetici tohumlama)
- **Yapay Zeka (Ön Kontrol):** Yerel Ollama API (`/api/generate` - varsayılan model: `gemma4:12b`)
- **Frontend:** Svelte 5 + Vite 8

## Temel Özellikler ve İş Kuralları

1. **Rol Tabanlı Erişim Kontrolü (RBAC):**
   - **Katılımcı (`contributor`):** Kamera (5 sn sayaçlı veya anlık) ya da dosya üzerinden işaret fotoğrafı yükler, el odak alanını kırpar (`512x512`) ve paket yönetir.
   - **Uzman (`referee`):** Katılımcı paketlerini zimmetine alır (`claim`), fotoğrafları onaylar (`+0.25` puan), reddeder (`0` puan) veya alakasız (`-10.00` puan) olarak işaretler; kara liste oylamalarına katılır.
   - **Sistem Yöneticisi (`admin`):** Yeni uzman hesapları tanımlar ve tüm uzman yetkilerine sahiptir.
2. **12 Fotoğraflık Paket (Batch) ve Kota Sistemi:**
   - Her paket azami **12 fotoğraf** alır. Mevcut paket kotası dolmadan ve uzman tarafından tamamı incelenmeden yeni paket açılmaz.
3. **Asenkron Yapay Zeka Ön Denetimi:**
   - Yüklenen her fotoğraf arka plan işçisi (`startAIWorker`) tarafından yerel Ollama modeline gönderilir ve teknik kalite skoru (`0-100`) hesaplanır (`>= 70` onaylı).
4. **Kredi Puanı ve Kara Liste Konsensüsü:**
   - Katılımcılar `50.00` kredi puanı ile başlar. Puanı `0` altına düşen veya uzman tarafından doğrudan spama sevk edilen kullanıcılar kurul oylamasına (`in_review`) alınır. Aktif uzmanların salt çoğunluğu (`> %50`) ile ihraç (`banned`) veya af (`forgive` -> `50.00` puan) kararı uygulanır.

## Kurulum ve Çalıştırma

### 1) Backend'i Çalıştır

```powershell
cd backend
go run .
```

- API Adresi: `http://localhost:8000`
- Sağlık Kontrolü: `http://localhost:8000/api/health`

### 2) Frontend'i Çalıştır

```powershell
cd frontend
npm install
npm run dev
```

- Uygulama Adresi: `http://localhost:5173`
