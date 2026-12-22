package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"my-ple-backend/controller"
	"my-ple-backend/db"
	"my-ple-backend/email"
	"my-ple-backend/middleware"
	"my-ple-backend/notification"
	"my-ple-backend/realtime"
)

func newHandler(database *db.Database, corsOrigin string, contexts ...context.Context) http.Handler {
	sessionTTL, err := time.ParseDuration(envOr("SESSION_TTL", "8h"))
	if err != nil || sessionTTL <= 0 {
		sessionTTL = 8 * time.Hour
	}
	secureCookie := strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true") || strings.EqualFold(os.Getenv("APP_ENV"), "production")
	authCtrl := controller.NewAuthController(database, sessionTTL, secureCookie)
	hub := realtime.NewHub(corsOrigin)
	authCtrl.OnLogout = hub.CloseSession
	notifications := &notification.Service{DB: database, Hub: hub}
	if database != nil && len(contexts) > 0 {
		go notifications.Relay(contexts[0], os.Getenv("DATABASE_URL"))
	}
	protected := middleware.RequireAuth(database, changeEvents(protectedHandler(database, authCtrl, notifications), notifications))
	guestRoutes := controller.FinanceGuestRoutes(database, corsOrigin, secureCookie, email.SendFinanceGuest, func(ctx context.Context, project int64) {
		notifications.Changed(ctx, "finance-guests.changed", 0, strconv.FormatInt(project, 10), 0)
	})
	publicCash := controller.PublicCashRequests(database)
	var aiSnapshot http.Handler
	var aiImport http.Handler
	if database != nil {
		aiSnapshot = controller.NewAISnapshotHandler(database)
		aiImport = controller.NewAIImportHandler(database)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/internal/ai/") {
			if r.URL.Path == "/internal/ai/v1/drafts/import" || strings.HasPrefix(r.URL.Path, "/internal/ai/v1/analyses/") {
				if aiImport == nil {
					http.Error(w, "AI import unavailable", http.StatusServiceUnavailable)
					return
				}
				aiImport.ServeHTTP(w, r)
				return
			}
			if aiSnapshot == nil {
				http.Error(w, "AI snapshot unavailable", http.StatusServiceUnavailable)
				return
			}
			aiSnapshot.ServeHTTP(w, r)
			return
		}
		w.Header().Add("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Origin", corsOrigin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, If-Match")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("Origin") != "" && r.Header.Get("Origin") != corsOrigin {
			controller.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "Origin tidak diizinkan."})
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/health" {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if database == nil || database.Conn == nil || database.Conn.PingContext(ctx) != nil {
				controller.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable", "database": "unavailable"})
				return
			}
			controller.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "database": "configured"})
			return
		}
		if database == nil {
			controller.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Database belum dikonfigurasi."})
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/ws/notifications" {
			hub.ServeHTTP(database, w, r)
			return
		}

		switch {
		case r.URL.Path == "/public/cash-requests":
			publicCash.ServeHTTP(w, r)
			return
		case r.Method == http.MethodPost && r.URL.Path == "/auth/login":
			authCtrl.Login(w, r)
			return
		}
		if _, pattern := guestRoutes.Handler(r); pattern != "" {
			guestRoutes.ServeHTTP(w, r)
			return
		}
		protected.ServeHTTP(w, r)
	})
}

