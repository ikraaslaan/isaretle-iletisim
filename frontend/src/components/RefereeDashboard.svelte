<script>
  import { onMount } from 'svelte';
  import {
    getRefereeBatches,
    claimRefereeBatch,
    releaseRefereeBatch,
    getRefereeBatchSubmissions,
    reviewSubmissionByReferee,
    flagUserAsSpam,
    getBlacklistedUsers,
    voteBlacklistUser,
  } from '../services/api.js';

  let activeTab = 'batches'; // 'batches', 'review', 'blacklist'
  let batches = [];
  let blacklistedUsers = [];
  let loadingBatches = false;
  let loadingBlacklist = false;
  let errorMsg = '';
  let successMsg = '';

  // Aktif İnceleme Durumu
  let activeUser = null;
  let activeSubmissions = [];
  let currentSubIndex = 0;
  let reviewNote = '';
  let reviewing = false;
  let previewMedia = null; // { url, mediaType, label }
  let playbackRate = 1.0;
  let reviewVideoEl;

  $: if (reviewVideoEl) {
    reviewVideoEl.playbackRate = playbackRate;
  }

  // Spama Sevk Etme Modalı
  let showSpamModal = false;
  let spamReason = '';
  let spamming = false;

  // Kara Liste Oy Verme Formu
  let voteReason = {};
  let votingUser = null;

  // 1. İnceleme Havuzunu Getir
  async function loadBatches(preserveError = false) {
    loadingBatches = true;
    if (!preserveError) errorMsg = '';
    try {
      batches = await getRefereeBatches();
      const myLocked = batches.find((b) => b.is_locked_to_me);
      if (myLocked && !activeUser) {
        await selectBatchForReview(myLocked.user_id, false);
      }
    } catch (err) {
      if (!preserveError) {
        errorMsg = err.message || 'Kullanıcı havuzu alınamadı.';
      }
    } finally {
      loadingBatches = false;
    }
  }

  // 2. Kara Liste Kullanıcılarını Getir
  async function loadBlacklist() {
    loadingBlacklist = true;
    errorMsg = '';
    try {
      blacklistedUsers = await getBlacklistedUsers();
    } catch (err) {
      errorMsg = err.message || 'Kara liste kayıtları alınamadı.';
    } finally {
      loadingBlacklist = false;
    }
  }

  // 3. Kullanıcı Paketini Seç / Kilitle ve İncelemeye Başla
  async function selectBatchForReview(userId, shouldClaim = true) {
    errorMsg = '';
    successMsg = '';
    try {
      if (shouldClaim) {
        await claimRefereeBatch(userId);
      }
      const data = await getRefereeBatchSubmissions(userId);
      activeUser = data.user;
      activeSubmissions = data.submissions || [];
      currentSubIndex = 0;
      reviewNote = '';
      activeTab = 'review';
    } catch (err) {
      errorMsg = err.message || 'Kullanıcı paketine erişilemedi.';
      await loadBatches(true);
    }
  }

  // 4. Kullanıcı Paketini Havuza Geri Bırak
  async function handleReleaseBatch(userId) {
    if (!confirm('Bu kullanıcının fotoğraflarını havuza geri bırakmak istiyor musunuz?')) return;
    try {
      await releaseRefereeBatch(userId);
      if (activeUser && activeUser.id === userId) {
        activeUser = null;
        activeSubmissions = [];
      }
      successMsg = 'Kullanıcı paketi havuza geri bırakıldı.';
      activeTab = 'batches';
      await loadBatches();
    } catch (err) {
      errorMsg = err.message || 'Paket bırakılırken hata oluştu.';
    }
  }

  // 5. Fotoğraf Değerlendirme (Onay, Red, Alakasız)
  async function handleReview(decision) {
    if (!activeSubmissions || activeSubmissions.length === 0) return;
    const currentSub = activeSubmissions[currentSubIndex];
    if (!currentSub) return;

    reviewing = true;
    errorMsg = '';
    try {
      const resp = await reviewSubmissionByReferee(currentSub.id, decision, reviewNote);
      successMsg = `Karar kaydedildi. Güncel kullanıcı kredi notu: ${resp.new_reputation_score?.toFixed(2)}`;
      
      if (activeUser) {
        activeUser.reputation_score = resp.new_reputation_score;
      }

      activeSubmissions = activeSubmissions.filter((_, idx) => idx !== currentSubIndex);
      reviewNote = '';

      if (currentSubIndex >= activeSubmissions.length) {
        currentSubIndex = Math.max(0, activeSubmissions.length - 1);
      }

      if (activeSubmissions.length === 0) {
        alert('Bu kullanıcının tüm bekleyen fotoğrafları incelendi.');
        activeUser = null;
        activeTab = 'batches';
        await loadBatches();
      }
    } catch (err) {
      errorMsg = err.message || 'Değerlendirme kaydedilemedi.';
    } finally {
      reviewing = false;
    }
  }

  // 6. Kullanıcıyı Spama Sevk Et
  async function handleFlagSpam() {
    if (!activeUser) return;
    if (!spamReason.trim()) {
      alert('Lütfen sevk gerekçesini belirtiniz.');
      return;
    }

    spamming = true;
    errorMsg = '';
    try {
      await flagUserAsSpam(activeUser.id, spamReason.trim());
      alert(`Kullanıcı (${activeUser.full_name}) Kara Liste oylamasına sevk edildi.`);
      showSpamModal = false;
      spamReason = '';
      activeUser = null;
      activeSubmissions = [];
      activeTab = 'blacklist';
      await loadBlacklist();
      await loadBatches();
    } catch (err) {
      errorMsg = err.message || 'Kullanıcı spama sevk edilemedi.';
    } finally {
      spamming = false;
    }
  }

  // 7. Kara Liste Kullanıcısına Oy Ver
  async function handleVoteBlacklist(userId, vote) {
    const reason = voteReason[userId] || '';
    votingUser = userId;
    errorMsg = '';
    try {
      await voteBlacklistUser(userId, vote, reason);
      successMsg = 'Oyunuz kaydedildi.';
      await loadBlacklist();
    } catch (err) {
      errorMsg = err.message || 'Oy işlemi gerçekleştirilemedi.';
    } finally {
      votingUser = null;
    }
  }

  function handleTabChange(tab) {
    activeTab = tab;
    errorMsg = '';
    successMsg = '';
    if (tab === 'batches') loadBatches();
    if (tab === 'blacklist') loadBlacklist();
  }

  onMount(() => {
    loadBatches();
    loadBlacklist();
  });
