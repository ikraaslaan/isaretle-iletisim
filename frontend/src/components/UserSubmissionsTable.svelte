<script>
  import { onMount, onDestroy, createEventDispatcher } from 'svelte';
  import { getMySubmissions, confirmSubmission, deleteSubmission } from '../services/api.js';

  const dispatch = createEventDispatcher();

  let submissions = [];
  let loading = false;
  let error = '';
  let previewImage = null; // Büyütülmüş görsel önizleme modalı için
  let pollTimer = null;
  let actionInProgress = null; // İşlemdeki gönderi ID'si

  export async function refresh() {
    loading = true;
    error = '';
    try {
      const data = await getMySubmissions();
      submissions = data || [];
      schedulePoll();
    } catch (err) {
      error = err.message || 'Yüklemeler alınırken bir hata oluştu.';
    } finally {
      loading = false;
    }
  }

  async function handleConfirm(id) {
    if (actionInProgress) return;
    actionInProgress = id;
    try {
      await confirmSubmission(id);
      await refresh();
      dispatch('changed');
    } catch (err) {
      alert('Onaylama işlemi başarısız: ' + (err.message || err));
    } finally {
      actionInProgress = null;
    }
  }

  async function handleDelete(id) {
    if (actionInProgress) return;
    if (!confirm('Bu fotoğrafı silmek ve yeni bir fotoğraf çekmek istiyor musunuz?')) {
      return;
    }
    actionInProgress = id;
    try {
      await deleteSubmission(id);
      await refresh();
      dispatch('changed');
    } catch (err) {
      alert('Fotoğraf silinirken hata oluştu: ' + (err.message || err));
    } finally {
      actionInProgress = null;
    }
  }

  function schedulePoll() {
    if (pollTimer) clearTimeout(pollTimer);
    const hasPendingAI = submissions.some((s) => !s.ai_validation_result && s.status === 'pending');
    if (hasPendingAI) {
      pollTimer = setTimeout(async () => {
        try {
          const data = await getMySubmissions();
          submissions = data || [];
          schedulePoll();
        } catch (_) {}
      }, 3500);
    }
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
    refresh();
  });

  onDestroy(() => {
    if (pollTimer) clearTimeout(pollTimer);
  });
</script>

