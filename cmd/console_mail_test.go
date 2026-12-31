package main

import (
	"testing"

	"github.com/miguellzzz72-source/tract/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConsoleMailFromConfig(t *testing.T) {
	build := func(address, from, url string) (bool, string, error) {
		mail, where, err := consoleMailFromConfig(&config.Configuration{
			Email: config.EmailConfig{SMTPAddress: address, From: from, ConsoleURL: url}})
		return mail != nil, where, err
	}
	on, _, err := build("", "", "")
	require.NoError(t, err)
	assert.False(t, on, "nothing set up is not an error")

	on, url, err := build("smtp.example.com:587", "Tract <no-reply@example.com>", "https://app.example.com/app")
	require.NoError(t, err)
	assert.True(t, on)
	assert.Equal(t, "https://app.example.com/app/", url)
	_, _, err = build("localhost:1025", "a@example.com", "http://localhost:5004/app/")
	assert.NoError(t, err)

	for name, c := range map[string][3]string{
		"no sender":        {"smtp.example.com:587", "", "https://app.example.com/app/"},
		"no console":       {"smtp.example.com:587", "a@example.com", ""},
		"no port":          {"smtp.example.com", "a@example.com", "https://app.example.com/app/"},
		"link in the open": {"smtp.example.com:587", "a@example.com", "http://app.example.com/app/"},
		"no host":          {"smtp.example.com:587", "a@example.com", "/app/"},
		"a fragment":       {"smtp.example.com:587", "a@example.com", "https://app.example.com/app/#/x"},
	} {
		_, _, err := build(c[0], c[1], c[2])
		assert.Error(t, err, name)
	}
}

func TestConsoleSSOFromConfig(t *testing.T) {
	build := func(console, email string) (string, error) {
		sso, err := consoleSSOFromConfig(&config.Configuration{
			Console: config.ConsoleConfig{URL: console}, Email: config.EmailConfig{ConsoleURL: email}})
		return sso.ConsoleURL, err
	}
	for _, c := range [][3]string{
		{"", "", ""},
		{"https://app.example.com/app", "", "https://app.example.com/app/"},
		{"", "https://mail.example.com/app/", "https://mail.example.com/app/"},
		{"https://app.example.com/app/", "https://mail.example.com/app/", "https://app.example.com/app/"},
	} {
		address, err := build(c[0], c[1])
		require.NoError(t, err)
		assert.Equal(t, c[2], address)
	}
	for _, wrong := range []string{"https://app.example.com", "http://app.example.com/app/", "app.example.com/app/"} {
		_, err := build(wrong, "")
		assert.ErrorContains(t, err, "console.url", wrong)
	}
}
