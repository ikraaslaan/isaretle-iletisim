<script>
  import { onMount } from 'svelte';
  import { createReferee, listReferees } from '../services/api.js';

  let fullName = '';
  let email = '';
  let password = '';
  let referees = [];
  let loadingList = false;
  let loadingCreate = false;
  let error = '';
  let successMsg = '';

  async function fetchReferees() {
    loadingList = true;
    try {
      referees = await listReferees();
    } catch (err) {
      error = err.message;
    } finally {
      loadingList = false;
    }
  }

  async function handleCreateReferee() {
    error = '';
    successMsg = '';
    loadingCreate = true;

    try {
      const newRef = await createReferee(fullName, email, password);
      successMsg = `Hakem "${newRef.full_name}" başarıyla oluşturuldu!`;
      fullName = '';
      email = '';
      password = '';
      await fetchReferees();
    } catch (err) {
      error = err.message;
    } finally {
      loadingCreate = false;
    }
  }

  onMount(() => {
    fetchReferees();
  });
</script>

<div class="admin-panel">
  <div class="panel-header">
    <div class="title-wrap">
      <span class="shield">🛡️</span>
      <div>
        <h3>Hakem Yönetim Paneli</h3>
        <p class="desc">Sadece Yöneticiler yeni hakem hesabı tanımlayabilir veya mevcut hakemleri görebilir.</p>
      </div>
    </div>
  </div>

  {#if error}
    <div class="alert error">{error}</div>
  {/if}

  {#if successMsg}
    <div class="alert success">{successMsg}</div>
  {/if}

  <div class="grid">
    <!-- Hakem Ekleme Formu -->
    <div class="card form-card">
      <h4>Yeni Hakem Tanımla</h4>
      <form on:submit|preventDefault={handleCreateReferee}>
        <div class="form-group">
          <label for="ref-name">Hakem Adı ve Soyadı</label>
          <input
            id="ref-name"
            type="text"
            placeholder="Örn: Mehmet Hakem"
            bind:value={fullName}
            required
          />
        </div>

        <div class="form-group">
          <label for="ref-email">Hakem E-Posta Adresi</label>
          <input
            id="ref-email"
            type="email"
            placeholder="hakem@isaretle.org"
            bind:value={email}
            required
          />
        </div>

        <div class="form-group">
          <label for="ref-password">Geçici Şifre (En az 6 karakter)</label>
          <input
            id="ref-password"
            type="password"
            placeholder="••••••••"
            bind:value={password}
            minlength="6"
            required
          />
        </div>

        <button type="submit" class="create-btn" disabled={loadingCreate}>
          {loadingCreate ? 'Hakem Tanımlanıyor...' : '+ Hakem Olarak Kaydet'}
        </button>
      </form>
    </div>

    <!-- Mevcut Hakemler Listesi -->
    <div class="card list-card">
      <div class="list-header">
        <h4>Sistemdeki Hakemler ({referees.length})</h4>
        <button class="small-btn" on:click={fetchReferees} disabled={loadingList}>
          {loadingList ? '...' : 'Yenile'}
        </button>
      </div>

      {#if loadingList}
        <p class="muted">Hakemler yükleniyor...</p>
      {:else if referees.length === 0}
        <div class="empty-state">
          <p>Henüz tanımlanmış bir hakem bulunmuyor.</p>
          <span>Soldaki formu kullanarak ilk hakemi sisteme ekleyebilirsiniz.</span>
        </div>
      {:else}
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Ad Soyad</th>
                <th>E-Posta</th>
                <th>Rol</th>
                <th>Durum</th>
              </tr>
            </thead>
            <tbody>
              {#each referees as ref (ref.id)}
                <tr>
                  <td><strong>{ref.full_name}</strong></td>
                  <td><code>{ref.email}</code></td>
                  <td><span class="role-badge">Hakem</span></td>
                  <td>
                    <span class="status-pill {ref.is_active ? 'active' : ''}">
                      {ref.is_active ? 'Aktif' : 'Pasif'}
                    </span>
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </div>
  </div>
</div>

<style>
  .admin-panel {
    margin-top: 10px;
  }

  .panel-header {
    margin-bottom: 18px;
  }

  .title-wrap {
    display: flex;
    align-items: center;
    gap: 12px;
  }

  .shield {
    font-size: 28px;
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

  .grid {
    display: grid;
    grid-template-columns: 1fr 1.3fr;
    gap: 20px;
  }

  @media (max-width: 850px) {
    .grid {
      grid-template-columns: 1fr;
    }
  }

  .card {
    background: white;
    padding: 24px;
    border-radius: 16px;
    border: 1px solid #e2e8f0;
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.04);
  }

  h4 {
    margin: 0 0 16px;
    font-size: 16px;
    color: #1e293b;
  }

  .form-group {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-bottom: 14px;
  }

  label {
    font-size: 13px;
    font-weight: 600;
    color: #334155;
  }

  input {
    padding: 10px 14px;
    border-radius: 10px;
    border: 1px solid #cbd5e1;
    font-size: 14px;
    outline: none;
  }

  input:focus {
    border-color: #3b82f6;
  }

  .create-btn {
    width: 100%;
    padding: 11px;
    background: #2563eb;
    color: white;
    border: none;
    border-radius: 10px;
    font-weight: 600;
    font-size: 14px;
    cursor: pointer;
  }

  .create-btn:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  .list-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 12px;
  }

  .small-btn {
    background: #f1f5f9;
    border: 1px solid #cbd5e1;
    padding: 5px 10px;
    border-radius: 6px;
    font-size: 12px;
    cursor: pointer;
  }

  .table-wrap {
    overflow-x: auto;
  }

  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 13px;
    text-align: left;
  }

  th {
    padding: 10px 8px;
    background: #f8fafc;
    color: #64748b;
    font-weight: 600;
    border-bottom: 1px solid #e2e8f0;
  }

  td {
    padding: 12px 8px;
    border-bottom: 1px solid #f1f5f9;
    color: #1e293b;
  }

  code {
    background: #f1f5f9;
    padding: 2px 6px;
    border-radius: 4px;
    font-size: 12px;
  }

  .role-badge {
    background: #dbeafe;
    color: #1e40af;
    padding: 3px 8px;
    border-radius: 999px;
    font-size: 11px;
    font-weight: 700;
  }

  .status-pill {
    font-size: 11px;
    font-weight: 700;
    padding: 3px 8px;
    border-radius: 999px;
    background: #f1f5f9;
    color: #64748b;
  }

  .status-pill.active {
    background: #dcfce7;
    color: #15803d;
  }

  .empty-state {
    text-align: center;
    padding: 32px 16px;
    color: #64748b;
  }

  .empty-state p {
    font-weight: 600;
    margin: 0 0 4px;
    color: #334155;
  }

  .alert {
    padding: 10px 14px;
    border-radius: 8px;
    font-size: 13px;
    margin-bottom: 16px;
  }

  .alert.error {
    background: #fef2f2;
    color: #dc2626;
  }

  .alert.success {
    background: #f0fdf4;
    color: #16a34a;
  }
</style>