// ponytail: unified protected routing for reports and employee profile
func protectedHandler(database *db.Database, authCtrl *controller.AuthController, notificationService *notification.Service) http.Handler {
	feedback := controller.FeedbackHandler(email.SendFeedback)
	weeklyCtrl := controller.NewWeeklyController(database)
	jobCtrl := &controller.JobController{DB: database}
	checklistCtrl := &controller.DocumentChecklistController{DB: database}
	lessonsCtrl := &controller.LessonsLearnedController{DB: database}
	hermesChat := controller.NewHermesChatController(database)
	billingCtrl := &controller.BillingDocumentsController{DB: database}
	zoomCtrl := &controller.ZoomBookingController{DB: database, Notifications: notificationService}
	zoomResourceCtrl := &controller.ZoomResourceController{DB: database}
	notificationCtrl := &controller.NotificationController{DB: database}
	leaveCtrl := &controller.LeaveController{DB: database, Notifications: notificationService}
	overtimeCtrl := &controller.OvertimeController{DB: database, Notifications: notificationService}
	attendanceCtrl := controller.NewAttendanceController(database)
	workspaceCtrl := &controller.WorkspaceController{DB: database, Notifications: notificationService}
	aiPlans := &controller.AIPlansController{DB: database}
	aiAnalyses := &controller.AIAnalysesController{DB: database}
	uploadDir := envOr("UPLOAD_DIR", "upload")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current, ok := middleware.GetClaims(r.Context())
		if !ok {
			controller.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "Autentikasi diperlukan."})
			return
		}
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/uploads/") {
			name := strings.TrimPrefix(r.URL.Path, "/uploads/")
			if name == "" || strings.HasPrefix(name, ".") || strings.ContainsAny(name, `/\`) {
				http.NotFound(w, r)
				return
			}
			full := filepath.Join(uploadDir, name)
			info, err := os.Stat(full)
			if err != nil || info.IsDir() {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "private, max-age=300")
			http.ServeFile(w, r, full)
			return
		}
		if r.URL.Path == "/finance/cash-requests" || strings.HasPrefix(r.URL.Path, "/finance/cash-requests/") {
			controller.FinanceCashRequests(database, w, r, current.RoleName)
			return
		}
		if r.URL.Path == "/finance/cash-expenses" {
			controller.FinanceCashExpenses(database, w, r, current.RoleName)
			return
		}
		if r.URL.Path == "/finance/inventory" || strings.HasPrefix(r.URL.Path, "/finance/inventory/") {
			controller.FinanceInventory(database, w, r, current.RoleName)
			return
		}
		if r.URL.Path == "/finance/journal" || strings.HasPrefix(r.URL.Path, "/finance/journal/") {
			controller.FinanceJournal(database, w, r, current.RoleName)
			return
		}
		if projectPath, ok := strings.CutPrefix(r.URL.Path, "/finance/projects/"); ok {
			projectID, rest, _ := strings.Cut(projectPath, "/")
			if rest == "entries" || strings.HasPrefix(rest, "entries/") {
				controller.FinanceProjectEntries(database, w, r, current.RoleName, projectID, rest)
				return
			}
		}
		if r.URL.Path == "/finance/projects" || strings.HasPrefix(r.URL.Path, "/finance/projects/") {
			controller.FinanceProjects(database, w, r, current.RoleName)
			return
		}
		if r.URL.Path == "/feedback" {
			feedback.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/desktop-push" {
			controller.DesktopPush(database, w, r, current.ID)
			return
		}
		if r.URL.Path == "/hermes/chat" {
			hermesChat.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/ai-plans/") {
			aiPlans.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/ai-analyses/") {
			aiAnalyses.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/attendance" || strings.HasPrefix(r.URL.Path, "/attendance/") {
			attendanceCtrl.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/document-checklists" || strings.HasPrefix(r.URL.Path, "/document-checklists/") {
			checklistCtrl.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/lessons-learned" || strings.HasPrefix(r.URL.Path, "/lessons-learned/") {
			lessonsCtrl.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/billing-documents" || strings.HasPrefix(r.URL.Path, "/billing-documents/") {
			billingCtrl.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/leave-requests" || strings.HasPrefix(r.URL.Path, "/leave-requests/") {
			leaveCtrl.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/overtime-sheets/") || r.URL.Path == "/overtime-approvals" || strings.HasPrefix(r.URL.Path, "/overtime-approvals/") {
			overtimeCtrl.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/jobs" || strings.HasPrefix(r.URL.Path, "/jobs/") {
			jobCtrl.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/workspaces" || strings.HasPrefix(r.URL.Path, "/workspaces/") || strings.HasPrefix(r.URL.Path, "/work-items/") || strings.HasPrefix(r.URL.Path, "/workspace-pages/") {
			workspaceCtrl.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodGet && (r.URL.Path == "/me" || r.URL.Path == "/auth/me" || r.URL.Path == "/api/auth/me") {
			authCtrl.Profile(w, r, current.ID)
			return
		}
		if r.Method == http.MethodPost && (r.URL.Path == "/auth/logout" || r.URL.Path == "/api/auth/logout") {
			authCtrl.Logout(w, r)
			return
		}
		if r.Method == http.MethodPatch && r.URL.Path == "/profile/language" {
			authCtrl.UpdateLanguage(w, r, current.ID)
			return
		}
		if (r.Method == http.MethodGet) && r.URL.Path == "/profile" {
			authCtrl.Profile(w, r, current.ID)
			return
		}
		if (r.Method == http.MethodPut || r.Method == http.MethodPost || r.Method == http.MethodPatch) && r.URL.Path == "/profile" {
			authCtrl.UpdateProfile(w, r, current.ID)
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/profile/avatar" {
			authCtrl.UploadAvatar(w, r, current.ID)
			return
		}
		if strings.EqualFold(current.RoleName, "Admin") || strings.EqualFold(current.RoleName, "Management") || strings.EqualFold(current.RoleName, "HR") {
			if r.Method == http.MethodGet && r.URL.Path == "/roles" {
				authCtrl.Roles(w, r)
				return
			}
			if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/users/") && strings.HasSuffix(r.URL.Path, "/avatar") {
				authCtrl.UploadAvatar(w, r, strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/users/"), "/avatar"))
				return
			}
			if r.URL.Path == "/users" {
				if r.Method == http.MethodGet {
					authCtrl.ListUsers(w, r)
					return
				}
				if r.Method == http.MethodPost {
					authCtrl.Register(w, r)
					return
				}
			}
			if strings.HasPrefix(r.URL.Path, "/users/") {
				id := strings.TrimPrefix(r.URL.Path, "/users/")
				if id == "" {
					controller.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "Endpoint tidak ditemukan."})
					return
				}
				if r.Method == http.MethodPatch || r.Method == http.MethodPut {
					authCtrl.UpdateUser(w, r, id)
					return
				}
				if r.Method == http.MethodDelete {
					if id == current.ID {
						controller.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Anda tidak dapat menghapus akun sendiri."})
						return
					}
					authCtrl.DeleteUser(w, r, id)
					return
				}
			}
		}
		if r.URL.Path == "/roles" || r.URL.Path == "/users" || strings.HasPrefix(r.URL.Path, "/users/") {
			controller.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "Akses ditolak."})
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/dashboard" {
			name := current.Name
			if name == "" {
				name = current.Username
			}
			controller.WriteJSON(w, http.StatusOK, map[string]any{
				"greeting": "Halo, " + name,
				"menus": []map[string]string{
					{"id": "attendance", "name": "Absensi"},
					{"id": "weekly-progress", "name": "Weekly Progress"},
					{"id": "zoom-booking", "name": "Booking Zoom"},
					{"id": "workspace", "name": "Team Workspace"},
				},
			})
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/notifications" {
			notificationCtrl.List(w, r)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/notifications/unread-count" {
			notificationCtrl.UnreadCount(w, r)
			return
		}
		if r.Method == http.MethodPatch && r.URL.Path == "/notifications/read-all" {
			notificationCtrl.MarkAllRead(w, r)
			return
		}
		if r.Method == http.MethodPatch && r.URL.Path == "/notifications/dismiss-read" {
			notificationCtrl.DismissRead(w, r)
			return
		}
		if r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/notifications/") {
			notificationCtrl.Update(w, r)
			return
		}
		if r.URL.Path == "/zoom-bookings" {
			if r.Method == http.MethodGet {
				zoomCtrl.List(w, r)
				return
			}
			if r.Method == http.MethodPost {
				zoomCtrl.Create(w, r)
				return
			}
		}
		if r.Method == http.MethodGet && r.URL.Path == "/zoom-resources" {
			zoomResourceCtrl.List(w, r)
			return
		}
		if (r.Method == http.MethodPut || r.Method == http.MethodPatch) && strings.HasPrefix(r.URL.Path, "/zoom-resources/") {
			id, err := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/zoom-resources/"))
			if err == nil {
				zoomResourceCtrl.Update(w, r, id)
				return
			}
		}
		if strings.HasPrefix(r.URL.Path, "/zoom-bookings/") {
			id := strings.TrimPrefix(r.URL.Path, "/zoom-bookings/")
			if id != "" && !strings.Contains(id, "/") {
				if r.Method == http.MethodPut || r.Method == http.MethodPatch {
					zoomCtrl.Update(w, r, id)
					return
				}
				if r.Method == http.MethodDelete {
					zoomCtrl.Delete(w, r, id)
					return
				}
			}
		}
		if r.Method == http.MethodGet && (r.URL.Path == "/reports/history" || strings.HasPrefix(r.URL.Path, "/reports/history/")) {
			weeklyCtrl.History(w, r)
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/reports" {
			weeklyCtrl.Create(w, r)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/reports" {
			weeklyCtrl.List(w, r)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/reports.pdf" {
			weeklyCtrl.ExportPDF(w, r)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/reports.docx" {
			weeklyCtrl.ExportDOCX(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/reports/") {
			id := strings.TrimPrefix(r.URL.Path, "/reports/")
			if id == "" || strings.Contains(id, "/") {
				controller.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "Endpoint tidak ditemukan."})
				return
			}
			if r.Method == http.MethodPut || r.Method == http.MethodPatch {
				weeklyCtrl.Update(w, r, id)
				return
			}
			if r.Method == http.MethodDelete {
				weeklyCtrl.Delete(w, r, id)
				return
			}
		}
		controller.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "Endpoint tidak ditemukan."})
	})
}

func main() {
	loadDotEnv(".env")
	if len(os.Args) == 2 && os.Args[1] == "email-audit" {
		if err := runEmailAudit(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	var database *db.Database
	if url := os.Getenv("DATABASE_URL"); url != "" {
		conn, err := sql.Open("pgx", url)
		if err != nil {
			panic(err)
		}
		conn.SetMaxOpenConns(25)
		conn.SetMaxIdleConns(10)
		conn.SetConnMaxLifetime(30 * time.Minute)
		if err := conn.Ping(); err != nil {
			panic(err)
		}
		database = db.NewDatabase(conn)
		if err := database.Migrate(context.Background()); err != nil {
			panic(fmt.Errorf("database migration failed: %w", err))
		} else {
			fmt.Println("Database schema auto-migrated successfully.")
		}
		stopCleanup := startCleanup(database)
		defer conn.Close()
		defer stopCleanup()
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	fmt.Printf("my-ple backend listening on http://localhost:%s\n", port)
	shutdown, stopSignal := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignal()
	server := &http.Server{Addr: ":" + port, Handler: newHandler(database, envOr("FRONTEND_ORIGIN", "http://localhost:5173"), shutdown)}
	go func() {
		<-shutdown.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}()
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		panic(err)
	}
}

func startCleanup(database *db.Database) func() {
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	workers.Go(func() { notification.RunDesktopPush(ctx, database) })
	workers.Go(func() { (&notification.ZoomEmailWorker{DB: database}).Start(ctx) })
	workers.Go(func() { notification.NewAttendanceReminderService(database).Start(ctx) })

	workers.Go(func() {
		timer := time.NewTimer(time.Until(time.Now().Truncate(time.Minute).Add(time.Minute)))
		defer timer.Stop()
		weekly := controller.NewWeeklyLifecycle(database)
		changes := notification.Service{DB: database}
		runMinuteTasks := func() {
			divisions, err := database.ArchiveDoneWorkItems(ctx)
			if err != nil {
				fmt.Printf("Workspace auto-archive error: %v\n", err)
			} else {
				for _, division := range divisions {
					changes.Changed(ctx, "workspace.changed", division, "", 0)
				}
			}
			if err := database.AutoClockOut(ctx); err != nil {
				fmt.Printf("Attendance auto clock-out error: %v\n", err)
			}
			if err := weekly.Run(ctx, time.Now()); err != nil {
				fmt.Printf("Weekly lifecycle error: %v\n", err)
			}
		}
		runMinuteTasks() // Catch up all completed periods after downtime.
		lastCleanup := time.Time{}
		for {
			select {
			case <-timer.C:
				runMinuteTasks()
				timer.Reset(time.Until(time.Now().Truncate(time.Minute).Add(time.Minute)))
				if time.Since(lastCleanup) < time.Hour {
					continue
				}
				lastCleanup = time.Now()
				if _, err := database.DeleteExpiredSessions(ctx); err != nil {
					fmt.Printf("Warning: session cleanup error: %v\n", err)
				}
				if deleted, err := database.DeleteExpiredNotifications(ctx); err != nil {
					fmt.Printf("Warning: notification cleanup error: %v\n", err)
				} else if deleted > 0 {
					fmt.Printf("Deleted %d expired notifications.\n", deleted)
				}
			case <-ctx.Done():
				return
			}
		}
	})
	return func() { cancel(); workers.Wait() }
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
