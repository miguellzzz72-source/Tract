package main

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/internal/mailer"
)

// consoleMailFromConfig builds what sends the console's email, or nil when the deployment
// has not set it up. Half a configuration is an error: somebody who forgot their password
// is the worst person to find out that no message was ever going to come.
func consoleMailFromConfig(cfg *config.Configuration) (*mailer.SMTP, string, error) {
	e := cfg.Email
	if e.SMTPAddress == "" && e.From == "" && e.ConsoleURL == "" {
		return nil, "", nil
	}
	if e.SMTPAddress == "" || e.From == "" || e.ConsoleURL == "" {
		return nil, "", errors.New("email.smtp_address, email.from and email.console_url go together: set all three or none")
	}
	address, err := consoleURL("email.console_url", e.ConsoleURL)
	if err != nil {
		return nil, "", err
	}
	smtp, err := mailer.New(mailer.Config{Address: e.SMTPAddress, Username: e.SMTPUsername, Password: e.SMTPPassword, From: e.From})
	if err != nil {
		return nil, "", err
	}
	return smtp, address, nil
}

// consoleURL checks the address the links start with. A link that recovers a password must
// not travel in the clear, except to a console on this machine.
func consoleURL(setting, raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%s must be the address of the console, like https://app.example.com/app/, got %q", setting, raw)
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return "", fmt.Errorf("%s must start with https://, got %q", setting, raw)
	}
	return strings.TrimRight(u.String(), "/") + "/", nil
}

// consoleSSOFromConfig finds the public address that corporate sign-in returns to. Without
// one it stays off, and the console says why to whoever tries to set it up.
func consoleSSOFromConfig(cfg *config.Configuration) (consoleauth.SSOConfig, error) {
	sso := consoleauth.SSOConfig{AllowPrivate: cfg.Console.SSOAllowPrivate}
	setting, raw := "console.url", cfg.Console.URL
	if raw == "" {
		setting, raw = "email.console_url", cfg.Email.ConsoleURL
	}
	if raw == "" {
		return sso, nil
	}
	address, err := consoleURL(setting, raw)
	if err != nil {
		return sso, err
	}
	// The API is next to the console, and that is where the provider sends people back.
	if !strings.HasSuffix(address, "/app/") {
		return sso, fmt.Errorf("%s must end in /app/, got %q", setting, raw)
	}
	sso.ConsoleURL = address
	return sso, nil
}

// assistantHosts reads who may publish the assistants people connect.
func assistantHosts(cfg *config.Configuration) []string {
	var hosts []string
	for _, host := range strings.Split(cfg.Console.AssistantHosts, ",") {
		if host = strings.ToLower(strings.TrimSpace(host)); host != "" {
			hosts = append(hosts, host)
		}
	}
	return hosts
}
