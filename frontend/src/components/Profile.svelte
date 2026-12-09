<script>
  import { onMount } from 'svelte';
  import { getMe, getKVKKConsentStatus } from '../services/api.js';
  import { user, updateProfile } from '../stores/auth.js';
  import KVKKConsentModal from './KVKKConsentModal.svelte';

  let loading = false;
  let error = '';
  let kvkkStatus = null;
  let showKVKKModal = false;

  async function loadProfile() {
    loading = true;
    error = '';
    try {
      const [data, consent] = await Promise.all([
        getMe(),
        getKVKKConsentStatus().catch(() => null),
      ]);
      updateProfile(data);
      kvkkStatus = consent;
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }

  function formatConsentDate(iso) {
    if (!iso) return '';
    try {
      return new Date(iso).toLocaleString('tr-TR');
    } catch {
      return iso;
    }
  }

  onMount(() => {
    loadProfile();
  });
</script>

<div class="profile-card">
  <div class="header">
    <div>
      <h3>KULLANICI KİMLİK VE OTURUM BİLGİLERİ</h3>
      <p class="desc">Doğrulanmış oturum ve yetki matrisi detayları.</p>
    </div>
    <button class="refresh-btn" on:click={loadProfile} disabled={loading}>
      {loading ? 'YENİLENİYOR...' : 'YENİLE'}
    </button>
  </div>

  {#if error}
    <div class="gov-alert danger">{error}</div>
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
        <span class="label">Yetki Rolü</span>
        <div>
          <span class="role-pill {$user.role}">
            {#if $user.role === 'admin'}
              SİSTEM YÖNETİCİSİ (ADMIN)
            {:else if $user.role === 'referee'}
              UZMAN (EXPERT)
            {:else}
              VERİ KATILIMCISI (CONTRIBUTOR)
            {/if}
          </span>
        </div>
      </div>

      <div class="info-item">
        <span class="label">Kullanıcı Tanımlayıcı (UUID)</span>
        <code class="uuid">{$user.id}</code>
      </div>

      <div class="info-item">
        <span class="label">KVKK Açık Rıza Durumu</span>
        <div class="kvkk-profile-row">
          {#if kvkkStatus?.accepted}
            <span class="kvkk-ok-pill">
              ✓ Onaylandı ({kvkkStatus.required_version})
            </span>
            {#if kvkkStatus.accepted_at}
              <small class="kvkk-date">{formatConsentDate(kvkkStatus.accepted_at)}</small>
            {/if}
          {:else}
            <span class="kvkk-wait-pill">Onay Bekliyor</span>
          {/if}
          <button type="button" class="kvkk-view-btn" on:click={() => (showKVKKModal = true)}>
            Aydınlatma Metnini Görüntüle
          </button>
        </div>
      </div>
    </div>
  {/if}
</div>

<KVKKConsentModal
  open={showKVKKModal}
  version={kvkkStatus?.required_version || 'v1.0'}
  showAcceptButton={false}
  on:close={() => (showKVKKModal = false)}
/>

<style>
  .profile-card {
    background: #ffffff;
    padding: 20px;
    border-radius: 4px;
    border: 1px solid #cbd5e1;
    margin-bottom: 20px;
    width: 100%;
    box-sizing: border-box;
  }

  .header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    margin-bottom: 16px;
    padding-bottom: 12px;
    border-bottom: 1px solid #f1f5f9;
  }

  h3 {
    margin: 0 0 4px;
    font-size: 15px;
    font-weight: 700;
    color: #0f172a;
    letter-spacing: 0.04em;
  }

  .desc {
    margin: 0;
    font-size: 13px;
    color: #64748b;
  }

  code {
    background: #f1f5f9;
    padding: 2px 6px;
    border-radius: 2px;
    font-size: 12px;
    color: #0f172a;
  }

  .uuid {
    font-size: 12px;
    word-break: break-all;
    font-family: monospace;
  }

  .refresh-btn {
    background: #f8fafc;
    border: 1px solid #cbd5e1;
    padding: 6px 12px;
    border-radius: 2px;
    font-size: 11px;
    font-weight: 700;
    color: #334155;
    cursor: pointer;
  }

  .refresh-btn:hover {
    background: #f1f5f9;
  }

  .info-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
    gap: 16px;
    background: #f8fafc;
    padding: 16px;
    border-radius: 2px;
    border: 1px solid #e2e8f0;
  }

  .info-item {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .label {
    font-size: 11px;
    color: #64748b;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }

  .value {
    font-size: 14px;
    color: #0f172a;
  }

  .role-pill {
    display: inline-block;
    padding: 3px 8px;
    border-radius: 2px;
    font-size: 11px;
    font-weight: 700;
    border: 1px solid transparent;
  }

  .role-pill.admin {
    background: #fef2f2;
    border-color: #fecaca;
    color: #991b1b;
  }

  .role-pill.referee {
    background: #eff6ff;
    border-color: #bfdbfe;
    color: #1e40af;
  }

  .role-pill.contributor {
    background: #f0fdf4;
    border-color: #bbf7d0;
    color: #166534;
  }

  .gov-alert {
    padding: 10px 14px;
    border-radius: 4px;
    font-size: 13px;
    font-weight: 500;
    margin-bottom: 14px;
  }

  .gov-alert.danger {
    background: #fef2f2;
    border: 1px solid #fecaca;
    color: #991b1b;
  }

  .kvkk-profile-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }

  .kvkk-ok-pill {
    display: inline-block;
    padding: 3px 8px;
    border-radius: 2px;
    font-size: 11px;
    font-weight: 700;
    background: #f0fdf4;
    border: 1px solid #bbf7d0;
    color: #166534;
  }

  .kvkk-wait-pill {
    display: inline-block;
    padding: 3px 8px;
    border-radius: 2px;
    font-size: 11px;
    font-weight: 700;
    background: #fffbeb;
    border: 1px solid #fde68a;
    color: #92400e;
  }

  .kvkk-date {
    font-size: 11px;
    color: #64748b;
  }

  .kvkk-view-btn {
    background: #ffffff;
    border: 1px solid #cbd5e1;
    color: #334155;
    padding: 3px 8px;
    border-radius: 3px;
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
  }

  .kvkk-view-btn:hover {
    background: #f1f5f9;
  }
</style>
