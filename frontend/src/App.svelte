<script>
  import Navbar from './components/Navbar.svelte';
  import Login from './components/Login.svelte';
  import Register from './components/Register.svelte';
  import Profile from './components/Profile.svelte';
  import AdminReferees from './components/AdminReferees.svelte';
  import UserStats from './components/UserStats.svelte';
  import UserUpload from './components/UserUpload.svelte';
  import UserSubmissionsTable from './components/UserSubmissionsTable.svelte';
  import RefereeDashboard from './components/RefereeDashboard.svelte';
  import { user } from './stores/auth.js';

  let activeTab = 'login'; // 'login' veya 'register'
  let statsComponent;
  let tableComponent;
  let pendingCount = 0;

  function handleUploadSuccess() {
    if (statsComponent && typeof statsComponent.refresh === 'function') {
      statsComponent.refresh();
    }
    if (tableComponent && typeof tableComponent.refresh === 'function') {
      tableComponent.refresh();
    }
  }
</script>

<main class="container">
  <Navbar />

  {#if !$user}
    <!-- Giriş Yapılmamışsa: Giriş ve Kayıt Ekranları -->
    <div class="auth-wrapper">
      <div class="tab-buttons">
        <button
          class="tab-btn {activeTab === 'login' ? 'active' : ''}"
          on:click={() => (activeTab = 'login')}
        >
          Giriş Yap
        </button>
        <button
          class="tab-btn {activeTab === 'register' ? 'active' : ''}"
          on:click={() => (activeTab = 'register')}
        >
          Yeni Kayıt
        </button>
      </div>

      {#if activeTab === 'login'}
        <Login />
      {:else}
        <Register />
      {/if}
    </div>
  {:else}
    <!-- Giriş Yapılmışsa: Rol Panelleri ve Profil -->
    <div class="dashboard">
      {#if $user.role === 'contributor'}
        <!-- Katılımcı (User) Arayüzü -->
        <UserStats bind:this={statsComponent} bind:pendingCount />
        <UserUpload {pendingCount} on:uploaded={handleUploadSuccess} />
        <UserSubmissionsTable bind:this={tableComponent} on:changed={handleUploadSuccess} />
      {:else if $user.role === 'referee'}
        <!-- Hakem Paneli -->
        <RefereeDashboard />
      {:else if $user.role === 'admin'}
        <!-- Admin Yönetim Paneli ve Hakem Denetleme -->
        <AdminReferees />
        <RefereeDashboard />
      {/if}

      <!-- Profil ve Oturum Bilgileri -->
      <Profile />
    </div>
  {/if}
</main>

<style>
  .container {
    max-width: 960px;
    margin: 0 auto;
    padding: 32px 16px 64px;
  }

  .auth-wrapper {
    max-width: 440px;
    margin: 20px auto 0;
  }

  .tab-buttons {
    display: flex;
    background: #e2e8f0;
    padding: 4px;
    border-radius: 12px;
    margin-bottom: 16px;
  }

  .tab-btn {
    flex: 1;
    padding: 10px;
    border: none;
    background: transparent;
    font-size: 14px;
    font-weight: 600;
    color: #64748b;
    border-radius: 8px;
    cursor: pointer;
    transition: all 0.2s;
  }

  .tab-btn.active {
    background: white;
    color: #0f172a;
    box-shadow: 0 2px 6px rgba(0, 0, 0, 0.06);
  }

  .dashboard {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
</style>
