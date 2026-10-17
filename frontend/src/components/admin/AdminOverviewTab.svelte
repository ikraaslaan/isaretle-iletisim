<script>
  import { onMount, createEventDispatcher } from 'svelte';
  import { getAdminOverview, forceUnlockBatch, forceUnlockOverdueBatches } from '../../services/api.js';

  const dispatch = createEventDispatcher();

  let data = null;
  let loading = true;
  let error = '';
  let actionMsg = '';

  export async function refresh() {
    loading = true;
    error = '';
    try {
      data = await getAdminOverview();
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }

  async function handleUnlockSingle(contributorId) {
    try {
      await forceUnlockBatch(contributorId);
      actionMsg = 'Paket kilidi çözüldü ve genel havuza aktarıldı.';
      await refresh();
    } catch (err) {
      error = err.message;
    }
  }

  async function handleUnlockAllOverdue() {
    try {
      const res = await forceUnlockOverdueBatches();
      actionMsg = res.message || 'Süresi dolmuş kilitler çözüldü.';
      await refresh();
    } catch (err) {
      error = err.message;
    }
  }

  onMount(() => {
    refresh();
  });
</script>

<div class="overview-tab">
  {#if error}
    <div class="alert danger">{error}</div>
  {/if}
  {#if actionMsg}
    <div class="alert success">{actionMsg}</div>
  {/if}

  {#if loading && !data}
    <div class="empty-box">Sistem metrikleri yükleniyor...</div>
  {:else if data}
    <!-- Üst Özet Kartları -->
    <div class="kpi-grid">
      <div class="kpi-card">
        <span class="kpi-label">KALICI ARŞİV & YENİ ONAYLI</span>
        <strong class="kpi-value">{data.archived_submissions || 0} Arşivde</strong>
        <span class="kpi-sub">
          <b class="ok">+{data.incoming_approved_submissions || 0} Kayıt Bekleyen Onaylı</b> · {data.pending_submissions} Hakemde
        </span>
      </div>

      <div class="kpi-card">
        <span class="kpi-label">RED & KURAL İHLALİ</span>
        <strong class="kpi-value">{data.rejected_submissions + data.spam_submissions}</strong>
        <span class="kpi-sub">
          {data.rejected_submissions} Normal Ret · <b class="bad">{data.spam_submissions} Alakasız (-10p)</b>
        </span>
      </div>

      <div class="kpi-card">
        <span class="kpi-label">KATILIMCI & MODERASYON</span>
        <strong class="kpi-value">{data.total_contributors}</strong>
        <span class="kpi-sub">
          <b class="warn">{data.in_review_users} Jüri İncelemesinde</b> · <b class="bad">{data.banned_users} Banlı</b>
        </span>
      </div>

      <div class="kpi-card">
        <span class="kpi-label">HAKEM & ZİMMET DURUMU</span>
        <strong class="kpi-value">{data.active_referees} / {data.total_referees}</strong>
        <span class="kpi-sub">
          {data.locked_batches_count} Aktif Zimmet · <b class={data.overdue_batches_count > 0 ? 'bad' : 'ok'}>{data.overdue_batches_count} Gecikmiş (72s+)</b>
        </span>
      </div>

      <div class="kpi-card">
        <span class="kpi-label">KELİME HEDEF & ACİL GÖREV</span>
        <strong class="kpi-value">{data.urgent_signs_count} Acil</strong>
        <span class="kpi-sub">
          Varsayılan Kota: <b>{data.settings?.default_sign_quota || 1000}</b> · Dolmuş: <b>{data.completed_signs_count}</b>
        </span>
      </div>

      <div class="kpi-card">
        <span class="kpi-label">DİNAMİK JÜRİ MOTORU</span>
        <strong class="kpi-value">{data.settings?.jury_size || 3} Hakem</strong>
        <span class="kpi-sub">
          Erken Kapanma Eşiği: <b>{data.settings?.vote_threshold || 2} Oy</b>
        </span>
      </div>
    </div>

    <!-- 72 Saati Geçen Kilitli Paketler Uyarısı -->
    {#if data.overdue_batches && data.overdue_batches.length > 0}
      <div class="overdue-banner">
        <div class="overdue-head">
          <div>
            <h4>⚠️ ZAMAN AŞIMINA UĞRAYAN ZİMMETLER ({data.overdue_batches.length})</h4>
            <p>{data.settings?.lock_timeout_hours || 72} saati geçtiği halde tamamlanmamış paketler tespit edildi.</p>
          </div>
          <button class="btn-danger" on:click={handleUnlockAllOverdue}>
            TÜM GECİKMİŞ KİLİTLERİ ÇÖZ (FORCE UNLOCK)
          </button>
        </div>
        <div class="overdue-list">
          {#each data.overdue_batches as b}
            <div class="overdue-item">
              <span><b>Katılımcı:</b> {b.contributor_name} ({b.pending_count} fotoğraf)</span>
              <span><b>Hakem:</b> {b.referee_name}</span>
              <span class="hours-badge">{b.locked_hours} saattir kilitli</span>
              <button class="btn-small" on:click={() => handleUnlockSingle(b.contributor_id)}>Kilidi Çöz</button>
            </div>
          {/each}
        </div>
      </div>
    {/if}

    <!-- Alt İki Sütun: En Çok Veri Biriken Kelimeler & Acil Veri Bekleyen Etiketler -->
    <div class="two-col">
      <div class="panel-card">
        <div class="card-head">
          <h4>ETİKET PAKETLERİ & KALICI ARŞİV ÖZETİ</h4>
          <button class="link-btn" on:click={() => dispatch('switchTab', 'datapool')}>Etiket Paketlerine Git →</button>
        </div>

        {#if !data.top_signs || data.top_signs.length === 0}
          <div class="empty-small">Henüz yüklenmiş işaret verisi bulunmuyor.</div>
        {:else}
          <div class="progress-list">
            {#each data.top_signs as item}
              <div class="progress-row">
                <div class="row-top">
                  <span class="word-name">
                    {item.sign_label}
                    {#if item.is_urgent}<span class="tag urgent">ACİL</span>{/if}
                    {#if item.is_disabled || item.is_quota_full}<span class="tag disabled">PASİF/DOLU</span>{/if}
                  </span>
                  <span class="word-counts">
                    Arşivde: <b>{item.archived_count || 0}</b> / {item.target_quota}
                    {#if item.incoming_approved_count > 0}
                      <small class="inc-highlight">(+{item.incoming_approved_count} Yeni Onaylı)</small>
                    {:else}
                      <small>({item.pending_count} hakemde)</small>
                    {/if}
                  </span>
                </div>
                <div class="bar-bg">
                  <div class="bar-fill" style="width: {Math.min(100, item.progress_pct)}%"></div>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>

      <div class="panel-card">
        <div class="card-head">
          <h4>🔥 ACİL VERİ BEKLEYEN GÖREV ETİKETLERİ</h4>
          <button class="link-btn" on:click={() => dispatch('switchTab', 'words')}>Kelime Yönetimine Git →</button>
        </div>

        {#if !data.urgent_signs || data.urgent_signs.length === 0}
          <div class="empty-small">
            Henüz acil işaretlenen etiket yok. "Kelime & Görev Yönetimi" sekmesinden öncelikli kelimeleri belirleyebilirsiniz.
          </div>
        {:else}
          <div class="progress-list">
            {#each data.urgent_signs as item}
              <div class="progress-row">
                <div class="row-top">
                  <span class="word-name">
                    {item.sign_label}
                    <span class="tag urgent">ÖNCELİKLİ GÖREV</span>
                  </span>
                  <span class="word-counts">
                    <b>{item.approved_count}</b> / {item.target_quota} ({item.progress_pct}%)
                  </span>
                </div>
                <div class="bar-bg">
                  <div class="bar-fill urgent-fill" style="width: {Math.min(100, item.progress_pct)}%"></div>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </div>
  {/if}
</div>

<style>
  .overview-tab {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }

  .kpi-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
    gap: 12px;
  }

  .kpi-card {
    background: #ffffff;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 14px 16px;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .kpi-label {
    font-size: 11px;
    font-weight: 700;
    color: #64748b;
    letter-spacing: 0.04em;
  }

  .kpi-value {
    font-size: 24px;
    font-weight: 800;
    color: #0f172a;
    line-height: 1.2;
  }

  .kpi-sub {
    font-size: 12px;
    color: #475569;
  }

  .kpi-sub b.ok {
    color: #15803d;
  }

  .kpi-sub b.warn {
    color: #b45309;
  }

  .kpi-sub b.bad {
    color: #b91c1c;
  }

  .overdue-banner {
    background: #fef2f2;
    border: 1px solid #fecaca;
    border-radius: 4px;
    padding: 16px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .overdue-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 10px;
  }

  .overdue-head h4 {
    margin: 0;
    font-size: 14px;
    color: #991b1b;
  }

  .overdue-head p {
    margin: 2px 0 0;
    font-size: 12px;
    color: #7f1d1d;
  }

  .overdue-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .overdue-item {
    background: #ffffff;
    border: 1px solid #fca5a5;
    padding: 8px 12px;
    border-radius: 4px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 12px;
    flex-wrap: wrap;
    gap: 8px;
  }

  .hours-badge {
    background: #fee2e2;
    color: #991b1b;
    font-weight: 700;
    padding: 2px 8px;
    border-radius: 3px;
  }

  .two-col {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 16px;
  }

  @media (max-width: 900px) {
    .two-col {
      grid-template-columns: 1fr;
    }
  }

  .panel-card {
    background: #ffffff;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 16px 18px;
  }

  .card-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 14px;
    padding-bottom: 10px;
    border-bottom: 1px solid #f1f5f9;
  }

  .card-head h4 {
    margin: 0;
    font-size: 13px;
    font-weight: 700;
    color: #0f172a;
    letter-spacing: 0.03em;
  }

  .link-btn {
    background: none;
    border: none;
    color: #1d4ed8;
    font-size: 12px;
    font-weight: 700;
    cursor: pointer;
  }

  .progress-list {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .progress-row {
    display: flex;
    flex-direction: column;
    gap: 5px;
  }

  .row-top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 12px;
  }

  .word-name {
    font-weight: 700;
    color: #0f172a;
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .word-counts {
    color: #475569;
  }

  .bar-bg {
    width: 100%;
    height: 8px;
    background: #e2e8f0;
    border-radius: 4px;
    overflow: hidden;
  }

  .bar-fill {
    height: 100%;
    background: #0f172a;
    min-width: 2px;
    transition: width 0.25s;
  }

  .bar-fill.urgent-fill {
    background: #ea580c;
  }

  .tag {
    font-size: 10px;
    padding: 1px 6px;
    border-radius: 3px;
    font-weight: 700;
  }

  .tag.urgent {
    background: #ffedd5;
    color: #c2410c;
    border: 1px solid #fdba74;
  }

  .tag.disabled {
    background: #f1f5f9;
    color: #64748b;
    border: 1px solid #cbd5e1;
  }

  .btn-danger {
    background: #991b1b;
    color: #ffffff;
    border: none;
    padding: 8px 12px;
    border-radius: 3px;
    font-size: 11px;
    font-weight: 700;
    cursor: pointer;
  }

  .btn-small {
    background: #0f172a;
    color: #ffffff;
    border: none;
    padding: 4px 10px;
    border-radius: 3px;
    font-size: 11px;
    font-weight: 700;
    cursor: pointer;
  }

  .empty-box,
  .empty-small {
    text-align: center;
    padding: 24px;
    color: #64748b;
    font-size: 13px;
  }

  .alert {
    padding: 10px 14px;
    border-radius: 4px;
    font-size: 13px;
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
