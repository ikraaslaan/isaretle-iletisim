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
      successMsg = `Hakem "${newRef.full_name}" başarıyla oluşturuldu.`;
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
      <div>
        <h3>HAKEM YÖNETİM PANELİ</h3>
        <p class="desc">Sistem yöneticisi tarafından yeni hakem hesabı oluşturma ve yetkili hakem listesi yönetimi.</p>
      </div>
    </div>
  </div>

  {#if error}
    <div class="gov-alert danger">{error}</div>
  {/if}

  {#if successMsg}
    <div class="gov-alert success">{successMsg}</div>
  {/if}

  <div class="grid">
    <!-- Hakem Ekleme Formu -->
    <div class="card form-card">
      <h4 class="card-title">YENİ HAKEM TANIMLAMA</h4>
      <form on:submit|preventDefault={handleCreateReferee}>
        <div class="form-group">
          <label for="ref-name">Ad Soyad</label>
          <input
            id="ref-name"
            type="text"
            placeholder="Ad ve soyad giriniz"
            bind:value={fullName}
            required
          />
        </div>

        <div class="form-group">
          <label for="ref-email">Kurumsal E-Posta</label>
          <input
            id="ref-email"
            type="email"
            placeholder="ornek@isaretle.gov.tr"
            bind:value={email}
            required
          />
        </div>

        <div class="form-group">
          <label for="ref-password">Geçici Erişim Parolası</label>
          <input
            id="ref-password"
            type="password"
            placeholder="En az 6 karakter"
            bind:value={password}
            minlength="6"
            required
          />
        </div>

        <button type="submit" class="create-btn" disabled={loadingCreate}>
          {loadingCreate ? 'KAYDEDİLİYOR...' : 'HAKEMİ KAYDET'}
        </button>
      </form>
    </div>

    <!-- Mevcut Hakemler Listesi -->
    <div class="card list-card">
      <div class="list-header">
        <h4 class="card-title">YETKİLİ HAKEM LİSTESİ ({referees.length})</h4>
        <button class="small-btn" on:click={fetchReferees} disabled={loadingList}>
          {loadingList ? '...' : 'YENİLE'}
        </button>
      </div>

      {#if loadingList}
        <div class="empty-state">Hakem listesi sorgulanıyor...</div>
      {:else if referees.length === 0}
        <div class="empty-state">
          <p>Kayıtlı hakem personeli bulunmuyor.</p>
          <span>Sol paneldeki form aracılığıyla sisteme yeni hakem tanımlayabilirsiniz.</span>
        </div>
      {:else}
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>AD SOYAD</th>
                <th>E-POSTA</th>
                <th>YETKİ</th>
                <th>DURUM</th>
              </tr>
            </thead>
            <tbody>
              {#each referees as ref (ref.id)}
                <tr>
                  <td><strong>{ref.full_name}</strong></td>
                  <td><code>{ref.email}</code></td>
                  <td><span class="role-badge">HAKEM</span></td>
                  <td>
                    <span class="status-pill {ref.is_active ? 'active' : ''}">
                      {ref.is_active ? 'AKTİF' : 'PASİF'}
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
    width: 100%;
    display: flex;
    flex-direction: column;
    gap: 16px;
  }

  .panel-header {
    background: #ffffff;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 16px 20px;
  }

  .title-wrap h3 {
    margin: 0 0 4px;
    font-size: 16px;
    font-weight: 700;
    color: #0f172a;
    letter-spacing: 0.04em;
  }

  .desc {
    margin: 0;
    font-size: 13px;
    color: #64748b;
  }

  .grid {
    display: grid;
    grid-template-columns: 1fr 1.5fr;
    gap: 16px;
  }

  @media (max-width: 850px) {
    .grid {
      grid-template-columns: 1fr;
    }
  }

  .card {
    background: #ffffff;
    padding: 20px;
    border-radius: 4px;
    border: 1px solid #cbd5e1;
  }

  .card-title {
    margin: 0 0 16px;
    font-size: 13px;
    font-weight: 700;
    color: #0f172a;
    letter-spacing: 0.05em;
  }

  .form-group {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-bottom: 14px;
  }

  label {
    font-size: 12px;
    font-weight: 700;
    color: #334155;
    text-transform: uppercase;
    letter-spacing: 0.03em;
  }

  input {
    padding: 9px 12px;
    border-radius: 2px;
    border: 1px solid #cbd5e1;
    font-size: 13px;
    color: #0f172a;
    outline: none;
    background: #ffffff;
  }

  input:focus {
    border-color: #0f172a;
  }

  .create-btn {
    width: 100%;
    padding: 10px;
    background: #0f172a;
    color: #ffffff;
    border: 1px solid #0f172a;
    border-radius: 2px;
    font-weight: 700;
    font-size: 12px;
    letter-spacing: 0.05em;
    cursor: pointer;
    margin-top: 6px;
  }

  .create-btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .list-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 14px;
    border-bottom: 1px solid #f1f5f9;
    padding-bottom: 10px;
  }

  .list-header .card-title {
    margin: 0;
  }

  .small-btn {
    background: #f8fafc;
    border: 1px solid #cbd5e1;
    padding: 5px 10px;
    border-radius: 2px;
    font-size: 11px;
    font-weight: 700;
    color: #334155;
    cursor: pointer;
  }

  .small-btn:hover {
    background: #f1f5f9;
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
    padding: 9px 10px;
    background: #f8fafc;
    color: #475569;
    font-weight: 700;
    font-size: 11px;
    letter-spacing: 0.04em;
    border-bottom: 1px solid #cbd5e1;
  }

  td {
    padding: 10px;
    border-bottom: 1px solid #e2e8f0;
    color: #1e293b;
    font-size: 13px;
  }

  code {
    background: #f1f5f9;
    padding: 2px 6px;
    border-radius: 2px;
    font-size: 12px;
    color: #0f172a;
  }

  .role-badge {
    background: #f1f5f9;
    color: #0f172a;
    padding: 2px 6px;
    border-radius: 2px;
    border: 1px solid #cbd5e1;
    font-size: 11px;
    font-weight: 700;
  }

  .status-pill {
    font-size: 11px;
    font-weight: 700;
    padding: 2px 6px;
    border-radius: 2px;
    background: #f1f5f9;
    color: #64748b;
  }

  .status-pill.active {
    background: #dcfce7;
    color: #166534;
  }

  .empty-state {
    text-align: center;
    padding: 32px 16px;
    color: #64748b;
    font-size: 13px;
  }

  .empty-state p {
    font-weight: 700;
    margin: 0 0 4px;
    color: #0f172a;
  }

  .gov-alert {
    padding: 10px 14px;
    border-radius: 4px;
    font-size: 13px;
    font-weight: 500;
    border: 1px solid transparent;
  }

  .gov-alert.danger {
    background: #fef2f2;
    border-color: #fecaca;
    color: #991b1b;
  }

  .gov-alert.success {
    background: #f0fdf4;
    border-color: #bbf7d0;
    color: #166534;
  }
</style>
