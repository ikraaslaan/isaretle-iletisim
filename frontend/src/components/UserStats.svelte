<script>
  import { onMount } from 'svelte';
  import { getUserStats } from '../services/api.js';

  export let pendingCount = 0;

  let stats = {
    total_submissions: 0,
    approved_count: 0,
    pending_count: 0,
    rejected_count: 0,
  };
  let loading = false;
  let error = '';

  export async function refresh() {
    loading = true;
    error = '';
    try {
      const data = await getUserStats();
      if (data) {
        stats = data;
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
