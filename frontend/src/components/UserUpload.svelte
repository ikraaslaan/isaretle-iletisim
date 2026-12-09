<script>
  import { onMount, tick, onDestroy, createEventDispatcher } from 'svelte';
  import {
    uploadSubmission,
    checkPhotoWithAI,
    searchDictionary,
    getKVKKConsentStatus,
    acceptKVKKConsent,
  } from '../services/api.js';
  import VideoCapture from './VideoCapture.svelte';
  import KVKKConsentModal from './KVKKConsentModal.svelte';

  const dispatch = createEventDispatcher();

  export let pendingCount = 0;

  $: isLimitReached = pendingCount >= 12;
  $: remainingQuota = Math.max(0, 12 - pendingCount);

  // Limit dolduysa açık kamerayı durdur
  $: if (isLimitReached && cameraActive) {
    stopCamera();
  }

  let signLabel = '';
  let dominantHand = 'right'; // 'right', 'left', 'both'
  let captureMode = 'camera'; // 'camera', 'file' veya 'video'
  let videoCaptureComponent;

  // KVKK Açık Rıza Durumu
  let kvkkLoading = true;
  let kvkkAccepted = false;
  let kvkkVersion = 'v1.0';
  let kvkkCheckBox = false;
  let kvkkSaving = false;
  let showKVKKModal = false;

  async function loadKVKKStatus() {
    kvkkLoading = true;
    try {
      const status = await getKVKKConsentStatus();
      kvkkAccepted = Boolean(status?.accepted);
      kvkkVersion = status?.required_version || 'v1.0';
    } catch (err) {
      kvkkAccepted = false;
      errorMessage = err.message || 'KVKK onay durumu doğrulanamadı.';
    } finally {
      kvkkLoading = false;
    }
  }

  async function handleAcceptKVKK() {
    if (!kvkkCheckBox) {
      errorMessage = 'Lütfen devam etmek için KVKK açık rıza kutucuğunu işaretleyiniz.';
      return;
    }
    kvkkSaving = true;
    errorMessage = '';
    try {
      const res = await acceptKVKKConsent(kvkkVersion);
      kvkkAccepted = Boolean(res?.accepted);
      successMessage = `KVKK Aydınlatma ve Açık Rıza onayınız (${kvkkVersion}) kaydedildi. Artık veri yükleyebilirsiniz.`;
    } catch (err) {
      errorMessage = err.message || 'KVKK onayı kaydedilemedi.';
    } finally {
      kvkkSaving = false;
    }
  }

  // Sözlük (temiz_sozluk.json) Seçici State'leri
  const ALPHABET = ['TÜMÜ', 'A', 'B', 'C', 'D', 'E', 'F', 'G', 'H', 'I', 'J', 'K', 'L', 'M', 'N', 'O', 'P', 'R', 'S', 'T', 'U', 'V', 'Y', 'Z'];
  let dictOpen = false;
  let dictQuery = '';
  let activeLetter = 'TÜMÜ';
  let dictItems = [];
  let dictTotal = 0;
  let dictLoading = false;
  let urgentWords = [];
  let disabledWordsSet = new Set();
  let localDictCache = null; // Tarayıcı içi hızlı yedek önbellek
  let searchDebounceTimer = null;

  function normalizeTr(str) {
    if (!str) return '';
    return str
      .trim()
      .replace(/[çÇ]/g, 'c')
      .replace(/[ğĞ]/g, 'g')
      .replace(/[ıIİ]/g, 'i')
      .replace(/[öÖ]/g, 'o')
      .replace(/[şŞ]/g, 's')
      .replace(/[üÜ]/g, 'u')
      .replace(/[âÂ]/g, 'a')
      .replace(/[îÎ]/g, 'i')
      .replace(/[ûÛ]/g, 'u')
      .toLowerCase();
  }

  function getFirstLetterGroup(word) {
    if (!word) return '#';
    const trimmed = word.trim();
    if (!trimmed) return '#';
    const first = trimmed[0];
    if (!/[a-zA-ZçÇğĞıIİöÖşŞüÜâÂîÎûÛ]/.test(first)) return '#';
    return normalizeTr(first).toUpperCase();
  }

  async function ensureLocalDict() {
    if (localDictCache) return localDictCache;
    const res = await fetch('/temiz_sozluk.json');
    if (!res.ok) throw new Error('Sözlük dosyası yüklenemedi');
    const rawList = await res.json();
    localDictCache = rawList.map((w) => {
      const trimmed = String(w).trim();
      const firstLetter = getFirstLetterGroup(trimmed);
      return {
        word: trimmed,
        norm: normalizeTr(trimmed),
        firstLetter,
        isSingle: firstLetter !== '#' && !/[ ().,\-']/.test(trimmed),
      };
    });
    return localDictCache;
  }

  function searchInLocalDict(entries, query, letter, limit = 100) {
    const normQ = normalizeTr(query);
    const normL = letter && letter !== 'TÜMÜ' ? letter.toUpperCase() : '';

    if (!normQ) {
      const singles = [];
      const phrases = [];
      let total = 0;
      for (let i = 0; i < entries.length; i++) {
        const e = entries[i];
        if (normL) {
          if (e.firstLetter !== normL) continue;
        } else if (e.firstLetter === '#') {
          continue;
        }
        total++;
        if (e.isSingle) {
          if (singles.length < limit) singles.push(e.word);
        } else if (singles.length + phrases.length < limit) {
          phrases.push(e.word);
        }
      }
      return { items: singles.concat(phrases).slice(0, limit), total };
    }

    const exact = [];
    const singlePrefix = [];
    const phrasePrefix = [];
    const contains = [];
    let total = 0;

    for (let i = 0; i < entries.length; i++) {
      const e = entries[i];
      if (normL && e.firstLetter !== normL) continue;

      if (e.norm === normQ) {
        total++;
        exact.push(e.word);
      } else if (e.norm.startsWith(normQ)) {
        total++;
        if (e.isSingle) {
          if (singlePrefix.length < limit) singlePrefix.push(e.word);
        } else if (phrasePrefix.length < limit) {
          phrasePrefix.push(e.word);
        }
      } else if (e.norm.includes(normQ)) {
        total++;
        if (contains.length < limit) contains.push(e.word);
      }
    }

    const combined = exact.concat(singlePrefix, phrasePrefix, contains).slice(0, limit);
    return { items: combined, total };
  }

  function isWordDisabled(word) {
    if (!word) return false;
    return disabledWordsSet.has(word.trim().toLocaleUpperCase('tr-TR'));
  }

  let dictRequestSeq = 0;

  async function loadDictionaryItems(query = dictQuery, letter = activeLetter) {
    const reqId = ++dictRequestSeq;
    dictLoading = true;
    try {
      try {
        const apiRes = await searchDictionary(query, letter === 'TÜMÜ' ? '' : letter, 100);
        if (reqId !== dictRequestSeq) return;
        if (apiRes && Array.isArray(apiRes.items)) {
          dictItems = apiRes.items;
          dictTotal = apiRes.total || apiRes.items.length;
          if (Array.isArray(apiRes.urgent_words)) {
            urgentWords = apiRes.urgent_words;
          }
          if (Array.isArray(apiRes.disabled_words)) {
            disabledWordsSet = new Set(apiRes.disabled_words.map((w) => String(w).trim().toLocaleUpperCase('tr-TR')));
          }
          return;
        }
      } catch (_) {
        // Backend yeniden başlatılmamışsa yerel JSON sözlüğünden yükle
      }
      const entries = await ensureLocalDict();
      if (reqId !== dictRequestSeq) return;
      const res = searchInLocalDict(entries, query, letter, 100);
      dictItems = res.items;
      dictTotal = res.total;
    } catch (err) {
      console.error('Sözlük yükleme hatası:', err);
    } finally {
      if (reqId === dictRequestSeq) {
        dictLoading = false;
      }
    }
  }

  function handleDictQueryInput(e) {
    dictQuery = e.target.value;
    if (searchDebounceTimer) clearTimeout(searchDebounceTimer);
    searchDebounceTimer = setTimeout(() => {
      loadDictionaryItems(dictQuery, activeLetter);
    }, 120);
  }

  function handleLetterSelect(letter) {
    activeLetter = letter;
    loadDictionaryItems(dictQuery, activeLetter);
  }

  function selectDictionaryWord(word) {
    if (isWordDisabled(word)) return;
    signLabel = word;
    dictOpen = false;
    errorMessage = '';
  }

  function clearSelectedLabel() {
    signLabel = '';
    dictOpen = true;
    loadDictionaryItems(dictQuery, activeLetter);
  }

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
  let cropW = 220;
  let cropH = 220;
  let cropPercent = 70; // 20 - 100
  let isCropExpanded = false;
  let isDraggingCrop = false;
  let isResizingCrop = false;
  let dragStartX = 0;
  let dragStartY = 0;
  let initialCropX = 0;
  let initialCropY = 0;
  let initialCropW = 0;
  let initialCropH = 0;

  // Yükleme durumu
  let loading = false;
  let successMessage = '';
  let errorMessage = '';

  // Yumuşak geri sayım bip sesi (tek AudioContext paylaşılır, sızıntı önlenir)
  let sharedAudioCtx = null;
  let cropInitTimer = null;

  function playBeep(isFinal = false) {
    try {
      const AudioCtx = window.AudioContext || window.webkitAudioContext;
      if (!AudioCtx) return;
      if (!sharedAudioCtx || sharedAudioCtx.state === 'closed') {
        sharedAudioCtx = new AudioCtx();
      }
      if (sharedAudioCtx.state === 'suspended') {
        sharedAudioCtx.resume().catch(() => {});
      }
      const ctx = sharedAudioCtx;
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
    if (captureMode === 'video' && mode !== 'video' && videoCaptureComponent?.stopCamera) {
      videoCaptureComponent.stopCamera();
    }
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

  // Kameradan anlık kareyi al (VideoCapture ile tutarlı olarak gerçek el yönünü korur - aynalamaz)
  function captureSnapshot() {
    if (!videoElement || !canvasElement) return;

    const width = videoElement.videoWidth || 640;
    const height = videoElement.videoHeight || 480;

    canvasElement.width = width;
    canvasElement.height = height;
    const ctx = canvasElement.getContext('2d');

    ctx.drawImage(videoElement, 0, 0, width, height);

    canvasElement.toBlob(
      (blob) => {
        if (blob) {
          if (previewUrl) {
            URL.revokeObjectURL(previewUrl);
          }
          capturedBlob = blob;
          previewUrl = URL.createObjectURL(blob);
          showWarningConfirm = false;
          aiResult = null;
          latestCroppedFile = null;
          if (!signLabel) {
            dictOpen = true;
            loadDictionaryItems(dictQuery, activeLetter);
          }
        }
      },
      'image/jpeg',
      0.92
    );
  }

  function applySelectedImageFile(file) {
    if (!file) return;
    errorMessage = '';
    const allowedTypes = ['image/jpeg', 'image/png', 'image/webp'];
    const ext = (file.name.split('.').pop() || '').toLowerCase();
    if (!allowedTypes.includes(file.type) && !['jpg', 'jpeg', 'png', 'webp'].includes(ext)) {
      errorMessage = 'Yalnızca JPG, PNG veya WebP formatında fotoğraf yükleyebilirsiniz.';
      return;
    }
    if (file.size > 10 * 1024 * 1024) {
      errorMessage = 'Fotoğraf boyutu en fazla 10 MB olabilir.';
      return;
    }

    selectedFile = file;
    if (previewUrl) {
      URL.revokeObjectURL(previewUrl);
    }
    previewUrl = URL.createObjectURL(file);
    showWarningConfirm = false;
    aiResult = null;
    latestCroppedFile = null;
    if (!signLabel) {
      dictOpen = true;
      loadDictionaryItems(dictQuery, activeLetter);
    }
  }

  // Dosya seçimi
  function handleFileSelect(e) {
    const file = e.target.files?.[0];
    applySelectedImageFile(file);
  }

  // Sürükle-bırak dosya seçimi
  function handleFileDrop(e) {
    const file = e.dataTransfer?.files?.[0];
    applySelectedImageFile(file);
  }

  // object-fit: contain ile çizilen görselin kapsayıcı içindeki gerçek dikdörtgenini (letterbox hariç) hesapla
  function getImageDisplayRect(img, containerRect) {
    const natW = img?.naturalWidth || 0;
    const natH = img?.naturalHeight || 0;
    if (!natW || !natH || !containerRect || !containerRect.width || !containerRect.height) {
      return {
        offsetX: 0,
        offsetY: 0,
        renderW: containerRect?.width || 0,
        renderH: containerRect?.height || 0,
        scale: 1,
      };
    }
    const containerRatio = containerRect.width / containerRect.height;
    const imgRatio = natW / natH;
    let renderW, renderH, offsetX, offsetY;
    if (imgRatio > containerRatio) {
      renderW = containerRect.width;
      renderH = containerRect.width / imgRatio;
      offsetX = 0;
      offsetY = (containerRect.height - renderH) / 2;
    } else {
      renderH = containerRect.height;
      renderW = containerRect.height * imgRatio;
      offsetX = (containerRect.width - renderW) / 2;
      offsetY = 0;
    }
    return { offsetX, offsetY, renderW, renderH, scale: natW / renderW };
  }

  // Fotoğraf yüklendiğinde kırpma alanını gerçek görsel sınırlarına göre başlat
  function initCropBox() {
    if (!cropContainer) return;
    const rect = cropContainer.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) return;

    const disp = getImageDisplayRect(previewImageElement, rect);
    const ratio = cropPercent / 100;
    cropW = Math.max(60, Math.round(disp.renderW * ratio));
    cropH = Math.max(60, Math.round(disp.renderH * ratio));
    cropX = Math.round(disp.offsetX + (disp.renderW - cropW) / 2);
    cropY = Math.round(disp.offsetY + (disp.renderH - cropH) / 2);

    if (cropInitTimer) clearTimeout(cropInitTimer);
    cropInitTimer = setTimeout(updateCropThumbnail, 60);
  }

  // Tüm fotoğrafı (%100) tek tıkla seç
  function selectFullImageCrop() {
    if (!cropContainer) return;
    const rect = cropContainer.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) return;
    const disp = getImageDisplayRect(previewImageElement, rect);
    cropPercent = 100;
    cropX = Math.round(disp.offsetX);
    cropY = Math.round(disp.offsetY);
    cropW = Math.round(disp.renderW);
    cropH = Math.round(disp.renderH);
    updateCropThumbnail();
  }

  // Kırpma alanını tam ekrana büyüt / normal boyuta döndür (seçili oranı koruyarak)
  async function toggleCropExpand() {
    let norm = null;
    if (cropContainer && previewImageElement) {
      const oldRect = cropContainer.getBoundingClientRect();
      const oldDisp = getImageDisplayRect(previewImageElement, oldRect);
      if (oldDisp.renderW > 0 && oldDisp.renderH > 0) {
        norm = {
          x: (cropX - oldDisp.offsetX) / oldDisp.renderW,
          y: (cropY - oldDisp.offsetY) / oldDisp.renderH,
          w: cropW / oldDisp.renderW,
          h: cropH / oldDisp.renderH,
        };
      }
    }
    isCropExpanded = !isCropExpanded;
    await tick();
    if (cropContainer && previewImageElement) {
      const newRect = cropContainer.getBoundingClientRect();
      const newDisp = getImageDisplayRect(previewImageElement, newRect);
      if (norm && newDisp.renderW > 0 && newDisp.renderH > 0) {
        cropW = Math.max(60, Math.min(Math.round(newDisp.renderW), Math.round(norm.w * newDisp.renderW)));
        cropH = Math.max(60, Math.min(Math.round(newDisp.renderH), Math.round(norm.h * newDisp.renderH)));
        cropX = Math.max(
          Math.round(newDisp.offsetX),
          Math.min(Math.round(newDisp.offsetX + newDisp.renderW - cropW), Math.round(newDisp.offsetX + norm.x * newDisp.renderW))
        );
        cropY = Math.max(
          Math.round(newDisp.offsetY),
          Math.min(Math.round(newDisp.offsetY + newDisp.renderH - cropH), Math.round(newDisp.offsetY + norm.y * newDisp.renderH))
        );
        updateCropThumbnail();
      } else {
        initCropBox();
      }
    }
  }

  // Boyut kaydırıcısı (%20 - %100; %100 tüm fotoğrafı kaplar)
  function handleCropSliderChange(e) {
    cropPercent = parseInt(e.target.value, 10);
    if (!cropContainer) return;
    const rect = cropContainer.getBoundingClientRect();
    const disp = getImageDisplayRect(previewImageElement, rect);
    const ratio = cropPercent / 100;
    const newW = Math.max(60, Math.round(disp.renderW * ratio));
    const newH = Math.max(60, Math.round(disp.renderH * ratio));

    const centerX = cropX + cropW / 2;
    const centerY = cropY + cropH / 2;

    cropW = newW;
    cropH = newH;
    cropX = Math.max(disp.offsetX, Math.min(disp.offsetX + disp.renderW - cropW, Math.round(centerX - cropW / 2)));
    cropY = Math.max(disp.offsetY, Math.min(disp.offsetY + disp.renderH - cropH, Math.round(centerY - cropH / 2)));

    updateCropThumbnail();
  }

  // Ortala
  function centerCropBox() {
    if (!cropContainer) return;
    const rect = cropContainer.getBoundingClientRect();
    const disp = getImageDisplayRect(previewImageElement, rect);
    cropX = Math.round(disp.offsetX + (disp.renderW - cropW) / 2);
    cropY = Math.round(disp.offsetY + (disp.renderH - cropH) / 2);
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

  // Yeniden boyutlandırma başlangıcı (sağ alt köşe - serbest yatay ve dikey büyütme)
  function startCropResize(e) {
    if (e.button !== 0 && e.pointerType === 'mouse') return;
    isResizingCrop = true;
    dragStartX = e.clientX;
    dragStartY = e.clientY;
    initialCropW = cropW;
    initialCropH = cropH;
    if (e.target && e.target.setPointerCapture) {
      try { e.target.setPointerCapture(e.pointerId); } catch (_) {}
    }
  }

  // Pointer hareketi
  function handleCropPointerMove(e) {
    if (!isDraggingCrop && !isResizingCrop) return;
    if (!cropContainer) return;

    const rect = cropContainer.getBoundingClientRect();
    const disp = getImageDisplayRect(previewImageElement, rect);

    if (isDraggingCrop) {
      const dx = e.clientX - dragStartX;
      const dy = e.clientY - dragStartY;
      cropX = Math.max(disp.offsetX, Math.min(disp.offsetX + disp.renderW - cropW, initialCropX + dx));
      cropY = Math.max(disp.offsetY, Math.min(disp.offsetY + disp.renderH - cropH, initialCropY + dy));
      updateCropThumbnail();
    } else if (isResizingCrop) {
      const dx = e.clientX - dragStartX;
      const dy = e.clientY - dragStartY;
      const minSize = 60;
      const maxW = Math.max(minSize, disp.offsetX + disp.renderW - cropX);
      const maxH = Math.max(minSize, disp.offsetY + disp.renderH - cropY);
      cropW = Math.max(minSize, Math.min(maxW, Math.round(initialCropW + dx)));
      cropH = Math.max(minSize, Math.min(maxH, Math.round(initialCropH + dy)));
      if (disp.renderW > 0 && disp.renderH > 0) {
        const pct = Math.round(((cropW / disp.renderW + cropH / disp.renderH) / 2) * 100);
        cropPercent = Math.min(100, Math.max(20, pct));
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

  // Küçük önizleme karesini en-boy oranını bozmadan çiz
  function updateCropThumbnail() {
    if (!previewUrl || !cropPreviewCanvas || !cropContainer) return;
    const img = previewImageElement;
    if (!img || !img.complete || img.naturalWidth === 0) return;

    const rect = cropContainer.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) return;

    const disp = getImageDisplayRect(img, rect);
    const sx = Math.max(0, (cropX - disp.offsetX) * disp.scale);
    const sy = Math.max(0, (cropY - disp.offsetY) * disp.scale);
    const sW = Math.max(1, Math.min(cropW * disp.scale, img.naturalWidth - sx));
    const sH = Math.max(1, Math.min(cropH * disp.scale, img.naturalHeight - sy));

    const ctx = cropPreviewCanvas.getContext('2d');
    ctx.fillStyle = '#0f172a';
    ctx.fillRect(0, 0, 128, 128);
    const fitScale = Math.min(128 / sW, 128 / sH);
    const drawW = sW * fitScale;
    const drawH = sH * fitScale;
    const drawX = (128 - drawW) / 2;
    const drawY = (128 - drawH) / 2;
    ctx.drawImage(img, sx, sy, sW, sH, drawX, drawY, drawW, drawH);
  }

  // Kırpılmış alanı oranını koruyarak dosya (File) olarak üret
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

        const disp = getImageDisplayRect(img, rect);
        const sx = Math.max(0, (cropX - disp.offsetX) * disp.scale);
        const sy = Math.max(0, (cropY - disp.offsetY) * disp.scale);
        const sW = Math.max(1, Math.min(cropW * disp.scale, img.naturalWidth - sx));
        const sH = Math.max(1, Math.min(cropH * disp.scale, img.naturalHeight - sy));

        const maxEdge = 768;
        const scaleOut = Math.min(1, maxEdge / Math.max(sW, sH));
        const outW = Math.max(128, Math.round(sW * scaleOut));
        const outH = Math.max(128, Math.round(sH * scaleOut));

        const canvas = document.createElement('canvas');
        canvas.width = outW;
        canvas.height = outH;
        const ctx = canvas.getContext('2d');

        ctx.drawImage(img, sx, sy, sW, sH, 0, 0, outW, outH);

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
    isCropExpanded = false;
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

  export async function startRetakeForSign(label, mediaType = 'image') {
    signLabel = label || '';
    dictOpen = !signLabel;
    errorMessage = '';
    if (mediaType === 'video') {
      stopCamera();
      captureMode = 'video';
      successMessage = `"${signLabel}" işareti için yeni video çekebilirsiniz.`;
      await tick();
      if (videoCaptureComponent?.startCamera) {
        videoCaptureComponent.startCamera();
      }
      return;
    }
    successMessage = `"${signLabel}" işareti için yeni fotoğraf çekebilirsiniz.`;
    captureMode = 'camera';
    resetCapture();
    startCamera();
  }

  function handleVideoUploaded(event) {
    const currentLabel = event?.detail?.signLabel || signLabel.trim();
    errorMessage = '';
    successMessage = `"${currentLabel}" videosu aktif pakete eklendi.`;
    signLabel = '';
    dictQuery = '';
    dictOpen = false;
    loadDictionaryItems('', activeLetter);
    dispatch('uploaded');
  }

  // Pakete ekleme butonu tıklandığında: Sadece el karesi kırpılır, taslak pakete kaydedilir ve AI arka planda kuyruğa alınır
  async function handleSubmit() {
    errorMessage = '';
    successMessage = '';

    if (!signLabel.trim()) {
      errorMessage = 'Lütfen sözlük listesinden yaptığınız işaretin etiketini seçiniz.';
      dictOpen = true;
      loadDictionaryItems(dictQuery, activeLetter);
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
      await uploadSubmission(currentLabel, croppedFile, null, dominantHand);
      successMessage = `"${currentLabel}" görseli aktif pakete eklendi. Yapay zeka ön kontrolü başlatıldı.`;
      signLabel = '';
      dictQuery = '';
      dictOpen = false;
      resetCapture();
      loadDictionaryItems('', activeLetter);
      dispatch('uploaded');
    } catch (err) {
      errorMessage = err.message || 'Fotoğraf yüklenirken bir hata oluştu.';
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    loadKVKKStatus();
    loadDictionaryItems('', 'TÜMÜ');
  });

  onDestroy(() => {
    stopCamera();
    if (searchDebounceTimer) {
      clearTimeout(searchDebounceTimer);
    }
    if (cropInitTimer) {
      clearTimeout(cropInitTimer);
    }
    if (sharedAudioCtx && sharedAudioCtx.state !== 'closed') {
      sharedAudioCtx.close().catch(() => {});
    }
    if (previewUrl) {
      URL.revokeObjectURL(previewUrl);
    }
  });
</script>

<svelte:window on:keydown={(e) => isCropExpanded && e.key === 'Escape' && toggleCropExpand()} />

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
        Fotoğrafınızı çektikten sonra sözlük listesinden yaptığınız işaretin etiketini seçerek paketinize ekleyiniz.
      </p>
    </div>

    {#if !isLimitReached && kvkkAccepted}
      <div class="mode-toggle">
        <button
          type="button"
          class="mode-btn {captureMode === 'camera' ? 'active' : ''}"
          on:click={() => handleModeChange('camera')}
        >
          Fotoğraf Çek
        </button>
        <button
          type="button"
          class="mode-btn {captureMode === 'video' ? 'active' : ''}"
          on:click={() => handleModeChange('video')}
        >
          🎥 Video Çek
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

  {#if kvkkLoading}
    <div class="limit-box">
      <div class="limit-content">
        <h4>KVKK Açık Rıza Durumu Kontrol Ediliyor...</h4>
        <p>Lütfen bekleyiniz.</p>
      </div>
    </div>
  {:else if !kvkkAccepted}
    <div class="kvkk-gate-box">
      <div class="kvkk-gate-head">
        <span class="kvkk-gate-pill">6698 SAYILI KVKK • AÇIK RIZA GEREKLİ</span>
        <h4>Veri Yüklemeden Önce KVKK Açık Rıza Onayı Gerekmektedir</h4>
        <p>
          İşaret dili fotoğraf ve videoları el/yüz görüntüsü içerdiğinden kişisel ve biyometrik veri niteliği taşıyabilir.
          Kayıt yükleyebilmek için Aydınlatma Metni'ni inceleyip açık rıza onayınızı vermeniz zorunludur (onayınız sürüm ve tarih bilgisiyle kayıt altına alınır).
        </p>
      </div>

      <label class="kvkk-gate-check">
        <input type="checkbox" bind:checked={kvkkCheckBox} />
        <span>
          <button type="button" class="kvkk-inline-link" on:click={() => (showKVKKModal = true)}>
            KVKK Aydınlatma Metni ve Biyometrik Veri Açık Rıza Beyanı ({kvkkVersion})
          </button>'nı okudum; yükleyeceğim fotoğraf ve videoların Türk İşaret Dili akademik araştırma ve yapay zeka veri seti geliştirme amacıyla işlenmesine açık rıza veriyorum.
        </span>
      </label>

      <div class="kvkk-gate-actions">
        <button type="button" class="kvkk-read-btn" on:click={() => (showKVKKModal = true)}>
          Metni Oku
        </button>
        <button
          type="button"
          class="kvkk-confirm-btn"
          disabled={kvkkSaving || !kvkkCheckBox}
          on:click={handleAcceptKVKK}
        >
          {kvkkSaving ? 'Onay Kaydediliyor...' : 'Onayla ve Veri Yüklemeye Başla'}
        </button>
      </div>
    </div>
  {:else if isLimitReached}
    <div class="limit-box">
      <div class="limit-content">
        <h4>Paket Kapasitesi Doldu (12 / 12)</h4>
        <p>
          Mevcut paketinizde azami <strong>12 adet fotoğraf</strong> sınırına ulaşıldı.
        </p>
        <span class="limit-desc">
          Yeni paket ancak uzman mevcut paketinizi değerlendirdikten sonra açılacaktır. Henüz göndermediyseniz aşağıdaki paket dosyasından "Paketi Uzmana Gönder" butonuna basınız.
        </span>
      </div>
    </div>
  {:else}
    <form on:submit|preventDefault={handleSubmit} class="form">
      <!-- 1. Adım: Kamera / Video / Dosya Çekimi ve Kırpma Alanı -->
      <div class="capture-area">
        <canvas bind:this={canvasElement} style="display: none;"></canvas>

        {#if captureMode === 'video'}
          <VideoCapture
            bind:this={videoCaptureComponent}
            {signLabel}
            {dominantHand}
            disabled={isLimitReached}
            on:uploaded={handleVideoUploaded}
          />
        {:else if previewUrl}
          <div class="cropper-wrapper {isCropExpanded ? 'expanded' : ''}">
            {#if isCropExpanded}
              <div class="crop-expand-bar">
                <strong>Geniş Kırpma Görünümü</strong>
                <button type="button" class="btn btn-sm-outline" on:click={toggleCropExpand}>
                  ✕ Normal Görünüme Dön
                </button>
              </div>
            {/if}
            <div
              class="crop-container {isCropExpanded ? 'expanded' : ''}"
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
                aria-label="Kırpma seçim çerçevesi"
                style="left: {cropX}px; top: {cropY}px; width: {cropW}px; height: {cropH}px;"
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
                  aria-label="Kırpma alanını serbestçe büyüt veya küçült"
                  aria-valuenow={cropPercent}
                  aria-valuemin="20"
                  aria-valuemax="100"
                  on:pointerdown|stopPropagation={startCropResize}
                  title="Sağ alt köşeden sürükleyerek alanı komple büyütebilirsiniz"
                ></div>
              </div>
            </div>

            <div class="crop-toolbar {isCropExpanded ? 'expanded' : ''}">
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
                    min="20"
                    max="100"
                    bind:value={cropPercent}
                    on:input={handleCropSliderChange}
                    class="crop-range-slider"
                  />
                </div>
                <div class="tool-btns-row">
                  <button type="button" class="btn btn-sm-primary" on:click={selectFullImageCrop}>
                    Tüm Fotoğrafı Seç (%100)
                  </button>
                  <button type="button" class="btn btn-sm-outline" on:click={toggleCropExpand}>
                    {isCropExpanded ? 'Küçült' : '⛶ Alanı Büyüt'}
                  </button>
                  <button type="button" class="btn btn-sm-outline" on:click={centerCropBox}>
                    Ortala
                  </button>
                  <button type="button" class="btn btn-sm-outline" on:click={handleRetake}>
                    {captureMode === 'camera' ? 'Yeniden Çek' : 'Farklı Görsel Seç'}
                  </button>
                </div>
                <p class="crop-hint">
                  Sağ alt köşeden sürükleyerek veya "Tüm Fotoğrafı Seç (%100)" ile tüm fotoğrafı seçebilirsiniz.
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
        {:else if captureMode === 'file' && !previewUrl}
          <div class="file-wrapper">
            <label
              class="file-dropzone"
              on:dragover|preventDefault
              on:drop|preventDefault={handleFileDrop}
            >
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

      <!-- 2. Adım: Sözlükten İşaret Etiketi Seçimi & Dominant El -->
      <div class="form-group dict-section {previewUrl && !signLabel ? 'highlight-step' : ''}">
        <div class="dict-label-row">
          <label for="dict-search-input">
            İşaret Adı / Etiketi (Sözlükten Seçiniz) <span class="required">*</span>
          </label>
          {#if previewUrl && !signLabel}
            <span class="step-badge">Fotoğraf çekildi — Lütfen aşağıdan işaret etiketini seçiniz</span>
          {/if}
        </div>

        <!-- Acil Veri Bekleyen Etiketler (Yönetici Öncelikli Görevleri) -->
        {#if urgentWords && urgentWords.length > 0 && !signLabel}
          <div class="urgent-tasks-banner">
            <span class="urgent-title">🔥 ACİL VERİ BEKLEYEN ETİKETLER (HIZLI SEÇİM):</span>
            <div class="urgent-chips">
              {#each urgentWords as uw}
                <button
                  type="button"
                  class="urgent-chip"
                  disabled={isWordDisabled(uw.sign_label)}
                  on:click={() => selectDictionaryWord(uw.sign_label)}
                >
                  <b>{uw.sign_label}</b>
                  <small>({uw.approved_count}/{uw.target_quota})</small>
                </button>
              {/each}
            </div>
          </div>
        {/if}

        {#if signLabel && !dictOpen}
          <!-- Seçilmiş Etiket Gösterimi -->
          <div class="selected-label-box">
            <div class="selected-label-info">
              <span class="selected-tag">SEÇİLEN ETİKET</span>
              <strong class="selected-word">{signLabel.toLocaleUpperCase('tr-TR')}</strong>
            </div>
            <div class="selected-actions">
              <button
                type="button"
                class="btn-change-label"
                disabled={loading}
                on:click={() => {
                  dictOpen = true;
                  loadDictionaryItems(dictQuery, activeLetter);
                }}
              >
                Etiketi Değiştir
              </button>
              <button
                type="button"
                class="btn-clear-label"
                disabled={loading}
                on:click={clearSelectedLabel}
              >
                Temizle
              </button>
            </div>
          </div>
        {:else}
          <!-- Sözlükten Seçim Açma / Arama ve Seçme Paneli -->
          {#if !dictOpen}
            <button
              type="button"
              class="dict-trigger-btn"
              on:click={() => {
                dictOpen = true;
                loadDictionaryItems(dictQuery, activeLetter);
              }}
            >
              <span>Sözlük Listesinden İşaret Etiketi Seçmek İçin Tıklayınız...</span>
              <span class="dict-trigger-tag">SÖZLÜKTEN SEÇ</span>
            </button>
          {:else}
            <div class="dict-picker-card">
              <div class="dict-search-bar">
                <input
                  id="dict-search-input"
                  type="text"
                  placeholder="Sözlükte kelime filtrele (Örn: merhaba, su, ev, teşekkür)..."
                  value={dictQuery}
                  on:input={handleDictQueryInput}
                  class="dict-search-input"
                  autocomplete="off"
                />
                {#if dictQuery}
                  <button
                    type="button"
                    class="dict-clear-query"
                    on:click={() => {
                      dictQuery = '';
                      loadDictionaryItems('', activeLetter);
                    }}
                  >
                    Aramayı Temizle
                  </button>
                {/if}
                {#if signLabel}
                  <button
                    type="button"
                    class="dict-close-btn"
                    on:click={() => (dictOpen = false)}
                  >
                    Kapat
                  </button>
                {/if}
              </div>

              <!-- Harf Sekmeleri -->
              <div class="dict-alphabet-bar">
                {#each ALPHABET as letter}
                  <button
                    type="button"
                    class="alpha-btn {activeLetter === letter ? 'active' : ''}"
                    on:click={() => handleLetterSelect(letter)}
                  >
                    {letter}
                  </button>
                {/each}
              </div>

              <!-- Sonuç Sayısı ve Liste -->
              <div class="dict-meta-bar">
                <span>
                  {#if dictLoading}
                    Sözlük taranıyor...
                  {:else}
                    Toplam <strong>{dictTotal.toLocaleString('tr-TR')}</strong> eşleşen kayıttan ilk <strong>{dictItems.length}</strong> tanesi listeleniyor (Kotası dolan veya pasif kelimeler seçilemez)
                  {/if}
                </span>
              </div>

              {#if dictLoading}
                <div class="dict-empty">Sözlük verileri yükleniyor...</div>
              {:else if dictItems.length === 0}
                <div class="dict-empty">
                  Aramanızla eşleşen sözlük maddesi bulunamadı. Farklı bir harf veya kelime deneyiniz.
                </div>
              {:else}
                <div class="dict-options-grid">
                  {#each dictItems as item}
                    {@const wordLocked = isWordDisabled(item)}
                    <button
                      type="button"
                      class="dict-option-btn {signLabel === item ? 'selected' : ''} {wordLocked ? 'locked' : ''}"
                      disabled={wordLocked}
                      title={wordLocked ? 'Bu kelimenin kotası dolmuş veya yönetici tarafından pasife alınmıştır' : item}
                      on:click={() => selectDictionaryWord(item)}
                    >
                      <span>{item}</span>
                      {#if wordLocked}
                        <small class="locked-tag">PASİF/DOLU</small>
                      {/if}
                    </button>
                  {/each}
                </div>
              {/if}
            </div>
          {/if}
        {/if}

        <!-- Dominant El Seçimi -->
        <div class="hand-selector-row">
          <span class="hand-lbl">KULLANILAN (DOMİNANT) EL:</span>
          <div class="hand-btns">
            <button
              type="button"
              class="hand-btn {dominantHand === 'right' ? 'active' : ''}"
              on:click={() => (dominantHand = 'right')}
            >
              ✋ Sağ El
            </button>
            <button
              type="button"
              class="hand-btn {dominantHand === 'left' ? 'active' : ''}"
              on:click={() => (dominantHand = 'left')}
            >
              🤚 Sol El
            </button>
            <button
              type="button"
              class="hand-btn {dominantHand === 'both' ? 'active' : ''}"
              on:click={() => (dominantHand = 'both')}
            >
              👐 Çift El
            </button>
          </div>
        </div>
      </div>

      {#if captureMode !== 'video'}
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
            disabled={loading || (!capturedBlob && !selectedFile) || !signLabel}
          >
            {#if loading}
              Pakete Ekleniyor...
            {:else if !signLabel && (capturedBlob || selectedFile)}
              Önce Sözlükten Etiket Seçiniz
            {:else}
              Pakete Ekle
            {/if}
          </button>
        </div>
      {/if}
    </form>
  {/if}
</div>

<KVKKConsentModal
  open={showKVKKModal}
  version={kvkkVersion}
  showAcceptButton={!kvkkAccepted}
  on:close={() => (showKVKKModal = false)}
  on:accept={() => {
    kvkkCheckBox = true;
    showKVKKModal = false;
  }}
/>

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

  .cropper-wrapper.expanded {
    position: fixed;
    inset: 0;
    z-index: 2100;
    background: rgba(15, 23, 42, 0.92);
    padding: 20px;
    justify-content: center;
    overflow-y: auto;
  }

  .crop-expand-bar {
    width: 100%;
    max-width: 1080px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    color: #ffffff;
    font-size: 14px;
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

  .crop-container.expanded {
    max-width: 1080px;
    max-height: 68vh;
    aspect-ratio: 16 / 9;
  }

  .crop-toolbar.expanded {
    max-width: 1080px;
    background: #ffffff;
    padding: 12px 16px;
    border-radius: 6px;
  }

  .btn-sm-primary {
    background: #0f172a;
    color: #ffffff;
    border: 1px solid #0f172a;
    padding: 6px 12px;
    border-radius: 4px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }

  .btn-sm-primary:hover {
    background: #1e293b;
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
    right: -7px;
    bottom: -7px;
    width: 18px;
    height: 18px;
    background: #ffffff;
    border: 2px solid #0f172a;
    border-radius: 2px;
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

  /* Sözlük Seçici Alanı Stilleri */
  .dict-section {
    background: #f8fafc;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 16px;
    transition: border-color 0.2s, box-shadow 0.2s;
  }

  .dict-section.highlight-step {
    border-color: #0f172a;
    background: #ffffff;
    box-shadow: 0 0 0 1px #0f172a;
  }

  .dict-label-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
    margin-bottom: 6px;
  }

  .step-badge {
    font-size: 11px;
    font-weight: 700;
    color: #0f172a;
    background: #e2e8f0;
    padding: 3px 8px;
    border-radius: 3px;
    letter-spacing: 0.02em;
  }

  .selected-label-box {
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 12px;
    background: #f0fdf4;
    border: 1px solid #bbf7d0;
    border-radius: 4px;
    padding: 12px 16px;
  }

  .selected-label-info {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }

  .selected-tag {
    font-size: 10px;
    font-weight: 800;
    color: #166534;
    background: #dcfce7;
    border: 1px solid #86efac;
    padding: 2px 6px;
    border-radius: 3px;
    letter-spacing: 0.05em;
  }

  .selected-word {
    font-size: 16px;
    font-weight: 800;
    color: #0f172a;
    letter-spacing: 0.02em;
  }

  .selected-actions {
    display: flex;
    gap: 8px;
  }

  .btn-change-label {
    background: #0f172a;
    color: #ffffff;
    border: 1px solid #0f172a;
    padding: 6px 12px;
    border-radius: 3px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }

  .btn-change-label:hover:not(:disabled) {
    background: #1e293b;
  }

  .btn-clear-label {
    background: #ffffff;
    color: #475569;
    border: 1px solid #cbd5e1;
    padding: 6px 10px;
    border-radius: 3px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }

  .btn-clear-label:hover:not(:disabled) {
    background: #f1f5f9;
    color: #0f172a;
  }

  .dict-trigger-btn {
    width: 100%;
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    padding: 12px 14px;
    background: #ffffff;
    border: 1px solid #94a3b8;
    border-radius: 4px;
    font-size: 13px;
    font-weight: 600;
    color: #334155;
    cursor: pointer;
    text-align: left;
    transition: border-color 0.15s, background-color 0.15s;
  }

  .dict-trigger-btn:hover {
    border-color: #0f172a;
    background: #f8fafc;
  }

  .dict-trigger-tag {
    background: #0f172a;
    color: #ffffff;
    font-size: 10px;
    font-weight: 700;
    padding: 4px 8px;
    border-radius: 3px;
    letter-spacing: 0.04em;
    white-space: nowrap;
  }

  .dict-picker-card {
    background: #ffffff;
    border: 1px solid #94a3b8;
    border-radius: 4px;
    overflow: hidden;
    display: flex;
    flex-direction: column;
  }

  .dict-search-bar {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 12px;
    background: #f8fafc;
    border-bottom: 1px solid #e2e8f0;
  }

  .dict-search-input {
    flex: 1;
    padding: 8px 12px;
    border: 1px solid #cbd5e1;
    border-radius: 3px;
    font-size: 13px;
    color: #0f172a;
    background: #ffffff;
    outline: none;
  }

  .dict-search-input:focus {
    border-color: #0f172a;
  }

  .dict-clear-query,
  .dict-close-btn {
    padding: 7px 10px;
    border: 1px solid #cbd5e1;
    background: #ffffff;
    color: #334155;
    border-radius: 3px;
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
    white-space: nowrap;
  }

  .dict-clear-query:hover,
  .dict-close-btn:hover {
    background: #e2e8f0;
  }

  .dict-alphabet-bar {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    padding: 8px 12px;
    background: #f1f5f9;
    border-bottom: 1px solid #e2e8f0;
  }

  .alpha-btn {
    padding: 4px 8px;
    border: 1px solid #cbd5e1;
    background: #ffffff;
    color: #334155;
    border-radius: 2px;
    font-size: 11px;
    font-weight: 700;
    cursor: pointer;
    min-width: 28px;
    text-align: center;
  }

  .alpha-btn:hover {
    background: #e2e8f0;
    color: #0f172a;
  }

  .alpha-btn.active {
    background: #0f172a;
    color: #ffffff;
    border-color: #0f172a;
  }

  .dict-meta-bar {
    padding: 6px 12px;
    font-size: 11px;
    color: #64748b;
    background: #ffffff;
    border-bottom: 1px solid #f1f5f9;
  }

  .dict-empty {
    padding: 24px 16px;
    text-align: center;
    font-size: 13px;
    color: #64748b;
  }

  .dict-options-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
    gap: 6px;
    padding: 10px 12px;
    max-height: 240px;
    overflow-y: auto;
    background: #ffffff;
  }

  .dict-option-btn {
    padding: 7px 10px;
    background: #f8fafc;
    border: 1px solid #e2e8f0;
    border-radius: 3px;
    font-size: 12px;
    font-weight: 600;
    color: #1e293b;
    text-align: left;
    cursor: pointer;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    transition: background-color 0.12s, border-color 0.12s, color 0.12s;
  }

  .dict-option-btn:hover {
    background: #0f172a;
    color: #ffffff;
    border-color: #0f172a;
  }

  .dict-option-btn.selected {
    background: #166534;
    color: #ffffff;
    border-color: #166534;
  }

  .dict-option-btn.locked {
    background: #f1f5f9;
    color: #94a3b8;
    border-color: #e2e8f0;
    cursor: not-allowed;
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 6px;
  }

  .dict-option-btn.locked:hover {
    background: #f1f5f9;
    color: #94a3b8;
    border-color: #e2e8f0;
  }

  .locked-tag {
    font-size: 9px;
    font-weight: 700;
    background: #e2e8f0;
    color: #64748b;
    padding: 1px 4px;
    border-radius: 2px;
  }

  .urgent-tasks-banner {
    background: #fffbeb;
    border: 1px solid #fde68a;
    border-radius: 4px;
    padding: 10px 12px;
    margin-bottom: 10px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .urgent-title {
    font-size: 11px;
    font-weight: 800;
    color: #9a3412;
  }

  .urgent-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .urgent-chip {
    background: #ffffff;
    border: 1px solid #fdba74;
    color: #9a3412;
    padding: 4px 10px;
    border-radius: 3px;
    font-size: 11.5px;
    cursor: pointer;
    display: flex;
    align-items: center;
    gap: 5px;
  }

  .urgent-chip:hover {
    background: #ea580c;
    color: #ffffff;
    border-color: #ea580c;
  }

  .hand-selector-row {
    margin-top: 12px;
    padding-top: 10px;
    border-top: 1px solid #e2e8f0;
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 8px;
  }

  .hand-lbl {
    font-size: 11.5px;
    font-weight: 700;
    color: #334155;
  }

  .hand-btns {
    display: flex;
    gap: 6px;
  }

  .hand-btn {
    padding: 6px 12px;
    font-size: 12px;
    font-weight: 700;
    border: 1px solid #cbd5e1;
    background: #f8fafc;
    color: #334155;
    border-radius: 3px;
    cursor: pointer;
  }

  .hand-btn.active {
    background: #0f172a;
    color: #ffffff;
    border-color: #0f172a;
  }

  .kvkk-gate-box {
    background: #f8fafc;
    border: 1px solid #cbd5e1;
    border-left: 4px solid #0f172a;
    border-radius: 4px;
    padding: 20px;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .kvkk-gate-pill {
    display: inline-block;
    background: #0f172a;
    color: #93c5fd;
    font-size: 10.5px;
    font-weight: 700;
    letter-spacing: 0.06em;
    padding: 3px 8px;
    border-radius: 3px;
    margin-bottom: 8px;
  }

  .kvkk-gate-head h4 {
    margin: 0 0 6px;
    font-size: 15px;
    font-weight: 700;
    color: #0f172a;
  }

  .kvkk-gate-head p {
    margin: 0;
    font-size: 13px;
    color: #475569;
    line-height: 1.5;
  }

  .kvkk-gate-check {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    background: #ffffff;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 12px 14px;
    font-size: 12.5px;
    line-height: 1.5;
    color: #1e293b;
    cursor: pointer;
  }

  .kvkk-gate-check input[type='checkbox'] {
    margin-top: 3px;
    width: 16px;
    height: 16px;
    flex-shrink: 0;
    cursor: pointer;
  }

  .kvkk-inline-link {
    background: none;
    border: none;
    padding: 0;
    color: #0f172a;
    font-size: 12.5px;
    font-weight: 700;
    text-decoration: underline;
    cursor: pointer;
    text-align: left;
  }

  .kvkk-gate-actions {
    display: flex;
    justify-content: flex-end;
    gap: 10px;
    flex-wrap: wrap;
  }

  .kvkk-read-btn {
    background: #ffffff;
    border: 1px solid #cbd5e1;
    color: #334155;
    padding: 9px 16px;
    border-radius: 4px;
    font-size: 13px;
    font-weight: 600;
    cursor: pointer;
  }

  .kvkk-read-btn:hover {
    background: #f1f5f9;
  }

  .kvkk-confirm-btn {
    background: #0f172a;
    border: 1px solid #0f172a;
    color: #ffffff;
    padding: 9px 18px;
    border-radius: 4px;
    font-size: 13px;
    font-weight: 600;
    cursor: pointer;
  }

  .kvkk-confirm-btn:hover:not(:disabled) {
    background: #1e293b;
  }

  .kvkk-confirm-btn:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }
</style>
