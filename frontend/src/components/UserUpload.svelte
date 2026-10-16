<script>
  import { tick, onDestroy, createEventDispatcher } from 'svelte';
  import { uploadSubmission, checkPhotoWithAI } from '../services/api.js';

  const dispatch = createEventDispatcher();

  export let pendingCount = 0;

  $: isLimitReached = pendingCount >= 12;
  $: remainingQuota = Math.max(0, 12 - pendingCount);

  // Limit dolduysa açık kamerayı durdur
  $: if (isLimitReached && cameraActive) {
    stopCamera();
  }

  let signLabel = '';
  let captureMode = 'camera'; // 'camera' veya 'file'

  // Yapay Zeka (Ollama gemma4:12b) state'leri
  let aiChecking = false;
  let aiResult = null;
  let aiError = '';
  let showWarningConfirm = false;
  
  // Kamera state'leri
  let videoElement = null;
  let canvasElement = null;
  let mediaStream = null;
  let cameraActive = false;
  let cameraError = '';
  
  // Geri sayım state'leri
  let isCountingDown = false;
  let countdownSeconds = 5;
  let countdownTimer = null;
  
  // Yakalanan / Seçilen Görsel
  let capturedBlob = null;
  let previewUrl = null;
  let selectedFile = null;

  // Kırpma (El İşareti Odak Alanı) State'leri
  let cropContainer = null;
  let previewImageElement = null;
  let cropPreviewCanvas = null;
  let latestCroppedFile = null;

  let cropX = 100;
  let cropY = 50;
  let cropSize = 220;
  let cropPercent = 60; // 30 - 95
  let isDraggingCrop = false;
  let isResizingCrop = false;
  let dragStartX = 0;
  let dragStartY = 0;
  let initialCropX = 0;
  let initialCropY = 0;
  let initialCropSize = 0;

  // Yükleme durumu
  let loading = false;
  let successMessage = '';
  let errorMessage = '';

  // Yumuşak geri sayım bip sesi (isteğe bağlı)
  function playBeep(isFinal = false) {
    try {
      const AudioCtx = window.AudioContext || window.webkitAudioContext;
      if (!AudioCtx) return;
      const ctx = new AudioCtx();
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      osc.type = 'sine';
      osc.frequency.setValueAtTime(isFinal ? 880 : 440, ctx.currentTime);
      gain.gain.setValueAtTime(0.1, ctx.currentTime);
      gain.gain.exponentialRampToValueAtTime(0.001, ctx.currentTime + (isFinal ? 0.3 : 0.15));
      osc.connect(gain);
      gain.connect(ctx.destination);
      osc.start();
      osc.stop(ctx.currentTime + (isFinal ? 0.35 : 0.2));
    } catch (_) {
      // Ses desteklenmezse veya engellendiyse sessizce devam et
    }
  }

  // Kamerayı başlat
  async function startCamera() {
    stopCamera();
    cameraError = '';

    if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
      cameraError = 'Tarayıcınız kamera erişimini desteklemiyor veya güvenli bağlantı (localhost/https) üzerinde değilsiniz.';
      return;
    }

    try {
      let stream;
      try {
        stream = await navigator.mediaDevices.getUserMedia({
          video: {
            facingMode: 'user',
            width: { ideal: 1280 },
            height: { ideal: 720 },
          },
          audio: false,
        });
      } catch (err) {
        // İdeal çözünürlük desteklenmiyorsa temel kamera kısıtlamasıyla tekrar dene
        stream = await navigator.mediaDevices.getUserMedia({ video: true, audio: false });
      }

      mediaStream = stream;
      cameraActive = true;

      // Svelte'in video elementini DOM'a bağlamasını bekle
      await tick();

      if (videoElement) {
        videoElement.srcObject = mediaStream;
        await videoElement.play().catch((playErr) => {
          console.warn('Otomatik oynatma uyarısı:', playErr);
        });
      }
    } catch (err) {
      console.error('Kamera erişim hatası:', err);
      cameraError = `Kameraya erişilemedi (${err.name || err.message}). Lütfen tarayıcı izinlerinizi kontrol ediniz veya "Dosya Seç" ile yükleyiniz.`;
      cameraActive = false;
      stopCamera();
    }
  }

  // Kamerayı durdur
  function stopCamera() {
    if (countdownTimer) {
      clearInterval(countdownTimer);
      countdownTimer = null;
    }
    isCountingDown = false;
    if (mediaStream) {
      mediaStream.getTracks().forEach((track) => track.stop());
      mediaStream = null;
    }
    cameraActive = false;
  }

  // Mod değişimi
  function handleModeChange(mode) {
    captureMode = mode;
    resetCapture();
    if (mode === 'camera') {
      startCamera();
    } else {
      stopCamera();
    }
  }

  // 5 Saniyelik Geri Sayımı Başlat
  function startCountdownCapture() {
    if (isCountingDown || !cameraActive) return;

    isCountingDown = true;
    countdownSeconds = 5;
    playBeep(false);

    countdownTimer = setInterval(() => {
      countdownSeconds -= 1;

      if (countdownSeconds > 0) {
        playBeep(false);
      } else {
        clearInterval(countdownTimer);
        countdownTimer = null;
        playBeep(true);
        captureSnapshot();
        isCountingDown = false;
      }
    }, 1000);
  }

  // Geri sayımı iptal et
  function cancelCountdown() {
    if (countdownTimer) {
      clearInterval(countdownTimer);
      countdownTimer = null;
    }
    isCountingDown = false;
  }

  // Kameradan anlık kareyi al
  function captureSnapshot() {
    if (!videoElement || !canvasElement) return;

    const width = videoElement.videoWidth || 640;
    const height = videoElement.videoHeight || 480;

    canvasElement.width = width;
    canvasElement.height = height;
    const ctx = canvasElement.getContext('2d');

    // Ekranda görünen ayna görüntüsüyle birebir aynı olması için yatay çevirerek çiz
    ctx.save();
    ctx.translate(width, 0);
    ctx.scale(-1, 1);
    ctx.drawImage(videoElement, 0, 0, width, height);
    ctx.restore();

    canvasElement.toBlob(
      (blob) => {
        if (blob) {
          capturedBlob = blob;
          previewUrl = URL.createObjectURL(blob);
          showWarningConfirm = false;
          aiResult = null;
          latestCroppedFile = null;
        }
      },
      'image/jpeg',
      0.92
    );
  }

  // Dosya seçimi
  function handleFileSelect(e) {
    const file = e.target.files?.[0];
    if (!file) return;

    selectedFile = file;
    if (previewUrl) {
      URL.revokeObjectURL(previewUrl);
    }
    previewUrl = URL.createObjectURL(file);
    showWarningConfirm = false;
    aiResult = null;
    latestCroppedFile = null;
  }

  // Fotoğraf yüklendiğinde kırpma alanını başlat
  function initCropBox() {
    if (!cropContainer) return;
    const rect = cropContainer.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) return;

    const minDim = Math.min(rect.width, rect.height);
    cropSize = Math.round((cropPercent / 100) * minDim);
    cropX = Math.round((rect.width - cropSize) / 2);
    cropY = Math.round((rect.height - cropSize) / 2);

    setTimeout(updateCropThumbnail, 60);
  }

  // Boyut kaydırıcısı
  function handleCropSliderChange(e) {
    cropPercent = parseInt(e.target.value, 10);
    if (!cropContainer) return;
    const rect = cropContainer.getBoundingClientRect();
    const minDim = Math.min(rect.width, rect.height);
    const newSize = Math.round((cropPercent / 100) * minDim);

    const centerX = cropX + cropSize / 2;
    const centerY = cropY + cropSize / 2;

    cropSize = newSize;
    cropX = Math.max(0, Math.min(rect.width - cropSize, Math.round(centerX - cropSize / 2)));
    cropY = Math.max(0, Math.min(rect.height - cropSize, Math.round(centerY - cropSize / 2)));

    updateCropThumbnail();
  }

  // Ortala
  function centerCropBox() {
    if (!cropContainer) return;
    const rect = cropContainer.getBoundingClientRect();
    cropX = Math.round((rect.width - cropSize) / 2);
    cropY = Math.round((rect.height - cropSize) / 2);
    updateCropThumbnail();
  }

  // Sürükleme başlangıcı
  function startCropDrag(e) {
    if (e.button !== 0 && e.pointerType === 'mouse') return;
    isDraggingCrop = true;
    dragStartX = e.clientX;
    dragStartY = e.clientY;
    initialCropX = cropX;
    initialCropY = cropY;
    if (e.target && e.target.setPointerCapture) {
      try { e.target.setPointerCapture(e.pointerId); } catch (_) {}
    }
  }

  // Yeniden boyutlandırma başlangıcı (sağ alt köşe)
  function startCropResize(e) {
    if (e.button !== 0 && e.pointerType === 'mouse') return;
    isResizingCrop = true;
    dragStartX = e.clientX;
    dragStartY = e.clientY;
    initialCropSize = cropSize;
    if (e.target && e.target.setPointerCapture) {
      try { e.target.setPointerCapture(e.pointerId); } catch (_) {}
    }
  }

  // Pointer hareketi
  function handleCropPointerMove(e) {
    if (!isDraggingCrop && !isResizingCrop) return;
    if (!cropContainer) return;

    const rect = cropContainer.getBoundingClientRect();

    if (isDraggingCrop) {
      const dx = e.clientX - dragStartX;
      const dy = e.clientY - dragStartY;
      cropX = Math.max(0, Math.min(rect.width - cropSize, initialCropX + dx));
      cropY = Math.max(0, Math.min(rect.height - cropSize, initialCropY + dy));
      updateCropThumbnail();
    } else if (isResizingCrop) {
      const delta = Math.max(e.clientX - dragStartX, e.clientY - dragStartY);
      const minSize = 60;
      const maxSize = Math.min(rect.width - cropX, rect.height - cropY);
      cropSize = Math.max(minSize, Math.min(maxSize, initialCropSize + delta));
      const minDim = Math.min(rect.width, rect.height);
      if (minDim > 0) {
        cropPercent = Math.round((cropSize / minDim) * 100);
      }
      updateCropThumbnail();
    }
  }

  // Pointer bırakma
  function handleCropPointerUp(e) {
    isDraggingCrop = false;
    isResizingCrop = false;
    updateCropThumbnail();
  }

  // Küçük önizleme karesini çiz
  function updateCropThumbnail() {
    if (!previewUrl || !cropPreviewCanvas || !cropContainer) return;
    const img = previewImageElement;
    if (!img || !img.complete || img.naturalWidth === 0) return;

    const rect = cropContainer.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) return;

    const scaleX = img.naturalWidth / rect.width;
    const scaleY = img.naturalHeight / rect.height;

    const sx = Math.max(0, cropX * scaleX);
    const sy = Math.max(0, cropY * scaleY);
    const sWidth = Math.min(img.naturalWidth - sx, cropSize * scaleX);
    const sHeight = Math.min(img.naturalHeight - sy, cropSize * scaleY);
    const sSize = Math.min(sWidth, sHeight);

    const ctx = cropPreviewCanvas.getContext('2d');
    ctx.clearRect(0, 0, 128, 128);
    ctx.drawImage(img, sx, sy, sSize, sSize, 0, 0, 128, 128);
  }

  // Kırpılmış kareyi dosya (File) olarak üret
  async function getCroppedFile() {
    return new Promise((resolve, reject) => {
      const raw = captureMode === 'camera' ? capturedBlob : selectedFile;
      if (!previewUrl || !cropContainer) {
        resolve(raw instanceof File ? raw : new File([raw], `sign_${Date.now()}.jpg`, { type: 'image/jpeg' }));
        return;
      }

      const img = new Image();
      img.onload = () => {
        const rect = cropContainer.getBoundingClientRect();
        if (rect.width === 0 || rect.height === 0) {
          resolve(raw instanceof File ? raw : new File([raw], `sign_${Date.now()}.jpg`, { type: 'image/jpeg' }));
          return;
        }

        const scaleX = img.naturalWidth / rect.width;
        const scaleY = img.naturalHeight / rect.height;

        const sx = Math.max(0, cropX * scaleX);
        const sy = Math.max(0, cropY * scaleY);
        const sWidth = Math.min(img.naturalWidth - sx, cropSize * scaleX);
        const sHeight = Math.min(img.naturalHeight - sy, cropSize * scaleY);
        const sSquare = Math.min(sWidth, sHeight);

        const targetDim = 512;
        const canvas = document.createElement('canvas');
        canvas.width = targetDim;
        canvas.height = targetDim;
        const ctx = canvas.getContext('2d');

        ctx.drawImage(img, sx, sy, sSquare, sSquare, 0, 0, targetDim, targetDim);

        canvas.toBlob(
          (blob) => {
            if (blob) {
              const file = new File([blob], `cropped_sign_${Date.now()}.jpg`, { type: 'image/jpeg' });
              resolve(file);
            } else {
              reject(new Error('Kırpma işlemi başarısız oldu.'));
            }
          },
          'image/jpeg',
          0.92
        );
      };
      img.onerror = () => reject(new Error('Görsel yüklenemedi.'));
      img.src = previewUrl;
    });
  }

  // Çekimi sıfırla / yeniden dene
  function resetCapture() {
    if (previewUrl) {
      URL.revokeObjectURL(previewUrl);
      previewUrl = null;
    }
    capturedBlob = null;
    selectedFile = null;
    latestCroppedFile = null;
    aiResult = null;
    aiError = '';
    aiChecking = false;
    showWarningConfirm = false;
    isDraggingCrop = false;
    isResizingCrop = false;
    cancelCountdown();

    if (captureMode === 'camera' && cameraActive && videoElement && mediaStream) {
      if (videoElement.srcObject !== mediaStream) {
        videoElement.srcObject = mediaStream;
      }
      videoElement.play().catch(() => {});
    }
  }

  function handleRetake() {
    resetCapture();
    if (captureMode === 'camera' && (!cameraActive || !mediaStream)) {
      startCamera();
    }
  }

  export function startRetakeForSign(label) {
    signLabel = label || '';
    errorMessage = '';
    successMessage = `"${signLabel}" işareti için yeni fotoğraf çekebilirsiniz.`;
    captureMode = 'camera';
    resetCapture();
    startCamera();
  }

  // Pakete ekleme butonu tıklandığında: Sadece el karesi kırpılır, taslak pakete kaydedilir ve AI arka planda kuyruğa alınır
  async function handleSubmit() {
    errorMessage = '';
    successMessage = '';

    if (!signLabel.trim()) {
      errorMessage = 'Lütfen yaptığınız işaretin adını yazınız (Örn: Merhaba, Teşekkürler).';
      return;
    }

    const fileToUpload = captureMode === 'camera' ? capturedBlob : selectedFile;
    if (!fileToUpload) {
      errorMessage = 'Lütfen bir fotoğraf çekiniz veya yükleyiniz.';
      return;
    }

    loading = true;

    try {
      // Yalnızca seçilen el karesini kırp ve hazırla
      const croppedFile = await getCroppedFile();
      const currentLabel = signLabel.trim();

      // Taslak pakete kaydet, AI analizi arka planda çalışır
      await uploadSubmission(currentLabel, croppedFile, null);
      successMessage = `"${currentLabel}" görseli aktif pakete eklendi. Yapay zeka ön kontrolü başlatıldı.`;
      signLabel = '';
      resetCapture();
      dispatch('uploaded');
    } catch (err) {
      errorMessage = err.message || 'Fotoğraf yüklenirken bir hata oluştu.';
    } finally {
      loading = false;
    }
  }

  onDestroy(() => {
    stopCamera();
    if (previewUrl) {
      URL.revokeObjectURL(previewUrl);
    }
  });
