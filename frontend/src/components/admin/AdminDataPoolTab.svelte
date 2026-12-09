<script>
  import { onMount } from 'svelte';
  import {
    getAdminDataPool,
    archiveAdminSignPackage,
    exportAdminDataset,
  } from '../../services/api.js';

  let selectedSignLabel = '';
  let packageFilter = 'all'; // 'all', 'incoming', 'archived'
  let searchQuery = '';
  let dominantHand = 'all';

  let signProgress = [];
  let submissions = [];
  let totalArchivedCount = 0;
  let totalIncomingCount = 0;

  let loading = false;
  let archiving = false;
  let exporting = false;
  let error = '';
  let successMsg = '';
  let previewMedia = null;

  const HAND_LABELS = {
    right: 'Sağ El',
    left: 'Sol El',
    both: 'Çift El',
  };

  $: filteredPackages = signProgress.filter((sp) => {
    if (searchQuery.trim()) {
      const q = searchQuery.trim().toLocaleUpperCase('tr-TR');
      if (!sp.sign_label.toLocaleUpperCase('tr-TR').includes(q)) return false;
    }
    if (packageFilter === 'incoming') return sp.incoming_approved_count > 0;
    if (packageFilter === 'archived') return sp.archived_count > 0;
    return true;
  });

  $: selectedPackage = signProgress.find((sp) => sp.sign_label === selectedSignLabel) || null;

  export async function loadDataPool() {
    loading = true;
    error = '';
    try {
      const res = await getAdminDataPool({
        signLabel: selectedSignLabel,
        filter: 'active_data',
        dominantHand,
        limit: 120,
      });
      signProgress = res.sign_progress || [];
      submissions = res.submissions || [];
      totalArchivedCount = res.total_archived_count || 0;
      totalIncomingCount = res.total_incoming_count || 0;

      // Seçili etiket henüz belirlenmemişse ve yeni gelen onaylı fotoğrafı olan bir paket varsa otomatik ilkini seç
      if (!selectedSignLabel && signProgress.length > 0) {
        const firstWithIncoming = signProgress.find((p) => p.incoming_approved_count > 0);
        if (firstWithIncoming) {
          selectPackage(firstWithIncoming.sign_label);
          return;
        }
      }
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }

  function selectPackage(label) {
    selectedSignLabel = selectedSignLabel === label ? '' : label;
    loadDataPool();
  }

  async function handleArchivePackage(labelToArchive) {
    if ((!labelToArchive || labelToArchive === 'ALL') && !confirm(`Bekleyen tüm yeni onaylı kayıtları (+${totalIncomingCount}) kalıcı arşive kaydetmek istiyor musunuz?`)) {
      return;
    }
    archiving = true;
    error = '';
    successMsg = '';
    try {
      const res = await archiveAdminSignPackage(labelToArchive || 'ALL');
      successMsg = res.message || 'Paket kalıcı olarak veri tabanı arşivine kaydedildi.';
      await loadDataPool();
    } catch (err) {
      error = err.message;
    } finally {
      archiving = false;
    }
  }

  async function handleExport(format, labelFilter = '') {
    exporting = true;
    error = '';
    successMsg = '';
    try {
      await exportAdminDataset(format, {
        signLabel: labelFilter,
        status: 'approved',
        dominantHand,
      });
      const targetName = labelFilter ? `"${labelFilter}" etiketi` : 'Tüm arşiv';
      successMsg = `${targetName} verileri ${format.toUpperCase()} olarak indirildi.`;
    } catch (err) {
      error = err.message;
    } finally {
      exporting = false;
    }
  }

  onMount(() => {
    loadDataPool();
  });
</script>

<div class="datapool-tab">
  <!-- Üst Başlık ve Arşiv Özeti -->
  <div class="header-card">
    <div class="header-info">
      <h3>5. ETİKET PAKETLERİ & KALICI VERİ ARŞİVİ</h3>
      <p>
        Uzmanların onayladığı fotoğraflar ilgili etiketin paketine düşer. Paketi kalıcı olarak kaydettiğinizde fotoğraflar gelen klasöründen kalkıp ana veri tabanı arşivine eklenir (Örn: Arşivde 100 veri varken +10 yeni fotoğraf kaydedildiğinde arşiv 110 olur).
      </p>
    </div>

    <div class="archive-summary-boxes">
      <div class="sum-box archived">
        <span class="sum-lbl">🗄️ KALICI ARŞİVDEKİ TOPLAM VERİ</span>
        <strong class="sum-val">{totalArchivedCount} Fotoğraf</strong>
      </div>

      <div class="sum-box incoming">
        <span class="sum-lbl">📥 PAKETLERDE KAYIT BEKLEYEN YENİ ONAYLI</span>
        <strong class="sum-val">+{totalIncomingCount} Yeni Fotoğraf</strong>
      </div>
    </div>
  </div>

  <!-- Genel İşlem Çubuğu -->
  <div class="action-bar">
    <div class="left-filters">
      <button class="f-pill {packageFilter === 'all' ? 'active' : ''}" on:click={() => (packageFilter = 'all')}>
        📁 Tüm Etiket Paketleri ({signProgress.length})
      </button>
      <button class="f-pill {packageFilter === 'incoming' ? 'active' : ''}" on:click={() => (packageFilter = 'incoming')}>
        📥 Yeni Onaylı Gelenler ({signProgress.filter((p) => p.incoming_approved_count > 0).length})
      </button>
      <button class="f-pill {packageFilter === 'archived' ? 'active' : ''}" on:click={() => (packageFilter = 'archived')}>
        🗄️ Kalıcı Arşivdekiler ({signProgress.filter((p) => p.archived_count > 0).length})
      </button>
    </div>

    <div class="right-actions">
      {#if totalIncomingCount > 0}
        <button
          class="btn-save-all"
          disabled={archiving}
          on:click={() => handleArchivePackage('ALL')}
        >
          💾 TÜM YENİ PAKETLERİ KALICI KAYDET (+{totalIncomingCount})
        </button>
      {/if}
      <button class="btn-export csv" disabled={exporting} on:click={() => handleExport('csv', '')}>
        📄 TÜM ARŞİVİ İNDİR (CSV)
      </button>
      <button class="btn-export zip" disabled={exporting} on:click={() => handleExport('zip', '')}>
        📦 TÜM VERİLERİ İNDİR (ZIP)
      </button>
    </div>
  </div>

  {#if error}
    <div class="alert danger">{error}</div>
  {/if}
  {#if successMsg}
    <div class="alert success">{successMsg}</div>
  {/if}

  <div class="main-split">
    <!-- Sol Sütun: Etiket Klasörleri / Paketleri Listesi -->
    <div class="packages-panel">
      <div class="panel-head">
        <h4>📁 ETİKET KLASÖRLERİ & ARŞİV DURUMU</h4>
      </div>

      <input
        type="text"
        class="pkg-search"
        placeholder="Etiket klasörü ara (Örn: ANNE, BABA, SU)..."
        bind:value={searchQuery}
      />

      {#if filteredPackages.length === 0}
        <div class="empty-small">Kriterlere uygun etiket klasörü bulunamadı.</div>
      {:else}
        <div class="pkg-list">
          {#each filteredPackages as sp (sp.sign_label)}
            <div class="pkg-card {selectedSignLabel === sp.sign_label ? 'selected' : ''} {sp.incoming_approved_count > 0 ? 'has-incoming' : ''}">
              <div
                class="pkg-clickable"
                role="button"
                tabindex="0"
                on:click={() => selectPackage(sp.sign_label)}
                on:keydown={(e) => e.key === 'Enter' && selectPackage(sp.sign_label)}
              >
                <div class="pkg-top">
                  <span class="pkg-name">
                    📁 {sp.sign_label}
                    {#if sp.is_urgent}<small class="u-tag">ACİL</small>{/if}
                  </span>
                  {#if sp.incoming_approved_count > 0}
                    <span class="incoming-badge">+{sp.incoming_approved_count} YENİ ONAYLI</span>
                  {/if}
                </div>

                <div class="pkg-stats-row">
                  <span class="arch-count">
                    🗄️ Kalıcı Arşiv: <b>{sp.archived_count}</b> / {sp.target_quota} Veri
                  </span>
                  <span class="pct-text">%{sp.progress_pct}</span>
                </div>

                <div class="bar-bg">
                  <div class="bar-fill" style="width: {Math.min(100, sp.progress_pct)}%"></div>
                </div>

                <div class="pkg-sub">
                  <span>Uzman Bekleyen: {sp.pending_count}</span>
                  <span>Toplam Onaylı: {sp.approved_count}</span>
                </div>
              </div>

              <!-- Paket Üzerinde Hızlı Aksiyonlar -->
              <div class="pkg-actions">
                {#if sp.incoming_approved_count > 0}
                  <button
                    class="btn-pkg-save"
                    disabled={archiving}
                    on:click|stopPropagation={() => handleArchivePackage(sp.sign_label)}
                  >
                    💾 Paketi Kaydet (+{sp.incoming_approved_count})
                  </button>
                {/if}
                {#if sp.archived_count + sp.incoming_approved_count > 0}
                  <button
                    class="btn-pkg-zip"
                    disabled={exporting}
                    on:click|stopPropagation={() => handleExport('zip', sp.sign_label)}
                  >
                    📥 ZIP İndir ({sp.archived_count + sp.incoming_approved_count})
                  </button>
                {/if}
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>

    <!-- Sağ Sütun: Seçili Paketin İçi (Yalnızca Yeni Gelen Onaylı Fotoğraflar) -->
    <div class="folder-panel">
      {#if selectedPackage}
        <div class="folder-banner">
          <div class="folder-title-wrap">
            <h4>📂 "{selectedPackage.sign_label}" ETİKET PAKETİ</h4>
            <div class="folder-counters">
              <span class="c-chip arch">
                🗄️ Arşivde Toplam Kayıtlı: <b>{selectedPackage.archived_count} Veri</b>
              </span>
              <span class="c-chip inc">
                📥 Klasörde Yeni Gelen (Onaylı): <b>+{selectedPackage.incoming_approved_count} Fotoğraf</b>
              </span>
              {#if selectedPackage.incoming_approved_count > 0}
                <span class="c-chip after">
                  ➔ Kayıt Sonrası Arşiv: <b>{selectedPackage.archived_count + selectedPackage.incoming_approved_count} Veri</b>
                </span>
              {/if}
            </div>
          </div>

          <div class="folder-actions">
            {#if selectedPackage.incoming_approved_count > 0}
              <button
                class="btn-save-folder"
                disabled={archiving}
                on:click={() => handleArchivePackage(selectedPackage.sign_label)}
              >
                💾 PAKETİ KALICI OLARAK KAYDET (+{selectedPackage.incoming_approved_count} FOTOĞRAF)
              </button>
            {/if}
            {#if selectedPackage.archived_count + selectedPackage.incoming_approved_count > 0}
              <button
                class="btn-zip-folder"
                disabled={exporting}
                on:click={() => handleExport('zip', selectedPackage.sign_label)}
              >
                📦 {selectedPackage.sign_label} VERİLERİNİ İNDİR ({selectedPackage.archived_count + selectedPackage.incoming_approved_count} ZIP)
              </button>
            {/if}
          </div>
        </div>
      {:else}
        <div class="panel-head">
          <h4>📥 KAYIT BEKLEYEN YENİ ONAYLI FOTOĞRAFLAR ({submissions.length})</h4>
          <span class="hint-text">Sol menüden bir etiket klasörüne tıklayarak o paketin detayını açabilirsiniz.</span>
        </div>
      {/if}

      {#if loading}
        <div class="empty-state">Paket içeriği yükleniyor...</div>
      {:else if submissions.length === 0}
        <div class="empty-state">
          {#if selectedPackage}
            <div class="clean-folder-box">
              <strong>✅ "{selectedPackage.sign_label}" Klasöründe Bekleyen Yeni Fotoğraf Yok</strong>
              <p>
                Bu etikete ait onaylanan tüm fotoğraflar kalıcı olarak veri tabanı arşivine kaydedilmiştir.
                Şu anda arşivde toplam <b>{selectedPackage.archived_count} adet</b> doğrulanmış "{selectedPackage.sign_label}" verisi bulunmaktadır.
              </p>
              {#if selectedPackage.archived_count > 0}
                <button
                  class="btn-zip-folder"
                  disabled={exporting}
                  on:click={() => handleExport('zip', selectedPackage.sign_label)}
                >
                  📦 ARŞİVDEKİ {selectedPackage.archived_count} ADET "{selectedPackage.sign_label}" VERİSİNİ İNDİR (ZIP)
                </button>
              {/if}
            </div>
          {:else}
            <div class="clean-folder-box">
              <strong>✅ Kayıt Bekleyen Yeni Onaylı Fotoğraf Bulunmuyor</strong>
              <p>
                Uzmanların onayladığı yeni fotoğraflar geldiğinde ilgili etiketin klasöründe (+N Yeni Onaylı) olarak belirecektir. Kalıcı kaydedilen fotoğraflar arayüzü yormamak için gizlenir ve doğrudan arşiv sayacına eklenir.
              </p>
            </div>
          {/if}
        </div>
      {:else}
        <div class="incoming-grid">
          {#each submissions as sub (sub.id)}
            <div class="inc-card">
              <div class="img-box">
                {#if sub.media_type === 'video'}
                  <button
                    type="button"
                    class="video-preview-trigger"
                    on:click={() => (previewMedia = { url: sub.image_url, mediaType: 'video', label: sub.sign_label, durationMs: sub.duration_ms || 0 })}
                    title="Videoyu oynat"
                  >
                    {#if sub.thumbnail_url}
                      <img src={sub.thumbnail_url} alt={sub.sign_label} loading="lazy" />
                    {:else}
                      <div class="video-placeholder">🎥 VİDEO</div>
                    {/if}
                    <span class="video-chip">▶ {sub.duration_ms ? `${(sub.duration_ms / 1000).toFixed(1)}s` : 'Video'}</span>
                  </button>
                {:else}
                  <button
                    type="button"
                    class="video-preview-trigger"
                    on:click={() => (previewMedia = { url: sub.image_url, mediaType: 'image', label: sub.sign_label })}
                    title="Görseli büyüt"
                  >
                    <img src={sub.image_url} alt={sub.sign_label} loading="lazy" />
                  </button>
                {/if}
                <span class="ok-badge">✓ UZMAN ONAYLI</span>
                <span class="hand-badge">✋ {HAND_LABELS[sub.dominant_hand] || 'Sağ El'}</span>
              </div>
              <div class="inc-meta">
                <div class="inc-row">
                  <strong>{sub.sign_label}</strong>
                  {#if sub.ai_validation_result}
                    <span class="ai-pill">AI: %{sub.ai_validation_result.confidence}</span>
                  {/if}
                </div>
                <small><b>Katılımcı:</b> {sub.user_full_name || 'Katılımcı'}</small>
                {#if sub.referee_full_name}
                  <small><b>Onaylayan Uzman:</b> {sub.referee_full_name}</small>
                {/if}
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>
  </div>
</div>

<svelte:window on:keydown={(e) => previewMedia && e.key === 'Escape' && (previewMedia = null)} />

{#if previewMedia}
  <div
    class="dp-modal-backdrop"
    role="dialog"
    aria-modal="true"
    tabindex="-1"
    on:click|self={() => (previewMedia = null)}
    on:keydown={(e) => e.key === 'Escape' && (previewMedia = null)}
  >
    <div class="dp-modal-box">
      <div class="dp-modal-head">
        <strong>{previewMedia.label} {previewMedia.mediaType === 'video' ? '(VİDEO)' : '(FOTOĞRAF)'}</strong>
        <button type="button" class="dp-modal-close" on:click={() => (previewMedia = null)}>✕</button>
      </div>
      {#if previewMedia.mediaType === 'video'}
        <video src={previewMedia.url} controls autoplay loop muted playsinline class="dp-modal-media"></video>
      {:else}
        <img src={previewMedia.url} alt={previewMedia.label} class="dp-modal-media" />
      {/if}
    </div>
  </div>
{/if}

<style>
  .video-preview-trigger {
    width: 100%;
    height: 100%;
    padding: 0;
    border: none;
    background: #0f172a;
    cursor: pointer;
    display: block;
    position: relative;
  }

  .video-placeholder {
    width: 100%;
    height: 100%;
    display: flex;
    align-items: center;
    justify-content: center;
    color: #e2e8f0;
    font-weight: 700;
    font-size: 13px;
  }

  .video-chip {
    position: absolute;
    left: 6px;
    bottom: 6px;
    background: rgba(15, 23, 42, 0.82);
    color: #ffffff;
    font-size: 10.5px;
    font-weight: 700;
    padding: 2px 6px;
    border-radius: 3px;
  }

  .dp-modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(15, 23, 42, 0.72);
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 16px;
    z-index: 2000;
  }

  .dp-modal-box {
    background: #ffffff;
    border-radius: 6px;
    max-width: 640px;
    width: 100%;
    overflow: hidden;
    box-shadow: 0 20px 40px rgba(0, 0, 0, 0.35);
  }

  .dp-modal-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 12px 16px;
    background: #0f172a;
    color: #ffffff;
    font-size: 13.5px;
  }

  .dp-modal-close {
    background: transparent;
    border: 1px solid #334155;
    color: #cbd5e1;
    border-radius: 4px;
    padding: 3px 8px;
    cursor: pointer;
  }

  .dp-modal-media {
    width: 100%;
    max-height: 75vh;
    object-fit: contain;
    background: #020617;
    display: block;
  }
  .datapool-tab {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .header-card,
  .action-bar,
  .packages-panel,
  .folder-panel {
    background: #ffffff;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 16px 20px;
  }

  .header-card {
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 16px;
  }

  .header-info h3 {
    margin: 0 0 4px;
    font-size: 15px;
    font-weight: 700;
    color: #0f172a;
  }

  .header-info p {
    margin: 0;
    font-size: 12.5px;
    color: #475569;
    max-width: 680px;
  }

  .archive-summary-boxes {
    display: flex;
    gap: 12px;
    flex-wrap: wrap;
  }

  .sum-box {
    padding: 10px 16px;
    border-radius: 4px;
    display: flex;
    flex-direction: column;
    gap: 2px;
    border: 1px solid #cbd5e1;
  }

  .sum-box.archived {
    background: #f8fafc;
  }

  .sum-box.incoming {
    background: #f0fdf4;
    border-color: #86efac;
  }

  .sum-lbl {
    font-size: 10px;
    font-weight: 800;
    color: #475569;
  }

  .sum-val {
    font-size: 18px;
    font-weight: 800;
    color: #0f172a;
  }

  .sum-box.incoming .sum-val {
    color: #15803d;
  }

  .action-bar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 12px;
  }

  .left-filters,
  .right-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  .f-pill {
    padding: 7px 12px;
    font-size: 11.5px;
    font-weight: 700;
    border: 1px solid #cbd5e1;
    background: #f8fafc;
    color: #334155;
    border-radius: 3px;
    cursor: pointer;
  }

  .f-pill.active {
    background: #0f172a;
    color: #ffffff;
    border-color: #0f172a;
  }

  .btn-save-all {
    padding: 8px 14px;
    font-size: 11.5px;
    font-weight: 800;
    background: #15803d;
    color: #ffffff;
    border: none;
    border-radius: 3px;
    cursor: pointer;
  }

  .btn-export {
    padding: 8px 14px;
    font-size: 11.5px;
    font-weight: 700;
    border: none;
    border-radius: 3px;
    cursor: pointer;
    color: #ffffff;
  }

  .btn-export.csv {
    background: #334155;
  }

  .btn-export.zip {
    background: #0f172a;
  }

  .main-split {
    display: grid;
    grid-template-columns: 360px 1fr;
    gap: 16px;
    align-items: start;
  }

  @media (max-width: 980px) {
    .main-split {
      grid-template-columns: 1fr;
    }
  }

  .panel-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 10px;
    padding-bottom: 8px;
    border-bottom: 1px solid #f1f5f9;
    flex-wrap: wrap;
    gap: 6px;
  }

  .panel-head h4 {
    margin: 0;
    font-size: 12.5px;
    font-weight: 700;
    color: #0f172a;
  }

  .hint-text {
    font-size: 11.5px;
    color: #64748b;
  }

  .pkg-search {
    width: 100%;
    padding: 8px 10px;
    border: 1px solid #cbd5e1;
    border-radius: 3px;
    font-size: 12.5px;
    margin-bottom: 10px;
    box-sizing: border-box;
  }

  .pkg-list {
    display: flex;
    flex-direction: column;
    gap: 10px;
    max-height: 680px;
    overflow-y: auto;
    padding-right: 4px;
  }

  .pkg-card {
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    background: #f8fafc;
    padding: 10px 12px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .pkg-card.has-incoming {
    border-left: 4px solid #16a34a;
    background: #f0fdf4;
  }

  .pkg-card.selected {
    border-color: #0f172a;
    box-shadow: 0 0 0 1px #0f172a;
  }

  .pkg-clickable {
    cursor: pointer;
    display: flex;
    flex-direction: column;
    gap: 5px;
  }

  .pkg-top {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .pkg-name {
    font-weight: 800;
    font-size: 13px;
    color: #0f172a;
  }

  .u-tag {
    background: #ffedd5;
    color: #c2410c;
    padding: 1px 5px;
    border-radius: 2px;
    font-size: 9.5px;
    margin-left: 4px;
  }

  .incoming-badge {
    background: #15803d;
    color: #ffffff;
    font-size: 10px;
    font-weight: 800;
    padding: 2px 7px;
    border-radius: 3px;
  }

  .pkg-stats-row {
    display: flex;
    justify-content: space-between;
    font-size: 11.5px;
    color: #334155;
  }

  .bar-bg {
    width: 100%;
    height: 7px;
    background: #cbd5e1;
    border-radius: 4px;
    overflow: hidden;
  }

  .bar-fill {
    height: 100%;
    background: #0f172a;
  }

  .pkg-sub {
    display: flex;
    justify-content: space-between;
    font-size: 10.5px;
    color: #64748b;
  }

  .pkg-actions {
    display: flex;
    gap: 6px;
    padding-top: 6px;
    border-top: 1px dashed #cbd5e1;
  }

  .btn-pkg-save {
    flex: 1;
    padding: 6px 8px;
    background: #15803d;
    color: #ffffff;
    border: none;
    border-radius: 3px;
    font-size: 11px;
    font-weight: 700;
    cursor: pointer;
  }

  .btn-pkg-zip {
    padding: 6px 8px;
    background: #0f172a;
    color: #ffffff;
    border: none;
    border-radius: 3px;
    font-size: 11px;
    font-weight: 700;
    cursor: pointer;
  }

  .folder-banner {
    background: #f8fafc;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 14px 16px;
    margin-bottom: 14px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 12px;
  }

  .folder-title-wrap h4 {
    margin: 0 0 6px;
    font-size: 14px;
    font-weight: 800;
    color: #0f172a;
  }

  .folder-counters {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  .c-chip {
    font-size: 11.5px;
    padding: 4px 9px;
    border-radius: 3px;
    background: #ffffff;
    border: 1px solid #cbd5e1;
  }

  .c-chip.inc {
    background: #dcfce7;
    border-color: #86efac;
    color: #166534;
  }

  .c-chip.after {
    background: #dbeafe;
    border-color: #93c5fd;
    color: #1e40af;
  }

  .folder-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  .btn-save-folder {
    padding: 9px 14px;
    background: #15803d;
    color: #ffffff;
    border: none;
    border-radius: 3px;
    font-size: 12px;
    font-weight: 800;
    cursor: pointer;
  }

  .btn-zip-folder {
    padding: 9px 14px;
    background: #0f172a;
    color: #ffffff;
    border: none;
    border-radius: 3px;
    font-size: 12px;
    font-weight: 700;
    cursor: pointer;
  }

  .clean-folder-box {
    max-width: 520px;
    margin: 0 auto;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 10px;
  }

  .clean-folder-box strong {
    font-size: 14px;
    color: #0f172a;
  }

  .clean-folder-box p {
    margin: 0;
    font-size: 12.5px;
    color: #475569;
    line-height: 1.5;
  }

  .incoming-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(210px, 1fr));
    gap: 12px;
  }

  .inc-card {
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    overflow: hidden;
    background: #ffffff;
  }

  .img-box {
    position: relative;
    height: 155px;
    background: #0f172a;
  }

  .img-box img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }

  .ok-badge {
    position: absolute;
    top: 8px;
    left: 8px;
    background: #15803d;
    color: #ffffff;
    font-size: 9.5px;
    font-weight: 800;
    padding: 2px 6px;
    border-radius: 3px;
  }

  .hand-badge {
    position: absolute;
    bottom: 8px;
    right: 8px;
    background: rgba(15, 23, 42, 0.85);
    color: #ffffff;
    font-size: 10px;
    font-weight: 700;
    padding: 2px 6px;
    border-radius: 3px;
  }

  .inc-meta {
    padding: 9px 11px;
    display: flex;
    flex-direction: column;
    gap: 3px;
  }

  .inc-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 13px;
    color: #0f172a;
  }

  .ai-pill {
    font-size: 10.5px;
    font-weight: 700;
    background: #f1f5f9;
    padding: 1px 5px;
    border-radius: 2px;
  }

  .inc-meta small {
    font-size: 11px;
    color: #64748b;
  }

  .empty-state,
  .empty-small {
    text-align: center;
    padding: 32px 16px;
    color: #64748b;
    font-size: 13px;
  }

  .alert {
    padding: 10px 14px;
    border-radius: 4px;
    font-size: 12.5px;
    font-weight: 600;
  }

  .alert.danger {
    background: #fef2f2;
    color: #991b1b;
    border: 1px solid #fecaca;
  }

  .alert.success {
    background: #f0fdf4;
    color: #166534;
    border: 1px solid #bbf7d0;
  }
</style>
