package controller

import (
	"database/sql"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"my-ple-backend/db"
	"my-ple-backend/middleware"
	"my-ple-backend/model"
)

const maxAvatarSize = 1 << 20

var (
	usernamePattern  = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,50}$`)
	emailPattern     = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	phonePattern     = regexp.MustCompile(`^(?:\+62|62|0)8[1-9][0-9]{7,10}$`)
	userIDPattern    = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
	employmentStatus = map[string]bool{"Permanent Employee": true, "Contract Employee": true, "Intern": true}
)

func isAdminRole(role string) bool {
	return strings.EqualFold(strings.TrimSpace(role), "Admin")
}

func canManageUser(actor model.Claims, targetID, currentRole, newRole string) bool {
	if strings.TrimSpace(actor.RoleName) == "" {
		return false
	}
	if isAdminRole(actor.RoleName) {
		return true
	}
	if isAdminRole(currentRole) || isAdminRole(newRole) {
		return false
	}
	if targetID != "" && targetID == actor.ID && newRole != "" && !strings.EqualFold(currentRole, newRole) {
		return false
	}
	return true
}

func validUUID(id string) bool {
	return userIDPattern.MatchString(strings.ToLower(id))
}

func ownsAvatar(id, path string) bool {
	return strings.HasPrefix(path, "/uploads/"+id+".") || strings.HasPrefix(path, "/uploads/"+id+"-")
}

type AuthController struct {
	DB                                     *db.Database
	SessionTTL                             time.Duration
	SecureCookie                           bool
	OnLogout                               func(string)
	loginIPs, loginAccounts, unknownLogins attemptLimiter
}

func NewAuthController(database *db.Database, sessionTTL time.Duration, secureCookie bool) *AuthController {
	return &AuthController{DB: database, SessionTTL: sessionTTL, SecureCookie: secureCookie}
}

func (c *AuthController) Register(w http.ResponseWriter, r *http.Request) {
	var input model.Credentials
	if !DecodeJSON(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Email = strings.TrimSpace(strings.ToLower(input.Email))
	input.Username = strings.TrimSpace(input.Username)

	if len(input.Name) < 2 || len(input.Name) > 100 {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Nama pengguna harus diisi (2-100 karakter)."})
		return
	}
	if !emailPattern.MatchString(input.Email) {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Format email tidak valid."})
		return
	}
	if !usernamePattern.MatchString(input.Username) {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Username tidak valid (3-50 karakter alfanumerik)."})
		return
	}
	if len(input.Password) < 8 {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Password minimal 8 karakter."})
		return
	}
	if input.EmploymentStatus == "" {
		input.EmploymentStatus = "Permanent Employee"
	}
	if !employmentStatus[input.EmploymentStatus] {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Status kepegawaian tidak valid."})
		return
	}

	var role model.Role
	var err error
	if input.RoleID > 0 {
		role, err = c.DB.FindRoleByID(r.Context(), input.RoleID)
	} else if strings.TrimSpace(input.RoleName) != "" {
		role, err = c.DB.FindRoleByName(r.Context(), strings.TrimSpace(input.RoleName))
	} else {
		role, err = c.DB.FindRoleByName(r.Context(), "PMO")
		if err != nil {
			roles, listErr := c.DB.ListRoles(r.Context())
			if listErr == nil && len(roles) > 0 {
				role = roles[0]
				err = nil
			}
		}
	}
	if err != nil {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Role tidak valid atau tidak ditemukan."})
		return
	}
	if current, ok := middleware.GetClaims(r.Context()); !ok || !canManageUser(current, "", "", role.Name) {
		WriteJSON(w, http.StatusForbidden, map[string]string{"error": "Akses ditolak."})
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Terjadi kesalahan pada server."})
		return
	}
	u, err := c.DB.CreateUser(r.Context(), model.User{
		ID:               db.NewID(),
		Name:             input.Name,
		Email:            input.Email,
		RoleID:           role.ID,
		Username:         input.Username,
		PasswordHash:     string(hash),
		JobTitle:         input.JobTitle,
		Salary:           input.Salary,
		Residence:        input.Residence,
		PhoneNumber:      input.PhoneNumber,
		EmploymentStatus: input.EmploymentStatus,
		IsActive:         true,
	})
	if db.UniqueViolation(err) {
		WriteJSON(w, http.StatusConflict, map[string]string{"error": "Username atau email sudah terdaftar."})
		return
	}
	if err != nil {
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Terjadi kesalahan pada server."})
		return
	}
	u.RoleName = role.Name
	WriteJSON(w, http.StatusCreated, map[string]any{"user": model.PublicUser(u)})
}

func (c *AuthController) allowLoginAccount(id, identifier string, now time.Time) bool {
	if id == "" {
		return c.unknownLogins.allow(middleware.HashToken(strings.ToLower(identifier)), 5, now)
	}
	return c.loginAccounts.allow(id, 5, now)
}

func loginLimited(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "60")
	WriteJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Terlalu banyak percobaan login. Coba lagi dalam satu menit."})
}

func (c *AuthController) Login(w http.ResponseWriter, r *http.Request) {
	if !c.loginIPs.allow(peerIP(r.RemoteAddr), 60, time.Now()) {
		loginLimited(w)
		return
	}
	var input model.Credentials
	if !DecodeJSON(w, r, &input) {
		return
	}
	identifier := strings.TrimSpace(input.Username)
	if identifier == "" {
		identifier = strings.TrimSpace(input.Email)
	}
	u, err := c.DB.FindUser(r.Context(), identifier)
	if !c.allowLoginAccount(u.ID, identifier, time.Now()) {
		loginLimited(w)
		return
	}
	if err != nil || !u.IsActive || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(input.Password)) != nil {
		WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "Username/email atau password salah."})
		return
	}
	token, tokenHash, err := middleware.NewSessionToken()
	if err != nil || c.DB.CreateSession(r.Context(), u.ID, tokenHash, time.Now().Add(c.SessionTTL)) != nil {
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Terjadi kesalahan pada server."})
		return
	}
	http.SetCookie(w, &http.Cookie{Name: middleware.SessionCookie, Value: token, Path: "/", HttpOnly: true, Secure: c.SecureCookie, SameSite: http.SameSiteLaxMode})
	WriteJSON(w, http.StatusOK, map[string]any{"user": model.PublicUser(u)})
}

func (c *AuthController) Logout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(middleware.SessionCookie)
	if err == nil {
		if err := c.DB.RevokeSession(r.Context(), middleware.HashToken(cookie.Value)); err != nil {
			WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Gagal keluar. Coba lagi."})
			return
		}
		if current, ok := middleware.GetClaims(r.Context()); ok && c.OnLogout != nil {
			c.OnLogout(current.SessionID)
		}
	}
	http.SetCookie(w, &http.Cookie{Name: middleware.SessionCookie, Path: "/", HttpOnly: true, Secure: c.SecureCookie, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

func (c *AuthController) Profile(w http.ResponseWriter, r *http.Request, userID string) {
	u, err := c.DB.FindUserByID(r.Context(), userID)
	if err != nil {
		WriteJSON(w, http.StatusNotFound, map[string]string{"error": "Pengguna tidak ditemukan."})
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"user": model.PublicUser(u)})
}

func (c *AuthController) UpdateProfile(w http.ResponseWriter, r *http.Request, userID string) {
	var input model.UpdateProfileInput
	if !DecodeStrictJSON(w, r, &input) {
		return
	}
	input.Residence = strings.TrimSpace(input.Residence)
	input.PhoneNumber = strings.TrimSpace(input.PhoneNumber)
	cleanPhone := strings.NewReplacer(" ", "", "-", "").Replace(input.PhoneNumber)
	if len(input.Residence) > 255 || len(input.PhoneNumber) > 50 || !phonePattern.MatchString(cleanPhone) {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Nomor telepon atau alamat tidak valid."})
		return
	}

	u, err := c.DB.UpdateUserProfile(r.Context(), userID, input)
	if db.UniqueViolation(err) {
		WriteJSON(w, http.StatusConflict, map[string]string{"error": "Email sudah digunakan oleh pengguna lain."})
		return
	}
	if err != nil {
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal memperbarui profil pengguna."})
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"message": "Employee profile updated successfully.",
		"user":    model.PublicUser(u),
	})
}

func (c *AuthController) Roles(w http.ResponseWriter, r *http.Request) {
	roles, err := c.DB.ListRoles(r.Context())
	if err != nil {
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal memuat data role."})
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"roles": roles})
}

func (c *AuthController) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := c.DB.ListUsers(r.Context())
	if err != nil {
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal memuat pengguna."})
		return
	}
	result := make([]map[string]any, len(users))
	for i, user := range users {
		result[i] = model.PublicUser(user)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"users": result})
}

func (c *AuthController) UpdateUser(w http.ResponseWriter, r *http.Request, id string) {
	if !validUUID(id) {
		WriteJSON(w, http.StatusNotFound, map[string]string{"error": "Pengguna tidak ditemukan."})
		return
	}
	var input model.UpdateUserInput
	if !DecodeJSON(w, r, &input) {
		return
	}
	input.Name, input.Email, input.Username = strings.TrimSpace(input.Name), strings.TrimSpace(strings.ToLower(input.Email)), strings.TrimSpace(input.Username)
	if input.AvatarURL != "" && !ownsAvatar(id, input.AvatarURL) {
		input.AvatarURL = ""
	}
	if len(input.Name) < 2 || !emailPattern.MatchString(input.Email) || !usernamePattern.MatchString(input.Username) || input.RoleID < 1 || input.Salary < 0 || !employmentStatus[input.EmploymentStatus] {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Data pengguna tidak valid."})
		return
	}
	targetRole, err := c.DB.FindRoleByID(r.Context(), input.RoleID)
	if err != nil {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Role tidak valid."})
		return
	}
	existing, err := c.DB.FindUserByID(r.Context(), id)
	if err != nil {
		WriteJSON(w, http.StatusNotFound, map[string]string{"error": "Pengguna tidak ditemukan."})
		return
	}
	if current, ok := middleware.GetClaims(r.Context()); !ok || !canManageUser(current, id, existing.RoleName, targetRole.Name) {
		WriteJSON(w, http.StatusForbidden, map[string]string{"error": "Akses ditolak."})
		return
	}
	passwordHash := ""
	if input.Password != "" {
		if len(input.Password) < 8 {
			WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Password minimal 8 karakter."})
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
		if err != nil {
			WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Terjadi kesalahan pada server."})
			return
		}
		passwordHash = string(hash)
	}
	u, err := c.DB.UpdateUser(r.Context(), id, input, passwordHash)
	if db.UniqueViolation(err) {
		WriteJSON(w, http.StatusConflict, map[string]string{"error": "Username atau email sudah terdaftar."})
		return
	}
	if err != nil {
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal memperbarui pengguna."})
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"user": model.PublicUser(u)})
}

func validateAvatarImage(file io.ReadSeeker) (string, bool) {
	cfg, format, err := image.DecodeConfig(io.LimitReader(file, maxAvatarSize+1))
	ext := map[string]string{"jpeg": "jpg", "png": "png", "gif": "gif"}[format]
	if err != nil || ext == "" || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 2048 || cfg.Height > 2048 {
		return "", false
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", false
	}
	if _, actual, err := image.Decode(io.LimitReader(file, maxAvatarSize+1)); err != nil || actual != format {
		return "", false
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", false
	}
	return ext, true
}

func (c *AuthController) UploadAvatar(w http.ResponseWriter, r *http.Request, id string) {
	if !userIDPattern.MatchString(id) {
		WriteJSON(w, http.StatusNotFound, map[string]string{"error": "Pengguna tidak ditemukan."})
		return
	}
	previous, err := c.DB.FindUserByID(r.Context(), id)
	if err != nil {
		WriteJSON(w, http.StatusNotFound, map[string]string{"error": "Pengguna tidak ditemukan."})
		return
	}
	if current, ok := middleware.GetClaims(r.Context()); !ok || (id != current.ID && !canManageUser(current, id, previous.RoleName, "")) {
		WriteJSON(w, http.StatusForbidden, map[string]string{"error": "Akses ditolak."})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAvatarSize+10240)
	if err := r.ParseMultipartForm(maxAvatarSize + 10240); err != nil {
		WriteJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "Ukuran foto maksimal 1 MB."})
		return
	}
	file, header, err := r.FormFile("avatar")
	if err != nil || header.Size > maxAvatarSize {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Pilih foto berukuran maksimal 1 MB."})
		return
	}
	defer file.Close()
	ext, ok := validateAvatarImage(file)
	if !ok {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "File harus berupa gambar JPEG, PNG, atau GIF yang valid (maksimal 2048 × 2048 piksel)."})
		return
	}
	dir := os.Getenv("UPLOAD_DIR")
	if dir == "" {
		dir = "upload"
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal menyimpan foto."})
		return
	}
	name := fmt.Sprintf("%s-%s.%s", id, db.NewID(), ext)
	tmp, err := os.CreateTemp(dir, ".avatar-*")
	if err != nil {
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal menyimpan foto."})
		return
	}
	_, copyErr := io.Copy(tmp, io.LimitReader(file, maxAvatarSize+1))
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil {
		os.Remove(tmp.Name())
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal menyimpan foto."})
		return
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
		os.Remove(tmp.Name())
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal menyimpan foto."})
		return
	}
	u, err := c.DB.UpdateAvatar(r.Context(), id, "/uploads/"+name)
	if err != nil {
		os.Remove(filepath.Join(dir, name))
		WriteJSON(w, http.StatusNotFound, map[string]string{"error": "Pengguna tidak ditemukan."})
		return
	}
	if ownsAvatar(id, previous.AvatarURL) && previous.AvatarURL != u.AvatarURL {
		_ = os.Remove(filepath.Join(dir, filepath.Base(previous.AvatarURL)))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"user": model.PublicUser(u)})
}

func (c *AuthController) DeleteUser(w http.ResponseWriter, r *http.Request, id string) {
	if !validUUID(id) {
		WriteJSON(w, http.StatusNotFound, map[string]string{"error": "Pengguna tidak ditemukan."})
		return
	}
	current, ok := middleware.GetClaims(r.Context())
	if !ok {
		WriteJSON(w, http.StatusForbidden, map[string]string{"error": "Akses ditolak."})
		return
	}
	if !isAdminRole(current.RoleName) {
		existing, err := c.DB.FindUserByID(r.Context(), id)
		if err != nil {
			WriteJSON(w, http.StatusNotFound, map[string]string{"error": "Pengguna tidak ditemukan."})
			return
		}
		if !canManageUser(current, id, existing.RoleName, "") {
			WriteJSON(w, http.StatusForbidden, map[string]string{"error": "Akses ditolak."})
			return
		}
	}
	if err := c.DB.DeleteUser(r.Context(), id); err != nil {
		if err == db.ErrUserHasReports {
			WriteJSON(w, http.StatusConflict, map[string]string{"error": "Pengguna memiliki laporan aktif. Nonaktifkan akun atau tunggu arsip dan reset mingguan sebelum menghapus."})
			return
		}
		if err != sql.ErrNoRows {
			log.Printf("delete user %s: %v", id, err)
			WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal menghapus pengguna."})
			return
		}
		WriteJSON(w, http.StatusNotFound, map[string]string{"error": "Pengguna tidak ditemukan."})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *AuthController) UpdateLanguage(w http.ResponseWriter, r *http.Request, userID string) {
	var input struct {
		Language string `json:"language"`
	}
	if !DecodeStrictJSON(w, r, &input) {
		return
	}
	if input.Language != "id" && input.Language != "en" {
		WriteJSON(w, 400, map[string]string{"error": "Bahasa tidak valid.", "code": "invalid_language"})
		return
	}
	user, err := c.DB.UpdateUserLanguage(r.Context(), userID, input.Language)
	if err != nil {
		WriteJSON(w, 500, map[string]string{"error": "Gagal menyimpan bahasa.", "code": "language_save_failed"})
		return
	}
	WriteJSON(w, 200, map[string]any{"user": model.PublicUser(user)})
}
