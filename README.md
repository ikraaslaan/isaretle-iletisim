# İşaretle İletişim — V0.1 Mock Prototip

Bu sürümde gerçek TİD modeli ve local LLM henüz bağlı değildir.

Amaç, daha veri/model entegrasyonuna geçmeden şu zinciri çalıştırmaktır:

**React → Go API → mock işaret tahmini → gloss dizisi → mock Türkçe çeviri → seslendirme**

## Gereksinimler

- Go 1.22+ (Yüklü: Go 1.27.1)
- Node.js: güncel Vite için **20.19+ veya 22.12+**

## 1) Backend'i çalıştır

Windows PowerShell:

```powershell
cd backend
go run .
```

Backend:
- API: http://127.0.0.1:8000

Kontrol:
- http://127.0.0.1:8000/api/health

## 2) Frontend'i çalıştır

Yeni bir terminal:

```powershell
cd frontend
npm install
npm run dev
```

Frontend:
- http://localhost:5173

## İlk test

Uygulamada:

1. `Kamerayı Aç` ile yalnızca kamera önizlemesini kontrol et.
2. Mock işaretlerden `BEN`, `BUGÜN`, `İYİ` işaretlerini sırayla ekle.
3. Gloss dizisi `BEN / BUGÜN / İYİ` olmalı.
4. `Türkçeye Çevir` butonuna bas.
5. Sonuç `Bugün iyiyim.` olmalı.
6. `Seslendir` butonuyla tarayıcının Türkçe TTS özelliğini test et.

## Sonraki aşamalar

1. MockTranslatorService → local LLM (Ollama/llama.cpp)
2. MockSignRecognitionService → pretrained TİD/AUTSL modeli
3. Temporal stabilizer / tekrar filtreleme
4. Gerçek zamanlı video inference
5. Feedback ve ölçümleme


## Mock liste boş görünüyorsa

Mock işaret listesi normalde backend'deki `/api/signs` endpointinden gelir.
V0.1.1 ile backend kapalı olsa bile örnek işaretler açılır listede görünür.

Ancak `İşareti Algıla` butonunun çalışması için backend yine açık olmalıdır:

```powershell
cd backend
go run .
```

Sonra tarayıcıda şunu kontrol et:

http://127.0.0.1:8000/api/signs

JSON olarak işaret listesini görüyorsan backend hazırdır.
