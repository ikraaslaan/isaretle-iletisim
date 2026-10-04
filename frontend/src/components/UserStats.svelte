<script>
  import { onMount } from 'svelte';
  import { getUserStats } from '../services/api.js';

  export let pendingCount = 0;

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

<div class="stats-container">
  <!-- Kredi Notu (İtibar Puanı) -->
  <div class="stat-card reputation {stats.reputation_score >= 50 ? 'good' : stats.reputation_score > 0 ? 'warning' : 'danger'}">
    <div class="icon">⭐</div>
    <div class="content">
      <div class="label-row">
        <span class="label">Kredi Notu</span>
        {#if stats.blacklist_status === 'in_review'}
          <span class="blacklist-badge">🚨 Oylamada</span>
        {/if}
      </div>
      <span class="value">{loading ? '...' : stats.reputation_score.toFixed(2)}</span>
    </div>
  </div>

  <div class="stat-card total">
    <div class="icon">📸</div>
    <div class="content">
      <span class="label">Toplam Katkı</span>
      <span class="value">{loading ? '...' : stats.total_submissions}</span>
    </div>
  </div>

  <div class="stat-card approved">
    <div class="icon">✅</div>
    <div class="content">
      <span class="label">Onaylanan</span>
      <span class="value">{loading ? '...' : stats.approved_count}</span>
    </div>
  </div>

  <div class="stat-card pending {stats.pending_count >= 12 ? 'limit-warning' : ''}">
    <div class="icon">⏳</div>
    <div class="content">
      <span class="label">İncelemede</span>
      <span class="value">
        {loading ? '...' : stats.pending_count}
        <span class="quota-max">/ 12</span>
      </span>
    </div>
  </div>

  <div class="stat-card rejected">
    <div class="icon">❌</div>
    <div class="content">
      <span class="label">Reddedilen</span>
      <span class="value">{loading ? '...' : stats.rejected_count}</span>
    </div>
  </div>
</div>

{#if error}
  <div class="error-msg">⚠️ İstatistikler alınamadı: {error}</div>
{/if}

<style>
  .stats-container {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
    gap: 16px;
    margin-bottom: 24px;
  }

  .stat-card {
    background: white;
    padding: 20px;
    border-radius: 14px;
    border: 1px solid #e2e8f0;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.04);
    display: flex;
    align-items: center;
    gap: 16px;
    transition: transform 0.2s, box-shadow 0.2s;
  }

  .stat-card:hover {
    transform: translateY(-2px);
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.08);
  }

  .icon {
    font-size: 28px;
    width: 48px;
    height: 48px;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: 12px;
    background: #f1f5f9;
  }

  .stat-card.total .icon {
    background: #eff6ff;
  }

  .stat-card.approved .icon {
    background: #ecfdf5;
  }

  .stat-card.pending .icon {
    background: #fffbeb;
  }

  .stat-card.rejected .icon {
    background: #fef2f2;
  }

  .stat-card.reputation .icon {
    background: #fef3c7;
  }

  .stat-card.reputation.good .value {
    color: #059669;
  }

  .stat-card.reputation.warning .value {
    color: #d97706;
  }

  .stat-card.reputation.danger .value {
    color: #dc2626;
  }

  .label-row {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .blacklist-badge {
    background: #fee2e2;
    color: #b91c1c;
    font-size: 10px;
    font-weight: 700;
    padding: 1px 6px;
    border-radius: 6px;
    border: 1px solid #fca5a5;
  }

  .content {
    display: flex;
    flex-direction: column;
  }

  .label {
    font-size: 13px;
    color: #64748b;
    font-weight: 500;
  }

  .value {
    font-size: 24px;
    font-weight: 700;
    color: #0f172a;
    line-height: 1.2;
    margin-top: 4px;
  }

  .stat-card.approved .value {
    color: #059669;
  }

  .stat-card.pending .value {
    color: #d97706;
  }

  .stat-card.pending.limit-warning {
    border-color: #f59e0b;
    background: #fffbeb;
  }

  .quota-max {
    font-size: 14px;
    font-weight: 500;
    color: #94a3b8;
  }

  .stat-card.rejected .value {
    color: #dc2626;
  }

  .error-msg {
    font-size: 13px;
    color: #ef4444;
    margin-bottom: 16px;
    padding: 8px 12px;
    background: #fef2f2;
    border-radius: 8px;
  }
</style>
