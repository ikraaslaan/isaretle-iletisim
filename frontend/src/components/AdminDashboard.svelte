<script>
  import AdminOverviewTab from './admin/AdminOverviewTab.svelte';
  import AdminWordsTab from './admin/AdminWordsTab.svelte';
  import AdminRefereesTab from './admin/AdminRefereesTab.svelte';
  import AdminModerationTab from './admin/AdminModerationTab.svelte';
  import AdminDataPoolTab from './admin/AdminDataPoolTab.svelte';

  let activeTab = 'overview';

  const TABS = [
    { id: 'overview', label: '1. GENEL BAKIŞ' },
    { id: 'words', label: '2. KELİME & GÖREV YÖNETİMİ' },
    { id: 'referees', label: '3. HAKEM YÖNETİMİ' },
    { id: 'moderation', label: '4. KULLANICILAR & MODERASYON' },
    { id: 'datapool', label: '5. ETİKET PAKETLERİ & ARŞİV' },
  ];

  function handleSwitchTab(e) {
    if (e.detail) {
      activeTab = e.detail;
    }
  }
</script>

<section class="admin-dashboard">
  <div class="admin-banner">
    <div class="banner-left">
      <span class="role-chip">MERKEZİ YÖNETİM KONSOLU</span>
      <h2>TİD VERİ TOPLAMA PLATFORMU YÖNETİCİ PANELİ</h2>
      <p>
        Kelime kotaları, hakem sapma (bias) ve zimmet denetimi, dinamik jüri konsensüs motoru ve doğrulanmış veri seti dışa aktarma merkezi.
      </p>
    </div>
  </div>

  <!-- 5 Ana Sekme Çubuğu -->
  <nav class="admin-tabs">
    {#each TABS as t}
      <button
        class="tab-btn {activeTab === t.id ? 'active' : ''}"
        on:click={() => (activeTab = t.id)}
      >
        {t.label}
      </button>
    {/each}
  </nav>

  <!-- Aktif Sekme İçeriği -->
  <div class="tab-content">
    {#if activeTab === 'overview'}
      <AdminOverviewTab on:switchTab={handleSwitchTab} />
    {:else if activeTab === 'words'}
      <AdminWordsTab />
    {:else if activeTab === 'referees'}
      <AdminRefereesTab />
    {:else if activeTab === 'moderation'}
      <AdminModerationTab />
    {:else if activeTab === 'datapool'}
      <AdminDataPoolTab />
    {/if}
  </div>
</section>

<style>
  .admin-dashboard {
    width: 100%;
    display: flex;
    flex-direction: column;
    gap: 14px;
    margin-top: 12px;
  }

  .admin-banner {
    background: #0f172a;
    color: #ffffff;
    border-radius: 4px;
    padding: 18px 22px;
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .role-chip {
    display: inline-block;
    background: #1e293b;
    color: #93c5fd;
    border: 1px solid #334155;
    font-size: 10.5px;
    font-weight: 700;
    padding: 3px 8px;
    border-radius: 3px;
    letter-spacing: 0.05em;
    margin-bottom: 6px;
  }

  .admin-banner h2 {
    margin: 0 0 4px;
    font-size: 18px;
    font-weight: 800;
    letter-spacing: 0.02em;
  }

  .admin-banner p {
    margin: 0;
    font-size: 12.5px;
    color: #cbd5e1;
  }

  .admin-tabs {
    display: grid;
    grid-template-columns: repeat(5, 1fr);
    gap: 6px;
    background: #e2e8f0;
    padding: 5px;
    border-radius: 4px;
    border: 1px solid #cbd5e1;
  }

  @media (max-width: 1024px) {
    .admin-tabs {
      grid-template-columns: 1fr 1fr;
    }
  }

  @media (max-width: 600px) {
    .admin-tabs {
      grid-template-columns: 1fr;
    }
  }

  .tab-btn {
    padding: 11px 10px;
    border: none;
    background: transparent;
    color: #334155;
    font-size: 12px;
    font-weight: 700;
    border-radius: 3px;
    cursor: pointer;
    letter-spacing: 0.02em;
    transition: background-color 0.15s, color 0.15s;
  }

  .tab-btn:hover {
    background: rgba(255, 255, 255, 0.6);
  }

  .tab-btn.active {
    background: #ffffff;
    color: #0f172a;
    box-shadow: 0 1px 3px rgba(15, 23, 42, 0.12);
  }

  .tab-content {
    width: 100%;
  }
</style>
