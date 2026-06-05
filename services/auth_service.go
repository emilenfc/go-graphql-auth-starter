package services

import (
	"book-app/config"
	"book-app/models"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

type AuthService struct {
	db     *sql.DB
	cfg    *config.Config
	mailer *Mailer
}

type customClaims struct {
	Role  string `json:"role"`
	Email string `json:"email"`
	jwt.RegisteredClaims
}

type userRecord struct {
	models.User
	PasswordHash string
}

func NewAuthService(db *sql.DB, cfg *config.Config, mailer *Mailer) *AuthService {
	return &AuthService{db: db, cfg: cfg, mailer: mailer}
}

func (s *AuthService) Register(ctx context.Context, email, name, password string) (*models.User, string, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	name = strings.TrimSpace(name)

	if err := validateEmailAndPassword(email, password); err != nil {
		return nil, "", err
	}
	if len(name) < 2 {
		return nil, "", fmt.Errorf("name must have at least 2 characters")
	}

	hash, err := hashPassword(password)
	if err != nil {
		return nil, "", err
	}

	query := `INSERT INTO users (email, name, password_hash, role, is_active, email_verified)
		VALUES ($1, $2, $3, 'user', true, false)
		RETURNING id, email, name, role, is_active, email_verified, created_at, updated_at`

	var user models.User
	err = s.db.QueryRowContext(ctx, query, email, name, hash).Scan(
		&user.ID, &user.Email, &user.Name, &user.Role,
		&user.IsActive, &user.EmailVerified, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate") {
			return nil, "", fmt.Errorf("email is already in use")
		}
		return nil, "", fmt.Errorf("failed to create user: %w", err)
	}

	token, err := s.createAccessToken(&user)
	if err != nil {
		return nil, "", err
	}

	return &user, token, nil
}

func (s *AuthService) Login(ctx context.Context, email, password string) (*models.User, string, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" || password == "" {
		return nil, "", fmt.Errorf("email and password are required")
	}

	user, err := s.findUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", fmt.Errorf("invalid credentials")
		}
		return nil, "", err
	}

	if !user.IsActive {
		return nil, "", fmt.Errorf("account is inactive")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, "", fmt.Errorf("invalid credentials")
	}

	token, err := s.createAccessToken(&user.User)
	if err != nil {
		return nil, "", err
	}

	return &user.User, token, nil
}

func (s *AuthService) GetUserByID(ctx context.Context, id int64) (*models.User, error) {
	var user models.User
	query := `SELECT id, email, name, role, is_active, email_verified, created_at, updated_at
		FROM users WHERE id = $1`
	if err := s.db.QueryRowContext(ctx, query, id).Scan(
		&user.ID, &user.Email, &user.Name, &user.Role,
		&user.IsActive, &user.EmailVerified, &user.CreatedAt, &user.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("user not found")
		}
		return nil, fmt.Errorf("failed to fetch user: %w", err)
	}
	return &user, nil
}

