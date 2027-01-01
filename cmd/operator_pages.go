package main

import (
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/pager"
	"github.com/sirupsen/logrus"
)

// pagerFromConfig prepares the messages to the operator's phone. A wrong address is said in
// the log and turns them off: the product must not stop because of them.
func pagerFromConfig(cfg *config.Configuration) *pager.Pager {
	if cfg.Notification.OperatorURL == "" {
		return nil
	}
	console := cfg.Console.URL
	if console == "" {
		console = cfg.Email.ConsoleURL
	}
	if console != "" {
		address, err := consoleURL("console.url", console)
		if err != nil {
			logrus.WithError(err).Warn("notification.operator_url: the messages will not lead to the console")
		}
		console = address
	}
	p, err := pager.New(cfg.Notification.OperatorURL, console, cfg.Notification.AllowPrivateTargets)
	if err != nil {
		logrus.WithError(err).Error("notification.operator_url: the operator will not be told of anything")
		return nil
	}
	return p
}
