<script>
  import { onMount } from 'svelte';
  import { getUserStats } from '../services/api.js';

  export let pendingCount = 0;
  export let activeBatchCount = null;

  let stats = {
    total_submissions: 0,
    approved_count: 0,
    pending_count: 0,
    rejected_count: 0,
    reputation_score: 50.00,
    blacklist_status: 'none',
  };
  let loading = false;
  let error = '';

  $: quotaCount = activeBatchCount !== null ? activeBatchCount : stats.pending_count;

  export async function refresh() {
    loading = true;
    error = '';
    try {
      const data = await getUserStats();
      if (data) {
        stats = {
          ...stats,
          ...data,
          reputation_score: data.reputation_score !== undefined ? data.reputation_score : 50.00,
        };
        pendingCount = data.pending_count;
      }
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    refresh();
  });
</script>

<div class="stats-wrapper">
  <div class="stats-container">
    <!-- 1. Kredi Notu -->
    <div class="stat-card">
      <div class="card-header-line">
        <span class="label">KREDİ NOTU</span>
        {#if stats.blacklist_status === 'in_review'}
          <span class="status-pill warn">OYLAMADA</span>
        {:else if stats.blacklist_status === 'banned'}
          <span class="status-pill danger">ENGELLEME</span>
        {:else}
          <span class="status-pill active">AKTİF</span>
        {/if}
      </div>
      <div class="value-row">
        <span class="value">{loading ? '—' : stats.reputation_score.toFixed(2)}</span>
        <span class="unit">Puan</span>
      </div>
      <span class="sub-hint">Başlangıç: 50.00</span>
    </div>

    <!-- 2. Toplam Katkı -->
    <div class="stat-card">
      <div class="card-header-line">
        <span class="label">TOPLAM GÖNDERİ</span>
      </div>
      <div class="value-row">
        <span class="value">{loading ? '—' : stats.total_submissions}</span>
        <span class="unit">Adet</span>
      </div>
      <span class="sub-hint">Kayıtlı işaret görseli</span>
    </div>

    <!-- 3. Onaylanan -->
    <div class="stat-card">
      <div class="card-header-line">
        <span class="label">ONAYLANAN</span>
      </div>
      <div class="value-row">
        <span class="value text-success">{loading ? '—' : stats.approved_count}</span>
        <span class="unit">Adet</span>
      </div>
      <span class="sub-hint">+0.25 Kredi / Görsel</span>
    </div>

    <!-- 4. İncelemede (Kota) -->
    <div class="stat-card {quotaCount >= 12 ? 'border-warn' : ''}">
      <div class="card-header-line">
        <span class="label">İNCELEMEDE</span>
        <span class="quota-tag {quotaCount >= 12 ? 'full' : ''}">
          {quotaCount} / 12 KOTA
        </span>
      </div>
      <div class="value-row">
        <span class="value">{loading ? '—' : stats.pending_count}</span>
        <span class="unit">Adet</span>
      </div>
      <span class="sub-hint">
        {quotaCount >= 12 ? 'Kota Dolu (Yeni yükleme kapalı)' : `Kalan hak: ${Math.max(0, 12 - quotaCount)}`}
      </span>
    </div>

    <!-- 5. Reddedilen -->
    <div class="stat-card">
      <div class="card-header-line">
        <span class="label">REDDEDİLEN</span>
      </div>
      <div class="value-row">
        <span class="value text-muted-num">{loading ? '—' : stats.rejected_count}</span>
        <span class="unit">Adet</span>
      </div>
      <span class="sub-hint">Kredi notunu etkilemez</span>
    </div>
  </div>

  {#if error}
    <div class="gov-alert error">İstatistik verisi alınamadı: {error}</div>
  {/if}
</div>

<style>
  .stats-wrapper {
    width: 100%;
  }

  .stats-container {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: 12px;
    width: 100%;
  }

  .stat-card {
    background: #ffffff;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 14px 16px;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    min-height: 100px;
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.04);
  }

  .stat-card.border-warn {
    border-color: #f97316;
  }

  .card-header-line {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 8px;
  }

  .label {
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.05em;
    color: #64748b;
  }

  .value-row {
    display: flex;
    align-items: baseline;
    gap: 6px;
  }

  .value {
    font-size: 24px;
    font-weight: 700;
    color: #0f172a;
    line-height: 1;
  }

  .value.text-success {
    color: #166534;
  }

  .value.text-muted-num {
    color: #475569;
  }

  .unit {
    font-size: 12px;
    font-weight: 500;
    color: #64748b;
  }

  .sub-hint {
    font-size: 11px;
    color: #94a3b8;
    margin-top: 6px;
  }

  .status-pill {
    font-size: 10px;
    font-weight: 700;
    padding: 2px 6px;
    border-radius: 3px;
    border: 1px solid;
    letter-spacing: 0.04em;
  }

  .status-pill.active {
    background: #f0fdf4;
    border-color: #bbf7d0;
    color: #166534;
  }

  .status-pill.warn {
    background: #fff7ed;
    border-color: #fed7aa;
    color: #c2410c;
  }

  .status-pill.danger {
    background: #fef2f2;
    border-color: #fecaca;
    color: #991b1b;
  }

  .quota-tag {
    font-size: 10px;
    font-weight: 700;
    padding: 2px 6px;
    border-radius: 3px;
    background: #f1f5f9;
    border: 1px solid #cbd5e1;
    color: #334155;
    letter-spacing: 0.03em;
  }

  .quota-tag.full {
    background: #fff7ed;
    border-color: #fdba74;
    color: #c2410c;
  }
</style>
