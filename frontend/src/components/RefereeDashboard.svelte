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
  let previewImage = null;

  // Spama Sevk Etme Modalı
  let showSpamModal = false;
  let spamReason = '';
  let spamming = false;

  // Kara Liste Oy Verme Formu
  let voteReason = {};
  let votingUser = null;

  // 1. İnceleme Havuzunu Getir
  async function loadBatches() {
    loadingBatches = true;
    errorMsg = '';
    try {
      batches = await getRefereeBatches();
      // Eğer halihazırda bize kilitli bir kullanıcı varsa otomatik aktif incelemeye alabiliriz
      const myLocked = batches.find((b) => b.is_locked_to_me);
      if (myLocked && !activeUser) {
        await selectBatchForReview(myLocked.user_id, false);
      }
    } catch (err) {
      errorMsg = err.message || 'Kullanıcı havuzu alınamadı.';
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
      errorMsg = err.message || 'Kara liste kullanıcıları alınamadı.';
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
      await loadBatches();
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
      successMsg = `Karar kaydedildi! Kullanıcının yeni kredi puanı: ${resp.new_reputation_score?.toFixed(2)}`;
      
      // Kullanıcı puanını güncelle
      if (activeUser) {
        activeUser.reputation_score = resp.new_reputation_score;
      }

      // İncelenen fotoğrafı listeden çıkar
      activeSubmissions = activeSubmissions.filter((_, idx) => idx !== currentSubIndex);
      reviewNote = '';

      if (currentSubIndex >= activeSubmissions.length) {
        currentSubIndex = Math.max(0, activeSubmissions.length - 1);
      }

      // Kullanıcının tüm fotoğrafları bittiyse tebrik et ve havuza dön
      if (activeSubmissions.length === 0) {
        alert('Tebrikler! Bu kullanıcının tüm bekleyen fotoğraflarını incelediniz.');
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
      alert('Lütfen spama sevk etme gerekçesini yazınız.');
      return;
    }

    spamming = true;
    errorMsg = '';
    try {
      await flagUserAsSpam(activeUser.id, spamReason.trim());
      alert(`Kullanıcı (${activeUser.full_name}) başarıyla Kara Liste oylamasına sevk edildi!`);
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
      successMsg = 'Oyunuz başarıyla kaydedildi!';
      await loadBlacklist();
    } catch (err) {
      errorMsg = err.message || 'Oy kullanılırken hata oluştu.';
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
  });
</script>

<div class="referee-dashboard">
  <!-- Başlık ve Sekmeler -->
  <div class="panel-header">
    <div class="header-left">
      <div class="badge-icon">⚖️</div>
      <div>
        <h2>Hakem Değerlendirme Paneli</h2>
        <p class="subtitle">İşaret dili fotoğraflarını inceleyin, kredi puanını yönetin ve kara liste oylamalarına katılın.</p>
      </div>
    </div>
  </div>

  <!-- Bildirim Mesajları -->
  {#if errorMsg}
    <div class="alert error">⚠️ {errorMsg}</div>
  {/if}
  {#if successMsg}
    <div class="alert success">✅ {successMsg}</div>
  {/if}

  <!-- Sekme Butonları -->
  <div class="nav-tabs">
    <button
      type="button"
      class="tab-btn {activeTab === 'batches' ? 'active' : ''}"
      on:click={() => handleTabChange('batches')}
    >
      📥 İnceleme Havuzu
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
      🔍 Aktif İnceleme
      {#if activeSubmissions.length > 0}
        <span class="count-pill active-pill">{activeSubmissions.length}</span>
      {/if}
    </button>

    <button
      type="button"
      class="tab-btn {activeTab === 'blacklist' ? 'active' : ''}"
      on:click={() => handleTabChange('blacklist')}
    >
      🚨 Kara Liste & Oylama
      {#if blacklistedUsers.length > 0}
        <span class="count-pill danger-pill">{blacklistedUsers.length}</span>
      {/if}
    </button>
  </div>

  <!-- SEKME 1: İNCELEME HAVUZU (KULLANICI PAKETLERİ) -->
  {#if activeTab === 'batches'}
    <div class="tab-content">
      <div class="info-card">
        <span class="info-icon">💡</span>
        <div class="info-text">
          <strong>Kullanıcı Paketi Kuralı:</strong> Bir kullanıcının yüklediği tüm fotoğraflar paylaştırılmadan <strong>tek bir hakeme</strong> atanır. 
          <em>"İncelemeye Başla"</em> dediğinizde o kullanıcının tüm bekleyen fotoğrafları size rezerve edilir ve diğer hakemler göremez.
        </div>
      </div>

      {#if loadingBatches}
        <div class="loading-state">Kullanıcı havuzu taranıyor...</div>
      {:else if batches.length === 0}
        <div class="empty-state">
          <span class="empty-icon">🎉</span>
          <p>İncelenmeyi bekleyen kullanıcı fotoğrafı bulunmuyor.</p>
          <span class="empty-sub">Katılımcılar yeni işaret fotoğrafları yükledikçe burada listelenecektir.</span>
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
                <div class="reputation-tag {b.reputation_score >= 50 ? 'good' : b.reputation_score > 0 ? 'medium' : 'danger'}">
                  ★ {b.reputation_score.toFixed(2)} Puan
                </div>
              </div>

              <div class="batch-body">
                <div class="stat-row">
                  <span class="stat-label">Bekleyen Fotoğraf:</span>
                  <span class="stat-val highlight">{b.pending_submissions_count} Adet</span>
                </div>
                <div class="stat-row">
                  <span class="stat-label">Kilit Durumu:</span>
                  {#if b.is_locked_to_me}
                    <span class="status-tag mine">🔒 Size Kilitli</span>
                  {:else if b.assigned_referee_id}
                    <span class="status-tag locked">🔒 {b.assigned_referee_name || 'Başka Hakem'}</span>
                  {:else}
                    <span class="status-tag open">🟢 İncelemeye Açık</span>
                  {/if}
                </div>
              </div>

              <div class="batch-footer">
                {#if b.is_locked_to_me}
                  <button class="btn-action primary" on:click={() => selectBatchForReview(b.user_id, false)}>
                    ▶️ İncelemeye Devam Et
                  </button>
                  <button class="btn-action release" on:click={() => handleReleaseBatch(b.user_id)}>
                    🔓 Havuza Bırak
                  </button>
                {:else if b.assigned_referee_id}
                  <button class="btn-action disabled" disabled>
                    İncelemede
                  </button>
                {:else}
                  <button class="btn-action start" on:click={() => selectBatchForReview(b.user_id, true)}>
                    🚀 İncelemeye Başla ({b.pending_submissions_count} Fotoğraf)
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
          <p>Şu anda incelenen bir kullanıcı paketi yok.</p>
          <button class="btn-action primary" on:click={() => handleTabChange('batches')}>
            Havuzdan Kullanıcı Seç
          </button>
        </div>
      {:else}
        <!-- Aktif Kullanıcı Özeti ve İlerleme -->
        <div class="review-top-bar">
          <div class="user-summary">
            <div>
              <span class="sub-label">İncelenen Katılımcı:</span>
              <h3>{activeUser.full_name} <span class="email-muted">({activeUser.email})</span></h3>
            </div>
            <div class="score-badge {activeUser.reputation_score >= 50 ? 'good' : 'warning'}">
              Kredi Notu: <strong>{activeUser.reputation_score.toFixed(2)}</strong>
            </div>
          </div>

          <div class="review-controls-right">
            <span class="progress-badge">Fotoğraf {currentSubIndex + 1} / {activeSubmissions.length}</span>
            <button class="btn-release-text" on:click={() => handleReleaseBatch(activeUser.id)}>
              🔓 Havuza Bırak
            </button>
          </div>
        </div>

        <!-- Fotoğraf ve Değerlendirme Alanı -->
        {#if activeSubmissions[currentSubIndex]}
          {@const sub = activeSubmissions[currentSubIndex]}
          <div class="review-main-card">
            <!-- Sol: Büyük Fotoğraf -->
            <div class="photo-viewer">
              <button
                type="button"
                class="photo-btn"
                on:click={() => (previewImage = sub.image_url)}
                title="Büyütmek için tıklayın"
              >
                <img src={sub.image_url} alt={sub.sign_label} class="review-image" />
                <span class="zoom-hint">🔍 Fotoğrafı Büyüt</span>
              </button>
            </div>

            <!-- Sağ: Bilgiler, AI Tespiti ve Karar Butonları -->
            <div class="review-sidebar">
              <div class="sign-title-box">
                <span class="tag-label">İşaret Dili Hareketi:</span>
                <h1 class="sign-title">{sub.sign_label}</h1>
              </div>

              <!-- Yerel Vision LLM Tespiti -->
              {#if sub.ai_validation_result}
                <div class="ai-insight-box">
                  <div class="ai-box-header">
                    <span>🤖 Yapay Zeka (Ollama) Ön İncelemesi</span>
                    <span class="ai-pill {sub.ai_validation_result.confidence >= 70 ? 'pass' : 'warn'}">
                      %{sub.ai_validation_result.confidence} Kalite
                    </span>
                  </div>
                  <p class="ai-reason">{sub.ai_validation_result.reasoning || 'Ön analiz mevcut.'}</p>
                  {#if sub.ai_validation_result.issues && sub.ai_validation_result.issues !== 'yok'}
                    <div class="ai-issues">
                      <strong>Tespit Edilen Kusurlar:</strong> {sub.ai_validation_result.issues}
                    </div>
                  {/if}
                </div>
              {/if}

              <!-- Hakem Notu Girişi -->
              <div class="note-input-group">
                <label for="review-note">Hakem Notu / Açıklama (İsteğe bağlı):</label>
                <textarea
                  id="review-note"
                  rows="2"
                  bind:value={reviewNote}
                  placeholder="Red veya alakasız durumlarda kullanıcıya gerekçe belirtebilirsiniz..."
                ></textarea>
              </div>

              <!-- Karar Butonları -->
              <div class="decision-section">
                <span class="decision-label">Hakem Kararı:</span>
                <div class="decision-buttons">
                  <button
                    type="button"
                    class="btn-decision approve"
                    disabled={reviewing}
                    on:click={() => handleReview('approved')}
                  >
                    <span class="icon">✅</span>
                    <span class="btn-text">
                      <strong>Onayla</strong>
                      <small>+0.25 Kredi</small>
                    </span>
                  </button>

                  <button
                    type="button"
                    class="btn-decision reject"
                    disabled={reviewing}
                    on:click={() => handleReview('rejected')}
                  >
                    <span class="icon">❌</span>
                    <span class="btn-text">
                      <strong>Reddet</strong>
                      <small>0 Puan (Etkisiz)</small>
                    </span>
                  </button>

                  <button
                    type="button"
                    class="btn-decision irrelevant"
                    disabled={reviewing}
                    on:click={() => handleReview('irrelevant')}
                  >
                    <span class="icon">🚫</span>
                    <span class="btn-text">
                      <strong>Alakasız Görsel</strong>
                      <small>-10.00 Puan</small>
                    </span>
                  </button>
                </div>
              </div>

              <!-- Tehlikeli Alan: Spama Sevk Etme -->
              <div class="spam-danger-box">
                <button
                  type="button"
                  class="btn-flag-spam"
                  on:click={() => (showSpamModal = true)}
                >
                  🚨 Kullanıcıyı Spama Gönder (Kara Liste Oylaması)
                </button>
              </div>
            </div>
          </div>
        {/if}
      {/if}
    </div>

  <!-- SEKME 3: KARA LİSTE & ORTAK HAKEM OYLAMASI -->
  {:else if activeTab === 'blacklist'}
    <div class="tab-content">
      <div class="info-card warning">
        <span class="info-icon">⚖️</span>
        <div class="info-text">
          <strong>Ortak Hakem Oylaması:</strong> Kredi puanı 0'ın altına düşen veya bir hakem tarafından spama sevk edilen kullanıcılar burada listelenir.
          Hakemlerin çoğunluğu (%50+) "Sistemden At" dediğinde kullanıcı sistemden kalıcı olarak banlanır.
        </div>
      </div>

      {#if loadingBlacklist}
        <div class="loading-state">Kara liste kayıtları yükleniyor...</div>
      {:else if blacklistedUsers.length === 0}
        <div class="empty-state">
          <span class="empty-icon">🛡️</span>
          <p>Oylaması devam eden kara liste kullanıcısı bulunmuyor.</p>
          <span class="empty-sub">Tüm katılımcıların kredi notu sağlıklı ve sistem güvenliği yüksek düzeyde.</span>
        </div>
      {:else}
        <div class="blacklist-list">
          {#each blacklistedUsers as bl (bl.user_id)}
            <div class="blacklist-card">
              <div class="bl-header">
                <div>
                  <h3 class="bl-user-name">{bl.full_name} <span class="email-muted">({bl.email})</span></h3>
                  <div class="bl-reason-box">
                    <strong>Sevk Sebebi:</strong> {bl.blacklisted_reason || 'Düşük kredi notu / Spam şüphesi'}
                  </div>
                </div>
                <div class="bl-score-tag danger">
                  Kredi Notu: {bl.reputation_score.toFixed(2)}
                </div>
              </div>

              <!-- Örnek Fotoğraflar -->
              {#if bl.submissions && bl.submissions.length > 0}
                <div class="bl-photos-preview">
                  <span class="preview-title">Kullanıcının Son Yüklemeleri:</span>
                  <div class="preview-thumbs">
                    {#each bl.submissions as s}
                      <button
                        type="button"
                        class="thumb-btn"
                        on:click={() => (previewImage = s.image_url)}
                        title="{s.sign_label} ({s.status})"
                      >
                        <img src={s.image_url} alt={s.sign_label} />
                        <span class="thumb-lbl">{s.sign_label}</span>
                      </button>
                    {/each}
                  </div>
                </div>
              {/if}

              <!-- Oylama Durumu ve Bar -->
              <div class="vote-status-bar-wrap">
                <div class="vote-numbers">
                  <span class="vote-stat ban">🚫 {bl.ban_votes_count} Ban Oyu</span>
                  <span class="vote-stat forgive">✅ {bl.forgive_votes_count} Af Oyu</span>
                  <span class="vote-stat total">👥 Toplam Hakem: {bl.total_referees_count} (Gereken Çoğunluk: {Math.floor(bl.total_referees_count / 2) + 1})</span>
                </div>
                <div class="progress-track">
                  <div
                    class="progress-fill ban"
                    style="width: {(bl.ban_votes_count / bl.total_referees_count) * 100}%;"
                  ></div>
                </div>
              </div>

              <!-- Hakem Oy Verme Alanı -->
              <div class="voting-action-box">
                {#if bl.current_user_vote}
                  <div class="my-vote-indicator">
                    <span>Sizin Oyunuz:</span>
                    <strong class="vote-text {bl.current_user_vote === 'ban' ? 'ban' : 'forgive'}">
                      {bl.current_user_vote === 'ban' ? '🚫 Sistemden At (Ban)' : '✅ Affet'}
                    </strong>
                    <span class="vote-update-hint">(Dilerseniz aşağıdaki butonlarla oyunuzu değiştirebilirsiniz)</span>
                  </div>
                {/if}

                <div class="vote-inputs">
                  <input
                    type="text"
                    placeholder="Oy verme gerekçeniz (isteğe bağlı)..."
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
                      🚫 Sistemden At
                    </button>
                    <button
                      type="button"
                      class="btn-vote forgive {bl.current_user_vote === 'forgive' ? 'selected' : ''}"
                      disabled={votingUser === bl.user_id}
                      on:click={() => handleVoteBlacklist(bl.user_id, 'forgive')}
                    >
                      ✅ Affet (50 Puana Sıfırla)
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

<!-- Modal: Görsel Büyütme -->
{#if previewImage}
  <div
    class="modal-backdrop"
    role="dialog"
    aria-modal="true"
    tabindex="-1"
    on:click={() => (previewImage = null)}
    on:keydown={(e) => e.key === 'Escape' && (previewImage = null)}
  >
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div class="modal-content" on:click|stopPropagation>
      <button class="modal-close" on:click={() => (previewImage = null)}>✕</button>
      <img src={previewImage} alt="Fotoğraf Detayı" class="modal-img" />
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
        <h3>🚨 Kullanıcıyı Spama Sevk Et</h3>
        <p><strong>{activeUser.full_name}</strong> adlı kullanıcıyı doğrudan Kara Liste oylamasına sevk etmek üzeresiniz.</p>
      </div>

      <div class="spam-modal-body">
        <label for="spam-reason">Sevk Gerekçesi (Zorunlu):</label>
        <textarea
          id="spam-reason"
          rows="3"
          bind:value={spamReason}
          placeholder="Örn: Sürekli kasti boş görsel yükleme, uygunsuz içerik vb."
        ></textarea>
      </div>

      <div class="spam-modal-actions">
        <button type="button" class="btn-cancel" on:click={() => (showSpamModal = false)} disabled={spamming}>
          Vazgeç
        </button>
        <button type="button" class="btn-confirm-spam" on:click={handleFlagSpam} disabled={spamming}>
          {spamming ? 'Sevk Ediliyor...' : 'Spama Gönder & Ban Oyu Ver'}
        </button>
      </div>
    </div>
  </div>
{/if}

<style>
  .referee-dashboard {
    max-width: 1040px;
    margin: 0 auto;
    display: flex;
    flex-direction: column;
    gap: 20px;
  }

  .panel-header {
    background: white;
    padding: 24px 28px;
    border-radius: 16px;
    border: 1px solid #e2e8f0;
    box-shadow: 0 2px 10px rgba(0, 0, 0, 0.03);
  }

  .header-left {
    display: flex;
    align-items: center;
    gap: 16px;
  }

  .badge-icon {
    font-size: 38px;
    line-height: 1;
  }

  h2 {
    margin: 0 0 4px;
    font-size: 22px;
    color: #0f172a;
    font-weight: 700;
  }

  .subtitle {
    margin: 0;
    font-size: 14px;
    color: #64748b;
  }

  /* Sekme Butonları */
  .nav-tabs {
    display: flex;
    gap: 10px;
    background: #f1f5f9;
    padding: 6px;
    border-radius: 12px;
  }

  .tab-btn {
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    background: transparent;
    border: none;
    padding: 12px 16px;
    border-radius: 9px;
    font-size: 14px;
    font-weight: 600;
    color: #475569;
    cursor: pointer;
    transition: all 0.2s ease;
  }

  .tab-btn:hover:not(:disabled) {
    color: #0f172a;
    background: rgba(255, 255, 255, 0.5);
  }

  .tab-btn.active {
    background: white;
    color: #0284c7;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.06);
  }

  .tab-btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .count-pill {
    background: #cbd5e1;
    color: #334155;
    padding: 2px 8px;
    border-radius: 12px;
    font-size: 12px;
    font-weight: 700;
  }

  .count-pill.active-pill {
    background: #0284c7;
    color: white;
  }

  .count-pill.danger-pill {
    background: #ef4444;
    color: white;
  }

  /* Bilgilendirme Kutusu */
  .info-card {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    background: #f0fdf4;
    border: 1px solid #bbf7d0;
    padding: 14px 18px;
    border-radius: 12px;
    font-size: 13px;
    color: #166534;
    line-height: 1.5;
    margin-bottom: 18px;
  }

  .info-card.warning {
    background: #fffbeb;
    border-color: #fde68a;
    color: #92400e;
  }

  .info-icon {
    font-size: 20px;
    line-height: 1;
  }

  /* Grid: Kullanıcı Paketleri */
  .batches-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(310px, 1fr));
    gap: 16px;
  }

  .batch-card {
    background: white;
    border: 1.5px solid #e2e8f0;
    border-radius: 14px;
    padding: 20px;
    display: flex;
    flex-direction: column;
    gap: 14px;
    transition: all 0.2s ease;
  }

  .batch-card:hover {
    border-color: #cbd5e1;
    box-shadow: 0 4px 16px rgba(0, 0, 0, 0.04);
  }

  .batch-card.mine {
    border-color: #38bdf8;
    background: #f8fafc;
  }

  .batch-card.locked {
    opacity: 0.75;
  }

  .batch-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 10px;
  }

  .user-name {
    margin: 0 0 2px;
    font-size: 16px;
    color: #0f172a;
  }

  .user-email {
    font-size: 12px;
    color: #64748b;
  }

  .reputation-tag {
    padding: 3px 10px;
    border-radius: 14px;
    font-size: 12px;
    font-weight: 700;
    white-space: nowrap;
  }

  .reputation-tag.good {
    background: #ecfdf5;
    color: #059669;
    border: 1px solid #a7f3d0;
  }

  .reputation-tag.medium {
    background: #fffbeb;
    color: #d97706;
    border: 1px solid #fde68a;
  }

  .reputation-tag.danger {
    background: #fee2e2;
    color: #dc2626;
    border: 1px solid #fca5a5;
  }

  .batch-body {
    display: flex;
    flex-direction: column;
    gap: 8px;
    font-size: 13px;
    padding: 10px 0;
    border-top: 1px solid #f1f5f9;
    border-bottom: 1px solid #f1f5f9;
  }

  .stat-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .stat-label {
    color: #64748b;
  }

  .stat-val.highlight {
    font-weight: 700;
    color: #0f172a;
  }

  .status-tag {
    font-size: 11px;
    font-weight: 600;
    padding: 2px 8px;
    border-radius: 10px;
  }

  .status-tag.open {
    background: #dcfce7;
    color: #15803d;
  }

  .status-tag.mine {
    background: #e0f2fe;
    color: #0369a1;
  }

  .status-tag.locked {
    background: #f1f5f9;
    color: #64748b;
  }

  .batch-footer {
    display: flex;
    gap: 8px;
  }

  .btn-action {
    flex: 1;
    padding: 10px 14px;
    border-radius: 10px;
    font-size: 13px;
    font-weight: 600;
    cursor: pointer;
    border: none;
    transition: all 0.2s ease;
  }

  .btn-action.start {
    background: #0284c7;
    color: white;
  }

  .btn-action.start:hover {
    background: #0369a1;
  }

  .btn-action.primary {
    background: #0284c7;
    color: white;
  }

  .btn-action.release {
    background: white;
    color: #64748b;
    border: 1px solid #cbd5e1;
  }

  .btn-action.release:hover {
    background: #f8fafc;
    color: #0f172a;
  }

  .btn-action.disabled {
    background: #f1f5f9;
    color: #94a3b8;
    cursor: not-allowed;
  }

  /* Aktif İnceleme Ekranı */
  .review-top-bar {
    background: white;
    padding: 16px 24px;
    border-radius: 14px;
    border: 1px solid #e2e8f0;
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 18px;
    flex-wrap: wrap;
    gap: 12px;
  }

  .user-summary {
    display: flex;
    align-items: center;
    gap: 16px;
  }

  .sub-label {
    font-size: 11px;
    color: #64748b;
    text-transform: uppercase;
    font-weight: 700;
    letter-spacing: 0.5px;
  }

  .user-summary h3 {
    margin: 2px 0 0;
    font-size: 18px;
    color: #0f172a;
  }

  .email-muted {
    font-size: 14px;
    color: #64748b;
    font-weight: normal;
  }

  .score-badge {
    padding: 5px 12px;
    border-radius: 16px;
    font-size: 13px;
    font-weight: 600;
  }

  .score-badge.good {
    background: #ecfdf5;
    color: #059669;
    border: 1px solid #a7f3d0;
  }

  .score-badge.warning {
    background: #fffbeb;
    color: #d97706;
    border: 1px solid #fde68a;
  }

  .review-controls-right {
    display: flex;
    align-items: center;
    gap: 12px;
  }

  .progress-badge {
    background: #f1f5f9;
    color: #334155;
    font-weight: 700;
    font-size: 13px;
    padding: 6px 12px;
    border-radius: 10px;
  }

  .btn-release-text {
    background: transparent;
    border: 1px solid #cbd5e1;
    color: #64748b;
    padding: 6px 12px;
    border-radius: 8px;
    font-size: 12px;
    cursor: pointer;
  }

  .btn-release-text:hover {
    background: #f8fafc;
    color: #0f172a;
  }

  /* Ana İnceleme Kartı */
  .review-main-card {
    background: white;
    border: 1px solid #e2e8f0;
    border-radius: 16px;
    padding: 24px;
    display: grid;
    grid-template-columns: 1fr 1.15fr;
    gap: 28px;
    align-items: flex-start;
  }

  .photo-viewer {
    display: flex;
    flex-direction: column;
    align-items: center;
  }

  .photo-btn {
    position: relative;
    border: 2px solid #e2e8f0;
    border-radius: 14px;
    overflow: hidden;
    cursor: pointer;
    background: #0f172a;
    display: flex;
    max-width: 420px;
    width: 100%;
  }

  .review-image {
    width: 100%;
    aspect-ratio: 1 / 1;
    object-fit: cover;
    display: block;
    transition: transform 0.2s ease;
  }

  .photo-btn:hover .review-image {
    transform: scale(1.02);
  }

  .zoom-hint {
    position: absolute;
    bottom: 12px;
    right: 12px;
    background: rgba(0, 0, 0, 0.7);
    color: white;
    font-size: 12px;
    padding: 4px 10px;
    border-radius: 8px;
    backdrop-filter: blur(4px);
  }

  .review-sidebar {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }

  .sign-title-box {
    border-bottom: 1px solid #f1f5f9;
    padding-bottom: 12px;
  }

  .tag-label {
    font-size: 12px;
    color: #64748b;
    font-weight: 600;
  }

  .sign-title {
    margin: 2px 0 0;
    font-size: 26px;
    color: #0284c7;
    letter-spacing: -0.5px;
  }

  /* AI Insight */
  .ai-insight-box {
    background: #f8fafc;
    border: 1px solid #e2e8f0;
    border-radius: 12px;
    padding: 12px 16px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .ai-box-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 13px;
    font-weight: 700;
    color: #334155;
  }

  .ai-pill {
    font-size: 11px;
    padding: 2px 8px;
    border-radius: 10px;
    font-weight: 700;
  }

  .ai-pill.pass {
    background: #ecfdf5;
    color: #059669;
  }

  .ai-pill.warn {
    background: #fffbeb;
    color: #d97706;
  }

  .ai-reason {
    margin: 0;
    font-size: 12px;
    color: #475569;
    line-height: 1.4;
  }

  .ai-issues {
    font-size: 12px;
    color: #dc2626;
    background: #fef2f2;
    padding: 4px 8px;
    border-radius: 6px;
  }

  /* Not Girişi */
  .note-input-group label {
    display: block;
    font-size: 12px;
    font-weight: 600;
    color: #475569;
    margin-bottom: 4px;
  }

  .note-input-group textarea {
    width: 100%;
    padding: 10px;
    border: 1.5px solid #cbd5e1;
    border-radius: 10px;
    font-size: 13px;
    box-sizing: border-box;
    font-family: inherit;
  }

  /* Karar Butonları */
  .decision-section {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .decision-label {
    font-size: 13px;
    font-weight: 700;
    color: #1e293b;
  }

  .decision-buttons {
    display: grid;
    grid-template-columns: 1fr 1fr 1fr;
    gap: 10px;
  }

  .btn-decision {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 4px;
    padding: 14px 10px;
    border-radius: 12px;
    cursor: pointer;
    border: 1.5px solid transparent;
    transition: all 0.2s ease;
  }

  .btn-decision .icon {
    font-size: 20px;
  }

  .btn-decision .btn-text {
    display: flex;
    flex-direction: column;
    align-items: center;
    line-height: 1.2;
  }

  .btn-decision .btn-text strong {
    font-size: 13px;
  }

  .btn-decision .btn-text small {
    font-size: 11px;
    opacity: 0.85;
  }

  .btn-decision.approve {
    background: #ecfdf5;
    color: #065f46;
    border-color: #a7f3d0;
  }

  .btn-decision.approve:hover:not(:disabled) {
    background: #059669;
    color: white;
  }

  .btn-decision.reject {
    background: #f8fafc;
    color: #475569;
    border-color: #cbd5e1;
  }

  .btn-decision.reject:hover:not(:disabled) {
    background: #64748b;
    color: white;
  }

  .btn-decision.irrelevant {
    background: #fef2f2;
    color: #991b1b;
    border-color: #fecaca;
  }

  .btn-decision.irrelevant:hover:not(:disabled) {
    background: #dc2626;
    color: white;
  }

  .btn-decision:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  /* Spama Sevk Etme */
  .spam-danger-box {
    margin-top: 10px;
    padding-top: 14px;
    border-top: 1px dashed #f1f5f9;
  }

  .btn-flag-spam {
    width: 100%;
    background: #fff1f2;
    color: #be123c;
    border: 1px dashed #f43f5e;
    padding: 10px;
    border-radius: 10px;
    font-size: 13px;
    font-weight: 600;
    cursor: pointer;
    transition: all 0.2s ease;
  }

  .btn-flag-spam:hover {
    background: #ffe4e6;
  }

  /* SEKME 3: KARA LİSTE & OYLAMA */
  .blacklist-list {
    display: flex;
    flex-direction: column;
    gap: 18px;
  }

  .blacklist-card {
    background: white;
    border: 1.5px solid #fecaca;
    border-radius: 16px;
    padding: 22px;
    display: flex;
    flex-direction: column;
    gap: 16px;
    box-shadow: 0 4px 14px rgba(239, 68, 68, 0.04);
  }

  .bl-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
  }

  .bl-user-name {
    margin: 0 0 6px;
    font-size: 18px;
    color: #991b1b;
  }

  .bl-reason-box {
    font-size: 13px;
    color: #7f1d1d;
    background: #fef2f2;
    padding: 6px 12px;
    border-radius: 8px;
    border-left: 3px solid #ef4444;
  }

  .bl-score-tag.danger {
    background: #fee2e2;
    color: #dc2626;
    padding: 5px 12px;
    border-radius: 14px;
    font-weight: 700;
    font-size: 13px;
    border: 1px solid #fca5a5;
    white-space: nowrap;
  }

  /* Önizleme Fotoğrafları */
  .preview-title {
    display: block;
    font-size: 12px;
    font-weight: 700;
    color: #64748b;
    margin-bottom: 8px;
  }

  .preview-thumbs {
    display: flex;
    gap: 10px;
    flex-wrap: wrap;
  }

  .thumb-btn {
    border: 1.5px solid #e2e8f0;
    background: #0f172a;
    border-radius: 8px;
    overflow: hidden;
    padding: 0;
    width: 68px;
    height: 68px;
    position: relative;
    cursor: pointer;
  }

  .thumb-btn img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  .thumb-lbl {
    position: absolute;
    bottom: 0;
    inset-inline: 0;
    background: rgba(0, 0, 0, 0.75);
    color: white;
    font-size: 9px;
    padding: 2px 4px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  /* Oylama Çubuğu */
  .vote-status-bar-wrap {
    background: #f8fafc;
    border: 1px solid #e2e8f0;
    padding: 12px 16px;
    border-radius: 12px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .vote-numbers {
    display: flex;
    gap: 16px;
    font-size: 13px;
    font-weight: 600;
    flex-wrap: wrap;
  }

  .vote-stat.ban {
    color: #dc2626;
  }

  .vote-stat.forgive {
    color: #059669;
  }

  .vote-stat.total {
    color: #64748b;
    margin-left: auto;
  }

  .progress-track {
    height: 10px;
    background: #e2e8f0;
    border-radius: 6px;
    overflow: hidden;
  }

  .progress-fill.ban {
    height: 100%;
    background: #ef4444;
    transition: width 0.3s ease;
  }

  /* Oy Verme Alanı */
  .voting-action-box {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding-top: 10px;
    border-top: 1px solid #f1f5f9;
  }

  .my-vote-indicator {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    color: #475569;
    flex-wrap: wrap;
  }

  .vote-text.ban {
    color: #dc2626;
  }

  .vote-text.forgive {
    color: #059669;
  }

  .vote-update-hint {
    font-size: 12px;
    color: #94a3b8;
  }

  .vote-inputs {
    display: flex;
    gap: 10px;
    flex-wrap: wrap;
  }

  .vote-reason-input {
    flex: 1;
    min-width: 220px;
    padding: 10px 14px;
    border: 1.5px solid #cbd5e1;
    border-radius: 10px;
    font-size: 13px;
  }

  .vote-btn-group {
    display: flex;
    gap: 8px;
  }

  .btn-vote {
    padding: 10px 16px;
    border-radius: 10px;
    font-size: 13px;
    font-weight: 700;
    cursor: pointer;
    border: 1.5px solid transparent;
    transition: all 0.2s ease;
  }

  .btn-vote.ban {
    background: #fee2e2;
    color: #dc2626;
    border-color: #fca5a5;
  }

  .btn-vote.ban:hover:not(:disabled) {
    background: #dc2626;
    color: white;
  }

  .btn-vote.ban.selected {
    box-shadow: 0 0 0 3px rgba(239, 68, 68, 0.3);
  }

  .btn-vote.forgive {
    background: #ecfdf5;
    color: #059669;
    border-color: #a7f3d0;
  }

  .btn-vote.forgive:hover:not(:disabled) {
    background: #059669;
    color: white;
  }

  .btn-vote.forgive.selected {
    box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.3);
  }

  /* Modallar */
  .modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(15, 23, 42, 0.8);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 1000;
    padding: 20px;
    backdrop-filter: blur(4px);
  }

  .modal-content {
    background: white;
    border-radius: 16px;
    overflow: hidden;
    position: relative;
    max-width: 90vw;
    max-height: 90vh;
    box-shadow: 0 20px 40px rgba(0, 0, 0, 0.3);
  }

  .modal-close {
    position: absolute;
    top: 12px;
    right: 12px;
    background: rgba(0, 0, 0, 0.6);
    color: white;
    border: none;
    border-radius: 50%;
    width: 32px;
    height: 32px;
    font-size: 16px;
    cursor: pointer;
    z-index: 10;
  }

  .modal-img {
    display: block;
    max-width: 80vw;
    max-height: 80vh;
    object-fit: contain;
  }

  /* Spam Modal */
  .spam-modal {
    max-width: 480px;
    width: 100%;
    padding: 24px;
    display: flex;
    flex-direction: column;
    gap: 16px;
  }

  .spam-modal-header h3 {
    margin: 0 0 6px;
    font-size: 18px;
    color: #be123c;
  }

  .spam-modal-header p {
    margin: 0;
    font-size: 13px;
    color: #64748b;
  }

  .spam-modal-body label {
    display: block;
    font-size: 13px;
    font-weight: 600;
    color: #334155;
    margin-bottom: 6px;
  }

  .spam-modal-body textarea {
    width: 100%;
    padding: 10px;
    border: 1.5px solid #cbd5e1;
    border-radius: 10px;
    font-size: 13px;
    box-sizing: border-box;
    font-family: inherit;
  }

  .spam-modal-actions {
    display: flex;
    justify-content: flex-end;
    gap: 10px;
  }

  .btn-cancel {
    background: #f1f5f9;
    color: #475569;
    border: none;
    padding: 10px 16px;
    border-radius: 10px;
    font-size: 13px;
    font-weight: 600;
    cursor: pointer;
  }

  .btn-confirm-spam {
    background: #e11d48;
    color: white;
    border: none;
    padding: 10px 18px;
    border-radius: 10px;
    font-size: 13px;
    font-weight: 700;
    cursor: pointer;
  }

  .empty-state {
    text-align: center;
    padding: 48px 20px;
    color: #64748b;
    background: white;
    border-radius: 16px;
    border: 1px solid #e2e8f0;
  }

  .empty-icon {
    font-size: 40px;
    display: block;
    margin-bottom: 10px;
  }

  .empty-sub {
    font-size: 13px;
    color: #94a3b8;
    display: block;
    margin-top: 4px;
  }

  .loading-state {
    text-align: center;
    padding: 40px;
    color: #64748b;
  }

  .alert {
    padding: 12px 16px;
    border-radius: 10px;
    font-size: 13px;
    font-weight: 500;
  }

  .alert.error {
    background: #fef2f2;
    color: #991b1b;
    border: 1px solid #fecaca;
  }

  .alert.success {
    background: #ecfdf5;
    color: #065f46;
    border: 1px solid #a7f3d0;
  }

  @media (max-width: 768px) {
    .review-main-card {
      grid-template-columns: 1fr;
    }
    .decision-buttons {
      grid-template-columns: 1fr;
    }
  }
</style>
