package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"netflix-household-validator/internal/logging"
	"netflix-household-validator/internal/models"

	"go.yaml.in/yaml/v3"
)

// Load reads the configuration from the specified YAML file and returns a Config struct
func Load(filepath string) (*models.Config, error) {
	var cfg models.Config

	// Load YAML (optional)
	if filepath != "" {
		data, err := os.ReadFile(filepath)
		if err != nil {
			return nil, err
		}

		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return nil, err
		}
		warnUnknownKeys(data)
	}

	// Override with environment variables if set
	overrideFromEnv(&cfg)
	if value := os.Getenv("DRY_RUN"); value != "" {
		dryRun, err := strconv.ParseBool(value)
		if err != nil {
			return nil, fmt.Errorf("invalid DRY_RUN %q: expected true or false", value)
		}
		cfg.DryRun = dryRun
	}
	if err := loadPasswordFile(&cfg); err != nil {
		return nil, err
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// warnUnknownKeys reports typos and obsolete keys without refusing to start:
// configurations written for older versions must keep working.
func warnUnknownKeys(data []byte) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var ignored models.Config
	if err := decoder.Decode(&ignored); err != nil && !errors.Is(err, io.EOF) {
		logging.Log.Warnf("Ignoring unknown configuration keys: %v", err)
	}
}

// overrideFromEnv checks for specific environment variables and overrides the corresponding fields in the Config struct if they are set
func overrideFromEnv(cfg *models.Config) {
	setString(&cfg.TargetFrom, "TARGET_FROM")
	setString(&cfg.TargetSubject, "TARGET_SUBJECT")
	setList(&cfg.TargetSubjects, "TARGET_SUBJECTS")
	setList(&cfg.SuccessPhrases, "SUCCESS_PHRASES")
	setString(&cfg.AlertWebhook, "ALERT_WEBHOOK")
	setString(&cfg.AuthServID, "AUTH_SERV_ID")

	setString(&cfg.Email.Imap, "EMAIL_IMAP")
	setString(&cfg.Email.Login, "EMAIL_LOGIN")
	setString(&cfg.Email.Password, "EMAIL_PASSWORD")
	setString(&cfg.Email.MailBox, "EMAIL_MAILBOX")
}

// setString checks if the specified environment variable is set and not empty, and if so, assigns its value to the provided string pointer
func setString(field *string, envKey string) {
	if v, ok := os.LookupEnv(envKey); ok && v != "" {
		*field = v
	}
}

// loadPasswordFile reads the password from EMAIL_PASSWORD_FILE (Docker secrets)
// unless EMAIL_PASSWORD is set.
func loadPasswordFile(cfg *models.Config) error {
	path := os.Getenv("EMAIL_PASSWORD_FILE")
	if path == "" || os.Getenv("EMAIL_PASSWORD") != "" {
		return nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read EMAIL_PASSWORD_FILE: %w", err)
	}
	cfg.Email.Password = strings.TrimRight(string(data), "\r\n")
	return nil
}

// setList reads a "|" separated list from the environment.
func setList(field *[]string, envKey string) {
	if v := os.Getenv(envKey); v != "" {
		*field = strings.Split(v, "|")
	}
}
