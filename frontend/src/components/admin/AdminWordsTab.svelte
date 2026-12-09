<script>
  import { onMount, onDestroy } from 'svelte';
  import { getAdminWords, updateAdminWordSetting } from '../../services/api.js';

  const ALPHABET = ['TÜMÜ', 'A', 'B', 'C', 'D', 'E', 'F', 'G', 'H', 'I', 'J', 'K', 'L', 'M', 'N', 'O', 'P', 'R', 'S', 'T', 'U', 'V', 'Y', 'Z'];

  let filterMode = 'all'; // 'all', 'urgent', 'active_data', 'disabled'
  let searchQuery = '';
  let activeLetter = 'TÜMÜ';
  let items = [];
  let total = 0;
  let loading = false;
  let savingLabel = '';
  let error = '';
  let successMsg = '';
  let debounceTimer = null;
  let loadSeq = 0;

  export async function loadWords() {
    const reqId = ++loadSeq;
    loading = true;
    error = '';
    try {
      const res = await getAdminWords(
        filterMode,
        searchQuery,
        activeLetter === 'TÜMÜ' ? '' : activeLetter,
        120
      );
      if (reqId !== loadSeq) return;
      items = res.items || [];
      total = res.total || items.length;
    } catch (err) {
      if (reqId === loadSeq) {
        error = err.message;
      }
    } finally {
      if (reqId === loadSeq) {
        loading = false;
      }
    }
  }

  function handleSearchInput(e) {
    searchQuery = e.target.value;
    if (debounceTimer) clearTimeout(debounceTimer);
    debounceTimer = setTimeout(() => {
      loadWords();
    }, 180);
  }

  function setFilter(mode) {
    filterMode = mode;
    loadWords();
  }

  function setLetter(letter) {
    activeLetter = letter;
    loadWords();
  }

  async function saveWordSetting(item, changes = {}) {
    savingLabel = item.sign_label;
    error = '';
    successMsg = '';
    const rawQuota = changes.target_quota !== undefined ? Number(changes.target_quota) : Number(item.target_quota || 1000);
    if (!Number.isFinite(rawQuota) || rawQuota < 1 || rawQuota > 100000) {
      error = 'Hedef kota 1 ile 100.000 arasında geçerli bir sayı olmalıdır.';
      savingLabel = '';
      await loadWords();
      return;
    }
    const updatedQuota = Math.round(rawQuota);
    const updatedDisabled = changes.is_disabled !== undefined ? Boolean(changes.is_disabled) : Boolean(item.is_disabled);
    const updatedUrgent = changes.is_urgent !== undefined ? Boolean(changes.is_urgent) : Boolean(item.is_urgent);

    try {
      const saved = await updateAdminWordSetting(item.sign_label, updatedQuota, updatedDisabled, updatedUrgent);
      items = items.map((w) => (w.sign_label === item.sign_label ? { ...w, ...saved } : w));
      successMsg = `"${item.sign_label}" etiketi güncellendi.`;
    } catch (err) {
      error = err.message;
      await loadWords();
    } finally {
      savingLabel = '';
    }
  }

  onMount(() => {
    loadWords();
  });

  onDestroy(() => {
    if (debounceTimer) clearTimeout(debounceTimer);
  });
</script>

