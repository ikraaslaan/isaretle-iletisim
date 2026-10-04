<script>
  import { onMount } from 'svelte';
  import { getMe } from '../services/api.js';
  import { user, updateProfile } from '../stores/auth.js';

  let loading = false;
  let error = '';

  async function loadProfile() {
    loading = true;
    error = '';
    try {
      const data = await getMe();
      updateProfile(data);
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    loadProfile();
  });
</script>

<div class="card">
  <div class="header">
    <div>
      <h3>Kullanıcı Profili</h3>
      <p class="desc">Korumalı <code>/api/auth/me</code> endpoint'i ile doğrulanan oturum bilgileriniz.</p>
    </div>
    <button class="refresh-btn" on:click={loadProfile} disabled={loading}>
      {loading ? 'Yenileniyor...' : '🔄 Yenile'}
    </button>
  </div>

  {#if error}
    <div class="alert error">{error}</div>
  {/if}

  {#if $user}
    <div class="info-grid">
      <div class="info-item">
        <span class="label">Ad Soyad</span>
        <strong class="value">{$user.full_name}</strong>
      </div>

      <div class="info-item">
        <span class="label">E-Posta Adresi</span>
        <strong class="value">{$user.email}</strong>
      </div>

      <div class="info-item">
        <span class="label">Sistem Rolü</span>
        <div>
          <span class="role-pill {$user.role}">
            {#if $user.role === 'admin'}
              👑 Sistem Yöneticisi (Admin)
            {:else if $user.role === 'referee'}
              ⚖️ Doğrulama Hakemi (Referee)
            {:else}
              👤 Veri Katılımcısı (Contributor)
            {/if}
          </span>
        </div>
      </div>

      <div class="info-item">
        <span class="label">Kullanıcı Kimliği (UUID)</span>
        <code class="uuid">{$user.id}</code>
      </div>
    </div>
  {/if}
</div>

<style>
  .card {
    background: white;
    padding: 28px;
    border-radius: 16px;
    border: 1px solid #e2e8f0;
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.04);
    margin-bottom: 24px;
  }

  .header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    margin-bottom: 20px;
  }

  h3 {
    margin: 0 0 4px;
    font-size: 20px;
    color: #0f172a;
  }

  .desc {
    margin: 0;
    font-size: 14px;
    color: #64748b;
  }

  code {
    background: #f1f5f9;
    padding: 2px 6px;
    border-radius: 4px;
    font-size: 13px;
    color: #0f172a;
  }

  .uuid {
    font-size: 12px;
    word-break: break-all;
  }

  .refresh-btn {
    background: #f8fafc;
    border: 1px solid #cbd5e1;
    padding: 8px 14px;
    border-radius: 8px;
    font-size: 13px;
    font-weight: 600;
    color: #334155;
    cursor: pointer;
  }

  .refresh-btn:hover {
    background: #f1f5f9;
  }

  .info-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
    gap: 18px;
    background: #f8fafc;
    padding: 20px;
    border-radius: 12px;
  }

  .info-item {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .label {
    font-size: 12px;
    color: #64748b;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.05em;
  }

  .value {
    font-size: 16px;
    color: #1e293b;
  }

  .role-pill {
    display: inline-block;
    padding: 4px 10px;
    border-radius: 999px;
    font-size: 12px;
    font-weight: 700;
  }

  .role-pill.admin {
    background: #fee2e2;
    color: #b91c1c;
  }

  .role-pill.referee {
    background: #dbeafe;
    color: #1d4ed8;
  }

  .role-pill.contributor {
    background: #dcfce7;
    color: #15803d;
  }

  .alert.error {
    background: #fef2f2;
    color: #dc2626;
    padding: 10px 14px;
    border-radius: 8px;
    font-size: 13px;
    margin-bottom: 16px;
  }
</style>
