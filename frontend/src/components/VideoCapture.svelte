<script>
  import { onDestroy, tick, createEventDispatcher } from 'svelte';
  import { uploadVideoSubmission, searchDictionary } from '../services/api.js';

  const dispatch = createEventDispatcher();

  export let signLabel = '';
  export let dominantHand = 'right';
  export let disabled = false;

  const MAX_DURATION_SEC = 5.0;
  const MAX_UPLOAD_SOURCE_SEC = 60.0;
  const MAX_VIDEO_FILE_BYTES = 20 * 1024 * 1024; // 20 MB
  const MIN_TRIM_SEC = 0.5;
  const COUNTDOWN_START = 3;

  let liveVideoEl;
  let previewVideoEl;
  let fileInputEl;
  let mediaStream = null;
  let cameraActive = false;
  let cameraError = '';
  let videoSource = 'camera'; // 'camera' veya 'file'

  // Pop-up içi hızlı kelime seçici (çekim öncesi kelime seçilmemişse)
  let modalWordQuery = '';
  let modalWordItems = [];
  let modalDisabledWordsSet = new Set();
  let modalWordLoading = false;
  let modalWordTimer = null;
  let modalWordReqSeq = 0;
  let modalSelectedLabel = '';

  function isModalWordDisabled(word) {
    if (!word) return false;
    return modalDisabledWordsSet.has(word.trim().toLocaleUpperCase('tr-TR'));
  }

  $: effectiveLabel = (signLabel && signLabel.trim()) || (modalSelectedLabel && modalSelectedLabel.trim()) || '';

  // Geri sayım ve kayıt durumları
  let countdown = 0; // 3, 2, 1, 0
  let countdownInterval = null;
  let isRecording = false;
  let mediaRecorder = null;
  let recordedChunks = [];
  let recordStartTime = 0;
  let elapsedSec = 0;
  let recordTickTimer = null;
  let recordAutoStopTimer = null;
  let activeMimeType = 'video/webm';

  // Onay & Kırpma Pop-up (Modal) durumları
  let showConfirmModal = false;
  let recordedBlob = null;
  let recordedObjectURL = '';
  let totalDuration = MAX_DURATION_SEC;
  let trimStart = 0;
  let trimEnd = MAX_DURATION_SEC;
  let currentPlaySec = 0;
  let isProcessing = false;
  let processingLabel = '';
  let modalError = '';
  let localSuccess = '';
  let loopRafId = null;

  $: if (disabled && cameraActive) {
    stopCamera();
  }

  $: selectedDuration = Math.max(MIN_TRIM_SEC, Number((trimEnd - trimStart).toFixed(1)));
  $: isTrimmed = trimStart > 0.05 || trimEnd < totalDuration - 0.1;
  $: leftPct = totalDuration > 0 ? Math.min(100, Math.max(0, (trimStart / totalDuration) * 100)) : 0;
  $: widthPct = totalDuration > 0 ? Math.min(100 - leftPct, Math.max(0, ((trimEnd - trimStart) / totalDuration) * 100)) : 100;
  $: playheadPct = totalDuration > 0 ? Math.min(100, Math.max(0, (currentPlaySec / totalDuration) * 100)) : 0;
  $: recordProgressPct = Math.min(100, (elapsedSec / MAX_DURATION_SEC) * 100);

  function pickSupportedMimeType() {
    if (typeof MediaRecorder === 'undefined') return 'video/webm';
    const candidates = [
      'video/mp4;codecs=avc1.42E01E',
      'video/mp4',
      'video/webm;codecs=vp9',
      'video/webm;codecs=vp8',
      'video/webm',
    ];
    for (const mime of candidates) {
      if (MediaRecorder.isTypeSupported(mime)) {
        return mime;
      }
    }
    return '';
  }

  function mimeToExt(mime) {
    if (!mime) return '.webm';
    if (mime.includes('mp4')) return '.mp4';
    if (mime.includes('quicktime') || mime.includes('mov')) return '.mov';
    return '.webm';
  }

  function triggerFilePicker() {
    if (disabled || isRecording || countdown > 0) return;
    cameraError = '';
    localSuccess = '';
    if (fileInputEl) {
      fileInputEl.value = '';
      fileInputEl.click();
    }
  }

  function readVideoFileDuration(file) {
    return new Promise((resolve, reject) => {
      const url = URL.createObjectURL(file);
      const vid = document.createElement('video');
      vid.preload = 'metadata';
      vid.muted = true;
      vid.src = url;
      const timer = setTimeout(() => {
        URL.revokeObjectURL(url);
        reject(new Error('Video süresi okunamadı. Desteklenen bir MP4/WebM/MOV dosyası seçiniz.'));
      }, 4000);
      vid.onloadedmetadata = () => {
        clearTimeout(timer);
        const dur = vid.duration;
        URL.revokeObjectURL(url);
        if (!Number.isFinite(dur) || dur <= 0) {
          reject(new Error('Video dosyasının süresi geçersiz.'));
          return;
        }
        resolve(dur);
      };
      vid.onerror = () => {
        clearTimeout(timer);
        URL.revokeObjectURL(url);
        reject(new Error('Video dosyası okunamadı. Lütfen MP4, WebM veya MOV formatında bir dosya seçiniz.'));
      };
    });
  }

  async function handleVideoFileSelect(e) {
    const file = e.target?.files?.[0];
    if (!file) return;
    cameraError = '';
    localSuccess = '';

    const ext = (file.name.split('.').pop() || '').toLowerCase();
    const allowedExt = ['mp4', 'webm', 'mov'];
    if (!allowedExt.includes(ext) && !file.type.startsWith('video/')) {
      cameraError = 'Yalnızca MP4, WebM veya MOV formatında video dosyaları kabul edilir.';
      return;
    }
    if (file.size > MAX_VIDEO_FILE_BYTES) {
      cameraError = 'Video dosya boyutu en fazla 20 MB olabilir.';
      return;
    }

    try {
      const dur = await readVideoFileDuration(file);
      if (dur < MIN_TRIM_SEC) {
        cameraError = 'Video süresi en az 0.5 saniye olmalıdır.';
        return;
      }
      if (dur > MAX_UPLOAD_SOURCE_SEC) {
        cameraError = 'Yüklenen kaynak video en fazla 60 saniye olabilir (içinden 5 sn kırpabilirsiniz).';
        return;
      }
      activeMimeType = file.type || (ext === 'mp4' ? 'video/mp4' : ext === 'mov' ? 'video/quicktime' : 'video/webm');
      await openConfirmModal(file, dur, 'file');
    } catch (err) {
      cameraError = err?.message || 'Video dosyası açılamadı.';
    }
  }

  export async function startCamera() {
    if (disabled) return;
    cameraError = '';
    localSuccess = '';
    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        video: {
          width: { ideal: 960 },
          height: { ideal: 720 },
          facingMode: 'user',
        },
        audio: false, // İşaret dilinde ses gerekmez; boyut ve mahremiyet avantajı
      });
      mediaStream = stream;
      cameraActive = true;
      await tick();
      if (liveVideoEl) {
        liveVideoEl.srcObject = stream;
        await liveVideoEl.play().catch(() => {});
      }
    } catch (err) {
      cameraError = 'Kameraya erişilemedi. Lütfen tarayıcı kamera iznini kontrol ediniz.';
      cameraActive = false;
    }
  }

  export function stopCamera() {
    cancelCountdown();
    cancelRecordingSilently();
    if (mediaStream) {
      mediaStream.getTracks().forEach((t) => t.stop());
      mediaStream = null;
    }
    if (liveVideoEl) {
      liveVideoEl.srcObject = null;
    }
    cameraActive = false;
  }

  function cancelCountdown() {
    if (countdownInterval) {
      clearInterval(countdownInterval);
      countdownInterval = null;
    }
    countdown = 0;
  }

  function clearRecordTimers() {
    if (recordTickTimer) {
      clearInterval(recordTickTimer);
      recordTickTimer = null;
    }
    if (recordAutoStopTimer) {
      clearTimeout(recordAutoStopTimer);
      recordAutoStopTimer = null;
    }
  }

  function cancelRecordingSilently() {
    clearRecordTimers();
    if (mediaRecorder && mediaRecorder.state !== 'inactive') {
      mediaRecorder.onstop = null;
      try {
        mediaRecorder.stop();
      } catch (_) {}
    }
    mediaRecorder = null;
    recordedChunks = [];
    isRecording = false;
    elapsedSec = 0;
  }

  // "Video Çek" -> 3 saniye hazırlık geri sayımı -> otomatik kayıt başlar
  function handleStartCountdown() {
    cameraError = '';
    localSuccess = '';

    if (disabled) {
      cameraError = 'Aktif paket kotası (12/12) doldu.';
      return;
    }
    if (!cameraActive || !mediaStream) {
      cameraError = 'Lütfen önce kamerayı başlatınız.';
      return;
    }
    if (isRecording || countdown > 0) return;

    countdown = COUNTDOWN_START;
    countdownInterval = setInterval(() => {
      countdown -= 1;
      if (countdown <= 0) {
        clearInterval(countdownInterval);
        countdownInterval = null;
        beginRecording();
      }
    }, 1000);
  }

  async function loadModalWords(q = '') {
    const reqId = ++modalWordReqSeq;
    modalWordLoading = true;
    try {
      const res = await searchDictionary(q, '', 24);
      if (reqId !== modalWordReqSeq) return;
      modalWordItems = res?.items || [];
      if (Array.isArray(res?.disabled_words)) {
        modalDisabledWordsSet = new Set(res.disabled_words.map((w) => String(w).trim().toLocaleUpperCase('tr-TR')));
      }
    } catch (_) {
      if (reqId === modalWordReqSeq) {
        modalWordItems = [];
      }
    } finally {
      if (reqId === modalWordReqSeq) {
        modalWordLoading = false;
      }
    }
  }

  function handleModalWordInput(e) {
    modalWordQuery = e.target.value;
    if (modalWordTimer) clearTimeout(modalWordTimer);
    modalWordTimer = setTimeout(() => {
      loadModalWords(modalWordQuery);
    }, 200);
  }

  function beginRecording() {
    if (!mediaStream) return;
    recordedChunks = [];
    activeMimeType = pickSupportedMimeType();

    try {
      const options = activeMimeType
        ? { mimeType: activeMimeType, videoBitsPerSecond: 1800000 }
        : { videoBitsPerSecond: 1800000 };
      mediaRecorder = new MediaRecorder(mediaStream, options);
      if (mediaRecorder.mimeType) {
        activeMimeType = mediaRecorder.mimeType;
      }
    } catch (err) {
      cameraError = 'Tarayıcı video kaydını başlatamadı: ' + (err?.message || '');
      return;
    }

    mediaRecorder.ondataavailable = (e) => {
      if (e.data && e.data.size > 0) {
        recordedChunks.push(e.data);
      }
    };

    mediaRecorder.onstop = async () => {
      clearRecordTimers();
      isRecording = false;
      const actualSec = Math.min(
        MAX_DURATION_SEC,
        Math.max(MIN_TRIM_SEC, Number(((performance.now() - recordStartTime) / 1000).toFixed(1)))
      );

      const blob = new Blob(recordedChunks, { type: activeMimeType || 'video/webm' });
      recordedChunks = [];

      if (blob.size === 0) {
        cameraError = 'Video kaydı oluşturulamadı. Lütfen tekrar deneyiniz.';
        return;
      }

      await openConfirmModal(blob, actualSec, 'camera');
    };

    recordStartTime = performance.now();
    elapsedSec = 0;
    isRecording = true;
    mediaRecorder.start(150);

    recordTickTimer = setInterval(() => {
      elapsedSec = Math.min(MAX_DURATION_SEC, (performance.now() - recordStartTime) / 1000);
    }, 50);

    // 5. saniyede otomatik bitir
    recordAutoStopTimer = setTimeout(() => {
      stopRecordingNow();
    }, MAX_DURATION_SEC * 1000);
  }

  function stopRecordingNow() {
    if (mediaRecorder && mediaRecorder.state === 'recording') {
      try {
        mediaRecorder.stop();
      } catch (_) {}
    }
  }

  async function openConfirmModal(blob, durationSec, source = 'camera') {
    cleanupModalResources();
    videoSource = source;
    recordedBlob = blob;
    recordedObjectURL = URL.createObjectURL(blob);
    const maxCap = source === 'file' ? MAX_UPLOAD_SOURCE_SEC : MAX_DURATION_SEC;
    totalDuration = Math.max(MIN_TRIM_SEC, Number(Math.min(maxCap, durationSec).toFixed(1)));
    trimStart = 0;
    trimEnd = Number(Math.min(totalDuration, MAX_DURATION_SEC).toFixed(1));
    currentPlaySec = 0;
    modalError = '';
    modalSelectedLabel = signLabel ? signLabel.trim() : '';
    modalWordQuery = '';
    showConfirmModal = true;

    if (!modalSelectedLabel) {
      loadModalWords('');
    }

    await tick();
    if (previewVideoEl) {
      previewVideoEl.currentTime = 0;
      previewVideoEl.play().catch(() => {});
      startPreviewLoopWatcher();
    }
  }

  function handlePreviewLoadedMetadata() {
    if (!previewVideoEl) return;
    const maxCap = videoSource === 'file' ? MAX_UPLOAD_SOURCE_SEC : MAX_DURATION_SEC;
    if (Number.isFinite(previewVideoEl.duration) && previewVideoEl.duration >= MIN_TRIM_SEC && previewVideoEl.duration <= maxCap + 0.5) {
      totalDuration = Number(Math.min(maxCap, previewVideoEl.duration).toFixed(1));
      trimStart = 0;
      trimEnd = Number(Math.min(totalDuration, MAX_DURATION_SEC).toFixed(1));
    }
    previewVideoEl.currentTime = trimStart;
    previewVideoEl.play().catch(() => {});
  }

  function startPreviewLoopWatcher() {
    stopPreviewLoopWatcher();
    const step = () => {
      if (!showConfirmModal || !previewVideoEl) return;
      if (!previewVideoEl.paused && !isProcessing) {
        const cur = previewVideoEl.currentTime;
        currentPlaySec = cur;
        if (cur >= trimEnd - 0.04 || cur < trimStart - 0.05) {
          previewVideoEl.currentTime = trimStart;
          currentPlaySec = trimStart;
        }
      }
      loopRafId = requestAnimationFrame(step);
    };
    loopRafId = requestAnimationFrame(step);
  }

  function stopPreviewLoopWatcher() {
    if (loopRafId) {
      cancelAnimationFrame(loopRafId);
      loopRafId = null;
    }
  }

  function handleTrimStartInput(e) {
    let val = Number(e.target.value);
    if (val < 0) val = 0;
    if (val > totalDuration - MIN_TRIM_SEC) val = Number((totalDuration - MIN_TRIM_SEC).toFixed(1));
    trimStart = val;
    if (trimEnd < trimStart + MIN_TRIM_SEC) {
      trimEnd = Number(Math.min(totalDuration, trimStart + MIN_TRIM_SEC).toFixed(1));
    } else if (trimEnd - trimStart > MAX_DURATION_SEC) {
      trimEnd = Number(Math.min(totalDuration, trimStart + MAX_DURATION_SEC).toFixed(1));
    }
    if (previewVideoEl) {
      previewVideoEl.currentTime = trimStart;
      currentPlaySec = trimStart;
    }
  }

  function handleTrimEndInput(e) {
    let val = Number(e.target.value);
    if (val > totalDuration) val = totalDuration;
    if (val < MIN_TRIM_SEC) val = MIN_TRIM_SEC;
    trimEnd = val;
    if (trimStart > trimEnd - MIN_TRIM_SEC) {
      trimStart = Number(Math.max(0, trimEnd - MIN_TRIM_SEC).toFixed(1));
    } else if (trimEnd - trimStart > MAX_DURATION_SEC) {
      trimStart = Number(Math.max(0, trimEnd - MAX_DURATION_SEC).toFixed(1));
    }
    if (previewVideoEl) {
      previewVideoEl.currentTime = Math.max(trimStart, trimEnd - 0.3);
      currentPlaySec = previewVideoEl.currentTime;
    }
  }

  function resetTrim() {
    trimStart = 0;
    trimEnd = Number(Math.min(totalDuration, MAX_DURATION_SEC).toFixed(1));
    if (previewVideoEl) {
      previewVideoEl.currentTime = 0;
      currentPlaySec = 0;
    }
  }

  function cleanupModalResources() {
    stopPreviewLoopWatcher();
    if (recordedObjectURL) {
      URL.revokeObjectURL(recordedObjectURL);
      recordedObjectURL = '';
    }
    recordedBlob = null;
  }

  function closeModalDiscard() {
    if (isProcessing) return;
    showConfirmModal = false;
    cleanupModalResources();
  }

  function handleRetakeFromModal() {
    if (isProcessing) return;
    const wasFile = videoSource === 'file';
    showConfirmModal = false;
    cleanupModalResources();
    if (wasFile) {
      triggerFilePicker();
      return;
    }
    // Kamera açıksa hemen 3 sn geri sayımla yeniden çekime geç
    if (cameraActive && mediaStream) {
      handleStartCountdown();
    }
  }

  // Videodan 3 örnek kare (%20, %50, %80) çıkarır; ortadaki kare hem kapak görseli hem AI karesi olur
  async function extractSampleFramesFromBlob(blob, durationSec) {
    const safeDur = Math.max(MIN_TRIM_SEC, durationSec || MIN_TRIM_SEC);
    const ratios = [0.2, 0.5, 0.8];
    const seekTimes = ratios.map((r) => Math.max(0.05, Number((safeDur * r).toFixed(2))));

    const frames = [];
    for (let i = 0; i < seekTimes.length; i++) {
      const f = await extractThumbnailFromBlob(blob, seekTimes[i], `ai_frame_${i + 1}_${Date.now()}.jpg`);
      if (f) frames.push(f);
    }
    return frames;
  }

  // Belirli bir saniyeden tek JPEG kare çıkarır
  function extractThumbnailFromBlob(blob, seekSec, fileName = `thumb_${Date.now()}.jpg`) {
    return new Promise((resolve) => {
      const tempUrl = URL.createObjectURL(blob);
      const vid = document.createElement('video');
      vid.muted = true;
      vid.playsInline = true;
      vid.preload = 'auto';
      vid.src = tempUrl;

      let settled = false;
      let fallbackTimer = null;
      const finish = (file) => {
        if (settled) return;
        settled = true;
        if (fallbackTimer) clearTimeout(fallbackTimer);
        try {
          vid.pause();
          vid.removeAttribute('src');
          vid.load();
        } catch (_) {}
        URL.revokeObjectURL(tempUrl);
        resolve(file);
      };

      const captureFrame = () => {
        try {
          const vw = vid.videoWidth || 640;
          const vh = vid.videoHeight || 480;
          const scale = Math.min(1, 480 / vw);
          const canvas = document.createElement('canvas');
          canvas.width = Math.round(vw * scale);
          canvas.height = Math.round(vh * scale);
          const ctx = canvas.getContext('2d');
          ctx.drawImage(vid, 0, 0, canvas.width, canvas.height);
          canvas.toBlob(
            (imgBlob) => {
              if (!imgBlob) {
                finish(null);
                return;
              }
              finish(new File([imgBlob], fileName, { type: 'image/jpeg' }));
            },
            'image/jpeg',
            0.8
          );
        } catch (_) {
          finish(null);
        }
      };

      vid.onloadeddata = () => {
        const target = Math.max(0.05, seekSec);
        if (target <= 0.06) {
          captureFrame();
          return;
        }
        vid.onseeked = () => captureFrame();
        try {
          vid.currentTime = target;
        } catch (_) {
          captureFrame();
        }
      };
      vid.onerror = () => finish(null);
      fallbackTimer = setTimeout(() => finish(null), 2500);
    });
  }

  // Tarayıcı içinde harici FFmpeg olmadan gerçek zaman kırpması (Canvas + MediaRecorder)
  function trimVideoBlob(blob, startSec, endSec) {
    return new Promise((resolve, reject) => {
      const tempUrl = URL.createObjectURL(blob);
      const vid = document.createElement('video');
      vid.muted = true;
      vid.playsInline = true;
      vid.preload = 'auto';
      vid.src = tempUrl;

      let recorder = null;
      let captureStream = null;
      let rafId = null;
      let safetyTimer = null;
      let finished = false;
      const chunks = [];

      const cleanup = () => {
        if (rafId) cancelAnimationFrame(rafId);
        if (safetyTimer) clearTimeout(safetyTimer);
        if (captureStream) {
          captureStream.getTracks().forEach((t) => t.stop());
          captureStream = null;
        }
        try {
          vid.pause();
          vid.removeAttribute('src');
          vid.load();
        } catch (_) {}
        URL.revokeObjectURL(tempUrl);
      };

      vid.onerror = () => {
        cleanup();
        reject(new Error('Video kırpma sırasında okunamadı.'));
      };

      vid.onloadeddata = () => {
        const vw = vid.videoWidth || 640;
        const vh = vid.videoHeight || 480;
        const scale = Math.min(1, 960 / vw);
        const canvas = document.createElement('canvas');
        canvas.width = Math.round(vw * scale);
        canvas.height = Math.round(vh * scale);
        const ctx = canvas.getContext('2d');

        const mime = pickSupportedMimeType() || 'video/webm';
        captureStream = canvas.captureStream(30);

        try {
          recorder = new MediaRecorder(captureStream, mime ? { mimeType: mime, videoBitsPerSecond: 1800000 } : undefined);
        } catch (err) {
          cleanup();
          reject(new Error('Kırpılmış video kaydedici başlatılamadı.'));
          return;
        }

        recorder.ondataavailable = (e) => {
          if (e.data && e.data.size > 0) chunks.push(e.data);
        };

        recorder.onstop = () => {
          if (finished) return;
          finished = true;
          cleanup();
          const outBlob = new Blob(chunks, { type: recorder.mimeType || mime });
          if (outBlob.size === 0) {
            reject(new Error('Kırpılmış video dosyası boş oluştu.'));
            return;
          }
          resolve(outBlob);
        };

        const stopTrim = () => {
          if (recorder && recorder.state === 'recording') {
            try {
              recorder.stop();
            } catch (_) {}
          }
        };

        const drawFrame = () => {
          if (finished) return;
          ctx.drawImage(vid, 0, 0, canvas.width, canvas.height);
          if (vid.currentTime >= endSec - 0.03 || vid.ended) {
            stopTrim();
            return;
          }
          rafId = requestAnimationFrame(drawFrame);
        };

        const startPlaybackAndRecord = () => {
          ctx.drawImage(vid, 0, 0, canvas.width, canvas.height);
          recorder.start(100);
          vid.play().then(() => {
            rafId = requestAnimationFrame(drawFrame);
          }).catch((err) => {
            cleanup();
            reject(err);
          });

          const expectedMs = Math.max(600, Math.round((endSec - startSec) * 1000) + 450);
          safetyTimer = setTimeout(stopTrim, expectedMs);
        };

        if (startSec > 0.05) {
          vid.onseeked = () => {
            vid.onseeked = null;
            startPlaybackAndRecord();
          };
          vid.currentTime = startSec;
        } else {
          startPlaybackAndRecord();
        }
      };
    });
  }

  async function handleApproveAndUpload() {
    if (!recordedBlob || isProcessing) return;
    const chosenLabel = effectiveLabel;
    if (!chosenLabel) {
      modalError = 'Lütfen aşağıdan videonun ait olduğu TİD kelimesini seçiniz.';
      return;
    }

    isProcessing = true;
    modalError = '';
    if (previewVideoEl) previewVideoEl.pause();

    try {
      let finalBlob = recordedBlob;
      const finalDurationSec = Math.max(MIN_TRIM_SEC, trimEnd - trimStart);

      // 1. Kullanıcı kırpma yaptıysa seçili aralığı gerçekten kes
      if (isTrimmed) {
        processingLabel = `Video kırpılıyor (${trimStart.toFixed(1)} sn – ${trimEnd.toFixed(1)} sn)...`;
        finalBlob = await trimVideoBlob(recordedBlob, trimStart, trimEnd);
      }

      // 2. Yapay zeka ön kontrolü için 3 örnek kare (%20, %50, %80) çıkar; ortadaki kare kapak görseli olur
      processingLabel = 'Ön kontrol kareleri ve kapak görseli hazırlanıyor...';
      const aiFrames = await extractSampleFramesFromBlob(finalBlob, finalDurationSec);
      const thumbFile = aiFrames.length >= 2 ? aiFrames[1] : (aiFrames[0] || null);

      // 3. Sunucuya yükle (mevcut 12'lik taslak pakete + AI kuyruğuna)
      processingLabel = 'Video pakete kaydediliyor...';
      const ext = mimeToExt(finalBlob.type || activeMimeType);
      const videoFile = new File([finalBlob], `tid_video_${Date.now()}${ext}`, {
        type: finalBlob.type || activeMimeType || 'video/webm',
      });

      const savedSub = await uploadVideoSubmission(
        chosenLabel,
        videoFile,
        thumbFile,
        Math.round(finalDurationSec * 1000),
        dominantHand,
        aiFrames
      );

      showConfirmModal = false;
      cleanupModalResources();
      modalSelectedLabel = '';
      localSuccess = `"${chosenLabel}" videosu (${finalDurationSec.toFixed(1)} sn) pakete eklendi. Yapay zeka ön kontrolü başlatıldı!`;
      dispatch('uploaded', { submission: savedSub, signLabel: chosenLabel });
    } catch (err) {
      modalError = err?.message || 'Video yüklenirken bir hata oluştu.';
    } finally {
      isProcessing = false;
      processingLabel = '';
    }
  }

  function handleModalKeydown(e) {
    if (showConfirmModal && !isProcessing && e.key === 'Escape') {
      handleCancelModal();
    }
  }

  onDestroy(() => {
    stopCamera();
    if (modalWordTimer) {
      clearTimeout(modalWordTimer);
      modalWordTimer = null;
    }
    cleanupModalResources();
  });