<div class="submissions-card">
  <div class="header">
    <div>
      <h3>Kayıtlı Yüklemeler</h3>
      <p class="subtitle">Platforma iletilen işaret fotoğrafları ve güncel inceleme durumları.</p>
    </div>
    <button type="button" class="refresh-btn" on:click={refresh} disabled={loading}>
      {loading ? 'Yenileniyor...' : 'Tabloyu Yenile'}
    </button>
  </div>

  {#if error}
    <div class="gov-alert error">{error}</div>
  {/if}

  {#if loading && submissions.length === 0}
    <div class="empty-state">
      <p>Kayıtlar getiriliyor...</p>
    </div>
  {:else if submissions.length === 0}
    <div class="empty-state">
      <p>Henüz herhangi bir işaret görseli kaydedilmedi.</p>
      <span class="empty-sub">Yukarıdaki panelden ilk işaret fotoğrafınızı sisteme aktarabilirsiniz.</span>
    </div>
  {:else}
    <div class="table-container">
      <table class="submissions-table">
        <thead>
          <tr>
            <th>Görsel</th>
            <th>İşaret Adı</th>
            <th>Durum</th>
            <th>Yükleme Tarihi</th>
            <th>Hakem / Sistem Bilgisi</th>
          </tr>
        </thead>
        <tbody>
          {#each submissions as sub (sub.id)}
            <tr>
              <!-- Görsel Önizleme -->
              <td class="thumb-cell">
                <button
                  type="button"
                  class="thumb-btn"
                  on:click={() => (previewImage = sub.image_url)}
                  title="Görseli büyüt"
                >
                  <img src={sub.image_url} alt={sub.sign_label} class="thumb-img" />
                </button>
              </td>

              <!-- İşaret Adı -->
              <td class="sign-cell">
                <div class="sign-with-score">
                  <strong>{sub.sign_label}</strong>
                  {#if sub.ai_validation_result}
                    <span
                      class="ai-score-pill {sub.ai_validation_result.confidence >= 70 ? 'approved' : 'warning'}"
                      title="{sub.ai_validation_result.reasoning || ''}{sub.ai_validation_result.issues ? ' | Kusurlar: ' + sub.ai_validation_result.issues : ''}"
                    >
                      %{sub.ai_validation_result.confidence} Kalite
                    </span>
                  {:else}
                    <span class="ai-score-pill queued">
                      Ön İncelemede
                    </span>
                  {/if}
                </div>
              </td>

              <!-- Durum Rozeti -->
              <td>
                {#if sub.status === 'approved'}
                  <span class="status-badge approved">ONAYLANDI</span>
                {:else if sub.status === 'rejected'}
                  <span class="status-badge rejected">REDDEDİLDİ</span>
                {:else if sub.status === 'feedback'}
                  <span class="status-badge feedback">DÜZELTME</span>
                {:else if !sub.ai_validation_result}
                  <span class="status-badge queued">ÖN İNCELEMEDE</span>
                {:else if sub.ai_validation_result.confidence < 70 && !sub.ai_validation_result.user_confirmed}
                  <span class="status-badge warning">ONAY GEREKLİ</span>
                {:else}
                  <span class="status-badge pending">HAKEM İNCELEMESİ</span>
                {/if}
              </td>

              <!-- Tarih -->
              <td class="date-cell">
                {formatDate(sub.created_at)}
              </td>

              <!-- Hakem Açıklaması / Red Sebebi & Aksiyon -->
              <td class="note-cell">
                {#if sub.rejection_reason}
                  <div class="reason-box">
                    <span>{sub.rejection_reason}</span>
                  </div>
                {:else if sub.status === 'approved'}
                  <span class="note-ok">Veri setine dahil edildi</span>
                {:else if !sub.ai_validation_result}
                  <span class="note-queued">Otomatik ön kalite kontrolü devam ediyor.</span>
                {:else if sub.ai_validation_result.confidence < 70 && !sub.ai_validation_result.user_confirmed}
                  <div class="ai-action-card">
                    <div class="card-warning-header">
                      <span class="warning-title">Düşük Kalite Skoru (%{sub.ai_validation_result.confidence})</span>
                      {#if sub.ai_validation_result.issues && sub.ai_validation_result.issues !== 'yok'}
                        <span class="issues-pill">{sub.ai_validation_result.issues}</span>
                      {/if}
                    </div>
                    {#if sub.ai_validation_result.reasoning}
                      <p class="warning-reason-text">{sub.ai_validation_result.reasoning}</p>
                    {/if}
                    <div class="action-btn-group">
                      <button
                        type="button"
                        class="btn-action-send"
                        disabled={actionInProgress === sub.id}
                        on:click={() => handleConfirm(sub.id)}
                        title="Hakem inceleme sırasına gönder"
                      >
                        {actionInProgress === sub.id ? 'İletiliyor...' : 'Yine de Gönder'}
                      </button>
                      <button
                        type="button"
                        class="btn-action-delete"
                        disabled={actionInProgress === sub.id}
                        on:click={() => handleDelete(sub.id)}
                        title="Bu görseli sil ve kotanı geri al"
                      >
                        {actionInProgress === sub.id ? 'Siliniyor...' : 'Sil ve Yeniden Çek'}
                      </button>
                    </div>
                  </div>
                {:else if sub.ai_validation_result.confidence < 70 && sub.ai_validation_result.user_confirmed}
                  <span class="note-confirmed">Kullanıcı onayı ile hakem sırasına iletildi</span>
                {:else}
                  <span class="note-waiting">Hakem incelemesi bekleniyor</span>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</div>

<!-- Modal: Görsel Büyütme -->
{#if previewImage}
  <div
    class="modal-backdrop"
    role="dialog"
    aria-modal="true"
    tabindex="-1"
    on:click={() => (previewImage = null)}
    on:keydown={(e) => e.key === 'Escape' && (previewImage = null)}
  >
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div class="modal-content" on:click|stopPropagation>
      <div class="modal-header">
        <span>Görsel İnceleme</span>
        <button type="button" class="modal-close" on:click={() => (previewImage = null)}>Kapat</button>
      </div>
      <img src={previewImage} alt="İşaret Detayı" class="modal-img" />
    </div>
  </div>
{/if}

<style>
  .submissions-card {
    background: #ffffff;
    padding: 24px;
    border-radius: 4px;
    border: 1px solid #cbd5e1;
    box-shadow: 0 1px 3px rgba(0, 0, 0, 0.05);
  }

  .header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    margin-bottom: 16px;
    padding-bottom: 14px;
    border-bottom: 1px solid #e2e8f0;
    flex-wrap: wrap;
    gap: 12px;
  }

  h3 {
    margin: 0 0 4px;
    font-size: 16px;
    font-weight: 700;
    color: #0f172a;
    letter-spacing: -0.01em;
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
    transition: background-color 0.15s;
  }

  .refresh-btn:hover:not(:disabled) {
    background: #e2e8f0;
  }

  .refresh-btn:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  .table-container {
    overflow-x: auto;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
  }

  .submissions-table {
    width: 100%;
    border-collapse: collapse;
    text-align: left;
  }

  .submissions-table th {
    padding: 10px 14px;
    font-size: 11px;
    font-weight: 700;
    color: #475569;
    background: #f8fafc;
    border-bottom: 1px solid #cbd5e1;
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }

  .submissions-table td {
    padding: 12px 14px;
    border-bottom: 1px solid #f1f5f9;
    font-size: 13px;
    vertical-align: middle;
  }

  .submissions-table tbody tr:hover {
    background: #f8fafc;
  }

  .thumb-cell {
    width: 60px;
  }

  .thumb-btn {
    border: none;
    background: transparent;
    padding: 0;
    cursor: pointer;
    display: block;
  }

  .thumb-img {
    width: 44px;
    height: 44px;
    object-fit: cover;
    border-radius: 3px;
    border: 1px solid #cbd5e1;
  }

  .sign-cell {
    color: #0f172a;
    font-size: 14px;
  }

  .sign-with-score {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }

  .ai-score-pill {
    display: inline-flex;
    align-items: center;
    font-size: 10px;
    font-weight: 700;
    padding: 2px 6px;
    border-radius: 3px;
    border: 1px solid;
    letter-spacing: 0.03em;
  }

  .ai-score-pill.approved {
    background: #f0fdf4;
    color: #166534;
    border-color: #bbf7d0;
  }

  .ai-score-pill.warning {
    background: #fff7ed;
    color: #c2410c;
    border-color: #fed7aa;
  }

  .ai-score-pill.queued {
    background: #f8fafc;
    color: #475569;
    border-color: #cbd5e1;
  }

  .date-cell {
    color: #64748b;
    font-size: 12px;
    white-space: nowrap;
  }

  .status-badge {
    display: inline-block;
    padding: 3px 8px;
    border-radius: 3px;
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.04em;
    white-space: nowrap;
    border: 1px solid;
  }

  .status-badge.approved {
    background: #f0fdf4;
    border-color: #bbf7d0;
    color: #166534;
  }

  .status-badge.rejected {
    background: #fef2f2;
    border-color: #fecaca;
    color: #991b1b;
  }

  .status-badge.pending {
    background: #f8fafc;
    border-color: #cbd5e1;
    color: #334155;
  }

  .status-badge.queued {
    background: #eff6ff;
    border-color: #bfdbfe;
    color: #1d4ed8;
  }

  .status-badge.warning {
    background: #fff7ed;
    border-color: #fed7aa;
    color: #c2410c;
  }

  .status-badge.feedback {
    background: #f8fafc;
    border-color: #cbd5e1;
    color: #334155;
  }

  .note-cell {
    font-size: 12px;
    max-width: 320px;
  }

  .reason-box {
    background: #fef2f2;
    color: #991b1b;
    border: 1px solid #fecaca;
    padding: 6px 10px;
    border-radius: 3px;
    font-size: 11px;
    line-height: 1.4;
  }

  .note-ok {
    color: #166534;
    font-weight: 500;
  }

  .note-waiting {
    color: #64748b;
  }

  .note-queued {
    color: #475569;
    font-size: 11px;
    line-height: 1.4;
  }

  .note-confirmed {
    color: #9a3412;
    font-size: 11px;
    font-weight: 500;
    line-height: 1.4;
  }

  .ai-action-card {
    background: #fff7ed;
    border: 1px solid #fed7aa;
    border-radius: 3px;
    padding: 8px 10px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .card-warning-header {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }

  .warning-title {
    font-size: 11px;
    font-weight: 700;
    color: #9a3412;
  }

  .issues-pill {
    font-size: 10px;
    background: #fef2f2;
    color: #991b1b;
    border: 1px solid #fecaca;
    padding: 1px 5px;
    border-radius: 2px;
  }

  .warning-reason-text {
    margin: 0;
    font-size: 11px;
    color: #7c2d12;
    line-height: 1.35;
  }

  .action-btn-group {
    display: flex;
    gap: 6px;
    margin-top: 2px;
    flex-wrap: wrap;
  }

  .btn-action-send {
    background: #0f172a;
    color: #ffffff;
    border: 1px solid #0f172a;
    border-radius: 3px;
    padding: 4px 8px;
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
    transition: background-color 0.15s;
  }

  .btn-action-send:hover:not(:disabled) {
    background: #1e293b;
  }

  .btn-action-send:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  .btn-action-delete {
    background: #ffffff;
    color: #991b1b;
    border: 1px solid #fecaca;
    border-radius: 3px;
    padding: 4px 8px;
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
    transition: background-color 0.15s;
  }

  .btn-action-delete:hover:not(:disabled) {
    background: #fef2f2;
  }

  .btn-action-delete:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  .empty-state {
    text-align: center;
    padding: 36px 20px;
    color: #64748b;
  }

  .empty-state p {
    margin: 0 0 4px;
    font-size: 14px;
    color: #334155;
    font-weight: 600;
  }

  .empty-sub {
    font-size: 12px;
    color: #94a3b8;
  }

  /* Modal */
  .modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(15, 23, 42, 0.75);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 999;
    padding: 20px;
  }

  .modal-content {
    position: relative;
    max-width: 90vw;
    max-height: 85vh;
    background: #ffffff;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    overflow: hidden;
    box-shadow: 0 10px 25px rgba(0, 0, 0, 0.25);
    display: flex;
    flex-direction: column;
  }

  .modal-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 10px 14px;
    background: #0f172a;
    color: #ffffff;
    font-size: 12px;
    font-weight: 600;
  }

  .modal-close {
    background: transparent;
    color: #cbd5e1;
    border: 1px solid #334155;
    padding: 3px 8px;
    border-radius: 3px;
    font-size: 11px;
    cursor: pointer;
  }

  .modal-close:hover {
    color: #ffffff;
    background: #1e293b;
  }

  .modal-img {
    width: 100%;
    height: auto;
    max-height: 75vh;
    object-fit: contain;
    display: block;
    background: #0f172a;
  }
</style>
