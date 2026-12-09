<script>
  import { onMount, onDestroy, createEventDispatcher } from 'svelte';
  import {
    getUserBatches,
    getBatchDetails,
    submitBatch,
    deleteSubmission,
    confirmSubmission,
  } from '../services/api.js';

  const dispatch = createEventDispatcher();

  export let draftPhotoCount = 0;

  let batches = [];
  let selectedBatchId = null;
  let selectedBatch = null;
  let submissions = [];
  let loadingBatches = false;
  let loadingDetails = false;
  let submitting = false;
  let actionInProgress = null;
  let errorMsg = '';
  let successMsg = '';
  let previewMedia = null; // { url, mediaType, label, durationMs }
  let pollTimer = null;
  let pollAttempts = 0;
  let batchDetailSeq = 0;
  const MAX_POLL_ATTEMPTS = 25;

  $: draftSubmissions = submissions.filter((s) => s.status === 'draft' || s.status === 'ai_pending');
  $: canSubmitBatch = draftSubmissions.length > 0;

  export async function refresh() {
    await loadBatches(true);
  }

  async function loadBatches(keepSelection = true) {
    loadingBatches = true;
    errorMsg = '';
    try {
      const list = await getUserBatches();
      batches = list || [];

      // Aktif (tamamlanmamış ve kotası dolmamış, yoksa tamamlanmamış en güncel) paketin fotoğraf sayısını bildir
      const openBatch = batches.find((b) => b.status !== 'completed' && b.photo_count < b.max_photos);
      const pendingBatch = batches.find((b) => b.status !== 'completed');
      const activeBatch = openBatch || pendingBatch || null;
      draftPhotoCount = activeBatch ? activeBatch.photo_count : 0;

      if (keepSelection && selectedBatchId) {
        const stillExists = batches.find((b) => b.id === selectedBatchId);
        if (stillExists) {
          await loadBatchDetails(selectedBatchId, true);
          return;
        }
      }

      if (activeBatch && !selectedBatchId) {
        await selectBatch(activeBatch.id);
      }
    } catch (err) {
      errorMsg = err.message || 'Paket dosyaları alınamadı.';
    } finally {
      loadingBatches = false;
    }
  }

  async function selectBatch(batchId) {
    if (selectedBatchId === batchId) {
      selectedBatchId = null;
      selectedBatch = null;
      submissions = [];
      if (pollTimer) clearTimeout(pollTimer);
      pollAttempts = 0;
      return;
    }
    selectedBatchId = batchId;
    pollAttempts = 0;
    await loadBatchDetails(batchId, false);
  }

  async function loadBatchDetails(batchId, silent = false) {
    const reqId = ++batchDetailSeq;
    if (!silent) loadingDetails = true;
    try {
      const data = await getBatchDetails(batchId);
      if (reqId !== batchDetailSeq || selectedBatchId !== batchId) return;
      selectedBatch = data.batch;
      submissions = data.submissions || [];

      batches = batches.map((b) =>
        b.id === batchId
          ? {
              ...b,
              photo_count: submissions.length,
              draft_count: data.batch.draft_count,
              status: data.batch.status,
            }
          : b
      );

      const openBatch = batches.find((b) => b.status !== 'completed' && b.photo_count < b.max_photos);
      const pendingBatch = batches.find((b) => b.status !== 'completed');
      const activeBatch = openBatch || pendingBatch || null;
      draftPhotoCount = activeBatch ? activeBatch.photo_count : 0;

      schedulePoll();
    } catch (err) {
      if (!silent && reqId === batchDetailSeq) errorMsg = err.message || 'Paket içeriği yüklenemedi.';
    } finally {
      if (!silent && reqId === batchDetailSeq) loadingDetails = false;
    }
  }

  function schedulePoll() {
    if (pollTimer) clearTimeout(pollTimer);
    if (!selectedBatchId) return;
    // Yalnızca taslak aşamasındaki ve henüz AI sonucu gelmemiş gönderiler için sınırlı polling yap
    const needsPoll = submissions.some(
      (s) => (s.status === 'draft' || s.status === 'ai_pending') && !s.ai_validation_result
    );
    if (needsPoll && pollAttempts < MAX_POLL_ATTEMPTS) {
      pollAttempts += 1;
      pollTimer = setTimeout(() => {
        if (selectedBatchId) {
          loadBatchDetails(selectedBatchId, true);
        }
      }, 3000);
    } else if (!needsPoll) {
      pollAttempts = 0;
    }
  }

  async function handleKeepInBatch(sub) {
    if (actionInProgress) return;
    actionInProgress = sub.id;
    errorMsg = '';
    try {
      await confirmSubmission(sub.id);
      await loadBatchDetails(selectedBatchId, true);
    } catch (err) {
      errorMsg = err.message || 'İşlem başarısız oldu.';
    } finally {
      actionInProgress = null;
    }
  }

  async function handleDelete(sub, isRetake = false) {
    if (actionInProgress) return;
    const itemWord = sub.media_type === 'video' ? 'videosunu' : 'fotoğrafını';
    if (!isRetake && !confirm(`"${sub.sign_label}" ${itemWord} paketten silmek istediğinize emin misiniz?`)) {
      return;
    }
    actionInProgress = sub.id;
    errorMsg = '';
    try {
      const labelToRetake = sub.sign_label;
      const mediaTypeToRetake = sub.media_type || 'image';
      await deleteSubmission(sub.id);
      await loadBatchDetails(selectedBatchId, true);
      dispatch('changed');
      if (isRetake) {
        dispatch('retake', { signLabel: labelToRetake, mediaType: mediaTypeToRetake });
      }
    } catch (err) {
      errorMsg = err.message || 'Kayıt silinemedi.';
    } finally {
      actionInProgress = null;
    }
  }

  async function handleSubmitBatch() {
    if (!selectedBatch) return;
    if (draftSubmissions.length === 0) {
      errorMsg = 'Pakette uzmana gönderilecek yeni fotoğraf bulunmuyor.';
      return;
    }

    const unconfirmedLow = draftSubmissions.filter(
      (s) => s.ai_validation_result && getScore(s) < 70 && !s.ai_validation_result.user_confirmed
    );
    if (unconfirmedLow.length > 0) {
      const proceed = confirm(
        `Pakette düşük LLM skorlu ${unconfirmedLow.length} fotoğraf var. Bunları da paketin içinde tutarak ${draftSubmissions.length} fotoğrafı uzmana göndermek istiyor musunuz?`
      );
      if (!proceed) return;
    } else {
      const proceed = confirm(
        `Paket #${selectedBatch.batch_number} içerisindeki ${draftSubmissions.length} fotoğrafı uzman incelemesine göndermek istiyor musunuz?`
      );
      if (!proceed) return;
    }

    submitting = true;
    errorMsg = '';
    successMsg = '';
    try {
      await submitBatch(selectedBatch.id);
      const remaining = Math.max(0, selectedBatch.max_photos - submissions.length);
      if (remaining > 0) {
        successMsg = `Paket #${selectedBatch.batch_number} uzmana gönderildi. Paket kotası (${submissions.length}/${selectedBatch.max_photos}) henüz dolmadığı için yeni çekeceğiniz fotoğraflar aynı pakete ilave edilecektir.`;
      } else {
        successMsg = `Paket #${selectedBatch.batch_number} (${submissions.length}/${selectedBatch.max_photos}) tam kapasiteyle uzmana gönderildi.`;
      }
      await loadBatches(true);
      dispatch('submitted');
    } catch (err) {
      errorMsg = err.message || 'Paket uzmana gönderilemedi.';
    } finally {
      submitting = false;
    }
  }

  function isDraftPhoto(sub) {
    return sub.status === 'draft' || sub.status === 'ai_pending';
  }

  function getScore(sub) {
    const ai = sub.ai_validation_result;
    if (!ai) return null;
    return typeof ai.confidence === 'number' ? ai.confidence : ai.quality_score || 0;
  }

  function isAIApproved(sub) {
    const ai = sub.ai_validation_result;
    if (!ai) return false;
    const score = getScore(sub);
    return ai.passed || score >= 70;
  }

  function formatDate(isoStr) {
    if (!isoStr) return '-';
    try {
      const d = new Date(isoStr);
      return d.toLocaleDateString('tr-TR', {
        day: '2-digit',
        month: 'short',
        year: 'numeric',
        hour: '2-digit',
        minute: '2-digit',
      });
    } catch (_) {
      return isoStr;
    }
  }

  onMount(() => {
    loadBatches(false);
  });

  onDestroy(() => {
    if (pollTimer) clearTimeout(pollTimer);
  });
