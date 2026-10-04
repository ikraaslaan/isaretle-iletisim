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
      <h3>📋 Geçmiş Yüklemelerim</h3>
      <p class="subtitle">Platforma yüklediğiniz işaret fotoğrafları ve hakem inceleme durumları.</p>
    </div>
    <button class="refresh-btn" on:click={refresh} disabled={loading}>
      {loading ? 'Yenileniyor...' : '🔄 Yenile'}
    </button>
  </div>

  {#if error}
    <div class="alert error">⚠️ {error}</div>
  {/if}

  {#if loading && submissions.length === 0}
    <div class="empty-state">
      <p>Yüklemeleriniz getiriliyor...</p>
    </div>
  {:else if submissions.length === 0}
    <div class="empty-state">
      <span class="empty-icon">📭</span>
      <p>Henüz herhangi bir işaret fotoğrafı yüklemediniz.</p>
      <span class="empty-sub">Yukarıdaki formdan ilk işaret fotoğrafınızı yükleyerek veri setine katkıda bulunabilirsiniz.</span>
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
            <th>Hakem Notu / Durum</th>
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
                  title="Fotoğrafı büyüt"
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
                      🤖 %{sub.ai_validation_result.confidence}
                    </span>
                  {:else}
                    <span
                      class="ai-score-pill queued"
                      title="Yapay zeka (gemma4:12b) arka planda inceliyor..."
                    >
                      🤖 Kuyrukta...
                    </span>
                  {/if}
                </div>
              </td>

              <!-- Durum Rozeti -->
              <td>
                {#if sub.status === 'approved'}
                  <span class="status-badge approved">✅ Onaylandı</span>
                {:else if sub.status === 'rejected'}
                  <span class="status-badge rejected">❌ Reddedildi</span>
                {:else if sub.status === 'feedback'}
                  <span class="status-badge feedback">💬 Düzeltme</span>
                {:else if !sub.ai_validation_result}
                  <span class="status-badge queued">🤖 Sıraya Alındı</span>
                {:else if sub.ai_validation_result.confidence < 70 && !sub.ai_validation_result.user_confirmed}
                  <span class="status-badge warning">⚠️ AI Onaylamadı</span>
                {:else}
                  <span class="status-badge pending">⏳ Hakem Bekliyor</span>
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
                  <span class="note-ok">Veri setine kabul edildi</span>
                {:else if !sub.ai_validation_result}
                  <span class="note-queued">🤖 Yapay zeka ön kontrolü yapılıyor (Henüz hakeme iletilmedi)</span>
                {:else if sub.ai_validation_result.confidence < 70 && !sub.ai_validation_result.user_confirmed}
                  <div class="ai-action-card">
                    <div class="card-warning-header">
                      <span class="warning-title">⚠️ Düşük Kalite Skoru (%{sub.ai_validation_result.confidence})</span>
                      {#if sub.ai_validation_result.issues && sub.ai_validation_result.issues !== 'yok'}
                        <span class="issues-pill">Kusurlar: {sub.ai_validation_result.issues}</span>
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
                        title="Yapay zeka uyarısına rağmen hakem inceleme sırasına gönder"
                      >
                        {actionInProgress === sub.id ? 'İletiliyor...' : '📨 Yine de Gönder'}
                      </button>
                      <button
                        type="button"
                        class="btn-action-delete"
                        disabled={actionInProgress === sub.id}
                        on:click={() => handleDelete(sub.id)}
                        title="Bu fotoğrafı sil ve kotanı geri al"
                      >
                        {actionInProgress === sub.id ? 'Siliniyor...' : '🗑️ Tekrar Çek'}
                      </button>
                    </div>
                  </div>
                {:else if sub.ai_validation_result.confidence < 70 && sub.ai_validation_result.user_confirmed}
                  <span class="note-confirmed">⚠️ Kullanıcı onayıyla hakem sırasına alındı</span>
                {:else}
                  <span class="note-waiting">Hakem değerlendirmesi bekleniyor</span>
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
      <button class="modal-close" on:click={() => (previewImage = null)}>✕</button>
      <img src={previewImage} alt="İşaret Detayı" class="modal-img" />
    </div>
  </div>
{/if}

<style>
  .submissions-card {
    background: white;
    padding: 28px;
    border-radius: 16px;
    border: 1px solid #e2e8f0;
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.04);
  }

  .header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    margin-bottom: 20px;
    flex-wrap: wrap;
    gap: 12px;
  }

  h3 {
    margin: 0 0 4px;
    font-size: 20px;
    color: #0f172a;
  }

  .subtitle {
    margin: 0;
    font-size: 14px;
    color: #64748b;
  }

  .refresh-btn {
    padding: 8px 14px;
    border: 1px solid #cbd5e1;
    background: white;
    border-radius: 8px;
    font-size: 13px;
    font-weight: 600;
    color: #334155;
    cursor: pointer;
    transition: all 0.2s;
  }

  .refresh-btn:hover:not(:disabled) {
    background: #f8fafc;
    border-color: #94a3b8;
  }

  .refresh-btn:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  .table-container {
    overflow-x: auto;
  }

  .submissions-table {
    width: 100%;
    border-collapse: collapse;
    text-align: left;
  }

  .submissions-table th {
    padding: 12px 14px;
    font-size: 13px;
    font-weight: 600;
    color: #64748b;
    border-bottom: 2px solid #e2e8f0;
    text-transform: uppercase;
    letter-spacing: 0.03em;
  }

  .submissions-table td {
    padding: 14px;
    border-bottom: 1px solid #f1f5f9;
    font-size: 14px;
    vertical-align: middle;
  }

  .submissions-table tbody tr:hover {
    background: #f8fafc;
  }

  .thumb-cell {
    width: 72px;
  }

  .thumb-btn {
    border: none;
    background: transparent;
    padding: 0;
    cursor: pointer;
    display: block;
  }

  .thumb-img {
    width: 60px;
    height: 60px;
    object-fit: cover;
    border-radius: 8px;
    border: 1px solid #e2e8f0;
    transition: transform 0.2s;
  }

  .thumb-img:hover {
    transform: scale(1.05);
  }

  .sign-cell {
    color: #0f172a;
    font-size: 15px;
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
    font-size: 11px;
    font-weight: 700;
    padding: 2px 7px;
    border-radius: 12px;
    cursor: help;
  }

  .ai-score-pill.approved {
    background: #ecfdf5;
    color: #059669;
    border: 1px solid #a7f3d0;
  }

  .ai-score-pill.warning {
    background: #fffbeb;
    color: #d97706;
    border: 1px solid #fde68a;
  }

  .ai-score-pill.queued {
    background: #e0f2fe;
    color: #0369a1;
    border: 1px solid #bae6fd;
    animation: badgePulse 2s infinite ease-in-out;
  }

  @keyframes badgePulse {
    0%, 100% { opacity: 0.75; transform: scale(0.98); }
    50% { opacity: 1; transform: scale(1.02); }
  }

  .date-cell {
    color: #64748b;
    font-size: 13px;
    white-space: nowrap;
  }

  .status-badge {
    display: inline-block;
    padding: 5px 12px;
    border-radius: 20px;
    font-size: 12px;
    font-weight: 600;
    white-space: nowrap;
  }

  .status-badge.approved {
    background: #dcfce7;
    color: #15803d;
  }

  .status-badge.rejected {
    background: #fee2e2;
    color: #b91c1c;
  }

  .status-badge.pending {
    background: #fef3c7;
    color: #b45309;
  }

  .status-badge.queued {
    background: #e0f2fe;
    color: #0369a1;
    border: 1px solid #bae6fd;
    animation: badgePulse 2s infinite ease-in-out;
  }

  .status-badge.warning {
    background: #fef3c7;
    color: #92400e;
    border: 1px solid #fde68a;
  }

  .status-badge.feedback {
    background: #e0f2fe;
    color: #0369a1;
  }

  .note-cell {
    font-size: 13px;
    max-width: 290px;
  }

  .reason-box {
    background: #fef2f2;
    color: #b91c1c;
    border: 1px solid #fecaca;
    padding: 6px 10px;
    border-radius: 6px;
    font-size: 12px;
    line-height: 1.4;
  }

  .note-ok {
    color: #10b981;
    font-weight: 500;
  }

  .note-waiting {
    color: #94a3b8;
    font-style: italic;
  }

  .note-queued {
    color: #0284c7;
    font-size: 12px;
    font-style: italic;
    display: inline-block;
    line-height: 1.4;
  }

  .note-confirmed {
    color: #b45309;
    font-size: 12px;
    font-weight: 500;
    display: inline-block;
    line-height: 1.4;
  }

  .ai-action-card {
    background: #fffbeb;
    border: 1px solid #fde68a;
    border-radius: 8px;
    padding: 8px 10px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    box-shadow: 0 1px 4px rgba(245, 158, 11, 0.08);
  }

  .card-warning-header {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }

  .warning-title {
    font-size: 12px;
    font-weight: 700;
    color: #92400e;
  }

  .issues-pill {
    font-size: 11px;
    background: #fee2e2;
    color: #b91c1c;
    border: 1px solid #fecaca;
    padding: 1px 6px;
    border-radius: 4px;
    font-weight: 500;
  }

  .warning-reason-text {
    margin: 0;
    font-size: 11px;
    color: #78350f;
    line-height: 1.35;
  }

  .action-btn-group {
    display: flex;
    gap: 6px;
    margin-top: 2px;
    flex-wrap: wrap;
  }

  .btn-action-send {
    background: #f59e0b;
    color: white;
    border: none;
    border-radius: 6px;
    padding: 5px 10px;
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.15s ease;
  }

  .btn-action-send:hover:not(:disabled) {
    background: #d97706;
  }

  .btn-action-send:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  .btn-action-delete {
    background: white;
    color: #dc2626;
    border: 1px solid #fca5a5;
    border-radius: 6px;
    padding: 5px 8px;
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.15s ease;
  }

  .btn-action-delete:hover:not(:disabled) {
    background: #fef2f2;
    border-color: #ef4444;
  }

  .btn-action-delete:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  .empty-state {
    text-align: center;
    padding: 48px 24px;
    color: #64748b;
  }

  .empty-icon {
    font-size: 44px;
    display: block;
    margin-bottom: 12px;
  }

  .empty-sub {
    font-size: 13px;
    color: #94a3b8;
    display: block;
    margin-top: 6px;
  }

  .alert.error {
    background: #fef2f2;
    color: #991b1b;
    padding: 12px 16px;
    border-radius: 8px;
    margin-bottom: 16px;
    font-size: 14px;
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
    background: #000;
    border-radius: 12px;
    overflow: hidden;
    box-shadow: 0 20px 40px rgba(0, 0, 0, 0.5);
  }

  .modal-img {
    width: 100%;
    height: auto;
    max-height: 80vh;
    object-fit: contain;
    display: block;
  }

  .modal-close {
    position: absolute;
    top: 12px;
    right: 12px;
    background: rgba(0, 0, 0, 0.6);
    color: white;
    border: none;
    width: 36px;
    height: 36px;
    border-radius: 50%;
    font-size: 18px;
    cursor: pointer;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .modal-close:hover {
    background: rgba(0, 0, 0, 0.9);
  }
</style>
