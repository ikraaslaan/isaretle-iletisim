import { logout } from '../stores/auth.js';

const API_BASE = import.meta.env.VITE_API_BASE || '/api';

async function request(endpoint, options = {}) {
  const token = localStorage.getItem('token');
  const headers = {
    ...(options.body instanceof FormData ? {} : { 'Content-Type': 'application/json' }),
    ...(options.headers || {}),
  };

  if (token) {
    headers['Authorization'] = `Bearer ${token}`;
  }

  const response = await fetch(`${API_BASE}${endpoint}`, {
    ...options,
    headers,
  });

  const data = await response.json().catch(() => null);

  if (!response.ok) {
    if (response.status === 401 && token && !endpoint.startsWith('/auth/login') && !endpoint.startsWith('/auth/register')) {
      logout();
    }
    const errorMsg = data?.detail || 'Sunucu ile iletişim kurulurken bir hata oluştu.';
    throw new Error(errorMsg);
  }

  return data;
}

// 1. Yeni Kullanıcı Kaydı (KVKK açık rıza onayı zorunlu)
export function registerUser(fullName, email, password, kvkkAccepted = false, kvkkVersion = 'v1.0') {
  return request('/auth/register', {
    method: 'POST',
    body: JSON.stringify({
      full_name: fullName,
      email,
      password,
      kvkk_accepted: Boolean(kvkkAccepted),
      kvkk_version: kvkkVersion,
    }),
  });
}

// 2. Giriş
export function loginUser(email, password) {
  return request('/auth/login', {
    method: 'POST',
    body: JSON.stringify({ email, password }),
  });
}

// 3. Oturum Bilgisi
export function getMe() {
  return request('/auth/me', { method: 'GET' });
}

// 3.b KVKK Açık Rıza Durumu
export function getKVKKConsentStatus() {
  return request('/consent/status', { method: 'GET' });
}

// 3.c KVKK Açık Rıza Onayı Kaydet
export function acceptKVKKConsent(version = 'v1.0') {
  return request('/consent/accept', {
    method: 'POST',
    body: JSON.stringify({ accepted: true, consent_version: version }),
  });
}

// 4. Yönetici - Uzman Oluştur
export function createReferee(fullName, email, password) {
  return request('/admin/referees', {
    method: 'POST',
    body: JSON.stringify({ full_name: fullName, email, password }),
  });
}

// 5. Yönetici - Uzmanları Listele
export function listReferees() {
  return request('/admin/referees', { method: 'GET' });
}

// 5.b Yönetici - 1. Sekme: Genel Bakış
export function getAdminOverview() {
  return request('/admin/overview', { method: 'GET' });
}

// 5.c Yönetici - 2. Sekme: Kelime & Görev Yönetimi Listesi
export function getAdminWords(filter = 'all', query = '', letter = '', limit = 100) {
  const params = new URLSearchParams();
  if (filter) params.set('filter', filter);
  if (query) params.set('q', query);
  if (letter) params.set('letter', letter);
  if (limit) params.set('limit', String(limit));
  return request(`/admin/words?${params.toString()}`, { method: 'GET' });
}

// 5.d Yönetici - 2. Sekme: Kelime Kota / Durum / Acil Görev Güncelle
export function updateAdminWordSetting(signLabel, targetQuota, isDisabled, isUrgent) {
  return request('/admin/words', {
    method: 'PUT',
    body: JSON.stringify({
      sign_label: signLabel,
      target_quota: Number(targetQuota),
      is_disabled: Boolean(isDisabled),
      is_urgent: Boolean(isUrgent),
    }),
  });
}

// 5.e Yönetici - 3. Sekme: Uzman Yetki Durumu Dondur/Aktifleştir
export function updateRefereeStatus(refereeId, isActive) {
  return request(`/admin/referees/${refereeId}/status`, {
    method: 'PATCH',
    body: JSON.stringify({ is_active: Boolean(isActive) }),
  });
}

// 5.f Yönetici - 3. Sekme: Zimmet Kilidi Çöz (Force Unlock)
export function forceUnlockBatch(contributorId) {
  return request(`/admin/batches/${contributorId}/unlock`, { method: 'POST' });
}

// 5.g Yönetici - 3. Sekme: Süresi Dolmuş (72s+) Tüm Zimmetleri Çöz
export function forceUnlockOverdueBatches() {
  return request('/admin/batches/unlock-overdue', { method: 'POST' });
}