</script>

<div class="packages-section">
  <div class="section-header">
    <div>
      <h3>Fotoğraf Paketi (Dosyam)</h3>
      <p class="subtitle">
        Paket kotası (12 fotoğraf) dolana kadar çektiğiniz tüm fotoğraflar aynı paket dosyasına ilave edilir. Dosyaya tıklayarak içerik tablosunu açıp yönetebilirsiniz.
      </p>
    </div>
    <button type="button" class="refresh-btn" on:click={() => loadBatches(true)} disabled={loadingBatches}>
      {loadingBatches ? 'Yenileniyor...' : 'Paketi Yenile'}
    </button>
  </div>

  {#if errorMsg}
    <div class="gov-alert danger">{errorMsg}</div>
  {/if}
  {#if successMsg}
    <div class="gov-alert success">{successMsg}</div>
  {/if}

  <!-- Dosya Görünümlü Paket Listesi -->
  <div class="folders-grid">
    {#each batches as b (b.id)}
      <button
        type="button"
        class="folder-card {selectedBatchId === b.id ? 'active' : ''} {b.photo_count < b.max_photos ? 'is-draft' : 'is-submitted'}"
        on:click={() => selectBatch(b.id)}
      >
        <div class="folder-graphic">
          <div class="folder-tab-top"></div>
          <div class="folder-body-box">
            <span class="folder-count-num">{b.photo_count} / {b.max_photos}</span>
            <span class="folder-count-label">KOTA</span>
          </div>
        </div>

        <div class="folder-details">
          <div class="folder-title-row">
            <span class="folder-name">PAKET DOSYASI #{b.batch_number}</span>
            {#if b.status === 'completed'}
              <span class="folder-badge submitted">TAMAMLANDI (12/12)</span>
            {:else if b.photo_count >= b.max_photos && b.draft_count === 0}
              <span class="folder-badge draft">UZMAN DEĞERLENDİRMESİNDE (12/12)</span>
            {:else if b.draft_count > 0}
              <span class="folder-badge draft">{b.draft_count} YENİ FOTOĞRAF</span>
            {:else if b.status === 'submitted'}
              <span class="folder-badge submitted">İLAVE EDİLEBİLİR ({b.photo_count}/{b.max_photos})</span>
            {:else}
              <span class="folder-badge draft">AKTİF PAKET ({b.photo_count}/{b.max_photos})</span>
            {/if}
          </div>
          <span class="folder-date">
            {b.submitted_at
              ? `Son Gönderim: ${formatDate(b.submitted_at)}`
              : `Oluşturulma: ${formatDate(b.created_at)}`}
          </span>
          <span class="folder-click-hint">
            {selectedBatchId === b.id ? 'Tabloyu gizlemek için tıklayın' : 'Paket tablosunu açmak için tıklayın'}
          </span>
        </div>
      </button>
    {/each}
  </div>

  <!-- Seçili Dosyanın (Paketin) İçerik Tablosu -->
  {#if selectedBatch}
    <div class="batch-table-card">
      <div class="batch-table-header">
        <div>
          <div class="batch-title-group">
            <h4>PAKET DOSYASI #{selectedBatch.batch_number} — İÇERİK TABLOSU</h4>
            <span class="count-pill">Kapasite: {submissions.length} / {selectedBatch.max_photos}</span>
            {#if draftSubmissions.length > 0}
              <span class="draft-pill">Gönderilmeyi Bekleyen: {draftSubmissions.length}</span>
            {/if}
          </div>
          <p class="table-sub">
            {#if submissions.length < selectedBatch.max_photos}
              Paket kotası ({selectedBatch.max_photos}) dolana kadar yeni çektiğiniz fotoğraflar bu pakete ilave edilir. Yeni paket ancak bu paket dolup uzman tarafından değerlendirildikten sonra açılır.
            {:else if selectedBatch.status === 'completed'}
              Bu paket uzman tarafından tamamen değerlendirilmiştir.
            {:else}
              Paket kotası ({selectedBatch.max_photos}/{selectedBatch.max_photos}) dolmuştur. Uzman bu paketteki tüm fotoğrafları değerlendirdikten sonra yeni paket açılacaktır.
            {/if}
          </p>
        </div>

        <button
          type="button"
          class="btn-submit-package"
          disabled={submitting || !canSubmitBatch}
          on:click={handleSubmitBatch}
        >
          {#if submitting}
            Paketi Gönderiyor...
          {:else if canSubmitBatch}
            Paketi Uzmana Gönder ({draftSubmissions.length} Fotoğraf)
          {:else}
            Paketteki Fotoğraflar Gönderildi
          {/if}
        </button>
      </div>

      {#if loadingDetails}
        <div class="empty-box">Paket içeriği yükleniyor...</div>
      {:else if submissions.length === 0}
        <div class="empty-box">
          <p>Bu paket dosyasında henüz fotoğraf bulunmuyor.</p>
          <span>Yukarıdaki kayıt ekranından fotoğraf çektiğinizde otomatik olarak bu paketin içine düşecektir.</span>
        </div>
      {:else}
        <div class="table-scroll">
          <table class="package-table">
            <thead>
              <tr>
                <th>Görsel</th>
                <th>İşaret Adı</th>
                <th>LLM Skoru</th>
                <th>Durum / Bildirim</th>
                <th>Değerlendirme Açıklaması</th>
                <th>İşlemler</th>
              </tr>
            </thead>
            <tbody>
              {#each submissions as sub (sub.id)}
                <tr>
                  <!-- Küçük Görsel / Video Kapak -->
                  <td class="thumb-col">
                    <button
                      type="button"
                      class="thumb-btn"
                      on:click={() =>
                        (previewMedia = {
                          url: sub.image_url,
                          mediaType: sub.media_type || 'image',
                          label: sub.sign_label,
                          durationMs: sub.duration_ms || 0,
                        })}
                      title={sub.media_type === 'video' ? 'Videoyu izlemek için tıklayın' : 'Büyütmek için tıklayın'}
                    >
                      {#if sub.media_type === 'video'}
                        <div class="video-thumb-wrap">
                          {#if sub.thumbnail_url}
                            <img src={sub.thumbnail_url} alt={sub.sign_label} class="thumb-img" />
                          {:else}
                            <div class="video-thumb-fallback">🎥</div>
                          {/if}
                          <span class="video-badge-mini">
                            ▶ {sub.duration_ms ? `${(sub.duration_ms / 1000).toFixed(1)}s` : 'Video'}
                          </span>
                        </div>
                      {:else}
                        <img src={sub.image_url} alt={sub.sign_label} class="thumb-img" />
                      {/if}
                    </button>
                  </td>

                  <!-- İşaret Adı -->
                  <td class="label-col">
                    <strong>{sub.sign_label}</strong>
                    {#if sub.media_type === 'video'}
                      <span class="media-type-chip video">VİDEO</span>
                    {/if}
                  </td>

                  <!-- LLM Skoru -->
                  <td class="score-col">
                    {#if sub.ai_validation_result}
                      <span class="llm-score-badge {isAIApproved(sub) ? 'high' : 'low'}">
                        %{getScore(sub)}
                      </span>
                    {:else}
                      <span class="llm-score-badge waiting">Analizde...</span>
                    {/if}
                  </td>

                  <!-- Durum / Bildirim -->
                  <td class="status-col">
                    {#if sub.status === 'approved'}
                      <span class="status-pill approved">UZMAN ONAYLADI</span>
                    {:else if sub.status === 'rejected'}
                      <span class="status-pill rejected">UZMAN REDDETTİ</span>
                    {:else if sub.status === 'irrelevant'}
                      <span class="status-pill rejected">ALAKASIZ GÖRSEL (-10 PUAN)</span>
                    {:else if sub.status === 'feedback'}
                      <span class="status-pill warning">DÜZELTME İSTENDİ</span>
                    {:else if sub.status === 'pending'}
                      <span class="status-pill pending">UZMAN SIRASINDA</span>
                    {:else if !sub.ai_validation_result}
                      <span class="status-pill waiting">LLM İNCELEMESİNDE</span>
                    {:else if isAIApproved(sub)}
                      <span class="status-pill ai-approved">YAPAY ZEKA TARAFINDAN ONAYLANDI</span>
                    {:else if sub.ai_validation_result.user_confirmed}
                      <span class="status-pill kept">PAKETTE SAKLANDI</span>
                    {:else}
                      <span class="status-pill low-score">DÜŞÜK LLM SKORU</span>
                    {/if}
                  </td>

                  <!-- Açıklama -->
                  <td class="desc-col">
                    {#if sub.rejection_reason}
                      <div class="referee-note-box">Uzman Notu: {sub.rejection_reason}</div>
                    {:else if sub.ai_validation_result}
                      <div class="ai-desc-text">
                        <span>{sub.ai_validation_result.reasoning || '-'}</span>
                        {#if sub.ai_validation_result.issues && sub.ai_validation_result.issues !== 'yok'}
                          <small class="issue-line">Kusur: {sub.ai_validation_result.issues}</small>
                        {/if}
                      </div>
                    {:else if sub.media_type === 'video'}
                      <span class="muted">
                        LLM video karelerini inceliyor ({sub.duration_ms ? `${(sub.duration_ms / 1000).toFixed(1)} sn` : 'video'})...
                      </span>
                    {:else}
                      <span class="muted">LLM fotoğraf kalitesini inceliyor...</span>
                    {/if}
                  </td>

                  <!-- İşlemler (Sil / Yeniden Çek / Sakla) -->
                  <td class="actions-col">
                    {#if isDraftPhoto(sub)}
                      <div class="row-actions">
                        {#if sub.ai_validation_result && !isAIApproved(sub) && !sub.ai_validation_result.user_confirmed}
                          <button
                            type="button"
                            class="act-btn keep"
                            disabled={actionInProgress === sub.id}
                            on:click={() => handleKeepInBatch(sub)}
                            title="Düşük skora rağmen fotoğrafı paketin içinde tut"
                          >
                            Sakla
                          </button>
                        {/if}
                        <button
                          type="button"
                          class="act-btn retake"
                          disabled={actionInProgress === sub.id}
                          on:click={() => handleDelete(sub, true)}
                          title="Bu fotoğrafı sil ve aynı işaret için yeniden çek"
                        >
                          Yeniden Çek
                        </button>
                        <button
                          type="button"
                          class="act-btn delete"
                          disabled={actionInProgress === sub.id}
                          on:click={() => handleDelete(sub, false)}
                          title="Paketten tamamen sil"
                        >
                          Sil
                        </button>
                      </div>
                    {:else}
                      <span class="locked-label">Uzmana Gönderildi</span>
                    {/if}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>

        <div class="batch-table-footer">
          <span class="footer-note">
            Paket Kotası: <strong>{submissions.length} / {selectedBatch.max_photos}</strong>
            {#if submissions.length < selectedBatch.max_photos}
              — Kalan Kota: <strong>{selectedBatch.max_photos - submissions.length}</strong> fotoğraf daha bu pakete ilave edilebilir.
            {/if}
          </span>
          {#if canSubmitBatch}
            <button
              type="button"
              class="btn-submit-package"
              disabled={submitting}
              on:click={handleSubmitBatch}
            >
              {submitting ? 'Paketi Gönderiyor...' : `Paketi Uzmana Gönder (${draftSubmissions.length} Fotoğraf)`}
            </button>
          {/if}
        </div>
      {/if}
    </div>
  {/if}
</div>

<!-- Görsel / Video Önizleme Modalı -->
{#if previewMedia}
  <div
    class="modal-backdrop"
    role="dialog"
    aria-modal="true"
    tabindex="-1"
    on:click={() => (previewMedia = null)}
    on:keydown={(e) => e.key === 'Escape' && (previewMedia = null)}
  >
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div class="modal-content" on:click|stopPropagation>
      <div class="modal-bar">
        <span>
          {previewMedia.mediaType === 'video' ? 'VİDEO ÖN İZLEME' : 'GÖRSEL ÖN İZLEME'}
          {#if previewMedia.label}
            — {previewMedia.label}
          {/if}
        </span>
        <button type="button" class="modal-close" on:click={() => (previewMedia = null)}>KAPAT</button>
      </div>
      {#if previewMedia.mediaType === 'video'}
        <video
          src={previewMedia.url}
          controls
          autoplay
          loop
          muted
          playsinline
          class="modal-video"
        ></video>
      {:else}
        <img src={previewMedia.url} alt="Ön İzleme" class="modal-img" />
      {/if}
    </div>
  </div>
{/if}

<style>
  .packages-section {
    background: #ffffff;
    padding: 24px;
    border-radius: 4px;
    border: 1px solid #cbd5e1;
    box-shadow: 0 1px 3px rgba(0, 0, 0, 0.05);
  }

  .section-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 16px;
    flex-wrap: wrap;
    margin-bottom: 18px;
    padding-bottom: 14px;
    border-bottom: 1px solid #e2e8f0;
  }

  h3 {
    margin: 0 0 4px;
    font-size: 16px;
    font-weight: 700;
    color: #0f172a;
  }

  .subtitle {
    margin: 0;
    font-size: 13px;
    color: #64748b;
  }

  .refresh-btn {
    padding: 7px 14px;
    border: 1px solid #cbd5e1;
    background: #f8fafc;
    border-radius: 4px;
    font-size: 12px;
    font-weight: 600;
    color: #334155;
    cursor: pointer;
  }

  .refresh-btn:hover:not(:disabled) {
    background: #e2e8f0;
  }

  .gov-alert {
    padding: 10px 14px;
    font-size: 13px;
    font-weight: 500;
    margin-bottom: 16px;
    border-radius: 3px;
    border-left: 4px solid;
  }

  .gov-alert.danger {
    background: #fef2f2;
    border-color: #dc2626;
    color: #991b1b;
  }

  .gov-alert.success {
    background: #f0fdf4;
    border-color: #16a34a;
    color: #166534;
  }

  /* Dosya (Klasör) Kartları Grid */
  .folders-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(310px, 1fr));
    gap: 14px;
    margin-bottom: 20px;
  }

  .folder-card {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 14px 16px;
    background: #f8fafc;
    border: 2px solid #cbd5e1;
    border-radius: 4px;
    text-align: left;
    cursor: pointer;
    transition: border-color 0.15s, background-color 0.15s;
  }

  .folder-card:hover {
    background: #f1f5f9;
    border-color: #64748b;
  }

  .folder-card.active {
    background: #ffffff;
    border-color: #0f172a;
    box-shadow: 0 2px 6px rgba(15, 23, 42, 0.08);
  }

  /* Klasör İkonu Çizimi */
  .folder-graphic {
    width: 64px;
    height: 52px;
    position: relative;
    flex-shrink: 0;
  }

  .folder-tab-top {
    position: absolute;
    top: 0;
    left: 0;
    width: 28px;
    height: 9px;
    background: #334155;
    border-radius: 3px 3px 0 0;
  }

  .folder-card.is-draft .folder-tab-top,
  .folder-card.is-draft .folder-body-box {
    background: #0f172a;
  }

  .folder-body-box {
    position: absolute;
    top: 8px;
    left: 0;
    right: 0;
    bottom: 0;
    background: #475569;
    border-radius: 0 4px 4px 4px;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    color: #ffffff;
  }

  .folder-count-num {
    font-size: 13px;
    font-weight: 800;
    line-height: 1.1;
  }

  .folder-count-label {
    font-size: 8px;
    font-weight: 600;
    letter-spacing: 0.05em;
    opacity: 0.85;
    margin-top: 2px;
  }

  .folder-details {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
  }

  .folder-title-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }

  .folder-name {
    font-size: 13px;
    font-weight: 700;
    color: #0f172a;
  }

  .folder-badge {
    font-size: 9px;
    font-weight: 700;
    padding: 2px 6px;
    border-radius: 2px;
    letter-spacing: 0.04em;
    white-space: nowrap;
  }

  .folder-badge.draft {
    background: #e2e8f0;
    color: #0f172a;
  }

  .folder-badge.submitted {
    background: #f0fdf4;
    color: #166534;
    border: 1px solid #bbf7d0;
  }

  .folder-date {
    font-size: 11px;
    color: #64748b;
  }

  .folder-click-hint {
    font-size: 11px;
    font-weight: 600;
    color: #334155;
  }

  /* Açılan Paket Tablosu Alanı */
  .batch-table-card {
    border: 1px solid #94a3b8;
    border-radius: 4px;
    background: #ffffff;
    overflow: hidden;
  }

  .batch-table-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 16px;
    flex-wrap: wrap;
    padding: 16px 20px;
    background: #f8fafc;
    border-bottom: 1px solid #cbd5e1;
  }

  .batch-title-group {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 4px;
    flex-wrap: wrap;
  }

  .batch-title-group h4 {
    margin: 0;
    font-size: 14px;
    font-weight: 700;
    color: #0f172a;
  }

  .count-pill {
    font-size: 11px;
    font-weight: 700;
    padding: 2px 8px;
    background: #e2e8f0;
    color: #0f172a;
    border-radius: 3px;
  }

  .draft-pill {
    font-size: 11px;
    font-weight: 700;
    padding: 2px 8px;
    background: #0f172a;
    color: #ffffff;
    border-radius: 3px;
  }

  .table-sub {
    margin: 0;
    font-size: 12px;
    color: #475569;
  }

  .btn-submit-package {
    padding: 10px 18px;
    background: #0f172a;
    color: #ffffff;
    border: 1px solid #0f172a;
    border-radius: 3px;
    font-size: 12px;
    font-weight: 700;
    letter-spacing: 0.03em;
    cursor: pointer;
    white-space: nowrap;
  }

  .btn-submit-package:hover:not(:disabled) {
    background: #1e293b;
  }

  .btn-submit-package:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }

  .empty-box {
    padding: 36px 20px;
    text-align: center;
    color: #475569;
    font-size: 13px;
  }

  .empty-box p {
    margin: 0 0 6px;
    font-weight: 700;
    color: #0f172a;
  }

  .table-scroll {
    overflow-x: auto;
  }

  .package-table {
    width: 100%;
    border-collapse: collapse;
    text-align: left;
  }

  .package-table th {
    padding: 10px 14px;
    font-size: 11px;
    font-weight: 700;
    color: #475569;
    background: #f1f5f9;
    border-bottom: 1px solid #cbd5e1;
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }

  .package-table td {
    padding: 12px 14px;
    border-bottom: 1px solid #e2e8f0;
    font-size: 13px;
    vertical-align: middle;
  }

  .thumb-btn {
    border: 1px solid #cbd5e1;
    background: #ffffff;
    padding: 2px;
    border-radius: 3px;
    cursor: pointer;
  }

  .thumb-img {
    width: 48px;
    height: 48px;
    object-fit: cover;
    display: block;
    border-radius: 2px;
  }

  .llm-score-badge {
    display: inline-block;
    padding: 4px 8px;
    font-size: 12px;
    font-weight: 800;
    border-radius: 3px;
    border: 1px solid;
  }

  .llm-score-badge.high {
    background: #f0fdf4;
    color: #166534;
    border-color: #bbf7d0;
  }

  .llm-score-badge.low {
    background: #fff7ed;
    color: #9a3412;
    border-color: #fed7aa;
  }

  .llm-score-badge.waiting {
    background: #f8fafc;
    color: #64748b;
    border-color: #cbd5e1;
    font-size: 11px;
    font-weight: 600;
  }

  .status-pill {
    display: inline-block;
    padding: 3px 8px;
    font-size: 10px;
    font-weight: 700;
    border-radius: 3px;
    border: 1px solid;
    letter-spacing: 0.03em;
    white-space: nowrap;
  }

  .status-pill.ai-approved,
  .status-pill.approved {
    background: #f0fdf4;
    color: #166534;
    border-color: #bbf7d0;
  }

  .status-pill.kept,
  .status-pill.pending {
    background: #f8fafc;
    color: #0f172a;
    border-color: #94a3b8;
  }

  .status-pill.low-score,
  .status-pill.warning {
    background: #fff7ed;
    color: #9a3412;
    border-color: #fed7aa;
  }

  .status-pill.rejected {
    background: #fef2f2;
    color: #991b1b;
    border-color: #fecaca;
  }

  .status-pill.waiting {
    background: #f1f5f9;
    color: #475569;
    border-color: #cbd5e1;
  }

  .desc-col {
    max-width: 320px;
    font-size: 12px;
    color: #334155;
  }

  .ai-desc-text {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .issue-line {
    color: #991b1b;
    font-weight: 600;
  }

  .referee-note-box {
    background: #fef2f2;
    border: 1px solid #fecaca;
    color: #991b1b;
    padding: 6px 8px;
    border-radius: 3px;
    font-size: 11px;
  }

  .muted {
    color: #94a3b8;
    font-style: italic;
  }

  .row-actions {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }

  .act-btn {
    padding: 5px 10px;
    font-size: 11px;
    font-weight: 700;
    border-radius: 3px;
    cursor: pointer;
    border: 1px solid;
  }

  .act-btn.keep {
    background: #0f172a;
    color: #ffffff;
    border-color: #0f172a;
  }

  .act-btn.retake {
    background: #f8fafc;
    color: #0f172a;
    border-color: #64748b;
  }

  .act-btn.delete {
    background: #ffffff;
    color: #dc2626;
    border-color: #dc2626;
  }

  .act-btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .locked-label {
    font-size: 11px;
    color: #64748b;
  }

  .batch-table-footer {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 14px 20px;
    background: #f8fafc;
    border-top: 1px solid #cbd5e1;
    gap: 12px;
    flex-wrap: wrap;
  }

  .footer-note {
    font-size: 12px;
    color: #334155;
  }

  /* Modal */
  .modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(15, 23, 42, 0.75);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 1000;
    padding: 20px;
  }

  .modal-content {
    background: #ffffff;
    border-radius: 4px;
    border: 1px solid #cbd5e1;
    max-width: 800px;
    max-height: 90vh;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }

  .modal-bar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 10px 14px;
    background: #0f172a;
    color: #ffffff;
    font-size: 12px;
    font-weight: 700;
  }

  .modal-close {
    background: transparent;
    border: 1px solid #64748b;
    color: #ffffff;
    padding: 3px 8px;
    font-size: 11px;
    font-weight: 700;
    border-radius: 2px;
    cursor: pointer;
  }

  .modal-img {
    max-width: 100%;
    max-height: calc(90vh - 50px);
    object-fit: contain;
    background: #000000;
  }

  .modal-video {
    max-width: 100%;
    max-height: calc(90vh - 50px);
    background: #000000;
    display: block;
  }

  .video-thumb-wrap {
    position: relative;
    width: 100%;
    height: 100%;
    display: flex;
    align-items: center;
    justify-content: center;
    background: #0f172a;
  }

  .video-thumb-fallback {
    width: 64px;
    height: 64px;
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 24px;
    color: #ffffff;
  }

  .video-badge-mini {
    position: absolute;
    bottom: 2px;
    right: 2px;
    background: rgba(15, 23, 42, 0.85);
    color: #ffffff;
    font-size: 10px;
    font-weight: 700;
    padding: 1px 5px;
    border-radius: 3px;
  }

  .media-type-chip.video {
    display: inline-block;
    margin-left: 6px;
    background: #eff6ff;
    color: #1d4ed8;
    border: 1px solid #bfdbfe;
    font-size: 10px;
    font-weight: 700;
    padding: 1px 6px;
    border-radius: 4px;
    vertical-align: middle;
  }
</style>