func (s *AuthService) ListUsers(ctx context.Context, limit, offset int) (*models.UserPage, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&total); err != nil {
		return nil, fmt.Errorf("failed to count users: %w", err)
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT id, email, name, role, is_active, email_verified, created_at, updated_at
		FROM users ORDER BY id DESC LIMIT $1 OFFSET $2`,
		limit, offset,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch users: %w", err)
	}
	defer rows.Close()

	users := make([]models.User, 0, limit)
	for rows.Next() {
		var u models.User
		if err := rows.Scan(
			&u.ID, &u.Email, &u.Name, &u.Role,
			&u.IsActive, &u.EmailVerified, &u.CreatedAt, &u.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan user: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed during users iteration: %w", err)
	}

	return &models.UserPage{Users: users, Total: total}, nil
}

func (s *AuthService) UpdateProfile(ctx context.Context, userID int64, name string) (*models.User, error) {
	name = strings.TrimSpace(name)
	if len(name) < 2 {
		return nil, fmt.Errorf("name must have at least 2 characters")
	}

	query := `UPDATE users SET name = $1, updated_at = NOW() WHERE id = $2
		RETURNING id, email, name, role, is_active, email_verified, created_at, updated_at`
	var user models.User
	if err := s.db.QueryRowContext(ctx, query, name, userID).Scan(
		&user.ID, &user.Email, &user.Name, &user.Role,
		&user.IsActive, &user.EmailVerified, &user.CreatedAt, &user.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("user not found")
		}
		return nil, fmt.Errorf("failed to update profile: %w", err)
	}

	return &user, nil
}

func (s *AuthService) ChangePassword(ctx context.Context, userID int64, oldPassword, newPassword string) error {
	if err := validatePassword(newPassword); err != nil {
		return err
	}

	var currentHash string
	if err := s.db.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&currentHash); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("user not found")
		}
		return fmt.Errorf("failed to read current password: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(currentHash), []byte(oldPassword)); err != nil {
		return fmt.Errorf("old password is incorrect")
	}

	hash, err := hashPassword(newPassword)
	if err != nil {
		return err
	}

	if _, err := s.db.ExecContext(ctx,
		`UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2`,
		hash, userID,
	); err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}

	return nil
}

func (s *AuthService) RequestPasswordReset(ctx context.Context, email string) error {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" {
		return fmt.Errorf("email is required")
	}

	user, err := s.findUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil // don't reveal whether the email exists
		}
		return fmt.Errorf("failed to lookup user: %w", err)
	}

	rawToken, tokenHash, err := generateResetToken()
	if err != nil {
		return err
	}
	expiresAt := time.Now().UTC().Add(time.Duration(s.cfg.PasswordResetTTLMinutes) * time.Minute)

	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO password_reset_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
		user.ID, tokenHash, expiresAt,
	); err != nil {
		return fmt.Errorf("failed to persist reset token: %w", err)
	}

	if s.mailer == nil || !s.mailer.Enabled() {
		return fmt.Errorf("mail service is not configured")
	}

	resetURL := buildResetURL(s.cfg.PasswordResetBaseURL, rawToken)
	return s.mailer.SendPasswordReset(user.Email, user.Name, resetURL, s.cfg.PasswordResetTTLMinutes)
}

func (s *AuthService) ResetPassword(ctx context.Context, token, newPassword string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return fmt.Errorf("reset token is required")
	}
	if err := validatePassword(newPassword); err != nil {
		return err
	}

	hashedToken := hashResetToken(token)
	now := time.Now().UTC()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	var resetID, userID int64
	err = tx.QueryRowContext(ctx,
		`SELECT id, user_id FROM password_reset_tokens
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2
		ORDER BY created_at DESC LIMIT 1`,
		hashedToken, now,
	).Scan(&resetID, &userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("invalid or expired reset token")
		}
		return fmt.Errorf("failed to validate reset token: %w", err)
	}

	passwordHash, err := hashPassword(newPassword)
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2`,
		passwordHash, userID,
	); err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE password_reset_tokens SET used_at = NOW() WHERE id = $1`,
		resetID,
	); err != nil {
		return fmt.Errorf("failed to mark token as used: %w", err)
	}

	return tx.Commit()
}

// --- Admin operations ---

// SetUserActive activates or deactivates a user. Admins cannot change their own status.
func (s *AuthService) SetUserActive(ctx context.Context, adminID, targetID int64, active bool) (*models.User, error) {
	if adminID == targetID {
		return nil, fmt.Errorf("cannot change your own active status")
	}
	var user models.User
	err := s.db.QueryRowContext(ctx,
		`UPDATE users SET is_active = $1, updated_at = NOW() WHERE id = $2
		RETURNING id, email, name, role, is_active, email_verified, created_at, updated_at`,
		active, targetID,
	).Scan(&user.ID, &user.Email, &user.Name, &user.Role,
		&user.IsActive, &user.EmailVerified, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("user not found")
		}
		return nil, fmt.Errorf("failed to update user: %w", err)
	}
	return &user, nil
}

// DeleteUser permanently removes a user. Admins cannot delete themselves.
func (s *AuthService) DeleteUser(ctx context.Context, adminID, targetID int64) error {
	if adminID == targetID {
		return fmt.Errorf("cannot delete your own account via admin")
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, targetID)
	if err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return fmt.Errorf("user not found")
	}
	return nil
}

// ChangeUserRole updates a user's role. Admins cannot change their own role.
func (s *AuthService) ChangeUserRole(ctx context.Context, adminID, targetID int64, role string) (*models.User, error) {
	if adminID == targetID {
		return nil, fmt.Errorf("cannot change your own role")
	}
	if role != models.RoleUser && role != models.RoleAdmin {
		return nil, fmt.Errorf("invalid role: must be %q or %q", models.RoleUser, models.RoleAdmin)
	}
	var user models.User
	err := s.db.QueryRowContext(ctx,
		`UPDATE users SET role = $1, updated_at = NOW() WHERE id = $2
		RETURNING id, email, name, role, is_active, email_verified, created_at, updated_at`,
		role, targetID,
	).Scan(&user.ID, &user.Email, &user.Name, &user.Role,
		&user.IsActive, &user.EmailVerified, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("user not found")
		}
		return nil, fmt.Errorf("failed to change user role: %w", err)
	}
	return &user, nil
}

// --- internal helpers ---

func (s *AuthService) findUserByEmail(ctx context.Context, email string) (*userRecord, error) {
	query := `SELECT id, email, name, role, is_active, email_verified, created_at, updated_at, password_hash
		FROM users WHERE email = $1 LIMIT 1`
	var u userRecord
	if err := s.db.QueryRowContext(ctx, query, email).Scan(
		&u.ID, &u.Email, &u.Name, &u.Role,
		&u.IsActive, &u.EmailVerified, &u.CreatedAt, &u.UpdatedAt,
		&u.PasswordHash,
	); err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *AuthService) createAccessToken(user *models.User) (string, error) {
	now := time.Now().UTC()
	claims := customClaims{
		Role:  user.Role,
		Email: user.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   fmt.Sprintf("%d", user.ID),
			Issuer:    s.cfg.JWTIssuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(s.cfg.JWTTTLMinutes) * time.Minute)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(s.cfg.JWTSecret))
	if err != nil {
		return "", fmt.Errorf("failed to sign access token: %w", err)
	}
	return signed, nil
}

func validateEmailAndPassword(email, password string) error {
	if !strings.Contains(email, "@") || len(email) < 5 {
		return fmt.Errorf("invalid email address")
	}
	return validatePassword(password)
}

func validatePassword(password string) error {
	if len(password) < 8 {
		return fmt.Errorf("password must have at least 8 characters")
	}
	return nil
}

func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("failed to hash password: %w", err)
	}
	return string(hash), nil
}

func generateResetToken() (raw, hash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("failed to generate reset token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	hash = hashResetToken(raw)
	return raw, hash, nil
}

func hashResetToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func buildResetURL(baseURL, token string) string {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return fmt.Sprintf("%s?token=%s", baseURL, token)
	}
	q := parsed.Query()
	q.Set("token", token)
	parsed.RawQuery = q.Encode()
	return parsed.String()
}