<div class="words-tab">
  <div class="header-card">
    <div>
      <h3>KELİME & GÖREV YÖNETİMİ (TİD ETİKET HAVUZU)</h3>
      <p>
        Varsayılan <b>1000</b> kotasıyla tanımlanan TİD etiketlerini yönetin. Kotası dolan veya manuel pasife alınan kelimeler katılımcı ekranında otomatik olarak seçilemez (disabled) hale gelir; <b>Acil Görev</b> işaretlenen kelimeler katılımcılara öncelikli önerilir.
      </p>
    </div>
  </div>

  {#if error}
    <div class="alert danger">{error}</div>
  {/if}
  {#if successMsg}
    <div class="alert success">{successMsg}</div>
  {/if}

  <!-- Filtre ve Arama Çubuğu -->
  <div class="controls-card">
    <div class="filter-pills">
      <button class:active={filterMode === 'all'} on:click={() => setFilter('all')}>
        TÜM SÖZLÜK & GÖREVLER
      </button>
      <button class:active={filterMode === 'urgent'} on:click={() => setFilter('urgent')}>
        🔥 ACİL VERİ BEKLEYENLER
      </button>
      <button class:active={filterMode === 'active_data'} on:click={() => setFilter('active_data')}>
        📊 VERİ TOPLANAN ETİKETLER
      </button>
      <button class:active={filterMode === 'disabled'} on:click={() => setFilter('disabled')}>
        ⛔ PASİF / KOTASI DOLANLAR
      </button>
    </div>

    <div class="search-row">
      <input
        type="text"
        placeholder="TİD sözlüğü içinde kelime ara (ör: ANNE, OKUL, DOKTOR)..."
        value={searchQuery}
        on:input={handleSearchInput}
      />
      <span class="count-info">{total.toLocaleString('tr-TR')} kayıt</span>
    </div>

    <div class="alphabet-bar">
      {#each ALPHABET as letter}
        <button
          class="letter-btn {activeLetter === letter ? 'active' : ''}"
          on:click={() => setLetter(letter)}
        >
          {letter}
        </button>
      {/each}
    </div>
  </div>

  <!-- Kelime Tablosu -->
  <div class="table-card">
    {#if loading}
      <div class="empty-state">Kelime ve kota verileri yükleniyor...</div>
    {:else if items.length === 0}
      <div class="empty-state">Seçilen kriterlere uygun kelime etiketi bulunamadı.</div>
    {:else}
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>TİD ETİKETİ</th>
              <th>İLERLEME & ONAY DURUMU</th>
              <th>HEDEF KOTA</th>
              <th>KATILIMCI ERİŞİM DURUMU</th>
              <th>ÖNCELİK / GÖREV</th>
              <th>İŞLEMLER</th>
            </tr>
          </thead>
          <tbody>
            {#each items as item (item.sign_label)}
              <tr class:row-disabled={item.is_disabled || item.is_quota_full} class:row-urgent={item.is_urgent && !item.is_disabled}>
                <td>
                  <strong class="label-text">{item.sign_label}</strong>
                </td>
                <td class="progress-cell">
                  <div class="prog-meta">
                    <span><b>{item.approved_count}</b> / {item.target_quota} Onaylı ({item.progress_pct}%)</span>
                    <small>{item.pending_count} Bekleyen · {item.rejected_count} Ret</small>
                  </div>
                  <div class="bar-bg">
                    <div
                      class="bar-fill {item.is_quota_full ? 'full' : item.is_urgent ? 'urgent' : ''}"
                      style="width: {Math.min(100, item.progress_pct)}%"
                    ></div>
                  </div>
                </td>
                <td>
                  <div class="quota-input-wrap">
                    <input
                      type="number"
                      min="1"
                      max="100000"
                      bind:value={item.target_quota}
                      on:change={() => saveWordSetting(item, { target_quota: item.target_quota })}
                    />
                  </div>
                </td>
                <td>
                  {#if item.is_quota_full}
                    <span class="status-badge quota-full">KOTASI DOLDU (SEÇİLEMEZ)</span>
                  {:else if item.is_disabled}
                    <span class="status-badge passive">MANUEL PASİF (SEÇİLEMEZ)</span>
                  {:else}
                    <span class="status-badge active">AKTİF (SEÇİLEBİLİR)</span>
                  {/if}
                </td>
                <td>
                  {#if item.is_urgent}
                    <span class="status-badge urgent">🔥 ACİL VERİ BEKLİYOR</span>
                  {:else}
                    <span class="status-badge normal">STANDART</span>
                  {/if}
                </td>
                <td>
                  <div class="action-btns">
                    <button
                      class="btn-action {item.is_urgent ? 'urgent-on' : ''}"
                      disabled={savingLabel === item.sign_label}
                      on:click={() => saveWordSetting(item, { is_urgent: !item.is_urgent })}
                    >
                      {item.is_urgent ? 'Aciliyet Kaldır' : '🔥 Acil Görev Yap'}
                    </button>
                    <button
                      class="btn-action {item.is_disabled ? 'enable' : 'disable'}"
                      disabled={savingLabel === item.sign_label}
                      on:click={() => saveWordSetting(item, { is_disabled: !item.is_disabled })}
                    >
                      {item.is_disabled ? 'Aktife Al' : 'Pasife Al'}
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

<style>
  .words-tab {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .header-card,
  .controls-card,
  .table-card {
    background: #ffffff;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 16px 20px;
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

  .controls-card {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .filter-pills {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  .filter-pills button {
    padding: 7px 12px;
    font-size: 11.5px;
    font-weight: 700;
    border: 1px solid #cbd5e1;
    background: #f8fafc;
    color: #334155;
    border-radius: 3px;
    cursor: pointer;
  }

  .filter-pills button.active {
    background: #0f172a;
    color: #ffffff;
    border-color: #0f172a;
  }

  .search-row {
    display: flex;
    align-items: center;
    gap: 12px;
  }

  .search-row input {
    flex: 1;
    padding: 9px 12px;
    border: 1px solid #cbd5e1;
    border-radius: 3px;
    font-size: 13px;
  }

  .count-info {
    font-size: 12px;
    font-weight: 700;
    color: #64748b;
    white-space: nowrap;
  }

  .alphabet-bar {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
  }

  .letter-btn {
    padding: 4px 8px;
    font-size: 11px;
    font-weight: 700;
    border: 1px solid #cbd5e1;
    background: #ffffff;
    color: #334155;
    border-radius: 3px;
    cursor: pointer;
  }

  .letter-btn.active {
    background: #0f172a;
    color: #ffffff;
    border-color: #0f172a;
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
    padding: 10px;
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

  tr.row-disabled {
    background: #f8fafc;
    opacity: 0.85;
  }

  tr.row-urgent {
    background: #fffbeb;
  }

  .label-text {
    font-size: 13px;
    color: #0f172a;
  }

  .progress-cell {
    min-width: 220px;
  }

  .prog-meta {
    display: flex;
    justify-content: space-between;
    font-size: 11.5px;
    margin-bottom: 4px;
  }

  .prog-meta small {
    color: #64748b;
  }

  .bar-bg {
    width: 100%;
    height: 7px;
    background: #e2e8f0;
    border-radius: 4px;
    overflow: hidden;
  }

  .bar-fill {
    height: 100%;
    background: #0f172a;
  }

  .bar-fill.urgent {
    background: #ea580c;
  }

  .bar-fill.full {
    background: #16a34a;
  }

  .quota-input-wrap input {
    width: 84px;
    padding: 5px 8px;
    border: 1px solid #cbd5e1;
    border-radius: 3px;
    font-size: 12px;
    font-weight: 700;
  }

  .status-badge {
    display: inline-block;
    padding: 3px 7px;
    border-radius: 3px;
    font-size: 10.5px;
    font-weight: 700;
  }

  .status-badge.active {
    background: #dcfce7;
    color: #166534;
  }

  .status-badge.passive,
  .status-badge.quota-full {
    background: #fee2e2;
    color: #991b1b;
  }

  .status-badge.urgent {
    background: #ffedd5;
    color: #c2410c;
  }

  .status-badge.normal {
    background: #f1f5f9;
    color: #64748b;
  }

  .action-btns {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }

  .btn-action {
    padding: 5px 9px;
    font-size: 11px;
    font-weight: 700;
    border: 1px solid #cbd5e1;
    background: #ffffff;
    color: #0f172a;
    border-radius: 3px;
    cursor: pointer;
  }

  .btn-action.urgent-on {
    background: #ffedd5;
    border-color: #fdba74;
    color: #9a3412;
  }

  .btn-action.disable {
    color: #991b1b;
    border-color: #fecaca;
  }

  .btn-action.enable {
    background: #dcfce7;
    border-color: #86efac;
    color: #166534;
  }

  .empty-state {
    text-align: center;
    padding: 28px;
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
