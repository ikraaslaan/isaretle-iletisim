<script>
  import Navbar from './components/Navbar.svelte';
  import Login from './components/Login.svelte';
  import Register from './components/Register.svelte';
  import Profile from './components/Profile.svelte';
  import AdminDashboard from './components/AdminDashboard.svelte';
  import UserStats from './components/UserStats.svelte';
  import UserUpload from './components/UserUpload.svelte';
  import BatchPanel from './components/BatchPanel.svelte';
  import RefereeDashboard from './components/RefereeDashboard.svelte';
  import { user, token } from './stores/auth.js';

  let activeTab = 'login'; // 'login' veya 'register'
  let statsComponent;
  let uploadComponent;
  let batchComponent;
  let pendingCount = 0;
  let draftPhotoCount = 0;

  function handleUploadOrBatchChange() {
    if (statsComponent && typeof statsComponent.refresh === 'function') {
      statsComponent.refresh();
    }
    if (batchComponent && typeof batchComponent.refresh === 'function') {
      batchComponent.refresh();
    }
  }

  function handleRetakeFromBatch(event) {
    const signLabel = event.detail?.signLabel || '';
    const mediaType = event.detail?.mediaType || 'image';
    if (uploadComponent && typeof uploadComponent.startRetakeForSign === 'function') {
      uploadComponent.startRetakeForSign(signLabel, mediaType);
      window.scrollTo({ top: 0, behavior: 'smooth' });
    }
  }
</script>

<main class="app-root">
  <Navbar />

  {#if !$user || !$token}
    <!-- Giriş Yapılmamışsa: Resmi Giriş ve Kayıt Ekranı -->
    <div class="auth-wrapper">
      <div class="auth-header">
        <h1>Sisteme Giriş</h1>
        <p>Veri toplama ve doğrulama portalına erişmek için kimliğinizi doğrulayınız.</p>
      </div>

      <div class="tab-buttons">
        <button
          class="tab-btn {activeTab === 'login' ? 'active' : ''}"
          on:click={() => (activeTab = 'login')}
        >
          Kullanıcı Girişi
        </button>
        <button
          class="tab-btn {activeTab === 'register' ? 'active' : ''}"
          on:click={() => (activeTab = 'register')}
        >
          Yeni Hesap Oluştur
        </button>
      </div>

      {#if activeTab === 'login'}
        <Login />
      {:else}
        <Register />
      {/if}
    </div>
  {:else}
    <!-- Giriş Yapılmışsa: Tam Ekran Rol Panelleri -->
    <div class="dashboard-container">
      {#if $user.role === 'contributor'}
        <!-- Katılımcı Arayüzü -->
        <UserStats
          bind:this={statsComponent}
          bind:pendingCount
          activeBatchCount={draftPhotoCount}
        />
        <UserUpload
          bind:this={uploadComponent}
          pendingCount={draftPhotoCount}
          on:uploaded={handleUploadOrBatchChange}
        />
        <BatchPanel
          bind:this={batchComponent}
          bind:draftPhotoCount
          on:changed={handleUploadOrBatchChange}
          on:submitted={handleUploadOrBatchChange}
          on:retake={handleRetakeFromBatch}
        />
      {:else if $user.role === 'referee'}
        <!-- Uzman Paneli -->
        <RefereeDashboard />
      {:else if $user.role === 'admin'}
        <!-- 5 Sekmeli Merkezi Yönetim Paneli -->
        <AdminDashboard />
      {/if}

      <!-- Profil ve Oturum Bilgileri -->
      <Profile />
    </div>
  {/if}
</main>

<style>
  .app-root {
    width: 100%;
    min-height: 100vh;
    display: flex;
    flex-direction: column;
    background-color: #f8fafc;
  }

  .dashboard-container {
    width: 100%;
    max-width: 100%;
    padding: 0 24px 48px;
    display: flex;
    flex-direction: column;
    gap: 20px;
  }

  .auth-wrapper {
    max-width: 440px;
    width: 100%;
    margin: 40px auto 60px;
    padding: 0 16px;
  }

  .auth-header {
    text-align: center;
    margin-bottom: 24px;
  }

  .auth-header h1 {
    font-size: 22px;
    font-weight: 700;
    color: #0f172a;
    letter-spacing: -0.02em;
    margin-bottom: 6px;
  }

  .auth-header p {
    font-size: 13px;
    color: #64748b;
  }

  .tab-buttons {
    display: flex;
    background: #e2e8f0;
    padding: 3px;
    border-radius: 6px;
    margin-bottom: 16px;
  }

  .tab-btn {
    flex: 1;
    padding: 9px 12px;
    border: none;
    background: transparent;
    font-size: 13px;
    font-weight: 600;
    color: #475569;
    border-radius: 4px;
    cursor: pointer;
    transition: background-color 0.15s, color 0.15s;
  }

  .tab-btn.active {
    background: #ffffff;
    color: #0f172a;
    box-shadow: 0 1px 3px rgba(0, 0, 0, 0.08);
  }
</style>
