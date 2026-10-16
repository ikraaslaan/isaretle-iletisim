const API_BASE = '/api';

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
    const errorMsg = data?.detail || 'Sunucu ile iletişim kurulurken bir hata oluştu.';
    throw new Error(errorMsg);
  }

  return data;
}

// 1. Yeni Kullanıcı Kaydı
export function registerUser(fullName, email, password) {
  return request('/auth/register', {
    method: 'POST',
    body: JSON.stringify({ full_name: fullName, email, password }),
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

// 4. Yönetici - Hakem Oluştur
export function createReferee(fullName, email, password) {
  return request('/admin/referees', {
    method: 'POST',
    body: JSON.stringify({ full_name: fullName, email, password }),
  });
}

// 5. Yönetici - Hakemleri Listele
export function listReferees() {
  return request('/admin/referees', { method: 'GET' });
}

// 6. Yapay Zeka Ön Kontrol (isteğe bağlı)
export function checkPhotoWithAI(signLabel, imageFile) {
  const formData = new FormData();
  formData.append('sign_label', signLabel);
  formData.append('image', imageFile);
  return request('/submissions/ai-check', { method: 'POST', body: formData });
}

// 7. Fotoğraf Yükleme (Taslak Pakete)
export function uploadSubmission(signLabel, imageFile, aiResult = null) {
  const formData = new FormData();
  formData.append('sign_label', signLabel);
  formData.append('image', imageFile);
  if (aiResult) {
    formData.append('ai_result', JSON.stringify(aiResult));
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

// 13. Paketi Hakeme Gönder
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

// --- Hakem API ---

// 16. Hakem - Bekleyen Kullanıcı Paketleri
export function getRefereeBatches() {
  return request('/referee/batches', { method: 'GET' });
}

// 17. Hakem - Paketi Kilitle
export function claimRefereeBatch(userId) {
  return request(`/referee/batches/${userId}/claim`, { method: 'POST' });
}

// 18. Hakem - Paketi Bırak
export function releaseRefereeBatch(userId) {
  return request(`/referee/batches/${userId}/release`, { method: 'POST' });
}

// 19. Hakem - Paketteki Fotoğrafları Getir
export function getRefereeBatchSubmissions(userId) {
  return request(`/referee/batches/${userId}/submissions`, { method: 'GET' });
}

// 20. Hakem - Fotoğrafa Karar Ver
export function reviewSubmissionByReferee(id, decision, note = '') {
  return request(`/referee/submissions/${id}/review`, {
    method: 'POST',
    body: JSON.stringify({ decision, note }),
  });
}

// 21. Hakem - Kullanıcıyı Spama Sevk Et
export function flagUserAsSpam(userId, reason) {
  return request(`/referee/users/${userId}/spam`, {
    method: 'POST',
    body: JSON.stringify({ reason }),
  });
}

// 22. Hakem - Kara Listedeki Kullanıcılar
export function getBlacklistedUsers() {
  return request('/referee/blacklist', { method: 'GET' });
}

// 23. Hakem - Kara Liste Oy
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

