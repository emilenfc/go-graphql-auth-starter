package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds application configuration details.
type Config struct {
	AppEnv         string
	ServerPort     string
	EnableGraphiQL bool

	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	JWTSecret               string
	JWTIssuer               string
	JWTTTLMinutes           int
	PasswordResetTTLMinutes int

	MailHost       string
	MailPort       string
	MailUsername   string
	MailPassword   string
	MailSenderName string

	PasswordResetBaseURL string
}

// LoadConfig reads configuration from .env file.
func LoadConfig() (*Config, error) {
	_ = godotenv.Load(".env")

	jwtTTL, err := getInt("JWT_TTL_MINUTES", 60)
	if err != nil {
		return nil, err
	}
	resetTTL, err := getInt("PASSWORD_RESET_TTL_MINUTES", 30)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		AppEnv:         getOrDefault("APP_ENV", "development"),
		ServerPort:     getOrDefault("SERVER_PORT", "8080"),
		EnableGraphiQL: strings.EqualFold(getOrDefault("ENABLE_GRAPHIQL", "true"), "true"),

		DBHost:     os.Getenv("DB_HOST"),
		DBPort:     getOrDefault("DB_PORT", "5432"),
		DBUser:     os.Getenv("DB_USER"),
		DBPassword: os.Getenv("DB_PASSWORD"),
		DBName:     os.Getenv("DB_NAME"),
		DBSSLMode:  getOrDefault("DB_SSLMODE", "disable"),

		JWTSecret:               os.Getenv("JWT_SECRET"),
		JWTIssuer:               getOrDefault("JWT_ISSUER", "user-mgmt-starter"),
		JWTTTLMinutes:           jwtTTL,
		PasswordResetTTLMinutes: resetTTL,

		MailHost:       os.Getenv("MAIL_HOST"),
		MailPort:       getOrDefault("MAIL_PORT", "587"),
		MailUsername:   os.Getenv("MAIL_USERNAME"),
		MailPassword:   os.Getenv("MAIL_PASSWORD"),
		MailSenderName: getOrDefault("MAIL_SENDER_NAME", "Support"),

		PasswordResetBaseURL: getOrDefault("PASSWORD_RESET_BASE_URL", "http://localhost:3000/reset-password"),
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func (c *Config) validate() error {
	required := map[string]string{
		"DB_HOST":     c.DBHost,
		"DB_USER":     c.DBUser,
		"DB_PASSWORD": c.DBPassword,
		"DB_NAME":     c.DBName,
		"JWT_SECRET":  c.JWTSecret,
	}

	for key, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("missing required environment variable: %s", key)
		}
	}

	if c.MailHost != "" {
		mailRequired := map[string]string{
			"MAIL_USERNAME": c.MailUsername,
			"MAIL_PASSWORD": c.MailPassword,
		}
		for key, value := range mailRequired {
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("missing required mail environment variable: %s", key)
			}
		}
	}

	return nil
}

func getOrDefault(key, defaultValue string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return defaultValue
	}
	return value
}

func getInt(key string, defaultValue int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return defaultValue, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid integer for %s: %w", key, err)
	}
	return value, nil
}
