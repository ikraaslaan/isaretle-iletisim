package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"isaretle-iletisim/backend/internal/api"
	"isaretle-iletisim/backend/internal/config"
	"isaretle-iletisim/backend/internal/database"
	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/repository"
	"isaretle-iletisim/backend/internal/services"
	"isaretle-iletisim/backend/internal/storage"
)

func main() {
	// 1. Yapılandırma ayarlarını (.env) yükle
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("❌ Yapılandırma hatası: %v", err)
	}

	// 2. Veritabanı bağlantısını kur
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	log.Println("⏳ Supabase PostgreSQL bağlantısı kuruluyor...")
	dbPool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("❌ Veritabanı bağlantı hatası: %v", err)
	}
	defer dbPool.Close()
	log.Println("✅ Supabase PostgreSQL bağlantısı başarılı!")

	// 3. Tablo göçlerini (migration) çalıştır
	if err := database.Migrate(context.Background(), dbPool); err != nil {
		log.Fatalf("❌ Migration hatası: %v", err)
	}
	log.Println("✅ Veritabanı tabloları (users) doğrulandı.")

	// Sabit admin hesaplarını tohumla (seed)
	if err := database.SeedAdmins(context.Background(), dbPool); err != nil {
		log.Fatalf("❌ Admin tohumlama hatası: %v", err)
	}

	// 4. Servisler ve Handler'lar
	fileStorage, err := storage.NewFileStorage("./uploads")
	if err != nil {
		log.Fatalf("❌ Dosya depolama hatası: %v", err)
	}

	userRepo := repository.NewUserRepository(dbPool)
	authService := services.NewAuthService(userRepo, cfg.JWTSecret)
	authHandler := api.NewAuthHandler(authService)

	submissionRepo := repository.NewSubmissionRepository(dbPool)
	batchRepo := repository.NewBatchRepository(dbPool)
	aiService := services.NewAIService(cfg.OllamaBaseURL, cfg.OllamaModel)
	dictService, err := services.NewDictionaryService("./data/temiz_sozluk.json")
	if err != nil {
		log.Fatalf("❌ Sözlük dosyası yüklenemedi: %v", err)
	}
	log.Println("✅ İşaret dili sözlüğü (temiz_sozluk.json) belleğe yüklendi.")

	adminRepo := repository.NewAdminRepository(dbPool)
	adminService := services.NewAdminService(userRepo, adminRepo, dictService)
	adminHandler := api.NewAdminHandler(adminService)

	submissionService := services.NewSubmissionService(submissionRepo, batchRepo, fileStorage, aiService, dictService)
	submissionHandler := api.NewSubmissionHandler(submissionService, aiService, dictService)
	batchHandler := api.NewBatchHandler(submissionService)

	refereeRepo := repository.NewRefereeRepository(dbPool)
	refereeService := services.NewRefereeService(refereeRepo)
	refereeHandler := api.NewRefereeHandler(refereeService)


	// 5. HTTP Yönlendirici (ServeMux)
	mux := http.NewServeMux()

	// Yüklenen fotoğrafları servis eden statik dosya sunucusu
	mux.Handle("GET /uploads/", http.StripPrefix("/uploads/", http.FileServer(http.Dir("./uploads"))))

	// Kök endpoint (Tarayıcıdan http://localhost:8000 açıldığında)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"name":"İşaretle İletişim API","status":"running","db":"connected"}`))
	})

	// Sağlık kontrolü endpoint'i (http://localhost:8000/api/health)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok","db":"connected"}`))
	})

	// Kimlik Doğrulama Endpoint'leri (Hem /api/auth/... hem de /auth/... desteklenir)
	mux.HandleFunc("POST /api/auth/register", authHandler.Register)
	mux.HandleFunc("POST /auth/register", authHandler.Register)

	mux.HandleFunc("POST /api/auth/login", authHandler.Login)
	mux.HandleFunc("POST /auth/login", authHandler.Login)

	meHandler := api.AuthMiddleware(cfg.JWTSecret, authHandler.Me)
	mux.HandleFunc("GET /api/auth/me", meHandler)
	mux.HandleFunc("GET /auth/me", meHandler)

	// Yöneticiye Özel Endpoint'ler (Sadece 'admin' rolü erişebilir)
	adminOnly := func(handler http.HandlerFunc) http.HandlerFunc {
		return api.AuthMiddleware(cfg.JWTSecret, api.RequireRole(models.RoleAdmin, handler))
	}

	// 1. Sekme: Genel Bakış
	mux.HandleFunc("GET /api/admin/overview", adminOnly(adminHandler.GetOverview))
	mux.HandleFunc("GET /admin/overview", adminOnly(adminHandler.GetOverview))

	// 2. Sekme: Kelime & Görev Yönetimi
	mux.HandleFunc("GET /api/admin/words", adminOnly(adminHandler.GetWords))
	mux.HandleFunc("GET /admin/words", adminOnly(adminHandler.GetWords))
	mux.HandleFunc("PUT /api/admin/words", adminOnly(adminHandler.UpdateWordSetting))
	mux.HandleFunc("PUT /admin/words", adminOnly(adminHandler.UpdateWordSetting))

	// 3. Sekme: Hakem Yönetimi & Kilit Çözme (Force Unlock)
	mux.HandleFunc("POST /api/admin/referees", adminOnly(adminHandler.CreateReferee))
	mux.HandleFunc("POST /admin/referees", adminOnly(adminHandler.CreateReferee))
	mux.HandleFunc("GET /api/admin/referees", adminOnly(adminHandler.ListReferees))
	mux.HandleFunc("GET /admin/referees", adminOnly(adminHandler.ListReferees))
	mux.HandleFunc("PATCH /api/admin/referees/{id}/status", adminOnly(adminHandler.UpdateRefereeStatus))
	mux.HandleFunc("PATCH /admin/referees/{id}/status", adminOnly(adminHandler.UpdateRefereeStatus))
	mux.HandleFunc("POST /api/admin/batches/{userId}/unlock", adminOnly(adminHandler.ForceUnlockBatch))
	mux.HandleFunc("POST /admin/batches/{userId}/unlock", adminOnly(adminHandler.ForceUnlockBatch))
	mux.HandleFunc("POST /api/admin/batches/unlock-overdue", adminOnly(adminHandler.ForceUnlockOverdueBatches))
	mux.HandleFunc("POST /admin/batches/unlock-overdue", adminOnly(adminHandler.ForceUnlockOverdueBatches))

	// 4. Sekme: Kullanıcılar, Moderasyon & Dinamik Jüri Motoru
	mux.HandleFunc("GET /api/admin/users", adminOnly(adminHandler.GetUsersForModeration))
	mux.HandleFunc("GET /admin/users", adminOnly(adminHandler.GetUsersForModeration))
	mux.HandleFunc("POST /api/admin/users/{id}/moderate", adminOnly(adminHandler.ModerateUser))
	mux.HandleFunc("POST /admin/users/{id}/moderate", adminOnly(adminHandler.ModerateUser))
	mux.HandleFunc("PUT /api/admin/settings", adminOnly(adminHandler.UpdateSystemSettings))
	mux.HandleFunc("PUT /admin/settings", adminOnly(adminHandler.UpdateSystemSettings))

	// 5. Sekme: Veri Havuzu, Kalıcı Arşiv Paketleri & Dışa Aktarma (CSV / ZIP)
	mux.HandleFunc("GET /api/admin/datapool", adminOnly(adminHandler.GetDataPool))
	mux.HandleFunc("GET /admin/datapool", adminOnly(adminHandler.GetDataPool))
	mux.HandleFunc("POST /api/admin/datapool/archive", adminOnly(adminHandler.ArchiveSignPackage))
	mux.HandleFunc("POST /admin/datapool/archive", adminOnly(adminHandler.ArchiveSignPackage))
	mux.HandleFunc("POST /api/admin/submissions/{id}/review", adminOnly(adminHandler.AdminReviewSubmission))
	mux.HandleFunc("POST /admin/submissions/{id}/review", adminOnly(adminHandler.AdminReviewSubmission))
	mux.HandleFunc("GET /api/admin/export", adminOnly(adminHandler.ExportDataset))
	mux.HandleFunc("GET /admin/export", adminOnly(adminHandler.ExportDataset))

	// Hakem ve Yöneticiye Özel Endpoint'ler (Hakem veya Admin erişebilir)
	refereeOrAdmin := func(handler http.HandlerFunc) http.HandlerFunc {
		return api.AuthMiddleware(cfg.JWTSecret, api.RequireAnyRole(handler, models.RoleReferee, models.RoleAdmin))
	}

	// Hakem Değerlendirme, Kullanıcı Havuzu ve Kara Liste Oylama Rotaları
	mux.HandleFunc("GET /api/referee/batches", refereeOrAdmin(refereeHandler.GetPendingBatches))
	mux.HandleFunc("GET /referee/batches", refereeOrAdmin(refereeHandler.GetPendingBatches))

	mux.HandleFunc("POST /api/referee/batches/{userId}/claim", refereeOrAdmin(refereeHandler.ClaimBatch))
	mux.HandleFunc("POST /referee/batches/{userId}/claim", refereeOrAdmin(refereeHandler.ClaimBatch))

	mux.HandleFunc("POST /api/referee/batches/{userId}/release", refereeOrAdmin(refereeHandler.ReleaseBatch))
	mux.HandleFunc("POST /referee/batches/{userId}/release", refereeOrAdmin(refereeHandler.ReleaseBatch))

	mux.HandleFunc("GET /api/referee/batches/{userId}/submissions", refereeOrAdmin(refereeHandler.GetBatchSubmissions))
	mux.HandleFunc("GET /referee/batches/{userId}/submissions", refereeOrAdmin(refereeHandler.GetBatchSubmissions))

	mux.HandleFunc("POST /api/referee/submissions/{id}/review", refereeOrAdmin(refereeHandler.ReviewSubmission))
	mux.HandleFunc("POST /referee/submissions/{id}/review", refereeOrAdmin(refereeHandler.ReviewSubmission))

	mux.HandleFunc("POST /api/referee/users/{userId}/spam", refereeOrAdmin(refereeHandler.FlagUserAsSpam))
	mux.HandleFunc("POST /referee/users/{userId}/spam", refereeOrAdmin(refereeHandler.FlagUserAsSpam))

	mux.HandleFunc("GET /api/referee/blacklist", refereeOrAdmin(refereeHandler.GetBlacklistedUsers))
	mux.HandleFunc("GET /referee/blacklist", refereeOrAdmin(refereeHandler.GetBlacklistedUsers))

	mux.HandleFunc("POST /api/referee/blacklist/{userId}/vote", refereeOrAdmin(refereeHandler.VoteBlacklist))
	mux.HandleFunc("POST /referee/blacklist/{userId}/vote", refereeOrAdmin(refereeHandler.VoteBlacklist))

	// Katılımcı Fotoğraf Yükleme ve Takip Endpoint'leri (Oturum zorunlu)
	authOnly := func(handler http.HandlerFunc) http.HandlerFunc {
		return api.AuthMiddleware(cfg.JWTSecret, handler)
	}

	// Sözlük Etiket Listesi ve Arama Endpoint'i
	mux.HandleFunc("GET /api/dictionary", authOnly(submissionHandler.SearchDictionary))
	mux.HandleFunc("GET /dictionary", authOnly(submissionHandler.SearchDictionary))

	// Yapay Zeka ile Doğrulama (Ollama)
	mux.HandleFunc("POST /api/submissions/ai-check", authOnly(submissionHandler.AICheck))
	mux.HandleFunc("POST /submissions/ai-check", authOnly(submissionHandler.AICheck))

	mux.HandleFunc("POST /api/submissions", authOnly(submissionHandler.Upload))
	mux.HandleFunc("POST /submissions", authOnly(submissionHandler.Upload))

	mux.HandleFunc("GET /api/submissions/my", authOnly(submissionHandler.GetMySubmissions))
	mux.HandleFunc("GET /submissions/my", authOnly(submissionHandler.GetMySubmissions))

	mux.HandleFunc("GET /api/submissions/stats", authOnly(submissionHandler.GetStats))
	mux.HandleFunc("GET /submissions/stats", authOnly(submissionHandler.GetStats))

	mux.HandleFunc("POST /api/submissions/{id}/confirm", authOnly(submissionHandler.ConfirmSubmission))
	mux.HandleFunc("POST /submissions/{id}/confirm", authOnly(submissionHandler.ConfirmSubmission))

	mux.HandleFunc("DELETE /api/submissions/{id}", authOnly(submissionHandler.DeleteSubmission))
	mux.HandleFunc("DELETE /submissions/{id}", authOnly(submissionHandler.DeleteSubmission))

	// Paket (Batch) Yönetimi - Taslak paket görüntüleme ve hakeme gönderme
	mux.HandleFunc("GET /api/submissions/batch/current", authOnly(batchHandler.GetCurrentBatch))
	mux.HandleFunc("GET /submissions/batch/current", authOnly(batchHandler.GetCurrentBatch))

	mux.HandleFunc("POST /api/submissions/batch/submit", authOnly(batchHandler.SubmitBatch))
	mux.HandleFunc("POST /submissions/batch/submit", authOnly(batchHandler.SubmitBatch))

	mux.HandleFunc("GET /api/submissions/batches", authOnly(batchHandler.GetUserBatches))
	mux.HandleFunc("GET /submissions/batches", authOnly(batchHandler.GetUserBatches))

	mux.HandleFunc("GET /api/submissions/batches/{id}", authOnly(batchHandler.GetBatchDetails))
	mux.HandleFunc("GET /submissions/batches/{id}", authOnly(batchHandler.GetBatchDetails))


	// CORS ve URL sonundaki slash (/) işaretini temizleyen ve gelen istekleri loglayan ara yazılım
	var rootHandler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// CORS Başlıkları
		origin := r.Header.Get("Origin")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Accept, Origin, X-Requested-With")
		} else {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Accept, Origin, X-Requested-With")
		}

		// Preflight OPTIONS sorgularını anında 204 No Content ile yanıtla
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		if r.URL.Path != "/" && strings.HasSuffix(r.URL.Path, "/") {
			r.URL.Path = strings.TrimSuffix(r.URL.Path, "/")
		}
		log.Printf("📥 Gelen İstek: [%s] %s", r.Method, r.URL.Path)
		mux.ServeHTTP(w, r)
	})

	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      rootHandler,
		ReadTimeout:  120 * time.Second,
		WriteTimeout: 120 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// 5. Sunucuyu arka planda dinlemeye al
	go func() {
		fmt.Println("====================================================")
		fmt.Printf("🚀 İşaretle İletişim API Başlatıldı!\n")
		fmt.Printf("📍 Adres: http://localhost:%s\n", cfg.Port)
		fmt.Printf("🌍 Ortam: %s\n", cfg.Env)
		fmt.Println("📋 Rotalar:")
		fmt.Println("   - GET  /")
		fmt.Println("   - GET  /api/health")
		fmt.Println("   - POST /api/auth/register")
		fmt.Println("   - POST /api/auth/login")
		fmt.Println("   - GET  /api/auth/me")
		fmt.Println("   - POST /api/admin/referees (Sadece Admin)")
		fmt.Println("   - GET  /api/admin/referees (Sadece Admin)")
		fmt.Println("   - POST /api/submissions (Fotoğraf Yükle)")
		fmt.Println("   - GET  /api/submissions/my (Yüklemelerim)")
		fmt.Println("   - GET  /api/submissions/stats (İstatistiklerim)")
		fmt.Println("====================================================")

		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("❌ Sunucu başlatma hatası: %v", err)
		}
	}()

	// 6. Graceful shutdown (kademeli kapatma)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	log.Println("Sunucu kapatılıyor...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("Zorla kapatma: %v", err)
	}
	log.Println("Sunucu temiz bir şekilde kapatıldı.")
}
