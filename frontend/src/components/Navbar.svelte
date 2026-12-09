<script>
  import { user, logout } from '../stores/auth.js';

  function handleLogout() {
    logout();
  }
</script>

<header class="navbar">
  <div class="brand">
    <div class="brand-badge">TİD</div>
    <div class="brand-text">
      <h2>TÜRK İŞARET DİLİ VERİ VE DOĞRULAMA PORTALI</h2>
      <span class="subtext">Ulusal Veri Seti Toplama ve Uzman Denetim Sistemi</span>
    </div>
  </div>

  {#if $user}
    <div class="user-menu">
      <div class="user-info">
        <span class="user-name">{$user.full_name}</span>
        <span class="role-badge {$user.role}">
          {#if $user.role === 'admin'}
            SİSTEM YÖNETİCİSİ
          {:else if $user.role === 'referee'}
            UZMAN
          {:else}
            KATILIMCI
          {/if}
        </span>
      </div>
      <button type="button" class="logout-btn" on:click={handleLogout}>
        Oturumu Kapat
      </button>
    </div>
  {/if}
</header>

<style>
  .navbar {
    width: 100%;
    display: flex;
    justify-content: space-between;
    align-items: center;
    background-color: #0f172a;
    color: #ffffff;
    padding: 12px 24px;
    border-bottom: 1px solid #1e293b;
    margin-bottom: 24px;
  }

  .brand {
    display: flex;
    align-items: center;
    gap: 12px;
  }

  .brand-badge {
    background: #1e293b;
    border: 1px solid #334155;
    color: #f8fafc;
    font-weight: 800;
    font-size: 13px;
    letter-spacing: 0.08em;
    padding: 6px 10px;
    border-radius: 4px;
  }

  .brand-text h2 {
    margin: 0;
    font-size: 14px;
    font-weight: 700;
    letter-spacing: 0.04em;
    color: #f8fafc;
  }

  .subtext {
    font-size: 11px;
    color: #94a3b8;
    display: block;
    margin-top: 2px;
  }

  .user-menu {
    display: flex;
    align-items: center;
    gap: 16px;
  }

  .user-info {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 3px;
  }

  .user-name {
    font-size: 13px;
    font-weight: 600;
    color: #f8fafc;
  }

  .role-badge {
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.05em;
    padding: 2px 6px;
    border-radius: 3px;
    border: 1px solid;
  }

  .role-badge.admin {
    background: rgba(220, 38, 38, 0.15);
    border-color: rgba(220, 38, 38, 0.4);
    color: #fca5a5;
  }

  .role-badge.referee {
    background: rgba(37, 99, 235, 0.15);
    border-color: rgba(37, 99, 235, 0.4);
    color: #93c5fd;
  }

  .role-badge.contributor {
    background: rgba(22, 163, 74, 0.15);
    border-color: rgba(22, 163, 74, 0.4);
    color: #86efac;
  }

  .logout-btn {
    background: transparent;
    color: #cbd5e1;
    border: 1px solid #334155;
    padding: 6px 12px;
    border-radius: 4px;
    font-size: 12px;
    font-weight: 500;
    cursor: pointer;
    transition: background-color 0.15s, border-color 0.15s, color 0.15s;
  }

  .logout-btn:hover {
    background: #1e293b;
    border-color: #475569;
    color: #ffffff;
  }
</style>
