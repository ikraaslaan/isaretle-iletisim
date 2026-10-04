<script>
  import { user, logout } from '../stores/auth.js';

  function handleLogout() {
    logout();
  }
</script>

<header class="navbar">
  <div class="brand">
    <span class="logo">🤟</span>
    <div>
      <h2>İşaretle İletişim</h2>
      <span class="subtext">TİD Veri Toplama & Doğrulama Platformu</span>
    </div>
  </div>

  {#if $user}
    <div class="user-menu">
      <div class="user-info">
        <strong>{$user.full_name}</strong>
        <span class="role-badge {$user.role}">
          {#if $user.role === 'admin'}
            👑 Yönetici
          {:else if $user.role === 'referee'}
            ⚖️ Hakem
          {:else}
            👤 Katılımcı
          {/if}
        </span>
      </div>
      <button class="logout-btn" on:click={handleLogout}>Çıkış Yap</button>
    </div>
  {/if}
</header>

<style>
  .navbar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    background: #172033;
    color: white;
    padding: 16px 28px;
    border-radius: 16px;
    margin-bottom: 24px;
    box-shadow: 0 4px 20px rgba(0, 0, 0, 0.08);
  }

  .brand {
    display: flex;
    align-items: center;
    gap: 14px;
  }

  .logo {
    font-size: 32px;
  }

  .brand h2 {
    margin: 0;
    font-size: 20px;
    font-weight: 700;
  }

  .subtext {
    font-size: 12px;
    color: #94a3b8;
  }

  .user-menu {
    display: flex;
    align-items: center;
    gap: 18px;
  }

  .user-info {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 4px;
  }

  .role-badge {
    font-size: 11px;
    font-weight: 700;
    padding: 3px 8px;
    border-radius: 999px;
    text-transform: uppercase;
  }

  .role-badge.admin {
    background: #dc2626;
    color: white;
  }

  .role-badge.referee {
    background: #2563eb;
    color: white;
  }

  .role-badge.contributor {
    background: #16a34a;
    color: white;
  }

  .logout-btn {
    background: #334155;
    color: #f1f5f9;
    border: none;
    padding: 8px 14px;
    border-radius: 8px;
    font-weight: 600;
    font-size: 13px;
    cursor: pointer;
    transition: background 0.2s;
  }

  .logout-btn:hover {
    background: #475569;
  }
</style>