</script>

<div class="referee-dashboard">
  <!-- Başlık -->
  <div class="panel-header">
    <div class="header-main">
      <div class="header-titles">
        <h2>UZMAN DEĞERLENDİRME VE DOĞRULAMA PANELİ</h2>
        <p class="subtitle">Katılımcı veri paketlerini inceleyin, standartlara uygunluk kararı verin ve kara liste oylamalarını yönetin.</p>
      </div>
    </div>
  </div>

  <!-- Bildirim Mesajları -->
  {#if errorMsg}
    <div class="gov-alert danger">{errorMsg}</div>
  {/if}
  {#if successMsg}
    <div class="gov-alert success">{successMsg}</div>
  {/if}

  <!-- Sekmeler -->
  <div class="nav-tabs">
    <button
      type="button"
      class="tab-btn {activeTab === 'batches' ? 'active' : ''}"
      on:click={() => handleTabChange('batches')}
    >
      İNCELEME HAVUZU
      {#if batches.length > 0}
        <span class="count-pill">{batches.length}</span>
      {/if}
    </button>

    <button
      type="button"
      class="tab-btn {activeTab === 'review' ? 'active' : ''}"
      on:click={() => handleTabChange('review')}
      disabled={!activeUser}
    >
      AKTİF İNCELEME
      {#if activeSubmissions.length > 0}
        <span class="count-pill active-pill">{activeSubmissions.length}</span>
      {/if}
    </button>

    <button
      type="button"
      class="tab-btn {activeTab === 'blacklist' ? 'active' : ''}"
      on:click={() => handleTabChange('blacklist')}
    >
      KARA LİSTE VE OYLAMA
      {#if blacklistedUsers.length > 0}
        <span class="count-pill danger-pill">{blacklistedUsers.length}</span>
      {/if}
    </button>
  </div>

  <!-- SEKME 1: İNCELEME HAVUZU -->
  {#if activeTab === 'batches'}
    <div class="tab-content">
      <div class="info-banner">
        <strong>Atama Prosedürü:</strong> Bir katılımcının tüm gönderileri bütünlük açısından tek bir uzmana zimmetlenir.
        İnceleme başlatıldığında ilgili paket diğer uzmanlara kilitlenir.
      </div>

      {#if loadingBatches}
        <div class="loading-state">İnceleme havuzu sorgulanıyor...</div>
      {:else if batches.length === 0}
        <div class="empty-state">
          <p class="empty-title">Bekleyen İnceleme Paketi Bulunmuyor</p>
          <span class="empty-sub">Katılımcılar yeni veri yüklediğinde paketler bu ekranda listelenecektir.</span>
        </div>
      {:else}
        <div class="batches-grid">
          {#each batches as b (b.user_id)}
            <div class="batch-card {b.is_locked_to_me ? 'mine' : b.assigned_referee_id ? 'locked' : ''}">
              <div class="batch-header">
                <div>
                  <h4 class="user-name">{b.full_name}</h4>
                  <span class="user-email">{b.email}</span>
                </div>
                <div class="reputation-tag">
                  KREDİ NOTU: {b.reputation_score.toFixed(2)}
                </div>
              </div>

              <div class="batch-body">
                <div class="stat-row">
                  <span class="stat-label">Bekleyen Gönderi:</span>
                  <span class="stat-val">{b.pending_submissions_count} Adet</span>
                </div>
                <div class="stat-row">
                  <span class="stat-label">Durum:</span>
                  {#if b.is_locked_to_me}
                    <span class="status-tag mine">SİZE REZERVE</span>
                  {:else if b.assigned_referee_id}
                    <span class="status-tag locked">REZERVE: {b.assigned_referee_name || 'UZMAN'}</span>
                  {:else}
                    <span class="status-tag open">İNCELEMEYE AÇIK</span>
                  {/if}
                </div>
              </div>

              <div class="batch-footer">
                {#if b.is_locked_to_me}
                  <button class="btn-action primary" on:click={() => selectBatchForReview(b.user_id, false)}>
                    İncelemeye Devam Et
                  </button>
                  <button class="btn-action secondary" on:click={() => handleReleaseBatch(b.user_id)}>
                    Havuza İade Et
                  </button>
                {:else if b.assigned_referee_id}
                  <button class="btn-action disabled" disabled>
                    İnceleme Aşamasında
                  </button>
                {:else}
                  <button class="btn-action start" on:click={() => selectBatchForReview(b.user_id, true)}>
                    İncelemeye Başla ({b.pending_submissions_count} Görsel)
                  </button>
                {/if}
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>

  <!-- SEKME 2: FOTOĞRAF İNCELEME EKRANI -->
  {:else if activeTab === 'review'}
    <div class="tab-content">
      {#if !activeUser || activeSubmissions.length === 0}
        <div class="empty-state">
          <p class="empty-title">Aktif İnceleme Paketi Seçilmedi</p>
          <button class="btn-action start" on:click={() => handleTabChange('batches')}>
            Havuzdan Paket Seç
          </button>
        </div>
      {:else}
        <!-- Üst Bilgi Barı -->
        <div class="review-top-bar">
          <div class="user-summary">
            <div>
              <span class="sub-label">KATILIMCI</span>
              <h3 class="user-heading">{activeUser.full_name} <span class="email-muted">({activeUser.email})</span></h3>
            </div>
            <div class="score-badge">
              KREDİ NOTU: <strong>{activeUser.reputation_score.toFixed(2)}</strong>
            </div>
          </div>

          <div class="review-controls-right">
            <span class="progress-badge">Kayıt: {currentSubIndex + 1} / {activeSubmissions.length}</span>
            <button class="btn-release-text" on:click={() => handleReleaseBatch(activeUser.id)}>
              Havuza İade Et
            </button>
          </div>
        </div>

        <!-- Değerlendirme Alanı -->
        {#if activeSubmissions[currentSubIndex]}
          {@const sub = activeSubmissions[currentSubIndex]}
          <div class="review-main-card">
            <!-- Sol: Büyük Fotoğraf veya Video Oynatıcı -->
            <div class="photo-viewer">
              {#if sub.media_type === 'video'}
                <div class="ref-video-box">
                  <video
                    bind:this={reviewVideoEl}
                    src={sub.image_url}
                    controls
                    autoplay
                    loop
                    muted
                    playsinline
                    on:loadedmetadata={() => {
                      if (reviewVideoEl) reviewVideoEl.playbackRate = playbackRate;
                    }}
                    class="review-video"
                  ></video>
                  <div class="ref-video-toolbar">
                    <span class="ref-video-badge">
                      🎥 VİDEO {sub.duration_ms ? `(${(sub.duration_ms / 1000).toFixed(1)} sn)` : ''}
                    </span>
                    <div class="ref-speed-group">
                      <button
                        type="button"
                        class="ref-speed-btn {playbackRate === 0.5 ? 'active' : ''}"
                        on:click={() => (playbackRate = 0.5)}
                      >
                        0.5x Yavaş
                      </button>
                      <button
                        type="button"
                        class="ref-speed-btn {playbackRate === 1.0 ? 'active' : ''}"
                        on:click={() => (playbackRate = 1.0)}
                      >
                        1x Normal
                      </button>
                      <button
                        type="button"
                        class="ref-speed-btn"
                        on:click={() =>
                          (previewMedia = { url: sub.image_url, mediaType: 'video', label: sub.sign_label })}
                      >
                        Tam Ekran
                      </button>
                    </div>
                  </div>
                </div>
              {:else}
                <button
                  type="button"
                  class="photo-btn"
                  on:click={() =>
                    (previewMedia = { url: sub.image_url, mediaType: 'image', label: sub.sign_label })}
                  title="Görseli büyütmek için tıklayınız"
                >
                  <img src={sub.image_url} alt={sub.sign_label} class="review-image" />
                  <span class="zoom-hint">Tam Boyutta Görüntüle</span>
                </button>
              {/if}
            </div>

            <!-- Sağ: Panel Bilgileri ve Karar Butonları -->
            <div class="review-sidebar">
              <div class="sign-title-box">
                <span class="tag-label">İŞARET DİLİ HAREKETİ</span>
                <h1 class="sign-title">{sub.sign_label}</h1>
              </div>

              <!-- Uzman Notu -->
              <div class="note-input-group">
                <label for="review-note">Uzman Açıklaması / İnceleme Notu (İsteğe Bağlı):</label>
                <textarea
                  id="review-note"
                  rows="3"
                  bind:value={reviewNote}
                  placeholder="Red veya alakasız durumlarda açıklayıcı gerekçe yazabilirsiniz..."
                ></textarea>
              </div>

              <!-- Karar Butonları -->
              <div class="decision-section">
                <span class="decision-label">UZMAN DEĞERLENDİRME KARARI</span>
                <div class="decision-buttons">
                  <button
                    type="button"
                    class="btn-decision approve"
                    disabled={reviewing}
                    on:click={() => handleReview('approved')}
                  >
                    <span class="btn-title">ONAYLA</span>
                    <span class="btn-sub">+0.25 Kredi</span>
                  </button>

                  <button
                    type="button"
                    class="btn-decision reject"
                    disabled={reviewing}
                    on:click={() => handleReview('rejected')}
                  >
                    <span class="btn-title">REDDET</span>
                    <span class="btn-sub">Puan Etkisiz</span>
                  </button>

                  <button
                    type="button"
                    class="btn-decision irrelevant"
                    disabled={reviewing}
                    on:click={() => handleReview('irrelevant')}
                  >
                    <span class="btn-title">ALAKASIZ GÖRSEL</span>
                    <span class="btn-sub">-10.00 Kredi</span>
                  </button>
                </div>
              </div>

              <!-- Spama Sevk Etme -->
              <div class="spam-danger-box">
                <button
                  type="button"
                  class="btn-flag-spam"
                  on:click={() => (showSpamModal = true)}
                >
                  Kullanıcıyı Kara Liste Oylamasına Sevk Et
                </button>
              </div>
            </div>
          </div>
        {/if}
      {/if}
    </div>

  <!-- SEKME 3: KARA LİSTE & ORTAK UZMAN OYLAMASI -->
  {:else if activeTab === 'blacklist'}
    <div class="tab-content">
      <div class="info-banner warning">
        <strong>Kurul Oylama Kuralı:</strong> Kredi puanı 0 altına düşen veya uzman tarafından sevk edilen kullanıcılar bu listede yer alır.
        Salt çoğunluk (%50 üzeri) sağlandığında kullanıcının sistem erişimi sonlandırılır.
      </div>

      {#if loadingBlacklist}
        <div class="loading-state">Kara liste kayıtları taranıyor...</div>
      {:else if blacklistedUsers.length === 0}
        <div class="empty-state">
          <p class="empty-title">Aktif Kara Liste Kaydı Bulunmuyor</p>
          <span class="empty-sub">Tüm katılımcıların kredi puanı ve doğrulama geçmişi mevzuat sınırları dahilindedir.</span>
        </div>
      {:else}
        <div class="blacklist-list">
          {#each blacklistedUsers as bl (bl.user_id)}
            <div class="blacklist-card">
              <div class="bl-header">
                <div>
                  <h3 class="bl-user-name">{bl.full_name} <span class="email-muted">({bl.email})</span></h3>
                  <div class="bl-reason-box">
                    <strong>Sevk Gerekçesi:</strong> {bl.blacklisted_reason || 'Kredi notu yetersizliği / Kural ihlali'}
                  </div>
                </div>
                <div class="bl-score-tag">
                  KREDİ NOTU: {bl.reputation_score.toFixed(2)}
                </div>
              </div>

              <!-- Yalnızca Alakasız / Kural İhlali Fotoğrafları -->
              {#if bl.submissions && bl.submissions.length > 0}
                <div class="bl-photos-preview">
                  <span class="preview-title">Alakasız / Kural İhlali Görsel Kayıtları:</span>
                  <div class="preview-thumbs">
                    {#each bl.submissions as s}
                      <button
                        type="button"
                        class="thumb-btn"
                        on:click={() =>
                          (previewMedia = {
                            url: s.image_url,
                            mediaType: s.media_type || 'image',
                            label: s.sign_label,
                          })}
                        title="{s.sign_label} ({s.status})"
                      >
                        <img src={s.media_type === 'video' && s.thumbnail_url ? s.thumbnail_url : s.image_url} alt={s.sign_label} />
                        <span class="thumb-lbl">{s.media_type === 'video' ? '🎥 ' : ''}{s.sign_label}</span>
                      </button>
                    {/each}
                  </div>
                </div>
              {/if}

              <!-- Oylama Durumu -->
              <div class="vote-status-bar-wrap">
                <div class="vote-numbers">
                  <span class="vote-stat ban">İhraç Oyu: {bl.ban_votes_count}</span>
                  <span class="vote-stat forgive">Af Oyu: {bl.forgive_votes_count}</span>
                  <span class="vote-stat total">Jüri: {bl.total_referees_count} Uzman (Erken Kapanma Eşiği: {bl.vote_threshold || Math.floor(bl.total_referees_count / 2) + 1} Oy)</span>
                </div>
                <div class="progress-track">
                  <div
                    class="progress-fill ban"
                    style="width: {(bl.ban_votes_count / (bl.total_referees_count || 1)) * 100}%;"
                  ></div>
                </div>
              </div>

              <!-- Uzman Oy Verme Alanı -->
              <div class="voting-action-box">
                {#if bl.current_user_vote}
                  <div class="my-vote-indicator">
                    <span>Mevcut Tercihiniz:</span>
                    <strong class="vote-text {bl.current_user_vote}">
                      {bl.current_user_vote === 'ban' ? 'SİSTEMDEN İHRAÇ' : 'AFFET VE SIFIRLA'}
                    </strong>
                  </div>
                {/if}

                <div class="vote-inputs">
                  <input
                    type="text"
                    placeholder="Gerekçe açıklaması (isteğe bağlı)..."
                    bind:value={voteReason[bl.user_id]}
                    class="vote-reason-input"
                  />
                  <div class="vote-btn-group">
                    <button
                      type="button"
                      class="btn-vote ban {bl.current_user_vote === 'ban' ? 'selected' : ''}"
                      disabled={votingUser === bl.user_id}
                      on:click={() => handleVoteBlacklist(bl.user_id, 'ban')}
                    >
                      Sistemden İhraç Et
                    </button>
                    <button
                      type="button"
                      class="btn-vote forgive {bl.current_user_vote === 'forgive' ? 'selected' : ''}"
                      disabled={votingUser === bl.user_id}
                      on:click={() => handleVoteBlacklist(bl.user_id, 'forgive')}
                    >
                      Affet (50 Puana Sıfırla)
                    </button>
                  </div>
                </div>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>
  {/if}
</div>

<!-- Modal: Görsel / Video Büyütme -->
{#if previewMedia}
  <div
    class="modal-backdrop"
    role="dialog"
    aria-modal="true"
    tabindex="-1"
    on:click={() => (previewMedia = null)}
    on:keydown={(e) => e.key === 'Escape' && (previewMedia = null)}
  >
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div class="modal-content" on:click|stopPropagation>
      <div class="modal-bar">
        <span>
          {previewMedia.mediaType === 'video' ? 'VİDEO ÖN İZLEME' : 'GÖRSEL ÖN İZLEME'}
          {#if previewMedia.label}
            — {previewMedia.label}
          {/if}
        </span>
        <button class="modal-close" on:click={() => (previewMedia = null)}>KAPAT</button>
      </div>
      {#if previewMedia.mediaType === 'video'}
        <video
          src={previewMedia.url}
          controls
          autoplay
          loop
          muted
          playsinline
          class="modal-video"
        ></video>
      {:else}
        <img src={previewMedia.url} alt="Fotoğraf Detayı" class="modal-img" />
      {/if}
    </div>
  </div>
{/if}

<!-- Modal: Spama Sevk Etme -->
{#if showSpamModal && activeUser}
  <div
    class="modal-backdrop"
    role="dialog"
    aria-modal="true"
    tabindex="-1"
    on:click={() => (showSpamModal = false)}
    on:keydown={(e) => e.key === 'Escape' && (showSpamModal = false)}
  >
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div class="modal-content spam-modal" on:click|stopPropagation>
      <div class="spam-modal-header">
        <h3>KARA LİSTE SEVK İŞLEMİ</h3>
        <p><strong>{activeUser.full_name}</strong> adlı katılımcı doğrudan kurul oylamasına sevk edilecektir.</p>
      </div>

      <div class="spam-modal-body">
        <label for="spam-reason">Sevk Gerekçesi (Zorunlu):</label>
        <textarea
          id="spam-reason"
          rows="3"
          bind:value={spamReason}
          placeholder="Uygunsuz içerik, kasti sahte veri yükleme veya sistem kural ihlali..."
        ></textarea>
      </div>

      <div class="spam-modal-actions">
        <button type="button" class="btn-cancel" on:click={() => (showSpamModal = false)} disabled={spamming}>
          İptal
        </button>
        <button type="button" class="btn-confirm-spam" on:click={handleFlagSpam} disabled={spamming}>
          {spamming ? 'İşleniyor...' : 'Sevk Et ve İhraç Oyu Ver'}
        </button>
      </div>
    </div>
  </div>
{/if}

<style>
  .referee-dashboard {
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

  .header-main {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .header-titles h2 {
    margin: 0 0 4px;
    font-size: 16px;
    font-weight: 700;
    color: #0f172a;
    letter-spacing: 0.04em;
  }

  .subtitle {
    margin: 0;
    font-size: 13px;
    color: #64748b;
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

  .nav-tabs {
    display: flex;
    gap: 8px;
    border-bottom: 2px solid #e2e8f0;
    padding-bottom: 0;
  }

  .tab-btn {
    background: #f8fafc;
    border: 1px solid #e2e8f0;
    border-bottom: none;
    padding: 10px 18px;
    border-radius: 4px 4px 0 0;
    font-size: 13px;
    font-weight: 700;
    color: #475569;
    cursor: pointer;
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: -2px;
  }

  .tab-btn:hover:not(:disabled) {
    background: #f1f5f9;
    color: #0f172a;
  }

  .tab-btn.active {
    background: #ffffff;
    color: #0f172a;
    border-color: #cbd5e1;
    border-bottom: 2px solid #ffffff;
  }

  .tab-btn:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }

  .count-pill {
    background: #e2e8f0;
    color: #334155;
    font-size: 11px;
    font-weight: 700;
    padding: 2px 6px;
    border-radius: 2px;
  }

  .count-pill.active-pill {
    background: #0f172a;
    color: #ffffff;
  }

  .count-pill.danger-pill {
    background: #fee2e2;
    color: #991b1b;
  }

  .tab-content {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }

  .info-banner {
    background: #f8fafc;
    border: 1px solid #cbd5e1;
    border-left: 4px solid #0f172a;
    padding: 12px 16px;
    font-size: 13px;
    color: #334155;
    border-radius: 2px;
  }

  .info-banner.warning {
    border-left-color: #dc2626;
  }

  .loading-state,
  .empty-state {
    background: #ffffff;
    border: 1px solid #e2e8f0;
    border-radius: 4px;
    padding: 36px 20px;
    text-align: center;
  }

  .empty-title {
    margin: 0 0 6px;
    font-size: 15px;
    font-weight: 700;
    color: #1e293b;
  }

  .empty-sub {
    font-size: 13px;
    color: #64748b;
  }

  .batches-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
    gap: 16px;
  }

  .batch-card {
    background: #ffffff;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 16px;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    gap: 12px;
  }

  .batch-card.mine {
    border-color: #0f172a;
    background: #fcfcfd;
  }

  .batch-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 8px;
    padding-bottom: 10px;
    border-bottom: 1px solid #f1f5f9;
  }

  .user-name {
    margin: 0;
    font-size: 14px;
    font-weight: 700;
    color: #0f172a;
  }

  .user-email {
    font-size: 12px;
    color: #64748b;
  }

  .reputation-tag {
    font-size: 11px;
    font-weight: 700;
    background: #f1f5f9;
    color: #0f172a;
    padding: 3px 6px;
    border-radius: 2px;
    border: 1px solid #cbd5e1;
    white-space: nowrap;
  }

  .batch-body {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .stat-row {
    display: flex;
    justify-content: space-between;
    font-size: 12px;
  }

  .stat-label {
    color: #64748b;
  }

  .stat-val {
    font-weight: 700;
    color: #0f172a;
  }

  .status-tag {
    font-size: 11px;
    font-weight: 700;
    padding: 2px 6px;
    border-radius: 2px;
  }

  .status-tag.mine {
    background: #0f172a;
    color: #ffffff;
  }

  .status-tag.locked {
    background: #e2e8f0;
    color: #475569;
  }

  .status-tag.open {
    background: #f1f5f9;
    color: #0f172a;
    border: 1px solid #cbd5e1;
  }

  .batch-footer {
    display: flex;
    gap: 8px;
    margin-top: 4px;
  }

  .btn-action {
    flex: 1;
    padding: 8px 12px;
    font-size: 12px;
    font-weight: 700;
    border-radius: 2px;
    cursor: pointer;
    border: 1px solid transparent;
  }

  .btn-action.primary,
  .btn-action.start {
    background: #0f172a;
    color: #ffffff;
    border-color: #0f172a;
  }

  .btn-action.secondary {
    background: #ffffff;
    color: #334155;
    border-color: #cbd5e1;
  }

  .btn-action.disabled {
    background: #f1f5f9;
    color: #94a3b8;
    border-color: #e2e8f0;
    cursor: not-allowed;
  }

  /* Aktif İnceleme */
  .review-top-bar {
    background: #ffffff;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 14px 18px;
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .user-summary {
    display: flex;
    align-items: center;
    gap: 20px;
  }

  .sub-label {
    display: block;
    font-size: 11px;
    font-weight: 700;
    color: #64748b;
    letter-spacing: 0.05em;
  }

  .user-heading {
    margin: 2px 0 0;
    font-size: 15px;
    font-weight: 700;
    color: #0f172a;
  }

  .email-muted {
    font-size: 12px;
    font-weight: 400;
    color: #64748b;
  }

  .score-badge {
    background: #f8fafc;
    border: 1px solid #cbd5e1;
    padding: 6px 10px;
    border-radius: 2px;
    font-size: 12px;
    color: #0f172a;
  }

  .review-controls-right {
    display: flex;
    align-items: center;
    gap: 12px;
  }

  .progress-badge {
    font-size: 12px;
    font-weight: 700;
    background: #0f172a;
    color: #ffffff;
    padding: 5px 10px;
    border-radius: 2px;
  }

  .btn-release-text {
    background: transparent;
    border: 1px solid #cbd5e1;
    color: #475569;
    font-size: 12px;
    font-weight: 600;
    padding: 5px 10px;
    border-radius: 2px;
    cursor: pointer;
  }

  .btn-release-text:hover {
    background: #f1f5f9;
  }

  .review-main-card {
    display: grid;
    grid-template-columns: 1.2fr 1fr;
    gap: 16px;
    background: #ffffff;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 16px;
  }

  @media (max-width: 900px) {
    .review-main-card {
      grid-template-columns: 1fr;
    }
  }

  .photo-viewer {
    background: #000000;
    border-radius: 2px;
    display: flex;
    align-items: center;
    justify-content: center;
    min-height: 440px;
    position: relative;
  }

  .photo-btn {
    background: transparent;
    border: none;
    padding: 0;
    width: 100%;
    height: 100%;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    cursor: pointer;
  }

  .review-image {
    max-width: 100%;
    max-height: 480px;
    object-fit: contain;
  }

  .zoom-hint {
    position: absolute;
    bottom: 10px;
    background: rgba(15, 23, 42, 0.85);
    color: #ffffff;
    font-size: 11px;
    font-weight: 600;
    padding: 4px 8px;
    border-radius: 2px;
  }

  .review-sidebar {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }

  .sign-title-box {
    border-bottom: 1px solid #e2e8f0;
    padding-bottom: 12px;
  }

  .tag-label {
    font-size: 11px;
    font-weight: 700;
    color: #64748b;
    letter-spacing: 0.05em;
  }

  .sign-title {
    margin: 4px 0 0;
    font-size: 26px;
    font-weight: 800;
    color: #0f172a;
  }

  .note-input-group label {
    display: block;
    font-size: 12px;
    font-weight: 600;
    color: #334155;
    margin-bottom: 6px;
  }

  .note-input-group textarea {
    width: 100%;
    border: 1px solid #cbd5e1;
    border-radius: 2px;
    padding: 8px 10px;
    font-size: 13px;
    box-sizing: border-box;
    font-family: inherit;
    resize: vertical;
  }

  .note-input-group textarea:focus {
    outline: none;
    border-color: #0f172a;
  }

  .decision-section {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .decision-label {
    font-size: 11px;
    font-weight: 700;
    color: #64748b;
    letter-spacing: 0.05em;
  }

  .decision-buttons {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 8px;
  }

  .btn-decision {
    padding: 12px 8px;
    border-radius: 2px;
    border: 1px solid #cbd5e1;
    background: #f8fafc;
    cursor: pointer;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 4px;
    transition: background 0.1s;
  }

  .btn-decision:hover:not(:disabled) {
    background: #f1f5f9;
  }

  .btn-decision.approve {
    border-color: #166534;
    background: #f0fdf4;
    color: #166534;
  }

  .btn-decision.approve:hover:not(:disabled) {
    background: #dcfce7;
  }

  .btn-decision.reject {
    border-color: #64748b;
    background: #f8fafc;
    color: #334155;
  }

  .btn-decision.reject:hover:not(:disabled) {
    background: #e2e8f0;
  }

  .btn-decision.irrelevant {
    border-color: #991b1b;
    background: #fef2f2;
    color: #991b1b;
  }

  .btn-decision.irrelevant:hover:not(:disabled) {
    background: #fee2e2;
  }

  .btn-decision:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .btn-title {
    font-size: 12px;
    font-weight: 700;
  }

  .btn-sub {
    font-size: 10px;
    opacity: 0.85;
  }

  .spam-danger-box {
    margin-top: auto;
    padding-top: 12px;
    border-top: 1px solid #f1f5f9;
  }

  .btn-flag-spam {
    width: 100%;
    padding: 9px;
    background: transparent;
    border: 1px solid #dc2626;
    color: #dc2626;
    font-size: 12px;
    font-weight: 700;
    border-radius: 2px;
    cursor: pointer;
  }

  .btn-flag-spam:hover {
    background: #fef2f2;
  }

  /* Kara Liste Ekranı */
  .blacklist-list {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }

  .blacklist-card {
    background: #ffffff;
    border: 1px solid #cbd5e1;
    border-radius: 4px;
    padding: 16px;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .bl-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
  }

  .bl-user-name {
    margin: 0 0 4px;
    font-size: 15px;
    font-weight: 700;
    color: #0f172a;
  }

  .bl-reason-box {
    font-size: 13px;
    color: #475569;
  }

  .bl-score-tag {
    font-size: 12px;
    font-weight: 700;
    background: #fee2e2;
    color: #991b1b;
    border: 1px solid #fecaca;
    padding: 4px 8px;
    border-radius: 2px;
    white-space: nowrap;
  }

  .bl-photos-preview {
    border-top: 1px solid #f1f5f9;
    padding-top: 10px;
  }

  .preview-title {
    display: block;
    font-size: 11px;
    font-weight: 700;
    color: #64748b;
    margin-bottom: 8px;
    letter-spacing: 0.04em;
  }

  .preview-thumbs {
    display: flex;
    gap: 8px;
    overflow-x: auto;
  }

  .thumb-btn {
    border: 1px solid #cbd5e1;
    background: #f8fafc;
    padding: 4px;
    border-radius: 2px;
    cursor: pointer;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 4px;
  }

  .thumb-btn img {
    width: 64px;
    height: 64px;
    object-fit: cover;
    border-radius: 2px;
  }

  .thumb-lbl {
    font-size: 10px;
    color: #334155;
    font-weight: 600;
    max-width: 64px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .vote-status-bar-wrap {
    background: #f8fafc;
    border: 1px solid #e2e8f0;
    padding: 10px 12px;
    border-radius: 2px;
  }

  .vote-numbers {
    display: flex;
    justify-content: space-between;
    font-size: 12px;
    font-weight: 600;
    margin-bottom: 6px;
    gap: 12px;
    flex-wrap: wrap;
  }

  .vote-stat.ban {
    color: #991b1b;
  }

  .vote-stat.forgive {
    color: #166534;
  }

  .vote-stat.total {
    color: #475569;
  }

  .progress-track {
    height: 6px;
    background: #e2e8f0;
    border-radius: 3px;
    overflow: hidden;
  }

  .progress-fill.ban {
    height: 100%;
    background: #991b1b;
  }

  .voting-action-box {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .my-vote-indicator {
    font-size: 12px;
    color: #334155;
  }

  .vote-text.ban {
    color: #991b1b;
    font-weight: 700;
  }

  .vote-text.forgive {
    color: #166534;
    font-weight: 700;
  }

  .vote-inputs {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
  }

  .vote-reason-input {
    flex: 1;
    min-width: 220px;
    border: 1px solid #cbd5e1;
    border-radius: 2px;
    padding: 8px 10px;
    font-size: 13px;
  }

  .vote-btn-group {
    display: flex;
    gap: 8px;
  }

  .btn-vote {
    padding: 8px 14px;
    font-size: 12px;
    font-weight: 700;
    border-radius: 2px;
    cursor: pointer;
    border: 1px solid transparent;
  }

  .btn-vote.ban {
    background: #ffffff;
    border-color: #dc2626;
    color: #dc2626;
  }

  .btn-vote.ban:hover {
    background: #fef2f2;
  }

  .btn-vote.ban.selected {
    background: #dc2626;
    color: #ffffff;
  }

  .btn-vote.forgive {
    background: #ffffff;
    border-color: #16a34a;
    color: #16a34a;
  }

  .btn-vote.forgive:hover {
    background: #f0fdf4;
  }

  .btn-vote.forgive.selected {
    background: #16a34a;
    color: #ffffff;
  }

  /* Modallar */
  .modal-backdrop {
    position: fixed;
    top: 0;
    left: 0;
    right: 0;
    bottom: 0;
    background: rgba(15, 23, 42, 0.7);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 1000;
    padding: 20px;
  }

  .modal-content {
    background: #ffffff;
    border-radius: 4px;
    border: 1px solid #cbd5e1;
    max-width: 900px;
    max-height: 90vh;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }

  .modal-bar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 10px 14px;
    background: #0f172a;
    color: #ffffff;
    font-size: 12px;
    font-weight: 700;
    letter-spacing: 0.05em;
  }

  .modal-close {
    background: transparent;
    border: 1px solid #475569;
    color: #ffffff;
    padding: 4px 8px;
    font-size: 11px;
    font-weight: 700;
    border-radius: 2px;
    cursor: pointer;
  }

  .modal-img {
    max-width: 100%;
    max-height: calc(90vh - 60px);
    object-fit: contain;
    background: #000000;
  }

  .spam-modal {
    max-width: 480px;
    padding: 20px;
  }

  .spam-modal-header h3 {
    margin: 0 0 6px;
    font-size: 16px;
    font-weight: 700;
    color: #0f172a;
  }

  .spam-modal-header p {
    margin: 0 0 14px;
    font-size: 13px;
    color: #64748b;
  }

  .spam-modal-body label {
    display: block;
    font-size: 12px;
    font-weight: 600;
    color: #334155;
    margin-bottom: 6px;
  }

  .spam-modal-body textarea {
    width: 100%;
    border: 1px solid #cbd5e1;
    border-radius: 2px;
    padding: 8px 10px;
    font-size: 13px;
    box-sizing: border-box;
    font-family: inherit;
    resize: vertical;
  }

  .spam-modal-actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 16px;
  }

  .btn-cancel {
    padding: 8px 14px;
    background: #ffffff;
    border: 1px solid #cbd5e1;
    color: #334155;
    font-size: 12px;
    font-weight: 600;
    border-radius: 2px;
    cursor: pointer;
  }

  .btn-confirm-spam {
    padding: 8px 14px;
    background: #991b1b;
    border: 1px solid #991b1b;
    color: #ffffff;
    font-size: 12px;
    font-weight: 700;
    border-radius: 2px;
    cursor: pointer;
  }

  .ref-video-box {
    width: 100%;
    display: flex;
    flex-direction: column;
    background: #0f172a;
    border-radius: 6px;
    overflow: hidden;
  }

  .review-video {
    width: 100%;
    max-height: 460px;
    background: #0f172a;
    display: block;
  }

  .ref-video-toolbar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 8px;
    padding: 10px 12px;
    background: #1e293b;
    color: #f8fafc;
  }

  .ref-video-badge {
    font-size: 12px;
    font-weight: 700;
    color: #93c5fd;
  }

  .ref-speed-group {
    display: flex;
    gap: 6px;
  }

  .ref-speed-btn {
    border: 1px solid #475569;
    background: #0f172a;
    color: #e2e8f0;
    padding: 4px 10px;
    border-radius: 4px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }

  .ref-speed-btn.active {
    background: #2563eb;
    border-color: #3b82f6;
    color: #ffffff;
  }

  .modal-video {
    max-width: 100%;
    max-height: 75vh;
    background: #0f172a;
    display: block;
  }
</style>
