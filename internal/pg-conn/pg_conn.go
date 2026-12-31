package pgconn

import (
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"

	_ "github.com/lib/pq" // Import the postgres driver
	"github.com/miguellzzz72-source/tract/config"
	"github.com/sirupsen/logrus"
)

const (
	maxConnRetries    = 5
	initialRetryDelay = 1 * time.Second
)

var (
	channelBindingInURL  = regexp.MustCompile(`([?&])channel_binding=[^&]*(&|$)`)
	channelBindingInPair = regexp.MustCompile(`(^|\s)channel_binding=\S*`)
)

// WithoutChannelBinding drops a libpq setting that this driver does not know and would
// send to the server, which refuses it. Neon writes it in the address it hands out.
func WithoutChannelBinding(dsn string) string {
	if strings.Contains(dsn, "://") {
		return strings.TrimRight(channelBindingInURL.ReplaceAllString(dsn, "$1"), "?&")
	}
	return strings.TrimSpace(channelBindingInPair.ReplaceAllString(dsn, ""))
}

// ConnectDB establishes a database connection with pooling.
// It retries the initial ping up to maxConnRetries times with exponential backoff
// to handle transient network issues during startup.
func ConnectDB(dsConfig config.DataSourceConfig) (*sql.DB, error) {
	// An empty DSN cannot succeed on a later attempt, so retrying it five times with
	// exponential backoff spends fifteen seconds to produce the same error the first
	// ping produced. Failing immediately turns a misconfigured start into a one-second
	// failure with a message that names the problem.
	if strings.TrimSpace(dsConfig.Dns) == "" {
		return nil, fmt.Errorf("database DSN is empty: set data_source.dns or TRACT_DATA_SOURCE_DNS")
	}

	db, err := sql.Open("postgres", WithoutChannelBinding(dsConfig.Dns))
	if err != nil {
		return nil, err
	}

	// Apply connection pooling settings from configuration
	db.SetMaxOpenConns(dsConfig.MaxOpenConns)
	db.SetMaxIdleConns(dsConfig.MaxIdleConns)
	db.SetConnMaxLifetime(dsConfig.ConnMaxLifetime)
	db.SetConnMaxIdleTime(dsConfig.ConnMaxIdleTime)

	// Verify connection with retry
	delay := initialRetryDelay
	for attempt := 1; attempt <= maxConnRetries; attempt++ {
		err = db.Ping()
		if err == nil {
			logrus.Info("database connection established")
			return db, nil
		}

		logrus.WithError(err).WithField("attempt", attempt).
			Warnf("Database ping failed, retrying in %v...", delay)

		if attempt < maxConnRetries {
			time.Sleep(delay)
			delay *= 2 // exponential backoff
		}
	}

	// All retries exhausted
	_ = db.Close()
	logrus.WithError(err).Error("Database connection failed after retries")
	return nil, err
}