</script>

<div class="upload-card">
  <div class="card-header">
    <div>
      <div class="title-with-badge">
        <h3>İşaret Görseli Kaydı</h3>
        <span class="quota-pill {isLimitReached ? 'full' : ''}">
          {isLimitReached ? 'PAKET DOLDU (12/12)' : `PAKET KAPASİTESİ: ${pendingCount} / 12`}
        </span>
      </div>
      <p class="subtitle">
        Çektiğiniz fotoğraflar doğrudan hakeme gitmez; önce aktif paketinize eklenir ve kalite skoru hesaplanır.
      </p>
    </div>

    {#if !isLimitReached}
      <div class="mode-toggle">
        <button
          type="button"
          class="mode-btn {captureMode === 'camera' ? 'active' : ''}"
          on:click={() => handleModeChange('camera')}
        >
          Kamera İle Çek
        </button>
        <button
          type="button"
          class="mode-btn {captureMode === 'file' ? 'active' : ''}"
          on:click={() => handleModeChange('file')}
        >
          Dosyadan Yükle
        </button>
      </div>
    {/if}
  </div>

  {#if successMessage}
    <div class="gov-alert success">
      <span>{successMessage}</span>
    </div>
  {/if}

  {#if errorMessage}
    <div class="gov-alert error">
      <span>{errorMessage}</span>
    </div>
  {/if}

  {#if isLimitReached}
    <div class="limit-box">
      <div class="limit-content">
        <h4>Paket Kapasitesi Doldu (12 / 12)</h4>
        <p>
          Mevcut paketinizde azami <strong>12 adet fotoğraf</strong> sınırına ulaşıldı.
        </p>
        <span class="limit-desc">
          Yeni paket ancak hakem mevcut paketinizi değerlendirdikten sonra açılacaktır. Henüz göndermediyseniz aşağıdaki paket dosyasından "Paketi Hakeme Gönder" butonuna basınız.
        </span>
      </div>
    </div>
  {:else}
    <form on:submit|preventDefault={handleSubmit} class="form">
      <div class="form-group">
        <label for="sign-label">İşaret Adı / Etiketi <span class="required">*</span></label>
        <input
          id="sign-label"
          type="text"
          placeholder="Örn: Merhaba, Teşekkür, Su, Ev..."
          bind:value={signLabel}
          disabled={loading}
          class="text-input"
          required
        />
      </div>

      <div class="capture-area">
        <canvas bind:this={canvasElement} style="display: none;"></canvas>

        {#if previewUrl}
          <div class="cropper-wrapper">
            <div
              class="crop-container"
              role="region"
              aria-label="El işareti kırpma alanı"
              bind:this={cropContainer}
              on:pointermove={handleCropPointerMove}
              on:pointerup={handleCropPointerUp}
              on:pointercancel={handleCropPointerUp}
            >
              <img
                bind:this={previewImageElement}
                src={previewUrl}
                alt="İşaret Önizlemesi"
                class="crop-base-img"
                on:load={initCropBox}
              />

              <div
                class="crop-box"
                role="group"
                aria-label="El odak alanı karesi"
                style="left: {cropX}px; top: {cropY}px; width: {cropSize}px; height: {cropSize}px;"
                on:pointerdown={startCropDrag}
              >
                <div class="crop-grid">
                  <div class="crop-grid-line h1"></div>
                  <div class="crop-grid-line h2"></div>
                  <div class="crop-grid-line v1"></div>
                  <div class="crop-grid-line v2"></div>
                </div>
                <span class="crop-tag">Kırpma Alanı</span>

                <div
                  class="crop-resize-handle"
                  role="slider"
                  tabindex="0"
                  aria-label="Kare boyutunu ayarla"
                  aria-valuenow={cropPercent}
                  aria-valuemin="30"
                  aria-valuemax="95"
                  on:pointerdown={startCropResize}
                  title="Kare boyutunu ayarlamak için sürükleyiniz"
                ></div>
              </div>
            </div>

            <div class="crop-toolbar">
              <div class="crop-preview-col">
                <span class="toolbar-label">Önizleme:</span>
                <div class="crop-thumb-frame">
                  <canvas bind:this={cropPreviewCanvas} width="128" height="128" class="crop-thumb-canvas"></canvas>
                </div>
              </div>

              <div class="crop-controls-col">
                <div class="slider-row">
                  <label for="crop-slider">Çerçeve Boyutu: <strong>%{cropPercent}</strong></label>
                  <input
                    id="crop-slider"
                    type="range"
                    min="30"
                    max="95"
                    bind:value={cropPercent}
                    on:input={handleCropSliderChange}
                    class="crop-range-slider"
                  />
                </div>
                <div class="tool-btns-row">
                  <button type="button" class="btn btn-sm-outline" on:click={centerCropBox}>
                    Ortala
                  </button>
                  <button type="button" class="btn btn-sm-outline" on:click={handleRetake}>
                    {captureMode === 'camera' ? 'Yeniden Çek' : 'Farklı Görsel Seç'}
                  </button>
                </div>
                <p class="crop-hint">
                  Çerçeveyi el işaretinin üzerine getiriniz. Yalnızca bu kare veri setine aktarılacaktır.
                </p>
              </div>
            </div>
          </div>
        {/if}

        {#if captureMode === 'camera'}
          <div class="camera-wrapper" style={previewUrl ? 'display: none;' : ''}>
            {#if cameraError}
              <div class="camera-error">
                <p>{cameraError}</p>
                <button type="button" class="btn secondary" on:click={startCamera}>
                  Tekrar Dene
                </button>
              </div>
            {:else if !cameraActive}
              <div class="camera-idle">
                <p>Kamera erişimini başlatarak işaret fotoğrafı çekebilirsiniz.</p>
                <button type="button" class="btn primary" on:click={startCamera}>
                  Kamerayı Başlat
                </button>
              </div>
            {:else}
              <div class="video-container">
                <video
                  bind:this={videoElement}
                  autoplay
                  playsinline
                  muted
                  class="live-video"
                ></video>

                <div class="camera-hand-guide">
                  <div class="guide-square">
                    <span class="guide-label">İşaret Alanı Kılavuzu</span>
                  </div>
                </div>

                {#if isCountingDown}
                  <div class="countdown-overlay">
                    <div class="countdown-circle">
                      <span class="countdown-number">{countdownSeconds}</span>
                    </div>
                    <p class="countdown-hint">İşaret pozisyonunu koruyunuz.</p>
                    <button type="button" class="cancel-timer-btn" on:click={cancelCountdown}>
                      İptal
                    </button>
                  </div>
                {/if}

                {#if !isCountingDown}
                  <div class="video-controls">
                    <button
                      type="button"
                      class="btn timer-btn"
                      on:click={startCountdownCapture}
                    >
                      5 Sn Sayaç İle Çek
                    </button>
                    <button
                      type="button"
                      class="btn instant-btn"
                      on:click={captureSnapshot}
                      title="Sayaçsız doğrudan çek"
                    >
                      Anlık Çekim
                    </button>
                  </div>
                {/if}
              </div>
            {/if}
          </div>
        {:else if !previewUrl}
          <div class="file-wrapper">
            <label class="file-dropzone">
              <input
                type="file"
                accept="image/jpeg,image/png,image/webp"
                on:change={handleFileSelect}
                class="file-input"
              />
              <span class="dropzone-text">Görsel seçmek için tıklayınız veya sürükleyiniz</span>
              <span class="dropzone-sub">Desteklenen: JPG, PNG, WebP (Azami 10MB)</span>
            </label>
          </div>
        {/if}
      </div>

      <div class="submit-action">
        {#if previewUrl}
          <button
            type="button"
            class="btn retake-alt-btn"
            on:click={handleRetake}
            disabled={loading}
          >
            İptal ve Yeniden Çek
          </button>
        {/if}
        <button
          type="submit"
          class="btn submit-btn"
          disabled={loading || (!capturedBlob && !selectedFile)}
        >
          {#if loading}
            Pakete Ekleniyor...
          {:else}
            Pakete Ekle
          {/if}
        </button>
      </div>
    </form>
  {/if}
</div>

<style>
  .upload-card {
    background: #ffffff;
    padding: 24px;
    border-radius: 4px;
    border: 1px solid #cbd5e1;
    box-shadow: 0 1px 3px rgba(0, 0, 0, 0.05);
    margin-bottom: 20px;
  }

  .card-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    flex-wrap: wrap;
    gap: 16px;
    margin-bottom: 16px;
    border-bottom: 1px solid #e2e8f0;
    padding-bottom: 14px;
  }

  .title-with-badge {
    display: flex;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
    margin-bottom: 4px;
  }

  h3 {
    margin: 0;
    font-size: 16px;
    font-weight: 700;
    color: #0f172a;
    letter-spacing: -0.01em;
  }

  .quota-pill {
    display: inline-flex;
    align-items: center;
    padding: 2px 8px;
    border-radius: 3px;
    font-size: 11px;
    font-weight: 700;
    background: #f1f5f9;
    color: #334155;
    border: 1px solid #cbd5e1;
    letter-spacing: 0.04em;
  }

  .quota-pill.full {
    background: #fff7ed;
    color: #c2410c;
    border-color: #fed7aa;
  }

  .subtitle {
    margin: 0;
    font-size: 13px;
    color: #64748b;
  }

  /* Limit Kutusu */
  .limit-box {
    background: #fff7ed;
    border: 1px solid #fed7aa;
    border-radius: 4px;
    padding: 16px;
    margin-top: 10px;
  }

  .limit-content h4 {
    margin: 0 0 4px;
    font-size: 14px;
    font-weight: 700;
    color: #9a3412;
  }

  .limit-content p {
    margin: 0 0 4px;
    font-size: 13px;
    color: #7c2d12;
    line-height: 1.5;
  }

  .limit-desc {
    font-size: 12px;
    color: #9a3412;
  }

  .mode-toggle {
    display: flex;
    background: #e2e8f0;
    padding: 3px;
    border-radius: 4px;
    gap: 2px;
  }

  .mode-btn {
    padding: 6px 14px;
    border: none;
    background: transparent;
    border-radius: 3px;
    font-size: 12px;
    font-weight: 600;
    color: #475569;
    cursor: pointer;
    transition: background-color 0.15s, color 0.15s;
  }

  .mode-btn.active {
    background: #0f172a;
    color: #ffffff;
  }

  .form {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }

  .form-group {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  label {
    font-size: 12px;
    font-weight: 600;
    color: #334155;
    text-transform: uppercase;
    letter-spacing: 0.03em;
  }

  .required {
    color: #b91c1c;
  }

  .text-input {
    padding: 9px 12px;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    font-size: 14px;
    color: #0f172a;
    background: #ffffff;
    outline: none;
    transition: border-color 0.15s;
  }

  .text-input:focus {
    border-color: #0f172a;
    box-shadow: 0 0 0 1px #0f172a;
  }

  .capture-area {
    min-height: 280px;
    border-radius: 4px;
    background: #f8fafc;
    border: 1px solid #cbd5e1;
    overflow: hidden;
    position: relative;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  /* Kamera Alanı */
  .camera-wrapper {
    width: 100%;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 16px;
  }

  .camera-idle,
  .camera-error {
    text-align: center;
    padding: 32px 16px;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 12px;
  }

  .camera-idle p,
  .camera-error p {
    font-size: 13px;
    color: #64748b;
    margin: 0;
  }

  .video-container {
    position: relative;
    width: 100%;
    max-width: 640px;
    aspect-ratio: 4 / 3;
    background: #0f172a;
    border-radius: 4px;
    overflow: hidden;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .live-video {
    width: 100%;
    height: 100%;
    object-fit: cover;
    transform: scaleX(-1);
  }

  /* Sayaç Efekti */
  .countdown-overlay {
    position: absolute;
    inset: 0;
    background: rgba(15, 23, 42, 0.7);
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 12px;
    z-index: 10;
  }

  .countdown-circle {
    width: 80px;
    height: 80px;
    border-radius: 50%;
    background: #0f172a;
    border: 2px solid #ffffff;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .countdown-number {
    font-size: 36px;
    font-weight: 700;
    color: #ffffff;
  }

  .countdown-hint {
    color: #f8fafc;
    font-size: 13px;
    font-weight: 500;
    margin: 0;
  }

  .cancel-timer-btn {
    background: rgba(255, 255, 255, 0.15);
    color: #ffffff;
    border: 1px solid rgba(255, 255, 255, 0.3);
    padding: 5px 12px;
    border-radius: 3px;
    font-size: 11px;
    cursor: pointer;
  }

  .cancel-timer-btn:hover {
    background: rgba(255, 255, 255, 0.25);
  }

  /* Kamera Pozisyon Kılavuzu */
  .camera-hand-guide {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    pointer-events: none;
    z-index: 4;
  }

  .guide-square {
    width: 220px;
    height: 220px;
    border: 2px dashed rgba(255, 255, 255, 0.7);
    border-radius: 4px;
    display: flex;
    align-items: flex-end;
    justify-content: center;
    padding-bottom: 8px;
  }

  .guide-label {
    background: rgba(15, 23, 42, 0.85);
    color: #f8fafc;
    font-size: 10px;
    font-weight: 600;
    padding: 3px 8px;
    border-radius: 3px;
    letter-spacing: 0.03em;
  }

  .video-controls {
    position: absolute;
    bottom: 14px;
    display: flex;
    gap: 10px;
    z-index: 5;
  }

  .timer-btn {
    background: #0f172a;
    border: 1px solid rgba(255, 255, 255, 0.3);
    color: #ffffff;
    padding: 9px 16px;
    border-radius: 4px;
    font-weight: 600;
    font-size: 13px;
  }

  .timer-btn:hover {
    background: #1e293b;
  }

  .instant-btn {
    background: #ffffff;
    border: 1px solid #cbd5e1;
    color: #0f172a;
    padding: 9px 14px;
    border-radius: 4px;
    font-weight: 600;
    font-size: 13px;
  }

  .instant-btn:hover {
    background: #f1f5f9;
  }

  /* Kırpma Arayüzü */
  .cropper-wrapper {
    width: 100%;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 12px;
    padding: 12px;
  }

  .crop-container {
    position: relative;
    width: 100%;
    max-width: 640px;
    aspect-ratio: 4 / 3;
    background: #0f172a;
    border-radius: 4px;
    overflow: hidden;
    user-select: none;
    touch-action: none;
  }

  .crop-base-img {
    width: 100%;
    height: 100%;
    object-fit: contain;
    display: block;
    pointer-events: none;
  }

  .crop-box {
    position: absolute;
    border: 2px solid #ffffff;
    box-shadow: 0 0 0 9999px rgba(15, 23, 42, 0.7);
    border-radius: 2px;
    cursor: move;
    box-sizing: border-box;
    touch-action: none;
  }

  .crop-grid {
    position: absolute;
    inset: 0;
    pointer-events: none;
  }

  .crop-grid-line {
    position: absolute;
    background: rgba(255, 255, 255, 0.3);
  }

  .crop-grid-line.h1 { top: 33.3%; left: 0; right: 0; height: 1px; }
  .crop-grid-line.h2 { top: 66.6%; left: 0; right: 0; height: 1px; }
  .crop-grid-line.v1 { left: 33.3%; top: 0; bottom: 0; width: 1px; }
  .crop-grid-line.v2 { left: 66.6%; top: 0; bottom: 0; width: 1px; }

  .crop-tag {
    position: absolute;
    top: 4px;
    left: 4px;
    background: rgba(15, 23, 42, 0.85);
    color: #ffffff;
    font-size: 10px;
    font-weight: 600;
    padding: 2px 6px;
    border-radius: 2px;
    pointer-events: none;
    letter-spacing: 0.03em;
  }

  .crop-resize-handle {
    position: absolute;
    right: -6px;
    bottom: -6px;
    width: 14px;
    height: 14px;
    background: #ffffff;
    border: 2px solid #0f172a;
    cursor: nwse-resize;
    touch-action: none;
    z-index: 10;
  }

  .crop-toolbar {
    width: 100%;
    max-width: 640px;
    display: flex;
    align-items: center;
    gap: 16px;
    background: #ffffff;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 12px 16px;
    box-sizing: border-box;
    flex-wrap: wrap;
  }

  .crop-preview-col {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 4px;
  }

  .toolbar-label {
    font-size: 10px;
    font-weight: 700;
    color: #64748b;
    text-transform: uppercase;
    letter-spacing: 0.05em;
  }

  .crop-thumb-frame {
    width: 64px;
    height: 64px;
    border-radius: 2px;
    border: 1px solid #cbd5e1;
    overflow: hidden;
    background: #0f172a;
  }

  .crop-thumb-canvas {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }

  .crop-controls-col {
    flex: 1;
    min-width: 240px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .slider-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    font-size: 12px;
    color: #334155;
    font-weight: 600;
  }

  .crop-range-slider {
    flex: 1;
    accent-color: #0f172a;
    cursor: pointer;
  }

  .tool-btns-row {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }

  .btn-sm-outline {
    background: #f8fafc;
    color: #334155;
    border: 1px solid #cbd5e1;
    font-size: 12px;
    font-weight: 600;
    padding: 5px 10px;
    border-radius: 3px;
    cursor: pointer;
    transition: background-color 0.15s;
  }

  .btn-sm-outline:hover {
    background: #e2e8f0;
  }

  .crop-hint {
    margin: 0;
    font-size: 11px;
    color: #64748b;
    line-height: 1.4;
  }

  /* Dosya Seçim Alanı */
  .file-wrapper {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .file-dropzone {
    width: 100%;
    padding: 40px 20px;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    cursor: pointer;
    text-align: center;
  }

  .file-input {
    display: none;
  }

  .dropzone-text {
    font-size: 14px;
    font-weight: 600;
    color: #0f172a;
  }

  .dropzone-sub {
    font-size: 12px;
    color: #64748b;
    margin-top: 4px;
  }

  /* Butonlar & Aksiyon */
  .btn {
    border: none;
    cursor: pointer;
    font-family: inherit;
    transition: background-color 0.15s, opacity 0.15s;
  }

  .btn.primary {
    background: #0f172a;
    color: #ffffff;
    padding: 9px 18px;
    border-radius: 4px;
    font-weight: 600;
    font-size: 13px;
  }

  .btn.secondary {
    background: #f1f5f9;
    border: 1px solid #cbd5e1;
    color: #334155;
    padding: 8px 16px;
    border-radius: 4px;
    font-weight: 600;
    font-size: 13px;
  }

  .submit-action {
    display: flex;
    justify-content: flex-end;
    gap: 10px;
    flex-wrap: wrap;
    align-items: center;
    border-top: 1px solid #e2e8f0;
    padding-top: 14px;
  }

  .submit-btn {
    background: #0f172a;
    color: #ffffff;
    font-size: 14px;
    font-weight: 600;
    padding: 10px 24px;
    border-radius: 4px;
    border: 1px solid #0f172a;
  }

  .submit-btn:hover:not(:disabled) {
    background: #1e293b;
  }

  .submit-btn:disabled {
    background: #94a3b8;
    border-color: #94a3b8;
    cursor: not-allowed;
  }

  .retake-alt-btn {
    background: #ffffff;
    color: #334155;
    border: 1px solid #cbd5e1;
    font-size: 13px;
    font-weight: 600;
    padding: 10px 18px;
    border-radius: 4px;
  }

  .retake-alt-btn:hover:not(:disabled) {
    background: #f1f5f9;
  }
</style>