</script>

<svelte:window on:keydown={handleModalKeydown} />

<div class="video-capture-wrapper">
  <input
    bind:this={fileInputEl}
    type="file"
    accept="video/mp4,video/webm,video/quicktime,.mp4,.webm,.mov"
    on:change={handleVideoFileSelect}
    style="display: none;"
  />

  {#if cameraError}
    <div class="vc-alert vc-alert-error">{cameraError}</div>
  {/if}
  {#if localSuccess}
    <div class="vc-alert vc-alert-success">{localSuccess}</div>
  {/if}

  <div class="vc-stage">
    {#if !cameraActive}
      <div class="vc-placeholder">
        <div class="vc-icon">🎥</div>
        <h4>Hareketli TİD Kelimesi İçin Video Kaydı veya Yükleme</h4>
        <p>
          Kamera ile <strong>"Video Çek"</strong> dediğinizde <strong>3 saniye hazırlık sayacı</strong> başlar ve kayıt
          <strong>5. saniyede</strong> otomatik biter. Dilerseniz cihazınızdan hazır bir video (MP4/WebM/MOV, maks 20 MB)
          seçip içinden en fazla 5 saniyelik bölümü kırparak pakete ekleyebilirsiniz.
        </p>
        <div class="vc-controls">
          <button
            type="button"
            class="vc-btn vc-btn-primary"
            on:click={startCamera}
            disabled={disabled}
          >
            Kamerayı Başlat (Video)
          </button>
          <button
            type="button"
            class="vc-btn vc-btn-outline"
            on:click={triggerFilePicker}
            disabled={disabled}
          >
            📁 Dosyadan Video Seç
          </button>
        </div>
      </div>
    {:else}
      <div class="vc-camera-box">
        <video
          bind:this={liveVideoEl}
          autoplay
          playsinline
          muted
          class="vc-live-video"
        ></video>

        <!-- 3-2-1 Hazırlık Sayacı Katmanı -->
        {#if countdown > 0}
          <div class="vc-countdown-overlay">
            <div class="vc-countdown-number">{countdown}</div>
            <div class="vc-countdown-text">Hazırlanın, kayıt başlamak üzere...</div>
          </div>
        {/if}

        <!-- Canlı Kayıt Göstergesi -->
        {#if isRecording}
          <div class="vc-rec-badge">
            <span class="vc-rec-dot"></span>
            <span>KAYIT • {elapsedSec.toFixed(1)} / {MAX_DURATION_SEC.toFixed(1)} sn</span>
          </div>
          <div class="vc-progress-track">
            <div class="vc-progress-fill" style="width: {recordProgressPct}%"></div>
          </div>
        {/if}
      </div>

      <div class="vc-guide-note">
        Ellerinizin ve işaretin yapıldığı bölgenin tamamının kadrajda net göründüğünden emin olun. (Mikrofon kapalıdır.)
      </div>

      <div class="vc-controls">
        {#if countdown > 0}
          <button type="button" class="vc-btn vc-btn-secondary" on:click={cancelCountdown}>
            Sayacı İptal Et
          </button>
        {:else if isRecording}
          <button type="button" class="vc-btn vc-btn-danger" on:click={stopRecordingNow}>
            ⏹ Kaydı Bitir ({elapsedSec.toFixed(1)} sn)
          </button>
        {:else}
          <button
            type="button"
            class="vc-btn vc-btn-record"
            on:click={handleStartCountdown}
            disabled={disabled}
          >
            ● Video Çek (3 sn sayaç • maks 5 sn)
          </button>
          <button
            type="button"
            class="vc-btn vc-btn-outline"
            on:click={triggerFilePicker}
            disabled={disabled}
          >
            📁 Dosyadan Video Seç
          </button>
          <button type="button" class="vc-btn vc-btn-secondary" on:click={stopCamera}>
            Kamerayı Kapat
          </button>
        {/if}
      </div>
    {/if}
  </div>
</div>

<!-- Video Onay ve Zaman Kırpma Pop-up'ı -->
{#if showConfirmModal}
  <div class="vc-modal-backdrop" role="dialog" aria-modal="true" aria-label="Video Onaylama ve Kırpma">
    <div class="vc-modal-card">
      <div class="vc-modal-header">
        <div>
          <h3>Videoyu Onaylıyor musunuz?</h3>
          <p class="vc-modal-sub">
            {#if effectiveLabel}
              Kelime: <strong>{effectiveLabel}</strong> • Fazla kalan başlangıç veya bitiş saniyelerini aşağıdan kırpabilirsiniz.
            {:else}
              Aşağıdan videonun ait olduğu TİD kelimesini seçip gerekirse süresini kırparak pakete ekleyebilirsiniz.
            {/if}
          </p>
        </div>
        <button
          type="button"
          class="vc-close-btn"
          on:click={closeModalDiscard}
          disabled={isProcessing}
          aria-label="Kapat"
        >
          ✕
        </button>
      </div>

      {#if !signLabel.trim()}
        <div class="vc-word-picker">
          <div class="vc-word-picker-top">
            <label for="vc-modal-word-input">TİD Kelimesi Seçin <span style="color:#dc2626">*</span></label>
            {#if modalSelectedLabel}
              <span class="vc-selected-chip">Seçilen: <strong>{modalSelectedLabel}</strong></span>
            {/if}
          </div>
          <input
            id="vc-modal-word-input"
            type="text"
            class="vc-word-input"
            placeholder="Kelime ara (örn: merhaba, su, teşekkür)..."
            value={modalWordQuery}
            on:input={handleModalWordInput}
            disabled={isProcessing}
          />
          <div class="vc-word-chips">
            {#if modalWordLoading}
              <span class="vc-word-hint">Kelimeler aranıyor...</span>
            {:else if modalWordItems.length === 0}
              <span class="vc-word-hint">Eşleşen kelime bulunamadı.</span>
            {:else}
              {#each modalWordItems as w}
                {@const isDis = isModalWordDisabled(w)}
                <button
                  type="button"
                  class="vc-word-chip {modalSelectedLabel === w ? 'active' : ''} {isDis ? 'disabled-chip' : ''}"
                  on:click={() => {
                    if (isDis) return;
                    modalSelectedLabel = w;
                    modalError = '';
                  }}
                  disabled={isProcessing || isDis}
                  title={isDis ? 'Bu kelimenin kotası dolmuş veya pasife alınmıştır' : w}
                >
                  {w}{#if isDis} (DOLU){/if}
                </button>
              {/each}
            {/if}
          </div>
        </div>
      {/if}

      {#if modalError}
        <div class="vc-alert vc-alert-error">{modalError}</div>
      {/if}

      <div class="vc-preview-container">
        <video
          bind:this={previewVideoEl}
          src={recordedObjectURL}
          playsinline
          muted
          autoplay
          on:loadedmetadata={handlePreviewLoadedMetadata}
          class="vc-preview-video"
        ></video>
        <div class="vc-preview-pill">
          Kırpılmış Önizleme: {trimStart.toFixed(1)} sn – {trimEnd.toFixed(1)} sn ({selectedDuration.toFixed(1)} sn)
        </div>
      </div>

      <!-- Zaman Kırpma (Trim) Çubuğu -->
      <div class="vc-trim-box">
        <div class="vc-trim-header">
          <span class="vc-trim-title">
            ✂️ Video Süresini Kırp {#if totalDuration > MAX_DURATION_SEC}<small style="font-weight:500;color:#64748b">(maks 5.0 sn aralık)</small>{/if}
          </span>
          <div class="vc-trim-meta">
            <span>Seçili Süre: <strong>{selectedDuration.toFixed(1)} sn</strong> / {totalDuration.toFixed(1)} sn</span>
            {#if isTrimmed}
              <button type="button" class="vc-link-btn" on:click={resetTrim} disabled={isProcessing}>
                Sıfırla
              </button>
            {/if}
          </div>
        </div>

        <!-- Görsel Zaman Çizelgesi -->
        <div class="vc-timeline-bar">
          <div class="vc-timeline-selected" style="left: {leftPct}%; width: {widthPct}%;"></div>
          <div class="vc-timeline-playhead" style="left: {playheadPct}%;"></div>
        </div>

        <div class="vc-sliders-grid">
          <label class="vc-slider-field">
            <span>Başlangıç: <strong>{trimStart.toFixed(1)} sn</strong></span>
            <input
              type="range"
              min="0"
              max={Math.max(0, Number((totalDuration - MIN_TRIM_SEC).toFixed(1)))}
              step="0.1"
              value={trimStart}
              on:input={handleTrimStartInput}
              disabled={isProcessing}
            />
          </label>

          <label class="vc-slider-field">
            <span>Bitiş: <strong>{trimEnd.toFixed(1)} sn</strong></span>
            <input
              type="range"
              min={MIN_TRIM_SEC}
              max={totalDuration}
              step="0.1"
              value={trimEnd}
              on:input={handleTrimEndInput}
              disabled={isProcessing}
            />
          </label>
        </div>
      </div>

      {#if isProcessing}
        <div class="vc-processing-bar">
          <span class="vc-spinner"></span>
          <span>{processingLabel || 'İşleniyor...'}</span>
        </div>
      {/if}

      <div class="vc-modal-actions">
        <button
          type="button"
          class="vc-btn vc-btn-secondary"
          on:click={closeModalDiscard}
          disabled={isProcessing}
        >
          İptal
        </button>
        <button
          type="button"
          class="vc-btn vc-btn-outline"
          on:click={handleRetakeFromModal}
          disabled={isProcessing}
        >
          {videoSource === 'file' ? '📁 Farklı Video Seç' : '↻ Yeniden Çek'}
        </button>
        <button
          type="button"
          class="vc-btn vc-btn-approve"
          on:click={handleApproveAndUpload}
          disabled={isProcessing}
        >
          {#if isProcessing}
            Kaydediliyor...
          {:else}
            ✓ Onayla ve Pakete Ekle
          {/if}
        </button>
      </div>
    </div>
  </div>
{/if}

<style>
  .video-capture-wrapper {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .vc-alert {
    padding: 10px 14px;
    border-radius: 8px;
    font-size: 0.9rem;
    font-weight: 500;
  }

  .vc-alert-error {
    background: #fef2f2;
    color: #991b1b;
    border: 1px solid #fecaca;
  }

  .vc-alert-success {
    background: #ecfdf5;
    color: #065f46;
    border: 1px solid #a7f3d0;
  }

  .vc-stage {
    background: #f8fafc;
    border: 1px solid #e2e8f0;
    border-radius: 12px;
    padding: 16px;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 12px;
  }

  .vc-placeholder {
    text-align: center;
    max-width: 520px;
    padding: 24px 16px;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 10px;
  }

  .vc-icon {
    font-size: 2.5rem;
  }

  .vc-placeholder h4 {
    margin: 0;
    color: #0f172a;
    font-size: 1.05rem;
  }

  .vc-placeholder p {
    margin: 0;
    color: #475569;
    font-size: 0.9rem;
    line-height: 1.5;
  }

  .vc-camera-box {
    position: relative;
    width: 100%;
    max-width: 640px;
    background: #0f172a;
    border-radius: 12px;
    overflow: hidden;
    aspect-ratio: 4 / 3;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .vc-live-video {
    width: 100%;
    height: 100%;
    object-fit: cover;
    transform: scaleX(-1);
  }

  .vc-countdown-overlay {
    position: absolute;
    inset: 0;
    background: rgba(15, 23, 42, 0.55);
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 8px;
    color: #ffffff;
  }

  .vc-countdown-number {
    font-size: 5rem;
    font-weight: 800;
    line-height: 1;
    text-shadow: 0 4px 18px rgba(0, 0, 0, 0.45);
  }

  .vc-countdown-text {
    font-size: 1rem;
    font-weight: 600;
    background: rgba(15, 23, 42, 0.75);
    padding: 6px 14px;
    border-radius: 999px;
  }

  .vc-rec-badge {
    position: absolute;
    top: 12px;
    left: 12px;
    background: rgba(185, 28, 28, 0.92);
    color: #ffffff;
    padding: 6px 12px;
    border-radius: 999px;
    font-size: 0.85rem;
    font-weight: 700;
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .vc-rec-dot {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: #ffffff;
    animation: vcPulse 1s infinite;
  }

  @keyframes vcPulse {
    0%, 100% { opacity: 1; }
    50% { opacity: 0.25; }
  }

  .vc-progress-track {
    position: absolute;
    bottom: 0;
    left: 0;
    right: 0;
    height: 6px;
    background: rgba(255, 255, 255, 0.25);
  }

  .vc-progress-fill {
    height: 100%;
    background: #ef4444;
    transition: width 50ms linear;
  }

  .vc-guide-note {
    font-size: 0.84rem;
    color: #475569;
    text-align: center;
  }

  .vc-controls {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    justify-content: center;
  }

  .vc-btn {
    border: none;
    border-radius: 8px;
    padding: 10px 18px;
    font-size: 0.92rem;
    font-weight: 600;
    cursor: pointer;
    transition: opacity 0.15s, background 0.15s;
  }

  .vc-btn:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }

  .vc-btn-primary {
    background: #2563eb;
    color: #ffffff;
  }
  .vc-btn-primary:hover:not(:disabled) {
    background: #1d4ed8;
  }

  .vc-btn-record {
    background: #dc2626;
    color: #ffffff;
  }
  .vc-btn-record:hover:not(:disabled) {
    background: #b91c1c;
  }

  .vc-btn-danger {
    background: #991b1b;
    color: #ffffff;
  }

  .vc-btn-secondary {
    background: #e2e8f0;
    color: #1e293b;
  }
  .vc-btn-secondary:hover:not(:disabled) {
    background: #cbd5e1;
  }

  .vc-btn-outline {
    background: #ffffff;
    color: #1e293b;
    border: 1px solid #cbd5e1;
  }
  .vc-btn-outline:hover:not(:disabled) {
    background: #f1f5f9;
  }

  .vc-btn-approve {
    background: #059669;
    color: #ffffff;
  }
  .vc-btn-approve:hover:not(:disabled) {
    background: #047857;
  }

  /* Onay & Kırpma Pop-up (Modal) */
  .vc-modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(15, 23, 42, 0.72);
    z-index: 9999;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 16px;
  }

  .vc-modal-card {
    background: #ffffff;
    border-radius: 14px;
    width: 100%;
    max-width: 620px;
    max-height: 92vh;
    overflow-y: auto;
    padding: 20px;
    box-shadow: 0 24px 50px rgba(0, 0, 0, 0.35);
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .vc-modal-header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
  }

  .vc-modal-header h3 {
    margin: 0;
    color: #0f172a;
    font-size: 1.15rem;
  }

  .vc-modal-sub {
    margin: 4px 0 0;
    color: #475569;
    font-size: 0.88rem;
  }

  .vc-close-btn {
    border: none;
    background: #f1f5f9;
    color: #334155;
    width: 32px;
    height: 32px;
    border-radius: 8px;
    cursor: pointer;
    font-size: 1rem;
    font-weight: 700;
  }

  .vc-preview-container {
    position: relative;
    background: #0f172a;
    border-radius: 10px;
    overflow: hidden;
    aspect-ratio: 4 / 3;
    max-height: 340px;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .vc-preview-video {
    width: 100%;
    height: 100%;
    object-fit: contain;
  }

  .vc-preview-pill {
    position: absolute;
    bottom: 10px;
    left: 50%;
    transform: translateX(-50%);
    background: rgba(15, 23, 42, 0.82);
    color: #f8fafc;
    padding: 5px 12px;
    border-radius: 999px;
    font-size: 0.8rem;
    font-weight: 600;
    white-space: nowrap;
  }

  .vc-trim-box {
    background: #f8fafc;
    border: 1px solid #e2e8f0;
    border-radius: 10px;
    padding: 12px 14px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .vc-trim-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 8px;
    font-size: 0.88rem;
  }

  .vc-trim-title {
    font-weight: 700;
    color: #0f172a;
  }

  .vc-trim-meta {
    display: flex;
    align-items: center;
    gap: 10px;
    color: #334155;
  }

  .vc-link-btn {
    border: none;
    background: transparent;
    color: #2563eb;
    font-weight: 600;
    cursor: pointer;
    text-decoration: underline;
    padding: 0;
    font-size: 0.85rem;
  }

  .vc-timeline-bar {
    position: relative;
    height: 12px;
    background: #cbd5e1;
    border-radius: 999px;
    overflow: hidden;
  }

  .vc-timeline-selected {
    position: absolute;
    top: 0;
    bottom: 0;
    background: #2563eb;
    border-radius: 999px;
  }

  .vc-timeline-playhead {
    position: absolute;
    top: 0;
    bottom: 0;
    width: 3px;
    background: #facc15;
    z-index: 2;
  }

  .vc-sliders-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 14px;
  }

  @media (max-width: 520px) {
    .vc-sliders-grid {
      grid-template-columns: 1fr;
    }
  }

  .vc-slider-field {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 0.85rem;
    color: #334155;
  }

  .vc-slider-field input[type='range'] {
    width: 100%;
    accent-color: #2563eb;
    cursor: pointer;
  }

  .vc-processing-bar {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 10px;
    padding: 10px;
    background: #eff6ff;
    color: #1e40af;
    border-radius: 8px;
    font-size: 0.9rem;
    font-weight: 600;
  }

  .vc-spinner {
    width: 16px;
    height: 16px;
    border: 2px solid #93c5fd;
    border-top-color: #1d4ed8;
    border-radius: 50%;
    animation: vcSpin 0.8s linear infinite;
  }

  @keyframes vcSpin {
    to { transform: rotate(360deg); }
  }

  .vc-modal-actions {
    display: flex;
    justify-content: flex-end;
    flex-wrap: wrap;
    gap: 10px;
    padding-top: 4px;
  }

  .vc-word-picker {
    background: #fffbeb;
    border: 1px solid #fde68a;
    border-radius: 10px;
    padding: 10px 12px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .vc-word-picker-top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    font-size: 0.86rem;
    font-weight: 700;
    color: #92400e;
  }

  .vc-selected-chip {
    background: #ecfdf5;
    color: #065f46;
    border: 1px solid #a7f3d0;
    padding: 2px 8px;
    border-radius: 999px;
    font-size: 0.8rem;
  }

  .vc-word-input {
    width: 100%;
    padding: 8px 10px;
    border: 1px solid #cbd5e1;
    border-radius: 6px;
    font-size: 0.88rem;
    box-sizing: border-box;
  }

  .vc-word-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    max-height: 92px;
    overflow-y: auto;
  }

  .vc-word-chip {
    border: 1px solid #cbd5e1;
    background: #ffffff;
    color: #1e293b;
    padding: 4px 10px;
    border-radius: 6px;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
  }

  .vc-word-chip.active {
    background: #2563eb;
    border-color: #2563eb;
    color: #ffffff;
  }

  .vc-word-hint {
    font-size: 0.82rem;
    color: #64748b;
  }
</style>
