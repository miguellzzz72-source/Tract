/*
Copyright 2024 Tract Finance Authors.
Copyright 2024-2026 Tract Finance Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package tract

import (
	"embed"
	"errors"
	"net/http"
	"time"

	"github.com/hibiken/asynq"

	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/database"
	"github.com/miguellzzz72-source/tract/internal/cache"
	"github.com/miguellzzz72-source/tract/internal/hooks"
	"github.com/miguellzzz72-source/tract/internal/hotpairs"
	"github.com/miguellzzz72-source/tract/internal/netguard"
	"github.com/miguellzzz72-source/tract/internal/notification"
	redis_db "github.com/miguellzzz72-source/tract/internal/redis-db"
	"github.com/miguellzzz72-source/tract/internal/search"
	"github.com/miguellzzz72-source/tract/internal/tokenization"

	"github.com/redis/go-redis/v9"
	"github.com/miguellzzz72-source/tract/model"
)

// Tract represents the main struct for the Tract application.
type Tract struct {
	queue       *Queue
	search      *search.TypesenseClient
	redis       redis.UniversalClient
	asynqClient *asynq.Client
	datasource  database.IDataSource
	bt          *model.BalanceTracker
	tokenizer   *tokenization.TokenizationService
	httpClient  *http.Client
	Hooks       hooks.HookManager
	config      *config.Configuration
	cache       cache.Cache
	hotPairs    *hotpairs.Manager
}

const (
	GeneralLedgerID = "general_ledger_id"
)

//go:embed sql/*.sql
var SQLFiles embed.FS

// initializeRedisClients sets up both the Redis client and Asynq client
func initializeRedisClients(config *config.Configuration) (redis.UniversalClient, *asynq.Client, error) {
	pool := &redis_db.PoolConfig{
		PoolSize:        config.Redis.PoolSize,
		MinIdleConns:    config.Redis.MinIdleConns,
		ConnMaxIdleTime: config.Redis.ConnMaxIdleTime,
	}

	redisClient, err := redis_db.NewRedisClient([]string{config.Redis.Dns}, config.Redis.SkipTLSVerify, pool)
	if err != nil {
		return nil, nil, err
	}

	connOpt, err := redis_db.NewConnOpt(config.Redis.Dns, config.Redis.SkipTLSVerify, pool)
	if err != nil {
		// The client above is already connected. Returning here without closing it
		// leaked a pool of connections for a process that is about to exit with an
		// error anyway — but the exit path is exactly where leaks are invisible.
		_ = redisClient.Client().Close()
		return nil, nil, err
	}
	asynqClient := asynq.NewClient(connOpt)

	return redisClient.Client(), asynqClient, nil
}

// initializeTokenizationService creates and configures the tokenization service
func initializeTokenizationService(config *config.Configuration) *tokenization.TokenizationService {
	if config.TokenizationSecret == "" {
		return tokenization.NewTokenizationService(nil)
	}

	key := []byte(config.TokenizationSecret)
	return tokenization.NewTokenizationService(key)
}

// initializeHTTPClient creates and configures the HTTP client for webhook
// requests.
//
// The target is configuration, but "configuration" here means a URL the
// operator typed once and the server calls on every event — the shape of an
// SSRF bug. netguard refuses loopback and private addresses unless the
// operator explicitly opts in for a local receiver.
func initializeHTTPClient(conf *config.Configuration) *http.Client {
	allowPrivate := false
	if conf != nil {
		allowPrivate = conf.Notification.AllowPrivateTargets
	}
	return netguard.NewClient(netguard.Options{
		Timeout:             30 * time.Second,
		MaxRedirects:        3,
		AllowPrivate:        allowPrivate,
		MaxIdleConnsPerHost: 10,
	})
}

// NewTract initializes a new instance of Tract with the provided database datasource.
// It fetches the configuration, initializes Redis client, balance tracker, queue, and search client.
//
// Parameters:
// - db database.IDataSource: The datasource for database operations.
//
// Returns:
// - *Tract: A pointer to the newly created Tract instance.
// - error: An error if any of the initialization steps fail.
func NewTract(db database.IDataSource) (*Tract, error) {
	configuration, err := config.Fetch()
	if err != nil {
		return nil, err
	}

	redisClient, asynqClient, err := initializeRedisClients(configuration)
	if err != nil {
		return nil, err
	}

	bt := NewBalanceTracker()
	hotPairManager := hotpairs.NewManager(redisClient, hotpairs.Config{
		Enabled:                 configuration.Queue.EnableHotLane,
		HotQueueName:            configuration.Queue.HotQueueName,
		HotPairTTL:              configuration.Queue.HotPairTTL,
		LockContentionThreshold: configuration.Queue.HotPairLockContentionThreshold,
	})
	newQueue := NewQueue(configuration, asynqClient, redisClient)
	newSearch := search.NewTypesenseClient(configuration.TypeSenseKey, []string{configuration.TypeSense.Dns}, search.DefaultTimeout)
	hookManager := hooks.NewHookManager(redisClient, asynqClient)
	tokenizer := initializeTokenizationService(configuration)
	httpClient := initializeHTTPClient(configuration)

	newCache := cache.NewCacheWithClient(redisClient)

	b := &Tract{
		datasource:  db,
		bt:          bt,
		queue:       newQueue,
		redis:       redisClient,
		asynqClient: asynqClient,
		search:      newSearch,
		tokenizer:   tokenizer,
		httpClient:  httpClient,
		Hooks:       hookManager,
		config:      configuration,
		cache:       newCache,
		hotPairs:    hotPairManager,
	}

	notification.RegisterWebhookSender(func(event string, payload interface{}) error {
		return b.SendWebhook(NewWebhook{
			Event:   event,
			Payload: payload,
		})
	})

	return b, nil
}

// Close properly closes all connections and resources used by the Tract instance.
// Close releases every connection the instance opened.
//
// It used to close only the Asynq client, leaving the Redis client and the queue
// inspector open — three of the four handles, and the ones that hold the most
// connections. In a long-lived process this is invisible; in a test that builds an
// instance per case it is a file-descriptor leak that surfaces as a timeout
// somewhere unrelated.
func (b *Tract) Close() error {
	var errs []error
	if b.asynqClient != nil {
		errs = append(errs, b.asynqClient.Close())
	}
	if b.queue != nil && b.queue.Inspector != nil {
		errs = append(errs, b.queue.Inspector.Close())
	}
	if b.redis != nil {
		errs = append(errs, b.redis.Close())
	}
	return errors.Join(errs...)
}

// Config returns the cached configuration for the Tract instance.
// Falls back to config.Fetch() if not initialized (for backward compatibility with tests).
func (b *Tract) Config() *config.Configuration {
	if b.config != nil {
		return b.config
	}
	cfg, err := config.Fetch()
	if err != nil {
		return &config.Configuration{}
	}
	return cfg
}

func (b *Tract) GetSearchClient() *search.TypesenseClient {
	return b.search
}

func (b *Tract) GetDataSource() database.IDataSource {
	return b.datasource
}