// 5.h Yönetici - 4. Sekme: Kullanıcılar & Moderasyon Listesi
export function getAdminUsers(filter = 'all', query = '') {
  const params = new URLSearchParams();
  if (filter) params.set('filter', filter);
  if (query) params.set('q', query);
  return request(`/admin/users?${params.toString()}`, { method: 'GET' });
}

// 5.i Yönetici - 4. Sekme: Doğrudan Müdahale (Admin Overrule)
export function moderateUserByAdmin(userId, action, reason = '') {
  return request(`/admin/users/${userId}/moderate`, {
    method: 'POST',
    body: JSON.stringify({ action, reason }),
  });
}

// 5.j Yönetici - 4. Sekme: Dinamik Jüri Motoru & Sistem Ayarlarını Güncelle
export function updateAdminSystemSettings(defaultSignQuota, jurySize, voteThreshold, lockTimeoutHours = 72) {
  return request('/admin/settings', {
    method: 'PUT',
    body: JSON.stringify({
      default_sign_quota: Number(defaultSignQuota),
      jury_size: Number(jurySize),
      vote_threshold: Number(voteThreshold),
      lock_timeout_hours: Number(lockTimeoutHours),
    }),
  });
}

// 5.k Yönetici - 5. Sekme: Veri Havuzu & Kalıcı Arşiv Paketleri
export function getAdminDataPool({
  signLabel = '',
  filter = 'active_data',
  dominantHand = 'all',
  refereeId = 'all',
  limit = 100,
} = {}) {
  const params = new URLSearchParams();
  if (signLabel) params.set('sign_label', signLabel);
  if (filter) params.set('filter', filter);
  if (dominantHand) params.set('dominant_hand', dominantHand);
  if (refereeId) params.set('referee_id', refereeId);
  if (limit) params.set('limit', String(limit));
  return request(`/admin/datapool?${params.toString()}`, { method: 'GET' });
}

// 5.l Yönetici - 5. Sekme: Etiket Paketindeki Yeni Onaylıları Kalıcı Arşive Kaydet
export function archiveAdminSignPackage(signLabel = 'ALL') {
  return request('/admin/datapool/archive', {
    method: 'POST',
    body: JSON.stringify({ sign_label: signLabel }),
  });
}

