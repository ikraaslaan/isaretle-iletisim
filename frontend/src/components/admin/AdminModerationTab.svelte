<script>
  import { onMount, onDestroy } from 'svelte';
  import {
    getAdminUsers,
    moderateUserByAdmin,
    updateAdminSystemSettings,
  } from '../../services/api.js';

  let filter = 'all'; // 'all', 'in_review', 'banned', 'low_score'
  let search = '';
  let users = [];
  let settings = {
    default_sign_quota: 1000,
    jury_size: 3,
    vote_threshold: 2,
    lock_timeout_hours: 72,
  };
  let loading = false;
  let savingSettings = false;
  let error = '';
  let successMsg = '';
  let debounceTimer = null;
  let loadSeq = 0;

  export async function loadUsers() {
    const reqId = ++loadSeq;
    loading = true;
    error = '';
    try {
      const res = await getAdminUsers(filter, search);
      if (reqId !== loadSeq) return;
      users = res.users || [];
      if (res.settings) {
        settings = { ...settings, ...res.settings };
      }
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

  function handleSearch(e) {
    search = e.target.value;
    if (debounceTimer) clearTimeout(debounceTimer);
    debounceTimer = setTimeout(() => {
      loadUsers();
    }, 200);
  }

  function changeFilter(newFilter) {
    filter = newFilter;
    loadUsers();
  }

  async function handleSaveSettings() {
    error = '';
    successMsg = '';
    savingSettings = true;
    try {
      const updated = await updateAdminSystemSettings(
        settings.default_sign_quota,
        settings.jury_size,
        settings.vote_threshold,
        settings.lock_timeout_hours
      );
      settings = { ...settings, ...updated };
      successMsg = `Jüri Motoru (${settings.jury_size} Uzman / ${settings.vote_threshold} Oy Erken Kapanma) ve sistem ayarları güncellendi.`;
    } catch (err) {
      error = err.message;
    } finally {
      savingSettings = false;
    }
  }

  async function handleOverrule(user, action) {
    if (action === 'ban' && !confirm(`"${user.full_name}" kullanıcısını kalıcı olarak engellemek (banlamak) istiyor musunuz?`)) {
      return;
    }
    error = '';
    successMsg = '';
    let reason = '';
    if (action === 'ban') {
      reason = 'Yönetici doğrudan müdahalesi (Admin Overrule) ile kalıcı engellendi';
    } else if (action === 'in_review') {
      reason = 'Yönetici tarafından jüri incelemesine sevk edildi';
    }

    try {
      await moderateUserByAdmin(user.id, action, reason);
      const actionMap = {
        forgive: 'affedildi ve puanı 50.00 olarak sıfırlandı',
        ban: 'kalıcı olarak engellendi (banlandı)',
        reset_score: 'kredi puanı 50.00 olarak sıfırlandı',
        in_review: 'jüri oylamasına sevk edildi',
      };
      successMsg = `"${user.full_name}" ${actionMap[action] || 'güncellendi'}.`;
      await loadUsers();
    } catch (err) {
      error = err.message;
    }
  }

  onMount(() => {
    loadUsers();
  });

  onDestroy(() => {
    if (debounceTimer) clearTimeout(debounceTimer);
  });
</script>

<div class="moderation-tab">
  <!-- Dinamik Jüri Motoru Ayar Kartı -->
  <div class="jury-card">
    <div class="jury-info">
      <h3>⚖️ ESNEK JÜRİ MOTORU (N-UZMANLI KONSENSÜS & ERKEN KAPANMA)</h3>
      <p>
        Puanı 0'ın altına düşen veya spama atılan kullanıcılar için jüri büyüklüğünü ve erken kapanma oy eşiğini belirleyin. Çoğunluk eşiği sağlandığı anda oylama otomatik kapanır ve diğer uzmanların iş yükü kesilir.
      </p>
    </div>

    <form class="jury-form" on:submit|preventDefault={handleSaveSettings}>
      <div class="field">
        <label for="j-size">Jüri Uzman Sayısı (N)</label>
        <input id="j-size" type="number" min="1" max="50" bind:value={settings.jury_size} />
      </div>
      <div class="field">
        <label for="j-thresh">Erken Kapanma Oy Eşiği</label>
        <input id="j-thresh" type="number" min="1" max={settings.jury_size} bind:value={settings.vote_threshold} />
      </div>
      <div class="field">
        <label for="j-quota">Varsayılan Kelime Kotası</label>
        <input id="j-quota" type="number" min="10" max="100000" bind:value={settings.default_sign_quota} />
      </div>
      <div class="field">
        <label for="j-lock">Zimmet Kilit Süresi (Saat)</label>
        <input id="j-lock" type="number" min="1" max="720" bind:value={settings.lock_timeout_hours} />
      </div>
      <button type="submit" class="btn-save" disabled={savingSettings}>
        {savingSettings ? 'KAYDEDİLİYOR...' : 'MOTOR AYARLARINI KAYDET'}
      </button>
    </form>
  </div>

  {#if error}
    <div class="alert danger">{error}</div>
  {/if}
  {#if successMsg}
    <div class="alert success">{successMsg}</div>
  {/if}

  <!-- Filtre ve Arama -->
  <div class="filter-card">
    <div class="pills">
      <button class:active={filter === 'all'} on:click={() => changeFilter('all')}>
        TÜM KATILIMCILAR
      </button>
      <button class:active={filter === 'in_review'} on:click={() => changeFilter('in_review')}>
        ⚖️ JÜRİ OYLAMASINDAKİLER
      </button>
      <button class:active={filter === 'banned'} on:click={() => changeFilter('banned')}>
        🚫 KALICI BANLILAR
      </button>
      <button class:active={filter === 'low_score'} on:click={() => changeFilter('low_score')}>
        ⚠️ DÜŞÜK KREDİ PUANLILAR (&lt;20p)
      </button>
    </div>

    <input
      type="text"
      class="search-input"
      placeholder="Katılımcı adı veya e-posta ara..."
      value={search}
      on:input={handleSearch}
    />
  </div>

  <!-- Kullanıcı ve Moderasyon Listesi -->
  <div class="list-card">
    {#if loading}
      <div class="empty-state">Katılımcı ve moderasyon kayıtları yükleniyor...</div>
    {:else if users.length === 0}
      <div class="empty-state">Seçilen filtreye uygun katılımcı bulunamadı.</div>
    {:else}
      <div class="user-list">
        {#each users as u (u.id)}
          <div class="user-item {u.blacklist_status}">
            <div class="user-main">
              <div class="user-identity">
                <div class="name-line">
                  <strong>{u.full_name}</strong>
                  <code>{u.email}</code>
                  {#if u.blacklist_status === 'in_review'}
                    <span class="badge review">JÜRİ İNCELEMESİNDE</span>
                  {:else if u.blacklist_status === 'banned' || !u.is_active}
                    <span class="badge banned">KALICI ENGELLİ (BANLI)</span>
                  {:else}
                    <span class="badge active">AKTİF KATILIMCI</span>
                  {/if}
                </div>

                {#if u.blacklisted_reason}
                  <div class="reason-box">
                    <b> Moderasyon Gerekçesi:</b> {u.blacklisted_reason}
                  </div>
                {/if}
              </div>

              <div class="score-box">
                <span class="lbl">KREDİ PUANI</span>
                <strong class={u.reputation_score < 0 ? 'neg' : u.reputation_score < 20 ? 'low' : 'ok'}>
                  {Number(u.reputation_score).toFixed(2)} Puan
                </strong>
              </div>

              <div class="counts-box">
                <span class="c-pill ok">Onay: {u.approved_count}</span>
                <span class="c-pill">Bekleyen: {u.pending_count}</span>
                <span class="c-pill warn">Normal Ret: {u.rejected_count}</span>
                <span class="c-pill bad">Alakasız (-10p): {u.irrelevant_count}</span>
              </div>

              <div class="jury-box">
                <span class="lbl">JÜRİ KONSENSÜS DURUMU (EŞİK: {settings.vote_threshold} / {settings.jury_size})</span>
                <div class="vote-pills">
                  <span class="v-ban">🚫 Ban Oyu: {u.ban_votes_count} / {settings.vote_threshold}</span>
                  <span class="v-forgive">✅ Af Oyu: {u.forgive_votes_count} / {settings.vote_threshold}</span>
                </div>
              </div>
            </div>

            <!-- Kural İhlali Örnek Görselleri -->
            {#if u.sample_submissions && u.sample_submissions.length > 0}
              <div class="samples-row">
                <span class="samples-label">Alakasız / Kural İhlali Görsel Kayıtları:</span>
                <div class="thumbs">
                  {#each u.sample_submissions as sub}
                    <a href={sub.image_url} target="_blank" rel="noreferrer" class="thumb-item">
                      {#if sub.media_type === 'video'}
                        {#if sub.thumbnail_url}
                          <img src={sub.thumbnail_url} alt={sub.sign_label} />
                        {:else}
                          <div class="thumb-video-fallback">🎥</div>
                        {/if}
                        <span>🎥 {sub.sign_label}</span>
                      {:else}
                        <img src={sub.image_url} alt={sub.sign_label} />
                        <span>{sub.sign_label}</span>
                      {/if}
                    </a>
                  {/each}
                </div>
              </div>
            {/if}

            <!-- Admin Overrule (Doğrudan Müdahale) Butonları -->
            <div class="overrule-bar">
              <span class="overrule-title">YÖNETİCİ DOĞRUDAN MÜDAHALE (ADMIN OVERRULE):</span>
              <div class="overrule-btns">
                {#if u.blacklist_status !== 'none' || !u.is_active}
                  <button class="btn-forgive" on:click={() => handleOverrule(u, 'forgive')}>
                    ✅ Banı/İncelemeyi Kaldır & Affet (50 Puan)
                  </button>
                {/if}
                <button class="btn-reset" on:click={() => handleOverrule(u, 'reset_score')}>
                  🔄 Puanı 50'ye Sıfırla
                </button>
                {#if u.blacklist_status === 'none'}
                  <button class="btn-review" on:click={() => handleOverrule(u, 'in_review')}>
                    ⚖️ Jüri Oylamasına Sevk Et
                  </button>
                {/if}
                {#if u.blacklist_status !== 'banned'}
                  <button class="btn-ban" on:click={() => handleOverrule(u, 'ban')}>
                    🚫 Kalıcı Engelle (Banla)
                  </button>
                {/if}
              </div>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</div>

<style>
  .moderation-tab {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .jury-card,
  .filter-card,
  .list-card {
    background: #ffffff;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 16px 20px;
  }

  .jury-card {
    display: flex;
    flex-direction: column;
    gap: 14px;
    background: #f8fafc;
  }

  .jury-info h3 {
    margin: 0 0 4px;
    font-size: 14px;
    font-weight: 700;
    color: #0f172a;
  }

  .jury-info p {
    margin: 0;
    font-size: 12.5px;
    color: #475569;
  }

  .jury-form {
    display: flex;
    flex-wrap: wrap;
    gap: 12px;
    align-items: flex-end;
  }

  .field {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .field label {
    font-size: 11px;
    font-weight: 700;
    color: #334155;
  }

  .field input {
    width: 140px;
    padding: 7px 10px;
    border: 1px solid #cbd5e1;
    border-radius: 3px;
    font-size: 13px;
    font-weight: 700;
    background: #ffffff;
  }

  .btn-save {
    padding: 8px 16px;
    background: #0f172a;
    color: #ffffff;
    border: none;
    border-radius: 3px;
    font-size: 12px;
    font-weight: 700;
    cursor: pointer;
    height: 35px;
  }

  .filter-card {
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 10px;
  }

  .pills {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .pills button {
    padding: 7px 12px;
    font-size: 11.5px;
    font-weight: 700;
    border: 1px solid #cbd5e1;
    background: #f8fafc;
    color: #334155;
    border-radius: 3px;
    cursor: pointer;
  }

  .pills button.active {
    background: #0f172a;
    color: #ffffff;
    border-color: #0f172a;
  }

  .search-input {
    min-width: 260px;
    padding: 8px 12px;
    border: 1px solid #cbd5e1;
    border-radius: 3px;
    font-size: 13px;
  }

  .user-list {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .user-item {
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 14px 16px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    background: #ffffff;
  }

  .user-item.in_review {
    border-left: 4px solid #d97706;
    background: #fffbeb;
  }

  .user-item.banned {
    border-left: 4px solid #dc2626;
    background: #fef2f2;
  }

  .user-main {
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 14px;
  }

  .name-line {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }

  code {
    background: #f1f5f9;
    padding: 2px 6px;
    border-radius: 2px;
    font-size: 11.5px;
  }

  .badge {
    font-size: 10.5px;
    font-weight: 700;
    padding: 2px 7px;
    border-radius: 3px;
  }

  .badge.active {
    background: #dcfce7;
    color: #166534;
  }

  .badge.review {
    background: #fef3c7;
    color: #92400e;
  }

  .badge.banned {
    background: #fee2e2;
    color: #991b1b;
  }

  .reason-box {
    margin-top: 6px;
    font-size: 12px;
    color: #7f1d1d;
  }

  .score-box,
  .jury-box {
    display: flex;
    flex-direction: column;
    gap: 3px;
  }

  .lbl {
    font-size: 10px;
    font-weight: 700;
    color: #64748b;
  }

  .score-box strong {
    font-size: 15px;
  }

  .score-box strong.ok {
    color: #15803d;
  }

  .score-box strong.low {
    color: #b45309;
  }

  .score-box strong.neg {
    color: #b91c1c;
  }

  .counts-box {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }

  .c-pill {
    font-size: 11px;
    font-weight: 700;
    padding: 3px 8px;
    border-radius: 3px;
    background: #f1f5f9;
    color: #334155;
  }

  .c-pill.ok {
    background: #dcfce7;
    color: #166534;
  }

  .c-pill.warn {
    background: #fef3c7;
    color: #92400e;
  }

  .c-pill.bad {
    background: #fee2e2;
    color: #991b1b;
  }

  .vote-pills {
    display: flex;
    gap: 8px;
    font-size: 11.5px;
    font-weight: 700;
  }

  .v-ban {
    color: #991b1b;
  }

  .v-forgive {
    color: #166534;
  }

  .samples-row {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding-top: 8px;
    border-top: 1px dashed #cbd5e1;
  }

  .samples-label {
    font-size: 11px;
    font-weight: 700;
    color: #475569;
  }

  .thumbs {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
  }

  .thumb-item {
    display: flex;
    flex-direction: column;
    align-items: center;
    border: 1px solid #cbd5e1;
    border-radius: 3px;
    padding: 3px;
    background: #ffffff;
    text-decoration: none;
    color: #0f172a;
    font-size: 10px;
    font-weight: 700;
  }

  .thumb-item img {
    width: 68px;
    height: 52px;
    object-fit: cover;
    border-radius: 2px;
  }

  .overrule-bar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 10px;
    padding-top: 10px;
    border-top: 1px solid #e2e8f0;
  }

  .overrule-title {
    font-size: 11px;
    font-weight: 700;
    color: #475569;
  }

  .overrule-btns {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .overrule-btns button {
    padding: 6px 10px;
    font-size: 11px;
    font-weight: 700;
    border-radius: 3px;
    cursor: pointer;
    border: 1px solid transparent;
  }

  .btn-forgive {
    background: #dcfce7;
    color: #166534;
    border-color: #86efac;
  }

  .btn-reset {
    background: #f1f5f9;
    color: #0f172a;
    border-color: #cbd5e1;
  }

  .btn-review {
    background: #fef3c7;
    color: #92400e;
    border-color: #fde68a;
  }

  .btn-ban {
    background: #991b1b;
    color: #ffffff;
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
  .thumb-video-fallback {
    width: 100%;
    height: 58px;
    background: #0f172a;
    color: #ffffff;
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 18px;
  }
</style>
