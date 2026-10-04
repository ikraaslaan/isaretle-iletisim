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

  // Hakeme gönderme butonu tıklandığında: Sadece el karesi kırpılır ve hemen sunucuya yüklenir, AI arka planda kuyruğa alınır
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

      // Arka plan kuyruğuna gönder (Kullanıcı yapay zekayı beklemez, hemen yeni fotoğraf çekebilir)
      await uploadSubmission(currentLabel, croppedFile, null);

      successMessage = `🎉 "${currentLabel}" fotoğrafı başarıyla yüklendi! Yapay zeka arka planda inceliyor, hemen yeni fotoğraf çekebilirsiniz.`;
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
        <h3>📸 Yeni İşaret Fotoğrafı Yükle</h3>
        <span class="quota-pill {isLimitReached ? 'full' : ''}">
          {isLimitReached ? '🛑 Kota Doldu (12/12)' : `Kalan Hak: ${remainingQuota}/12`}
        </span>
      </div>
      <p class="subtitle">
        Kameranızla 5 saniye geri sayımla işaretinizi yapın veya cihazınızdan fotoğraf seçin.
      </p>
    </div>

    {#if !isLimitReached}
      <!-- Mod Seçimi Butonları -->
      <div class="mode-toggle">
        <button
          type="button"
          class="mode-btn {captureMode === 'camera' ? 'active' : ''}"
          on:click={() => handleModeChange('camera')}
        >
          📷 Kamera
        </button>
        <button
          type="button"
          class="mode-btn {captureMode === 'file' ? 'active' : ''}"
          on:click={() => handleModeChange('file')}
        >
          📁 Dosya Seç
        </button>
      </div>
    {/if}
  </div>

  {#if successMessage}
    <div class="alert success">
      <span>🎉 {successMessage}</span>
    </div>
  {/if}

  {#if errorMessage}
    <div class="alert error">
      <span>⚠️ {errorMessage}</span>
    </div>
  {/if}

  {#if isLimitReached}
    <!-- 12 Fotoğraf Sınırı Uyarı Kutusu -->
    <div class="limit-box">
      <span class="limit-icon">🛑</span>
      <div class="limit-content">
        <h4>İnceleme Kotası Doldu (12 / 12)</h4>
        <p>
          Onaylanmayan veya reddedilmeyen (incelemede olan) maksimum <strong>12 adet fotoğraf</strong> sınırına ulaştınız.
        </p>
        <span class="limit-desc">
          Hakemler mevcut yüklemelerinizi değerlendirip onaylayana veya reddedene kadar yeni fotoğraf çekemez ve yükleyemezsiniz.
        </span>
      </div>
    </div>
  {:else}
    <form on:submit|preventDefault={handleSubmit} class="form">
    <!-- İşaret Adı Girişi -->
    <div class="form-group">
      <label for="sign-label">Hangi İşareti Yaptınız? <span class="required">*</span></label>
      <input
        id="sign-label"
        type="text"
        placeholder="Örn: Merhaba, Teşekkür Ederim, Su, Ev..."
        bind:value={signLabel}
        disabled={loading}
        class="text-input"
        required
      />
    </div>

    <!-- Kamera veya Dosya veya Kırpma Alanı -->
    <div class="capture-area">
      <!-- Çizim için gizli canvas -->
      <canvas bind:this={canvasElement} style="display: none;"></canvas>

      {#if previewUrl}
        <!-- 📐 El İşareti Kırpma / Kare Seçim Arayüzü -->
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

            <!-- Sürüklenebilir & Boyutlandırılabilir Kırpma Karesi -->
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
              <span class="crop-tag">✋ El Alanı (Sürükleyin)</span>

              <!-- Sağ alt boyutlandırma tutamacı -->
              <div
                class="crop-resize-handle"
                role="slider"
                tabindex="0"
                aria-label="Kare boyutunu ayarla"
                aria-valuenow={cropPercent}
                aria-valuemin="30"
                aria-valuemax="95"
                on:pointerdown={startCropResize}
                title="Kareyi boyutlandırmak için çekiniz"
              ></div>
            </div>
          </div>

          <!-- Kırpma Kontrol ve Canlı Önizleme Çubuğu -->
          <div class="crop-toolbar">
            <div class="crop-preview-col">
              <span class="toolbar-label">🔍 Odaklanan El:</span>
              <div class="crop-thumb-frame">
                <canvas bind:this={cropPreviewCanvas} width="128" height="128" class="crop-thumb-canvas"></canvas>
              </div>
            </div>

            <div class="crop-controls-col">
              <div class="slider-row">
                <label for="crop-slider">📐 Kare Boyutu: <strong>%{cropPercent}</strong></label>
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
                  🎯 Ortala
                </button>
                <button type="button" class="btn btn-sm-outline" on:click={handleRetake}>
                  🔄 {captureMode === 'camera' ? 'Yeniden Çek' : 'Başka Fotoğraf Seç'}
                </button>
              </div>
              <p class="crop-hint">
                💡 Sarı kareyi el işaretinizin üzerine getiriniz. Yalnızca bu kare yapay zekaya ve hakeme iletilecektir.
              </p>
            </div>
          </div>
        </div>
      {/if}

      {#if captureMode === 'camera'}
        <!-- Canlı Kamera Kapsayıcısı (Kamera akışının kopmaması için DOM'da tutulur) -->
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
              <span class="idle-icon">📹</span>
              <p>Kameranızı açarak 5 saniyelik zamanlayıcı ile fotoğraf çekebilirsiniz.</p>
              <button type="button" class="btn primary" on:click={startCamera}>
                Kamerayı Başlat
              </button>
            </div>
          {:else}
            <!-- Canlı Kamera Kutusu (Video ve Butonlar Birlikte) -->
            <div class="video-container">
              <video
                bind:this={videoElement}
                autoplay
                playsinline
                muted
                class="live-video"
              ></video>

              <!-- El Pozisyon Kılavuz Çerçevesi -->
              <div class="camera-hand-guide">
                <div class="guide-square">
                  <span class="guide-label">✋ El İşaretinizi Buraya Getirin</span>
                </div>
              </div>

              <!-- Geri Sayım Rozeti / Animasyonu -->
              {#if isCountingDown}
                <div class="countdown-overlay">
                  <div class="countdown-circle">
                    <span class="countdown-number">{countdownSeconds}</span>
                  </div>
                  <p class="countdown-hint">Ellerinizi yerleştirin ve pozunuzu koruyun!</p>
                  <button type="button" class="cancel-timer-btn" on:click={cancelCountdown}>
                    İptal Et
                  </button>
                </div>
              {/if}

              <!-- Kamera Çekim Kontrolleri -->
              {#if !isCountingDown}
                <div class="video-controls">
                  <button
                    type="button"
                    class="btn timer-btn"
                    on:click={startCountdownCapture}
                  >
                    ⏱️ 5 Saniyelik Sayaç ile Çek
                  </button>
                  <button
                    type="button"
                    class="btn instant-btn"
                    on:click={captureSnapshot}
                    title="Sayaçsız hemen çek"
                  >
                    📸 Hemen Çek
                  </button>
                </div>
              {/if}
            </div>
          {/if}
        </div>
      {:else if !previewUrl}
        <!-- Dosya Yükleme Dropzone -->
        <div class="file-wrapper">
          <label class="file-dropzone">
            <input
              type="file"
              accept="image/jpeg,image/png,image/webp"
              on:change={handleFileSelect}
              class="file-input"
            />
            <span class="dropzone-icon">🖼️</span>
            <span class="dropzone-text">Fotoğraf seçmek için tıklayın veya sürükleyin</span>
            <span class="dropzone-sub">Desteklenen: JPG, PNG, WebP (Maksimum 10MB)</span>
          </label>
        </div>
      {/if}
    </div>

    <!-- Gönderim Aksiyon Butonları -->
    <div class="submit-action">
      {#if previewUrl}
        <button
          type="button"
          class="btn retake-alt-btn"
          on:click={handleRetake}
          disabled={loading}
        >
          🔄 Yeniden Çek
        </button>
      {/if}
      <button
        type="submit"
        class="btn submit-btn"
        disabled={loading || (!capturedBlob && !selectedFile)}
      >
        {#if loading}
          ⏳ Yükleniyor...
        {:else}
          🚀 Hakeme Gönder
        {/if}
      </button>
    </div>
  </form>
  {/if}
</div>

<style>
  .upload-card {
    background: white;
    padding: 28px;
    border-radius: 16px;
    border: 1px solid #e2e8f0;
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.04);
    margin-bottom: 24px;
  }

  .card-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    flex-wrap: wrap;
    gap: 16px;
    margin-bottom: 20px;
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
    font-size: 20px;
    color: #0f172a;
  }

  .quota-pill {
    display: inline-flex;
    align-items: center;
    padding: 3px 10px;
    border-radius: 20px;
    font-size: 12px;
    font-weight: 700;
    background: #e0f2fe;
    color: #0369a1;
    border: 1px solid #bae6fd;
  }

  .quota-pill.full {
    background: #fee2e2;
    color: #b91c1c;
    border-color: #fecaca;
  }

  .subtitle {
    margin: 0;
    font-size: 14px;
    color: #64748b;
  }

  /* Limit Kutusu */
  .limit-box {
    display: flex;
    align-items: flex-start;
    gap: 16px;
    background: #fffbeb;
    border: 1px solid #fde68a;
    border-radius: 12px;
    padding: 20px;
    margin-top: 10px;
  }

  .limit-icon {
    font-size: 32px;
    line-height: 1;
  }

  .limit-content h4 {
    margin: 0 0 6px;
    font-size: 16px;
    color: #92400e;
  }

  .limit-content p {
    margin: 0 0 4px;
    font-size: 14px;
    color: #78350f;
    line-height: 1.5;
  }

  .limit-desc {
    font-size: 13px;
    color: #b45309;
    font-style: italic;
  }

  .mode-toggle {
    display: flex;
    background: #f1f5f9;
    padding: 4px;
    border-radius: 10px;
    gap: 4px;
  }

  .mode-btn {
    padding: 8px 16px;
    border: none;
    background: transparent;
    border-radius: 8px;
    font-size: 13px;
    font-weight: 600;
    color: #64748b;
    cursor: pointer;
    transition: all 0.2s;
  }

  .mode-btn.active {
    background: white;
    color: #0284c7;
    box-shadow: 0 1px 4px rgba(0, 0, 0, 0.08);
  }

  .form {
    display: flex;
    flex-direction: column;
    gap: 20px;
  }

  .form-group {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  label {
    font-size: 14px;
    font-weight: 600;
    color: #334155;
  }

  .required {
    color: #ef4444;
  }

  .text-input {
    padding: 12px 16px;
    border: 1px solid #cbd5e1;
    border-radius: 10px;
    font-size: 15px;
    color: #0f172a;
    outline: none;
    transition: border-color 0.2s, box-shadow 0.2s;
  }

  .text-input:focus {
    border-color: #0284c7;
    box-shadow: 0 0 0 3px rgba(2, 132, 199, 0.15);
  }

  .capture-area {
    min-height: 280px;
    border-radius: 14px;
    background: #f8fafc;
    border: 2px dashed #cbd5e1;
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
  }

  .camera-idle,
  .camera-error {
    text-align: center;
    padding: 40px 20px;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 12px;
  }

  .idle-icon {
    font-size: 48px;
  }

  .video-container {
    position: relative;
    width: 100%;
    max-width: 640px;
    aspect-ratio: 4 / 3;
    background: #000;
    border-radius: 10px;
    overflow: hidden;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .live-video {
    width: 100%;
    height: 100%;
    object-fit: cover;
    transform: scaleX(-1); /* Ayna efekti */
  }

  /* 5 Saniyelik Sayaç Efekti */
  .countdown-overlay {
    position: absolute;
    inset: 0;
    background: rgba(15, 23, 42, 0.65);
    backdrop-filter: blur(2px);
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 16px;
    z-index: 10;
  }

  .countdown-circle {
    width: 110px;
    height: 110px;
    border-radius: 50%;
    background: #0284c7;
    display: flex;
    align-items: center;
    justify-content: center;
    box-shadow: 0 0 30px rgba(2, 132, 199, 0.8);
    animation: pulse 1s infinite;
  }

  @keyframes pulse {
    0% {
      transform: scale(0.95);
      box-shadow: 0 0 20px rgba(2, 132, 199, 0.6);
    }
    50% {
      transform: scale(1.1);
      box-shadow: 0 0 40px rgba(2, 132, 199, 0.9);
    }
    100% {
      transform: scale(0.95);
      box-shadow: 0 0 20px rgba(2, 132, 199, 0.6);
    }
  }

  .countdown-number {
    font-size: 54px;
    font-weight: 800;
    color: white;
  }

  .countdown-hint {
    color: white;
    font-size: 15px;
    font-weight: 600;
    text-shadow: 0 2px 4px rgba(0, 0, 0, 0.5);
    margin: 0;
  }

  .cancel-timer-btn {
    background: rgba(255, 255, 255, 0.2);
    color: white;
    border: 1px solid rgba(255, 255, 255, 0.4);
    padding: 6px 14px;
    border-radius: 20px;
    font-size: 12px;
    cursor: pointer;
  }

  .cancel-timer-btn:hover {
    background: rgba(255, 255, 255, 0.3);
  }

  /* Canlı Kamera El Pozisyon Kılavuzu */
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
    border: 2px dashed rgba(56, 189, 248, 0.7);
    border-radius: 16px;
    box-shadow: 0 0 20px rgba(56, 189, 248, 0.2);
    display: flex;
    align-items: flex-end;
    justify-content: center;
    padding-bottom: 8px;
    animation: guideBreathe 3s infinite ease-in-out;
  }

  @keyframes guideBreathe {
    0%, 100% { border-color: rgba(56, 189, 248, 0.5); transform: scale(1); }
    50% { border-color: rgba(56, 189, 248, 0.9); transform: scale(1.02); }
  }

  .guide-label {
    background: rgba(15, 23, 42, 0.75);
    color: #bae6fd;
    font-size: 11px;
    font-weight: 600;
    padding: 3px 8px;
    border-radius: 6px;
  }

  .video-controls {
    position: absolute;
    bottom: 16px;
    display: flex;
    gap: 12px;
    z-index: 5;
  }

  .timer-btn {
    background: #0284c7;
    color: white;
    padding: 12px 20px;
    border-radius: 30px;
    font-weight: 700;
    font-size: 14px;
    box-shadow: 0 4px 12px rgba(2, 132, 199, 0.4);
  }

  .timer-btn:hover {
    background: #0369a1;
  }

  .instant-btn {
    background: rgba(255, 255, 255, 0.9);
    color: #0f172a;
    padding: 12px 18px;
    border-radius: 30px;
    font-weight: 600;
    font-size: 13px;
  }

  .instant-btn:hover {
    background: white;
  }

  /* 📐 Kırpma Arayüzü */
  .cropper-wrapper {
    width: 100%;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 14px;
    padding: 10px 0;
  }

  .crop-container {
    position: relative;
    width: 100%;
    max-width: 640px;
    aspect-ratio: 4 / 3;
    background: #0f172a;
    border-radius: 12px;
    overflow: hidden;
    user-select: none;
    touch-action: none;
    box-shadow: 0 4px 16px rgba(0, 0, 0, 0.2);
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
    border: 2.5px solid #facc15;
    box-shadow: 0 0 0 9999px rgba(15, 23, 42, 0.65), 0 0 16px rgba(250, 204, 21, 0.35);
    border-radius: 6px;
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
    background: rgba(250, 204, 21, 0.3);
  }

  .crop-grid-line.h1 { top: 33.3%; left: 0; right: 0; height: 1px; }
  .crop-grid-line.h2 { top: 66.6%; left: 0; right: 0; height: 1px; }
  .crop-grid-line.v1 { left: 33.3%; top: 0; bottom: 0; width: 1px; }
  .crop-grid-line.v2 { left: 66.6%; top: 0; bottom: 0; width: 1px; }

  .crop-tag {
    position: absolute;
    top: 6px;
    left: 6px;
    background: rgba(0, 0, 0, 0.75);
    color: #facc15;
    font-size: 11px;
    font-weight: 700;
    padding: 2px 7px;
    border-radius: 4px;
    pointer-events: none;
    white-space: nowrap;
  }

  .crop-resize-handle {
    position: absolute;
    right: -7px;
    bottom: -7px;
    width: 22px;
    height: 22px;
    background: #facc15;
    border: 2px solid white;
    border-radius: 50%;
    cursor: nwse-resize;
    box-shadow: 0 2px 6px rgba(0, 0, 0, 0.4);
    touch-action: none;
    z-index: 10;
  }

  /* Kırpma Araç Çubuğu & Önizleme */
  .crop-toolbar {
    width: 100%;
    max-width: 640px;
    display: flex;
    align-items: center;
    gap: 16px;
    background: #f8fafc;
    border: 1px solid #e2e8f0;
    border-radius: 12px;
    padding: 14px 18px;
    box-sizing: border-box;
    flex-wrap: wrap;
  }

  .crop-preview-col {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
  }

  .toolbar-label {
    font-size: 11px;
    font-weight: 700;
    color: #475569;
    text-transform: uppercase;
    letter-spacing: 0.5px;
  }

  .crop-thumb-frame {
    width: 72px;
    height: 72px;
    border-radius: 8px;
    border: 2px solid #facc15;
    overflow: hidden;
    background: #0f172a;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.1);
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
    gap: 8px;
  }

  .slider-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    font-size: 13px;
    color: #334155;
    font-weight: 600;
  }

  .crop-range-slider {
    flex: 1;
    accent-color: #0284c7;
    cursor: pointer;
  }

  .tool-btns-row {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
  }

  .btn-sm-outline {
    background: white;
    color: #334155;
    border: 1px solid #cbd5e1;
    font-size: 12px;
    font-weight: 600;
    padding: 6px 12px;
    border-radius: 6px;
    cursor: pointer;
    transition: all 0.2s;
  }

  .btn-sm-outline:hover {
    background: #f1f5f9;
    border-color: #94a3b8;
  }

  .crop-hint {
    margin: 0;
    font-size: 12px;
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
    padding: 48px 24px;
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

  .dropzone-icon {
    font-size: 42px;
    margin-bottom: 8px;
  }

  .dropzone-text {
    font-size: 15px;
    font-weight: 600;
    color: #0284c7;
  }

  .dropzone-sub {
    font-size: 12px;
    color: #64748b;
    margin-top: 4px;
  }

  /* Butonlar & Genel */
  .btn {
    border: none;
    cursor: pointer;
    font-family: inherit;
    transition: all 0.2s;
  }

  .btn.primary {
    background: #0284c7;
    color: white;
    padding: 10px 20px;
    border-radius: 8px;
    font-weight: 600;
  }


  .submit-action {
    display: flex;
    justify-content: flex-end;
    gap: 12px;
    flex-wrap: wrap;
    align-items: center;
  }

  .submit-btn {
    background: #10b981;
    color: white;
    font-size: 15px;
    font-weight: 700;
    padding: 14px 28px;
    border-radius: 10px;
    box-shadow: 0 4px 12px rgba(16, 185, 129, 0.3);
  }

  .submit-btn:hover:not(:disabled) {
    background: #059669;
    transform: translateY(-1px);
  }

  .submit-btn:disabled {
    background: #94a3b8;
    box-shadow: none;
    cursor: not-allowed;
  }

  .retake-alt-btn {
    background: #f1f5f9;
    color: #334155;
    border: 1px solid #cbd5e1;
    font-size: 14px;
    font-weight: 600;
    padding: 12px 20px;
    border-radius: 10px;
  }

  .retake-alt-btn:hover:not(:disabled) {
    background: #e2e8f0;
  }

  @keyframes fadeIn {
    from { opacity: 0; transform: translateY(-4px); }
    to { opacity: 1; transform: translateY(0); }
  }

  .alert {
    padding: 12px 16px;
    border-radius: 10px;
    font-size: 14px;
    font-weight: 500;
  }

  .alert.success {
    background: #ecfdf5;
    color: #065f46;
    border: 1px solid #a7f3d0;
  }

  .alert.error {
    background: #fef2f2;
    color: #991b1b;
    border: 1px solid #fecaca;
  }
</style>