// 5.m Yönetici - 5. Sekme: Veri Setini Dışa Aktar (CSV veya ZIP)
export async function exportAdminDataset(format = 'zip', { signLabel = '', status = 'approved', dominantHand = 'all' } = {}) {
  const token = localStorage.getItem('token');
  const params = new URLSearchParams();
  params.set('format', format);
  if (signLabel) params.set('sign_label', signLabel);
  if (status) params.set('status', status);
  if (dominantHand) params.set('dominant_hand', dominantHand);

  const response = await fetch(`${API_BASE}/admin/export?${params.toString()}`, {
    method: 'GET',
    headers: token ? { Authorization: `Bearer ${token}` } : {},
  });

  if (!response.ok) {
    if (response.status === 401 && token) {
      logout();
    }
    const errData = await response.json().catch(() => null);
    throw new Error(errData?.detail || 'Veri seti dışa aktarılırken hata oluştu.');
  }

  const blob = await response.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  const safeLabel = signLabel ? `${signLabel.replace(/[^a-zA-Z0-9çğıöşüÇĞİÖŞÜ_-]+/g, '_')}_` : '';
  a.download = `tid_${safeLabel}arsiv_${new Date().toISOString().slice(0, 10)}.${format}`;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

// 6. Yapay Zeka Ön Kontrol (isteğe bağlı)
export function checkPhotoWithAI(signLabel, imageFile) {
  const formData = new FormData();
  formData.append('sign_label', signLabel);
  formData.append('image', imageFile);
  return request('/submissions/ai-check', { method: 'POST', body: formData });
}

// 7. Fotoğraf Yükleme (Taslak Pakete)
export function uploadSubmission(signLabel, imageFile, aiResult = null, dominantHand = 'right') {
  const formData = new FormData();
  formData.append('sign_label', signLabel);
  formData.append('dominant_hand', dominantHand || 'right');
  formData.append('media_type', 'image');
  formData.append('image', imageFile);
  if (aiResult) {
    formData.append('ai_result', JSON.stringify(aiResult));
  }
  return request('/submissions', { method: 'POST', body: formData });
}

// 7.b Video Yükleme (Taslak Pakete + AI ön kontrol için 3 örnek kare)
export function uploadVideoSubmission(signLabel, videoFile, thumbnailFile = null, durationMs = 0, dominantHand = 'right', aiFrames = []) {
  const formData = new FormData();
  formData.append('sign_label', signLabel);
  formData.append('dominant_hand', dominantHand || 'right');
  formData.append('media_type', 'video');
  formData.append('duration_ms', String(Math.round(durationMs || 0)));
  formData.append('video', videoFile);
  if (thumbnailFile) {
    formData.append('thumbnail', thumbnailFile);
  }
  if (Array.isArray(aiFrames)) {
    for (const frame of aiFrames.slice(0, 3)) {
      if (frame) {
        formData.append('ai_frames', frame);
      }
    }
  }
  return request('/submissions', { method: 'POST', body: formData });
}

// 8. Kullanıcı Yüklemeleri (tüm - geriye uyumluluk)
export function getMySubmissions() {
  return request('/submissions/my', { method: 'GET' });
}

// 9. Kullanıcı İstatistikleri
export function getUserStats() {
  return request('/submissions/stats', { method: 'GET' });
}

// 10. Fotoğrafı Pakette Sakla (Düşük LLM skoruna rağmen koru)
export function confirmSubmission(id) {
  return request(`/submissions/${id}/confirm`, { method: 'POST' });
}

// 11. Gönderi Sil
export function deleteSubmission(id) {
  return request(`/submissions/${id}`, { method: 'DELETE' });
}

// --- Paket (Batch) API ---

// 12. Mevcut Taslak Paketi Getir (fotoğraflarıyla birlikte)
export function getCurrentBatch() {
  return request('/submissions/batch/current', { method: 'GET' });
}

// 13. Paketi Uzmana Gönder
export function submitBatch(batchId) {
  return request('/submissions/batch/submit', {
    method: 'POST',
    body: JSON.stringify({ batch_id: batchId }),
  });
}

// 14. Tüm Paketleri Listele
export function getUserBatches() {
  return request('/submissions/batches', { method: 'GET' });
}

// 15. Belirli Bir Paketin İçeriğini Getir
export function getBatchDetails(batchId) {
  return request(`/submissions/batches/${batchId}`, { method: 'GET' });
}

// --- Uzman API ---

// 16. Uzman - Bekleyen Kullanıcı Paketleri
export function getRefereeBatches() {
  return request('/referee/batches', { method: 'GET' });
}

// 17. Uzman - Paketi Kilitle
export function claimRefereeBatch(userId) {
  return request(`/referee/batches/${userId}/claim`, { method: 'POST' });
}

// 18. Uzman - Paketi Bırak
export function releaseRefereeBatch(userId) {
  return request(`/referee/batches/${userId}/release`, { method: 'POST' });
}

// 19. Uzman - Paketteki Fotoğrafları Getir
export function getRefereeBatchSubmissions(userId) {
  return request(`/referee/batches/${userId}/submissions`, { method: 'GET' });
}

// 20. Uzman - Fotoğrafa Karar Ver
export function reviewSubmissionByReferee(id, decision, note = '') {
  return request(`/referee/submissions/${id}/review`, {
    method: 'POST',
    body: JSON.stringify({ decision, note }),
  });
}

// 21. Uzman - Kullanıcıyı Spama Sevk Et
export function flagUserAsSpam(userId, reason) {
  return request(`/referee/users/${userId}/spam`, {
    method: 'POST',
    body: JSON.stringify({ reason }),
  });
}

// 22. Uzman - Kara Listedeki Kullanıcılar
export function getBlacklistedUsers() {
  return request('/referee/blacklist', { method: 'GET' });
}

// 23. Uzman - Kara Liste Oy
export function voteBlacklistUser(userId, vote, reason = '') {
  return request(`/referee/blacklist/${userId}/vote`, {
    method: 'POST',
    body: JSON.stringify({ vote, reason }),
  });
}

// 24. Sözlük - İşaret Etiketi Arama ve Listeleme
export function searchDictionary(query = '', letter = '', limit = 100) {
  const params = new URLSearchParams();
  if (query) params.set('q', query);
  if (letter) params.set('letter', letter);
  if (limit) params.set('limit', String(limit));
  return request(`/dictionary?${params.toString()}`, { method: 'GET' });
}

