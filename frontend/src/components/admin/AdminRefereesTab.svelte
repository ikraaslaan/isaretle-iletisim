<script>
  import { onMount } from 'svelte';
  import {
    createReferee,
    listReferees,
    updateRefereeStatus,
    forceUnlockBatch,
    forceUnlockOverdueBatches,
  } from '../../services/api.js';

  let fullName = '';
  let email = '';
  let password = '';
  let referees = [];
  let loadingList = false;
  let loadingCreate = false;
  let error = '';
  let successMsg = '';

  export async function fetchReferees() {
    loadingList = true;
    error = '';
    try {
      referees = (await listReferees()) || [];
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
      successMsg = `Uzman "${newRef.full_name}" başarıyla tanımlandı.`;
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

  async function handleToggleReferee(ref) {
    if (ref.is_active && !confirm(`"${ref.full_name}" uzmanının yetkisini dondurmak ve üzerindeki zimmetleri boşa çıkarmak istiyor musunuz?`)) {
      return;
    }
    error = '';
    successMsg = '';
    try {
      await updateRefereeStatus(ref.id, !ref.is_active);
      successMsg = `"${ref.full_name}" yetki durumu ${!ref.is_active ? 'AKTİF' : 'ASKIYA ALINDI'} olarak güncellendi.`;
      await fetchReferees();
    } catch (err) {
      error = err.message;
    }
  }

  async function handleForceUnlock(contributorId, contributorName) {
    error = '';
    successMsg = '';
    try {
      await forceUnlockBatch(contributorId);
      successMsg = `"${contributorName}" paketinin zimmet kilidi çözüldü ve genel havuza aktarıldı.`;
      await fetchReferees();
    } catch (err) {
      error = err.message;
    }
  }

  async function handleUnlockOverdueAll() {
    if (!confirm('Süresi dolmuş tüm uzman zimmet kilitlerini topluca çözmek istiyor musunuz?')) {
      return;
    }
    error = '';
    successMsg = '';
    try {
      const res = await forceUnlockOverdueBatches();
      successMsg = res.message || 'Gecikmiş paket kilitleri çözüldü.';
      await fetchReferees();
    } catch (err) {
      error = err.message;
    }
  }

  onMount(() => {
    fetchReferees();
  });
</script>

<div class="referees-tab">
  <div class="header-card">
    <div>
      <h3>UZMAN YÖNETİMİ, SAPMA (BIAS) ANALİZİ & ZİMMET KİLİT KONTROLÜ</h3>
      <p>
        Yeni uzman tanımlama, yetki dondurma, onay/ret/spam dağılımı üzerinden sapma (bias) denetimi ve 72 saati aşan veya takılı kalan paket zimmetlerini zorla çözme (Force Unlock) ekranı.
      </p>
    </div>
    <button class="btn-secondary" on:click={handleUnlockOverdueAll}>
      🔓 72 SAATİ AŞAN ZİMMETLERİ ÇÖZ
    </button>
  </div>

  {#if error}
    <div class="alert danger">{error}</div>
  {/if}
  {#if successMsg}
    <div class="alert success">{successMsg}</div>
  {/if}

  <div class="grid">
    <!-- Yeni Uzman Formu -->
    <div class="card form-card">
      <h4 class="card-title">YENİ UZMAN TANIMLAMA</h4>
      <form on:submit|preventDefault={handleCreateReferee}>
        <div class="form-group">
          <label for="ref-name">Ad Soyad</label>
          <input id="ref-name" type="text" placeholder="Örn: Dr. Ayşe Kaya" bind:value={fullName} required />
        </div>

        <div class="form-group">
          <label for="ref-email">Kurumsal E-Posta</label>
          <input id="ref-email" type="email" placeholder="uzman@isaretle.org" bind:value={email} required />
        </div>

        <div class="form-group">
          <label for="ref-pass">Geçici Erişim Parolası</label>
          <input id="ref-pass" type="password" placeholder="En az 6 karakter" minlength="6" bind:value={password} required />
        </div>

        <button type="submit" class="btn-primary" disabled={loadingCreate}>
          {loadingCreate ? 'KAYDEDİLİYOR...' : 'UZMANI TANIMLA'}
        </button>
      </form>
    </div>

    <!-- Uzman Performans ve Bias Tablosu -->
    <div class="card list-card">
      <div class="list-head">
        <h4 class="card-title">YETKİLİ UZMANLAR VE PERFORMANS DENETİMİ ({referees.length})</h4>
        <button class="btn-small" on:click={fetchReferees} disabled={loadingList}>
          {loadingList ? '...' : 'YENİLE'}
        </button>
      </div>

      {#if loadingList}
        <div class="empty-state">Uzman performans ve bias verileri hesaplanıyor...</div>
      {:else if referees.length === 0}
        <div class="empty-state">Sistemde kayıtlı uzman bulunmuyor.</div>
      {:else}
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>UZMAN BİLGİSİ</th>
                <th>İNCELEME & ORANLAR</th>
                <th>SAPMA (BIAS) ANALİZİ</th>
                <th>AKTİF ZİMMETLER (KİLİT ÇÖZME)</th>
                <th>YETKİ & İŞLEM</th>
              </tr>
            </thead>
            <tbody>
              {#each referees as ref (ref.id)}
                <tr class:inactive-row={!ref.is_active}>
                  <td>
                    <div class="ref-name">{ref.full_name}</div>
                    <code>{ref.email}</code>
                  </td>

                  <td>
                    <div class="stats-line">
                      <b>{ref.total_reviewed || 0}</b> İnceleme
                    </div>
                    <div class="rate-bars">
                      <span class="pill ok">Onay: %{ref.approval_rate || 0} ({ref.approved_count || 0})</span>
                      <span class="pill warn">Ret: %{ref.rejection_rate || 0} ({ref.rejected_count || 0})</span>
                      <span class="pill bad">Spam: %{ref.irrelevant_rate || 0} ({ref.irrelevant_count || 0})</span>
                    </div>
                  </td>

                  <td>
                    <span class="bias-badge {ref.bias_status || 'normal'}">
                      {ref.bias_label || 'Dengeli / Normal'}
                    </span>
                  </td>

                  <td>
                    {#if !ref.locked_batches || ref.locked_batches.length === 0}
                      <span class="no-lock">Zimmetli paket yok</span>
                    {:else}
                      <div class="locked-list">
                        {#each ref.locked_batches as lb}
                          <div class="locked-item {lb.is_overdue ? 'overdue' : ''}">
                            <div>
                              <b>{lb.contributor_name}</b> ({lb.pending_count} görsel)
                              <small>{lb.locked_hours} saattir kilitli {lb.is_overdue ? '⚠️ >72s' : ''}</small>
                            </div>
                            <button
                              class="unlock-btn"
                              on:click={() => handleForceUnlock(lb.contributor_id, lb.contributor_name)}
                            >
                              Kilidi Çöz
                            </button>
                          </div>
                        {/each}
                      </div>
                    {/if}
                  </td>

                  <td>
                    <div class="status-actions">
                      <span class="state-pill {ref.is_active ? 'active' : 'frozen'}">
                        {ref.is_active ? 'AKTİF' : 'DONDURULDU'}
                      </span>
                      <button
                        class="toggle-btn {ref.is_active ? 'freeze' : 'unfreeze'}"
                        on:click={() => handleToggleReferee(ref)}
                      >
                        {ref.is_active ? 'Yetki Dondur' : 'Aktifleştir'}
                      </button>
                    </div>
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
  .referees-tab {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .header-card {
    background: #ffffff;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 16px 20px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 12px;
  }

  .header-card h3 {
    margin: 0 0 4px;
    font-size: 15px;
    font-weight: 700;
    color: #0f172a;
  }

  .header-card p {
    margin: 0;
    font-size: 12.5px;
    color: #475569;
  }

  .grid {
    display: grid;
    grid-template-columns: 310px 1fr;
    gap: 16px;
    align-items: start;
  }

  @media (max-width: 980px) {
    .grid {
      grid-template-columns: 1fr;
    }
  }

  .card {
    background: #ffffff;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 18px;
  }

  .card-title {
    margin: 0 0 14px;
    font-size: 13px;
    font-weight: 700;
    color: #0f172a;
  }

  .form-group {
    display: flex;
    flex-direction: column;
    gap: 5px;
    margin-bottom: 12px;
  }

  label {
    font-size: 11px;
    font-weight: 700;
    color: #334155;
    text-transform: uppercase;
  }

  input {
    padding: 8px 10px;
    border: 1px solid #cbd5e1;
    border-radius: 3px;
    font-size: 13px;
  }

  .btn-primary {
    width: 100%;
    padding: 10px;
    background: #0f172a;
    color: #ffffff;
    border: none;
    border-radius: 3px;
    font-size: 12px;
    font-weight: 700;
    cursor: pointer;
  }

  .btn-secondary {
    padding: 8px 14px;
    background: #f8fafc;
    border: 1px solid #94a3b8;
    color: #0f172a;
    border-radius: 3px;
    font-size: 11.5px;
    font-weight: 700;
    cursor: pointer;
  }

  .list-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 12px;
    padding-bottom: 10px;
    border-bottom: 1px solid #f1f5f9;
  }

  .list-head .card-title {
    margin: 0;
  }

  .btn-small {
    padding: 5px 10px;
    font-size: 11px;
    font-weight: 700;
    border: 1px solid #cbd5e1;
    background: #f8fafc;
    border-radius: 3px;
    cursor: pointer;
  }

  .table-wrap {
    overflow-x: auto;
  }

  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 12.5px;
    text-align: left;
  }

  th {
    padding: 9px 10px;
    background: #f8fafc;
    color: #475569;
    font-size: 11px;
    font-weight: 700;
    border-bottom: 1px solid #cbd5e1;
  }

  td {
    padding: 10px;
    border-bottom: 1px solid #e2e8f0;
    vertical-align: middle;
  }

  tr.inactive-row {
    background: #f8fafc;
    opacity: 0.78;
  }

  .ref-name {
    font-weight: 700;
    color: #0f172a;
    margin-bottom: 2px;
  }

  code {
    background: #f1f5f9;
    padding: 2px 5px;
    border-radius: 2px;
    font-size: 11.5px;
  }

  .stats-line {
    margin-bottom: 4px;
    font-size: 12px;
  }

  .rate-bars {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
  }

  .pill {
    font-size: 10.5px;
    font-weight: 700;
    padding: 2px 6px;
    border-radius: 3px;
  }

  .pill.ok {
    background: #dcfce7;
    color: #166534;
  }

  .pill.warn {
    background: #fef3c7;
    color: #92400e;
  }

  .pill.bad {
    background: #fee2e2;
    color: #991b1b;
  }

  .bias-badge {
    display: inline-block;
    padding: 4px 8px;
    border-radius: 3px;
    font-size: 11px;
    font-weight: 700;
  }

  .bias-badge.normal {
    background: #dcfce7;
    color: #166534;
  }

  .bias-badge.insufficient_data {
    background: #f1f5f9;
    color: #64748b;
  }

  .bias-badge.high_approval {
    background: #dbeafe;
    color: #1e40af;
  }

  .bias-badge.high_rejection {
    background: #ffedd5;
    color: #9a3412;
  }

  .bias-badge.high_spam {
    background: #fee2e2;
    color: #991b1b;
  }

  .no-lock {
    color: #94a3b8;
    font-size: 11.5px;
  }

  .locked-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .locked-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    background: #f8fafc;
    border: 1px solid #cbd5e1;
    padding: 5px 8px;
    border-radius: 3px;
    font-size: 11.5px;
  }

  .locked-item.overdue {
    background: #fef2f2;
    border-color: #fca5a5;
  }

  .locked-item small {
    display: block;
    color: #64748b;
    font-size: 10.5px;
  }

  .unlock-btn {
    padding: 4px 8px;
    background: #0f172a;
    color: #ffffff;
    border: none;
    border-radius: 2px;
    font-size: 10.5px;
    font-weight: 700;
    cursor: pointer;
    white-space: nowrap;
  }

  .status-actions {
    display: flex;
    flex-direction: column;
    gap: 6px;
    align-items: flex-start;
  }

  .state-pill {
    font-size: 10.5px;
    font-weight: 700;
    padding: 2px 6px;
    border-radius: 3px;
  }

  .state-pill.active {
    background: #dcfce7;
    color: #166534;
  }

  .state-pill.frozen {
    background: #fee2e2;
    color: #991b1b;
  }

  .toggle-btn {
    padding: 5px 9px;
    font-size: 11px;
    font-weight: 700;
    border-radius: 3px;
    cursor: pointer;
    border: 1px solid #cbd5e1;
    background: #ffffff;
  }

  .toggle-btn.freeze {
    color: #991b1b;
    border-color: #fecaca;
  }

  .toggle-btn.unfreeze {
    color: #166534;
    border-color: #86efac;
  }

  .empty-state {
    text-align: center;
    padding: 28px;
    color: #64748b;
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
