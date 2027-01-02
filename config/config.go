package config

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/kelseyhightower/envconfig"
	"github.com/sirupsen/logrus"
)

// Default constants
const (
	DEFAULT_PORT               = "5004"
	DEFAULT_CLEANUP_SEC        = 10800 // 3 hours in seconds
	DEFAULT_TYPESENSE_KEY      = "tract-api-key"
	DEFAULT_MONITORING_PORT    = "5001"
	DEFAULT_MAX_UPLOAD_SIZE_MB = 256 // caps reconciliation file uploads
	// DEFAULT_MAX_REQUEST_BODY_SIZE_MB caps non-upload request bodies so a large
	// POST can't exhaust memory before a handler (or the auth middleware) reads it.
	DEFAULT_MAX_REQUEST_BODY_SIZE_MB = 5
	// DEFAULT_UPLOAD_URL_TIMEOUT_SEC caps how long a URL-based reconciliation
	// upload may spend fetching the remote body, preventing a slow or stalled
	// upstream from hanging the handler.
	DEFAULT_UPLOAD_URL_TIMEOUT_SEC = 30
)

// Default values for different configurations
var (
	defaultTransaction = TransactionConfig{
		BatchSize:                  1000,
		MaxQueueSize:               1000,
		MaxWorkers:                 10,
		LockDuration:               5 * time.Minute,
		LockWaitTimeout:            3 * time.Second,
		IndexQueuePrefix:           "transactions",
		EnableCoalescing:           true,
		EnableQueuedChecks:         false,
		DisableBatchReferenceCheck: false,
	}

	defaultReconciliation = ReconciliationConfig{
		DefaultStrategy:  "one_to_one",
		ProgressInterval: 100,
		MaxRetries:       3,
		RetryDelay:       5 * time.Second,
	}

	defaultTypeSense = TypeSenseConfig{
		BackpressureRetryInterval: 5 * time.Second,
	}

	defaultQueue = QueueConfig{
		TransactionQueue:                "new:transaction",
		WebhookQueue:                    "new:webhook",
		IndexQueue:                      "new:index",
		InflightExpiryQueue:             "new:inflight-expiry",
		InflightCommitQueue:             "new:inflight-commit",
		ReconPullQueue:                  "new:recon-pull",
		ReconPullSchedule:               "0 6 * * *",
		ReconPruneQueue:                 "new:recon-prune",
		ReconPruneSchedule:              "0 4 * * *",
		PaymentsProjectionQueue:         "new:payments-projection",
		PaymentsProjectionSchedule:      "* * * * *",
		NumberOfQueues:                  20,
		EnableHotLane:                   false,
		HotQueueName:                    "hot_transactions",
		HotQueueConcurrency:             1,
		HotPairTTL:                      5 * time.Minute,
		HotPairLockContentionThreshold:  3,
		RejectLockContentionImmediately: false,
		MaxRetryAttempts:                5,
		MonitoringPort:                  DEFAULT_MONITORING_PORT,
		WebhookConcurrency:              20,
		TransactionWorkerConcurrency:    4,
		EnableBackpressure:              true,
		BackpressureMemoryPercent:       85,
		BackpressureCheckInterval:       500 * time.Millisecond,
	}

	defaultRedis = RedisConfig{
		PoolSize:        100,
		MinIdleConns:    20,
		ConnMaxIdleTime: 2 * time.Minute,
	}

	defaultDatabase = DataSourceConfig{
		MaxOpenConns:    50,
		MaxIdleConns:    25,
		ConnMaxLifetime: 30 * time.Minute,
		ConnMaxIdleTime: 5 * time.Minute,
	}
)

var ConfigStore atomic.Value

type ServerConfig struct {
	SSL             bool   `json:"ssl"                      envconfig:"TRACT_SERVER_SSL"`
	CertStoragePath string `json:"cert_storage_path"        envconfig:"TRACT_CERT_STORAGE_PATH"`
	Secure          bool   `json:"secure"                   envconfig:"TRACT_SERVER_SECURE"`
	SecretKey       string `json:"secret_key"               envconfig:"TRACT_SERVER_SECRET_KEY"`
	Domain          string `json:"domain"                   envconfig:"TRACT_SERVER_SSL_DOMAIN"`
	Email           string `json:"ssl_email"                envconfig:"TRACT_SERVER_SSL_EMAIL"`
	Port            string `json:"port"                     envconfig:"TRACT_SERVER_PORT"`
	// BindAddress is the interface the API listens on
	// (TRACT_SERVER_BIND_ADDRESS). Empty means loopback when authentication is
	// disabled, and every interface when it is enabled. Exposing an
	// unauthenticated ledger beyond this machine is never a default: it has to
	// be asked for here.
	BindAddress string `json:"bind_address"             envconfig:"TRACT_SERVER_BIND_ADDRESS"`
	// TrustedProxies is a comma-separated list of addresses or CIDR ranges of the
	// reverse proxies in front of the API (TRACT_SERVER_TRUSTED_PROXIES). Only they may
	// say who the client is with X-Forwarded-For. Empty means the address of the
	// connection is the client, so behind a proxy every visitor counts as one for the
	// signup and sign-in limits until this is set.
	TrustedProxies string `json:"trusted_proxies"          envconfig:"TRACT_SERVER_TRUSTED_PROXIES"`
	// ClientIPHeader names a header that the platform in front of the API always
	// overwrites with the address of the visitor, like CF-Connecting-IP behind
	// Cloudflare (TRACT_SERVER_CLIENT_IP_HEADER). Set it only when every request comes
	// through that platform: anywhere else the visitor writes it.
	ClientIPHeader string `json:"client_ip_header"         envconfig:"TRACT_SERVER_CLIENT_IP_HEADER"`
	// SecureCookies says that people reach the console over HTTPS even if the requests
	// do not show it (TRACT_SERVER_SECURE_COOKIES). Needed behind a proxy that ends TLS
	// and sends no X-Forwarded-Proto. Over plain HTTP nobody could stay signed in.
	SecureCookies        bool   `json:"secure_cookies"           envconfig:"TRACT_SERVER_SECURE_COOKIES"`
	MetricsBearerToken   string `json:"metrics_bearer_token"     envconfig:"TRACT_METRICS_BEARER_TOKEN"`
	MaxUploadSizeMB      int64  `json:"max_upload_size_mb"       envconfig:"TRACT_SERVER_MAX_UPLOAD_SIZE_MB"`
	MaxRequestBodySizeMB int64  `json:"max_request_body_size_mb" envconfig:"TRACT_SERVER_MAX_REQUEST_BODY_SIZE_MB"`

	// UploadWhitelist is a comma-separated list of exact hostnames permitted as
	// targets for URL-based reconciliation uploads (TRACT_UPLOAD_DOMAIN_WHITELIST).
	// Empty/unset means deny-by-default: every URL upload is rejected. Listing a
	// bare IP literal or "localhost" is unsafe and defeats the SSRF guard.
	UploadDomainWhitelist string `json:"upload_whitelist"       envconfig:"TRACT_UPLOAD_DOMAIN_WHITELIST"`
	// UploadURLTimeoutSec caps the HTTP GET issued for a URL-based upload
	// (TRACT_UPLOAD_URL_TIMEOUT_SEC). Defaults to DEFAULT_UPLOAD_URL_TIMEOUT_SEC.
	UploadURLTimeoutSec int `json:"upload_url_timeout_sec" envconfig:"TRACT_UPLOAD_URL_TIMEOUT_SEC"`
}

type DataSourceConfig struct {
	Dns             string        `json:"dns"                envconfig:"TRACT_DATA_SOURCE_DNS"`
	MaxOpenConns    int           `json:"max_open_conns"     envconfig:"TRACT_DATABASE_MAX_OPEN_CONNS"`
	MaxIdleConns    int           `json:"max_idle_conns"     envconfig:"TRACT_DATABASE_MAX_IDLE_CONNS"`
	ConnMaxLifetime time.Duration `json:"conn_max_lifetime"  envconfig:"TRACT_DATABASE_CONN_MAX_LIFETIME"`
	ConnMaxIdleTime time.Duration `json:"conn_max_idle_time" envconfig:"TRACT_DATABASE_CONN_MAX_IDLE_TIME"`
}

type RedisConfig struct {
	Dns           string `json:"dns"             envconfig:"TRACT_REDIS_DNS"`
	SkipTLSVerify bool   `json:"skip_tls_verify" envconfig:"TRACT_REDIS_SKIP_TLS_VERIFY"`
	PoolSize      int    `json:"pool_size"       envconfig:"TRACT_REDIS_POOL_SIZE"`
	MinIdleConns  int    `json:"min_idle_conns"  envconfig:"TRACT_REDIS_MIN_IDLE_CONNS"`
	// ConnMaxIdleTime must stay below any server or proxy idle timeout
	// (managed Redis/Valkey services commonly use 300s) so pooled connections
	// are recycled before the remote end closes them ("write: broken pipe").
	ConnMaxIdleTime time.Duration `json:"conn_max_idle_time" envconfig:"TRACT_REDIS_CONN_MAX_IDLE_TIME"`
}

type TypeSenseConfig struct {
	Dns                       string        `json:"dns"                             envconfig:"TRACT_TYPESENSE_DNS"`
	BackpressureRetryInterval time.Duration `json:"backpressure_retry_interval"     envconfig:"TRACT_TYPESENSE_BACKPRESSURE_RETRY_INTERVAL"`
}

type AccountGenerationHttpService struct {
	Url     string `json:"url"`
	Timeout int    `json:"timeout"`
	Headers struct {
		Authorization string `json:"Authorization"`
	} `json:"headers"`
}
type AccountNumberGenerationConfig struct {
	EnableAutoGeneration bool                         `json:"enable_auto_generation"`
	HttpService          AccountGenerationHttpService `json:"http_service"`
}

type RateLimitConfig struct {
	RequestsPerSecond  *float64 `json:"requests_per_second"  envconfig:"TRACT_RATE_LIMIT_RPS"`
	Burst              *int     `json:"burst"                envconfig:"TRACT_RATE_LIMIT_BURST"`
	CleanupIntervalSec *int     `json:"cleanup_interval_sec" envconfig:"TRACT_RATE_LIMIT_CLEANUP_INTERVAL_SEC"`
}

type SlackWebhook struct {
	WebhookUrl string `json:"webhook_url" envconfig:"TRACT_SLACK_WEBHOOK_URL"`
}

type WebhookConfig struct {
	Url     string            `json:"url"     envconfig:"TRACT_WEBHOOK_URL"`
	Headers map[string]string `json:"headers" envconfig:"TRACT_WEBHOOK_HEADERS"`
}

type Notification struct {
	Slack   SlackWebhook  `json:"slack"`
	Webhook WebhookConfig `json:"webhook"`
	// AllowPrivateTargets lets notification and webhook URLs point at loopback
	// or private addresses. It exists for a local receiver in development;
	// leaving it on in production reopens the SSRF path that the public-address
	// check closes.
	AllowPrivateTargets bool `json:"allow_private_targets" envconfig:"TRACT_NOTIFICATION_ALLOW_PRIVATE_TARGETS"`
	// OperatorURL is an ntfy topic that tells the operator's phone of a new account and of a
	// customer who says they paid, like https://ntfy.sh/a-long-secret-name. Whoever knows it
	// reads the messages, so they name nobody. Empty tells nothing.
	OperatorURL string `json:"operator_url" envconfig:"TRACT_NOTIFICATION_OPERATOR_URL"`
}

type TransactionConfig struct {
	BatchSize                  int             `json:"batch_size"                    envconfig:"TRACT_TRANSACTION_BATCH_SIZE"`
	MaxQueueSize               int             `json:"max_queue_size"                envconfig:"TRACT_TRANSACTION_MAX_QUEUE_SIZE"`
	MaxWorkers                 int             `json:"max_workers"                   envconfig:"TRACT_TRANSACTION_MAX_WORKERS"`
	LockDuration               time.Duration   `json:"lock_duration"                 envconfig:"TRACT_TRANSACTION_LOCK_DURATION"`
	LockWaitTimeout            time.Duration   `json:"lock_wait_timeout"             envconfig:"TRACT_TRANSACTION_LOCK_WAIT_TIMEOUT"`
	IndexQueuePrefix           string          `json:"index_queue_prefix"            envconfig:"TRACT_TRANSACTION_INDEX_QUEUE_PREFIX"`
	EnableCoalescing           bool            `json:"enable_coalescing"             envconfig:"TRACT_TRANSACTION_ENABLE_COALESCING"`
	EnableQueuedChecks         bool            `json:"enable_queued_checks"          envconfig:"TRACT_TRANSACTION_ENABLE_QUEUED_CHECKS"`
	DisableBatchReferenceCheck bool            `json:"disable_batch_reference_check" envconfig:"TRACT_TRANSACTION_DISABLE_BATCH_REFERENCE_CHECK"`
	HashChain                  HashChainConfig `json:"hash_chain"`
}

type ReconciliationConfig struct {
	DefaultStrategy  string        `json:"default_strategy"  envconfig:"TRACT_RECONCILIATION_DEFAULT_STRATEGY"`
	ProgressInterval int           `json:"progress_interval" envconfig:"TRACT_RECONCILIATION_PROGRESS_INTERVAL"`
	MaxRetries       int           `json:"max_retries"       envconfig:"TRACT_RECONCILIATION_MAX_RETRIES"`
	RetryDelay       time.Duration `json:"retry_delay"       envconfig:"TRACT_RECONCILIATION_RETRY_DELAY"`
	// WebhookSecret is the shared secret the provider sends on every webhook
	// delivery. Empty means the receiver refuses every event rather than
	// accepting unauthenticated ones: a payment webhook with no secret is an
	// endpoint anyone who guesses the URL can post to.
	//
	// It lives on the deployment rather than on each source, so only the operator's
	// sources take deliveries: sharing it with self-serve accounts would let each
	// one post to the others'.
	WebhookSecret string `json:"webhook_secret" envconfig:"TRACT_RECONCILIATION_WEBHOOK_SECRET"`
	// AbacatePayBaseURL points the provider connector at something other than
	// production: a sandbox, or a stub that replays the documented responses. Empty
	// means https://api.abacatepay.com.
	//
	// It is a deployment setting and not a per-source one on purpose. A URL a client
	// could choose would be a request the server makes to wherever the client says,
	// which is the definition of SSRF; an endpoint the operator configures at
	// start-up sits at the same trust level as the database URL.
	AbacatePayBaseURL string `json:"abacatepay_base_url" envconfig:"TRACT_RECONCILIATION_ABACATEPAY_BASE_URL"`
	// StripeBaseURL points the Stripe connector at a sandbox or stub. Empty means
	// https://api.stripe.com. Operator-owned for the same reason as the AbacatePay
	// URL: a URL a client could choose would be an SSRF request.
	StripeBaseURL string `json:"stripe_base_url" envconfig:"TRACT_RECONCILIATION_STRIPE_BASE_URL"`
	// MercadoPagoBaseURL points the Mercado Pago connector at a sandbox or stub.
	// Empty means https://api.mercadopago.com. Operator-owned like the others.
	MercadoPagoBaseURL string `json:"mercadopago_base_url" envconfig:"TRACT_RECONCILIATION_MERCADOPAGO_BASE_URL"`
	// PagarMeBaseURL points the Pagar.me connector at a sandbox or stub. Empty
	// means https://api.pagar.me. Operator-owned like the others.
	PagarMeBaseURL string `json:"pagarme_base_url" envconfig:"TRACT_RECONCILIATION_PAGARME_BASE_URL"`
	// AsaasBaseURL points the Asaas connector at a sandbox or stub. Empty means
	// https://api.asaas.com. Operator-owned like the others.
	AsaasBaseURL string `json:"asaas_base_url" envconfig:"TRACT_RECONCILIATION_ASAAS_BASE_URL"`
	// CandidateSource is where the ledger side of the match comes from: "ledger"
	// for Tract's own transaction ledger, "erp" for entries imported from the
	// client's ERP.
	//
	// It is explicit rather than automatic. Falling back to whichever has rows
	// would match against the wrong side of the reconciliation on the day somebody
	// imports a partial file, and the result would look like a working run.
	CandidateSource string `json:"candidate_source" envconfig:"TRACT_RECONCILIATION_CANDIDATE_SOURCE"`
}

type PaymentsConfig struct {
	// DefaultProvider names the provider used when a workflow node does not
	// select one explicitly. It must match a provider the deployment registered;
	// a name that does not resolve fails at startup rather than at payment time.
	DefaultProvider  string `json:"default_provider"   envconfig:"TRACT_PAYMENTS_DEFAULT_PROVIDER"`
	AbacatePayAPIKey string `json:"abacatepay_api_key" envconfig:"TRACT_PAYMENTS_ABACATEPAY_API_KEY"`

	// Stripe is registered only when an API key is present, so a deployment
	// without Stripe keeps starting unchanged.
	StripeAPIKey        string `json:"stripe_api_key"         envconfig:"TRACT_PAYMENTS_STRIPE_API_KEY"`
	StripeWebhookSecret string `json:"stripe_webhook_secret"  envconfig:"TRACT_PAYMENTS_STRIPE_WEBHOOK_SECRET"`
	StripeBaseURL       string `json:"stripe_base_url"        envconfig:"TRACT_PAYMENTS_STRIPE_BASE_URL"`
	StripeAPIVersion    string `json:"stripe_api_version"     envconfig:"TRACT_PAYMENTS_STRIPE_API_VERSION"`
	StripeSuccessURL    string `json:"stripe_success_url"     envconfig:"TRACT_PAYMENTS_STRIPE_SUCCESS_URL"`
	StripeCancelURL     string `json:"stripe_cancel_url"      envconfig:"TRACT_PAYMENTS_STRIPE_CANCEL_URL"`

	// Asaas is registered only when an API key is present, same as Stripe.
	// CustomerID is required for the adapter to accept a charge: Asaas attaches
	// every payment to a customer and the provider contract carries no payer.
	AsaasAPIKey        string `json:"asaas_api_key"         envconfig:"TRACT_PAYMENTS_ASAAS_API_KEY"`
	AsaasCustomerID    string `json:"asaas_customer_id"     envconfig:"TRACT_PAYMENTS_ASAAS_CUSTOMER_ID"`
	AsaasWebhookSecret string `json:"asaas_webhook_secret"  envconfig:"TRACT_PAYMENTS_ASAAS_WEBHOOK_SECRET"`
	AsaasBaseURL       string `json:"asaas_base_url"        envconfig:"TRACT_PAYMENTS_ASAAS_BASE_URL"`

	// Pagar.me is registered only when a secret key is present. CustomerID is
	// required for the adapter to accept a charge, for the same reason as Asaas.
	PagarMeSecretKey     string `json:"pagarme_secret_key"      envconfig:"TRACT_PAYMENTS_PAGARME_SECRET_KEY"`
	PagarMeCustomerID    string `json:"pagarme_customer_id"     envconfig:"TRACT_PAYMENTS_PAGARME_CUSTOMER_ID"`
	PagarMeWebhookSecret string `json:"pagarme_webhook_secret"  envconfig:"TRACT_PAYMENTS_PAGARME_WEBHOOK_SECRET"`
	PagarMeBaseURL       string `json:"pagarme_base_url"        envconfig:"TRACT_PAYMENTS_PAGARME_BASE_URL"`

	// The generated Pagar.me SDK schema marks `customer` required while the prose
	// docs show customer_id alone. Setting these sends a customer object inline
	// in addition to customer_id, satisfying either reading.
	PagarMeCustomerName     string `json:"pagarme_customer_name"      envconfig:"TRACT_PAYMENTS_PAGARME_CUSTOMER_NAME"`
	PagarMeCustomerDocument string `json:"pagarme_customer_document"  envconfig:"TRACT_PAYMENTS_PAGARME_CUSTOMER_DOCUMENT"`
	PagarMeCustomerEmail    string `json:"pagarme_customer_email"     envconfig:"TRACT_PAYMENTS_PAGARME_CUSTOMER_EMAIL"`

	// Webhook authentication is account-dependent: "hmac-sha256" (default) or
	// "token". Header defaults to X-Hub-Signature.
	PagarMeWebhookHeader string `json:"pagarme_webhook_header"  envconfig:"TRACT_PAYMENTS_PAGARME_WEBHOOK_HEADER"`
	PagarMeWebhookMode   string `json:"pagarme_webhook_mode"    envconfig:"TRACT_PAYMENTS_PAGARME_WEBHOOK_MODE"`
}

type QueueConfig struct {
	TransactionQueue    string `json:"transaction_queue"                  envconfig:"TRACT_QUEUE_TRANSACTION"`
	WebhookQueue        string `json:"webhook_queue"                      envconfig:"TRACT_QUEUE_WEBHOOK"`
	IndexQueue          string `json:"index_queue"                        envconfig:"TRACT_QUEUE_INDEX"`
	InflightExpiryQueue string `json:"inflight_expiry_queue"              envconfig:"TRACT_QUEUE_INFLIGHT_EXPIRY"`
	InflightCommitQueue string `json:"inflight_commit_queue"              envconfig:"TRACT_QUEUE_INFLIGHT_COMMIT"`
	// ReconPullQueue carries the scheduled pull of every provider connector.
	ReconPullQueue string `json:"recon_pull_queue"            envconfig:"TRACT_QUEUE_RECON_PULL"`
	// ReconPullSchedule is the cron for that pull, in the server's local time.
	// Daily at 06:00 by default: after the providers have settled the previous
	// day and before anyone opens the reconciliation screen.
	//
	// Five fields: minute hour day month weekday. Asynq rejects a six-field spec
	// with "expected exactly 5 fields", and that failure is a startup crash, not a
	// silent one — which is the right way round.
	ReconPullSchedule string `json:"recon_pull_schedule"         envconfig:"TRACT_RECON_PULL_SCHEDULE"`
	// ReconPruneQueue carries the job that forgets old webhook deliveries.
	ReconPruneQueue string `json:"recon_prune_queue"            envconfig:"TRACT_QUEUE_RECON_PRUNE"`
	// ReconPruneSchedule is its cron. Daily at 04:00: after the day is closed and
	// before the pull, so the pull never competes with a delete.
	ReconPruneSchedule string `json:"recon_prune_schedule"         envconfig:"TRACT_RECON_PRUNE_SCHEDULE"`
	// PaymentsProjectionQueue carries the payment webhook projection job.
	PaymentsProjectionQueue string `json:"payments_projection_queue" envconfig:"TRACT_QUEUE_PAYMENTS_PROJECTION"`
	// PaymentsProjectionSchedule is its cron. Every minute: the projection is a
	// small read-model update, not a provider pull.
	PaymentsProjectionSchedule      string        `json:"payments_projection_schedule" envconfig:"TRACT_QUEUE_PAYMENTS_PROJECTION_SCHEDULE"`
	NumberOfQueues                  int           `json:"number_of_queues"                   envconfig:"TRACT_QUEUE_NUMBER_OF_QUEUES"`
	EnableHotLane                   bool          `json:"enable_hot_lane"                    envconfig:"TRACT_QUEUE_ENABLE_HOT_LANE"`
	HotQueueName                    string        `json:"hot_queue_name"                     envconfig:"TRACT_QUEUE_HOT_QUEUE_NAME"`
	HotQueueConcurrency             int           `json:"hot_queue_concurrency"              envconfig:"TRACT_QUEUE_HOT_QUEUE_CONCURRENCY"`
	HotPairTTL                      time.Duration `json:"hot_pair_ttl"                       envconfig:"TRACT_QUEUE_HOT_PAIR_TTL"`
	HotPairLockContentionThreshold  int           `json:"hot_pair_lock_contention_threshold" envconfig:"TRACT_QUEUE_HOT_PAIR_LOCK_CONTENTION_THRESHOLD"`
	RejectLockContentionImmediately bool          `json:"reject_lock_contention_immediately" envconfig:"TRACT_QUEUE_REJECT_LOCK_CONTENTION_IMMEDIATELY"`
	InsufficientFundRetries         bool          `json:"insufficient_fund_retries"          envconfig:"TRACT_QUEUE_INSUFFICIENT_FUND_RETRIES"`
	MaxRetryAttempts                int           `json:"max_retry_attempts"                 envconfig:"TRACT_QUEUE_MAX_RETRY_ATTEMPTS"`
	MonitoringPort                  string        `json:"monitoring_port"                    envconfig:"TRACT_QUEUE_MONITORING_PORT"`
	WebhookConcurrency              int           `json:"webhook_concurrency"                envconfig:"TRACT_QUEUE_WEBHOOK_CONCURRENCY"`
	TransactionWorkerConcurrency    int           `json:"transaction_worker_concurrency"     envconfig:"TRACT_QUEUE_TRANSACTION_WORKER_CONCURRENCY"`
	EnableBackpressure              bool          `json:"enable_backpressure"                envconfig:"TRACT_QUEUE_ENABLE_BACKPRESSURE"`
	BackpressureMemoryPercent       float64       `json:"backpressure_memory_percent"        envconfig:"TRACT_QUEUE_BACKPRESSURE_MEMORY_PERCENT"`
	BackpressureMaxPendingTasks     int           `json:"backpressure_max_pending_tasks"     envconfig:"TRACT_QUEUE_BACKPRESSURE_MAX_PENDING_TASKS"`
	BackpressureCheckInterval       time.Duration `json:"backpressure_check_interval"        envconfig:"TRACT_QUEUE_BACKPRESSURE_CHECK_INTERVAL"`
}

type Configuration struct {
	ProjectName        string           `json:"project_name"              envconfig:"TRACT_PROJECT_NAME"`
	BackupDir          string           `json:"backup_dir"                envconfig:"TRACT_BACKUP_DIR"`
	AwsAccessKeyId     string           `json:"aws_access_key_id"         envconfig:"TRACT_AWS_ACCESS_KEY_ID"`
	S3Endpoint         string           `json:"s3_endpoint"               envconfig:"TRACT_S3_ENDPOINT"`
	AwsSecretAccessKey string           `json:"aws_secret_access_key"     envconfig:"TRACT_AWS_SECRET_ACCESS_KEY"`
	S3BucketName       string           `json:"s3_bucket_name"            envconfig:"TRACT_S3_BUCKET_NAME"`
	S3Region           string           `json:"s3_region"                 envconfig:"TRACT_S3_REGION"`
	Server             ServerConfig     `json:"server"`
	DataSource         DataSourceConfig `json:"data_source"`
	Redis              RedisConfig      `json:"redis"`
	TypeSense          TypeSenseConfig  `json:"typesense"`
	TypeSenseKey       string           `json:"type_sense_key"            envconfig:"TRACT_TYPESENSE_KEY"`
	TokenizationSecret string           `json:"tokenization_secret"       envconfig:"TRACT_TOKENIZATION_SECRET"`
	// ReconSecretKey seals provider credentials at rest. It is separate from
	// TokenizationSecret on purpose: rotating one must not break the other, and
	// a deployment that never tokenises anything still needs this.
	ReconSecretKey          string                        `json:"recon_secret_key"          envconfig:"TRACT_RECON_SECRET_KEY"`
	AccountNumberGeneration AccountNumberGenerationConfig `json:"account_number_generation"`
	Notification            Notification                  `json:"notification"`
	RateLimit               RateLimitConfig               `json:"rate_limit"`
	EnableTelemetry         bool                          `json:"enable_telemetry"          envconfig:"TRACT_ENABLE_TELEMETRY"`
	EnableObservability     bool                          `json:"enable_observability"      envconfig:"TRACT_ENABLE_OBSERVABILITY"`
	MonitoringDSN           string                        `json:"monitoring_dsn"            envconfig:"TRACT_MONITORING_DSN"`
	Transaction             TransactionConfig             `json:"transaction"`
	Reconciliation          ReconciliationConfig          `json:"reconciliation"`
	Payments                PaymentsConfig                `json:"payments"`
	Billing                 BillingConfig                 `json:"billing"`
	Console                 ConsoleConfig                 `json:"console"`
	Email                   EmailConfig                   `json:"email"`
	Queue                   QueueConfig                   `json:"queue"`
	// IdleAfter lets the database sleep when Tract was not used for this long: the
	// background loops stop asking it for work until the next request or task. For a
	// database that bills the hours it is up, like Neon's free plan. Zero, the default,
	// never stops.
	IdleAfter time.Duration `json:"idle_after" envconfig:"TRACT_IDLE_AFTER"`
}

// BillingConfig enables the commercial layer: plans, monthly usage metering,
// subscription checkout and offline license signing.
//
// Enabled is deliberately opt-in. A self-hosted deployment that never sets it
// keeps working with no quota, and attaching billing to a running installation
// is an explicit operator decision rather than a side effect of upgrading.
type BillingConfig struct {
	Enabled      bool   `json:"enabled"       envconfig:"TRACT_BILLING_ENABLED"`
	DefaultOwner string `json:"default_owner" envconfig:"TRACT_BILLING_DEFAULT_OWNER"`

	// Paddle is the Merchant of Record for card subscriptions. Price IDs are
	// created in the Paddle dashboard once per plan and interval; the checkout
	// endpoint refuses a plan with no configured price instead of guessing.
	PaddleAPIKey              string `json:"paddle_api_key"               envconfig:"TRACT_BILLING_PADDLE_API_KEY"`
	PaddleWebhookSecret       string `json:"paddle_webhook_secret"        envconfig:"TRACT_BILLING_PADDLE_WEBHOOK_SECRET"`
	PaddleBaseURL             string `json:"paddle_base_url"              envconfig:"TRACT_BILLING_PADDLE_BASE_URL"`
	PaddlePriceStarterMonthly string `json:"paddle_price_starter_monthly" envconfig:"TRACT_BILLING_PADDLE_PRICE_STARTER_MONTHLY"`
	PaddlePriceStarterYearly  string `json:"paddle_price_starter_yearly"  envconfig:"TRACT_BILLING_PADDLE_PRICE_STARTER_YEARLY"`
	PaddlePriceProMonthly     string `json:"paddle_price_pro_monthly"     envconfig:"TRACT_BILLING_PADDLE_PRICE_PRO_MONTHLY"`
	PaddlePriceProYearly      string `json:"paddle_price_pro_yearly"      envconfig:"TRACT_BILLING_PADDLE_PRICE_PRO_YEARLY"`

	// Pix sells the plans straight to a key of whoever operates the deployment, who confirms
	// each payment in the console. It needs no payment company. The name and the city are
	// those of the key's holder.
	PixKey  string `json:"pix_key"  envconfig:"TRACT_BILLING_PIX_KEY"`
	PixName string `json:"pix_name" envconfig:"TRACT_BILLING_PIX_NAME"`
	PixCity string `json:"pix_city" envconfig:"TRACT_BILLING_PIX_CITY"`

	// License signing keys, hex-encoded Ed25519. The private key lives only on
	// the issuing deployment; self-hosted installs verify with the public key.
	LicensePrivateKey string `json:"license_private_key" envconfig:"TRACT_BILLING_LICENSE_PRIVATE_KEY"`
	LicensePublicKey  string `json:"license_public_key"  envconfig:"TRACT_BILLING_LICENSE_PUBLIC_KEY"`

	// SignupEnabled exposes the public GET/POST /signup routes that create an
	// account, an API key and the one-time Pro trial. Off by default: a
	// deployment that enables billing only for plans should not also accept
	// anonymous account creation until the operator opts in.
	SignupEnabled bool `json:"signup_enabled" envconfig:"TRACT_BILLING_SIGNUP_ENABLED"`
}

// ConsoleConfig is what the console cannot find out by itself.
type ConsoleConfig struct {
	// URL is where people open the console, as in "https://app.example.com/app/". Corporate
	// sign-in needs it. Empty uses email.console_url.
	URL string `json:"url" envconfig:"TRACT_CONSOLE_URL"`
	// SSOAllowPrivate lets a sign-in provider be on a private network. Turn it on only when
	// every account of the deployment is trusted: they choose the address.
	SSOAllowPrivate bool `json:"sso_allow_private" envconfig:"TRACT_CONSOLE_SSO_ALLOW_PRIVATE"`
	// Preview says that this deployment is for trying Tract and promises nothing. The console
	// tells people so where they sign up and where they send files.
	Preview bool `json:"preview" envconfig:"TRACT_CONSOLE_PREVIEW"`
	// Support is the email of whoever helps the people who use this deployment. Somebody who
	// lost the password sees it when the server cannot send a link.
	Support string `json:"support" envconfig:"TRACT_CONSOLE_SUPPORT"`
	// AssistantHosts publish the assistants people may connect, separated by commas. Empty
	// accepts claude.ai and chatgpt.com. What is published there is trusted to say its name.
	AssistantHosts string `json:"assistant_hosts" envconfig:"TRACT_CONSOLE_ASSISTANT_HOSTS"`
}

// EmailConfig lets the console confirm addresses and recover passwords by email. It is off
// until SMTPAddress, From and ConsoleURL are all set.
type EmailConfig struct {
	// SMTPAddress is host:port. Port 465 is TLS from the start; any other needs STARTTLS.
	SMTPAddress  string `json:"smtp_address"  envconfig:"TRACT_EMAIL_SMTP_ADDRESS"`
	SMTPUsername string `json:"smtp_username" envconfig:"TRACT_EMAIL_SMTP_USERNAME"`
	SMTPPassword string `json:"smtp_password" envconfig:"TRACT_EMAIL_SMTP_PASSWORD"`
	// From is the sender, as in "Tract <no-reply@example.com>".
	From string `json:"from" envconfig:"TRACT_EMAIL_FROM"`
	// ConsoleURL is where people open the console, as in "https://app.example.com/app/".
	// The links in the messages start with it.
	ConsoleURL string `json:"console_url" envconfig:"TRACT_EMAIL_CONSOLE_URL"`
}

// HashChainConfig controls the background hash-chainer that seals transaction
// history into a tamper-evident chain. It lives under transaction config and is
// disabled by default.
type HashChainConfig struct {
	Enabled       bool          `json:"enabled"        envconfig:"TRACT_TRANSACTION_HASHCHAIN_ENABLED"`
	PollInterval  time.Duration `json:"poll_interval"  envconfig:"TRACT_TRANSACTION_HASHCHAIN_POLL_INTERVAL"`
	BatchSize     int           `json:"batch_size"     envconfig:"TRACT_TRANSACTION_HASHCHAIN_BATCH_SIZE"`
	TrailingDelay time.Duration `json:"trailing_delay" envconfig:"TRACT_TRANSACTION_HASHCHAIN_TRAILING_DELAY"`
}

func (cnf *Configuration) RemoteMonitoringDSN() string {
	if strings.TrimSpace(cnf.MonitoringDSN) != "" {
		return cnf.MonitoringDSN
	}
	return ""
}

func loadConfigFromFile(file string) error {
	var cnf Configuration
	_, err := os.Stat(file)
	if err == nil {
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		err = json.NewDecoder(f).Decode(&cnf)
		if err != nil {
			return err
		}

	} else if errors.Is(err, os.ErrNotExist) {
		logrus.Info("config json not passed, will use env variables")
	}

	// override config from environment variables
	err = envconfig.Process("tract", &cnf)
	if err != nil {
		return err
	}

	err = cnf.validateAndAddDefaults()
	if err != nil {
		return err
	}

	ConfigStore.Store(&cnf)
	return err
}

func InitConfig(configFile string) error {
	logger()
	return loadConfigFromFile(configFile)
}

func Fetch() (*Configuration, error) {
	config := ConfigStore.Load()
	c, ok := config.(*Configuration)
	if !ok {
		return nil, errors.New("config not loaded from file. Create a json file called tract.json with your config ")
	}
	return c, nil
}

func (cnf *Configuration) validateAndAddDefaults() error {
	if err := cnf.validateRequiredFields(); err != nil {
		return err
	}

	cnf.setDefaultValues()
	cnf.trimWhitespace()
	cnf.setupRateLimiting()

	// The master key is the only credential that exists on a fresh database.
	// Starting without it leaves no way to authenticate the request that creates
	// the first API key, so the deployment is locked out rather than secure.
	if cnf.Server.Secure && strings.TrimSpace(cnf.Server.SecretKey) == "" {
		return errors.New(
			"server.secret_key is required when server.secure is true: it is the master key, the only credential that can create the first API key on a fresh database",
		)
	}

	if !cnf.Server.Secure {
		logrus.Warn(
			"SECURITY: server.secure is false — API authentication is DISABLED. Do not use this configuration in production.",
		)
	}

	if cnf.Notification.AllowPrivateTargets {
		logrus.Warn(
			"SECURITY: notification.allow_private_targets is true — notification and webhook URLs may point at loopback or private addresses. Use it only for a local receiver.",
		)
	}

	// Validate tokenization secret length (AES-256 requires 32 bytes)
	if len(cnf.TokenizationSecret) > 0 && len(cnf.TokenizationSecret) != 32 {
		logrus.Warn("tokenization secret should be 32 bytes for AES-256 encryption")
	}

	return nil
}

func (cnf *Configuration) validateRequiredFields() error {
	if cnf.DataSource.Dns == "" {
		return errors.New("data source DNS is required")
	}

	if cnf.Redis.Dns == "" {
		return errors.New("redis DNS is required")
	}

	return nil
}

func (cnf *Configuration) setDefaultValues() {
	// Project defaults
	if cnf.ProjectName == "" {
		cnf.ProjectName = "Tract Server"
		logrus.Warn("project name is empty, setting default name")
	}

	// Server defaults
	if cnf.Server.Port == "" {
		cnf.Server.Port = DEFAULT_PORT
		logrus.WithField("port", DEFAULT_PORT).Warn("port not specified in config, setting default")
	}

	if cnf.Server.MaxUploadSizeMB <= 0 {
		cnf.Server.MaxUploadSizeMB = DEFAULT_MAX_UPLOAD_SIZE_MB
	}

	if cnf.Server.MaxRequestBodySizeMB <= 0 {
		cnf.Server.MaxRequestBodySizeMB = DEFAULT_MAX_REQUEST_BODY_SIZE_MB
	}

	if cnf.Server.UploadURLTimeoutSec <= 0 {
		cnf.Server.UploadURLTimeoutSec = DEFAULT_UPLOAD_URL_TIMEOUT_SEC
	}

	if cnf.TypeSenseKey == "" {
		cnf.TypeSenseKey = DEFAULT_TYPESENSE_KEY
	}

	// Set module defaults
	cnf.setRedisDefaults()
	cnf.setDatabaseDefaults()
	cnf.setTransactionDefaults()
	cnf.setReconciliationDefaults()
	cnf.setPaymentsDefaults()
	cnf.setTypeSenseDefaults()
	cnf.setQueueDefaults()
	cnf.setHashChainDefaults()

	if cnf.EnableTelemetry {
		logrus.Info("telemetry enabled")
	} else {
		logrus.Info("telemetry disabled")
	}

	if cnf.EnableObservability {
		logrus.Info("observability enabled")
	} else {
		logrus.Info("observability disabled")
	}
}

func (cnf *Configuration) setHashChainDefaults() {
	// Enabled stays false unless explicitly turned on.
	if cnf.Transaction.HashChain.PollInterval <= 0 {
		cnf.Transaction.HashChain.PollInterval = 5 * time.Second
	}
	if cnf.Transaction.HashChain.BatchSize <= 0 {
		cnf.Transaction.HashChain.BatchSize = 1000
	}
	if cnf.Transaction.HashChain.TrailingDelay <= 0 {
		cnf.Transaction.HashChain.TrailingDelay = 30 * time.Second
	}
}

func (cnf *Configuration) setTransactionDefaults() {
	if cnf.Transaction.BatchSize == 0 {
		cnf.Transaction.BatchSize = defaultTransaction.BatchSize
	}
	if cnf.Transaction.MaxQueueSize == 0 {
		cnf.Transaction.MaxQueueSize = defaultTransaction.MaxQueueSize
	}
	if cnf.Transaction.MaxWorkers == 0 {
		cnf.Transaction.MaxWorkers = defaultTransaction.MaxWorkers
	}
	if cnf.Transaction.LockDuration == 0 {
		cnf.Transaction.LockDuration = defaultTransaction.LockDuration
	} else if cnf.Transaction.LockDuration > 0 && cnf.Transaction.LockDuration < time.Second {
		cnf.Transaction.LockDuration = cnf.Transaction.LockDuration * time.Second
	}
	if cnf.Transaction.LockWaitTimeout == 0 {
		cnf.Transaction.LockWaitTimeout = defaultTransaction.LockWaitTimeout
	} else if cnf.Transaction.LockWaitTimeout > 0 && cnf.Transaction.LockWaitTimeout < time.Second {
		cnf.Transaction.LockWaitTimeout = cnf.Transaction.LockWaitTimeout * time.Second
	}
	if !cnf.Transaction.EnableCoalescing {
		cnf.Transaction.EnableCoalescing = defaultTransaction.EnableCoalescing
	}
	if cnf.Transaction.IndexQueuePrefix == "" {
		cnf.Transaction.IndexQueuePrefix = defaultTransaction.IndexQueuePrefix
	}
}

// setPaymentsDefaults keeps existing deployments working: before multi-provider
// support, AbacatePay was the only provider the builder could construct, so it
// stays the default when nothing selects one.
func (cnf *Configuration) setPaymentsDefaults() {
	cnf.Payments.DefaultProvider = strings.TrimSpace(cnf.Payments.DefaultProvider)
	if cnf.Payments.DefaultProvider == "" {
		cnf.Payments.DefaultProvider = "abacatepay"
	}
}

func (cnf *Configuration) setReconciliationDefaults() {
	if cnf.Reconciliation.DefaultStrategy == "" {
		cnf.Reconciliation.DefaultStrategy = defaultReconciliation.DefaultStrategy
	}
	if cnf.Reconciliation.ProgressInterval == 0 {
		cnf.Reconciliation.ProgressInterval = defaultReconciliation.ProgressInterval
	}
	if cnf.Reconciliation.MaxRetries == 0 {
		cnf.Reconciliation.MaxRetries = defaultReconciliation.MaxRetries
	}
	if cnf.Reconciliation.RetryDelay == 0 {
		cnf.Reconciliation.RetryDelay = defaultReconciliation.RetryDelay
	}
}

func (cnf *Configuration) setTypeSenseDefaults() {
	if cnf.TypeSense.BackpressureRetryInterval <= 0 {
		cnf.TypeSense.BackpressureRetryInterval = defaultTypeSense.BackpressureRetryInterval
	}
}

func (cnf *Configuration) setQueueDefaults() {
	if cnf.Queue.TransactionQueue == "" {
		cnf.Queue.TransactionQueue = defaultQueue.TransactionQueue
	}
	if cnf.Queue.WebhookQueue == "" {
		cnf.Queue.WebhookQueue = defaultQueue.WebhookQueue
	}
	if cnf.Queue.IndexQueue == "" {
		cnf.Queue.IndexQueue = defaultQueue.IndexQueue
	}
	// The reconciliation pull queue and its cron. Both need an explicit default
	// here: this function applies defaults field by field, so a new field added to
	// defaultQueue alone would stay empty and the scheduler would silently
	// disable itself.
	if cnf.Queue.ReconPullQueue == "" {
		cnf.Queue.ReconPullQueue = defaultQueue.ReconPullQueue
	}
	if cnf.Queue.ReconPullSchedule == "" {
		cnf.Queue.ReconPullSchedule = defaultQueue.ReconPullSchedule
	}
	if cnf.Reconciliation.CandidateSource == "" {
		cnf.Reconciliation.CandidateSource = "ledger"
	}
	if cnf.Queue.ReconPruneQueue == "" {
		cnf.Queue.ReconPruneQueue = defaultQueue.ReconPruneQueue
	}
	if cnf.Queue.ReconPruneSchedule == "" {
		cnf.Queue.ReconPruneSchedule = defaultQueue.ReconPruneSchedule
	}
	if cnf.Queue.PaymentsProjectionQueue == "" {
		cnf.Queue.PaymentsProjectionQueue = defaultQueue.PaymentsProjectionQueue
	}
	if cnf.Queue.PaymentsProjectionSchedule == "" {
		cnf.Queue.PaymentsProjectionSchedule = defaultQueue.PaymentsProjectionSchedule
	}
	if cnf.Queue.InflightExpiryQueue == "" {
		cnf.Queue.InflightExpiryQueue = defaultQueue.InflightExpiryQueue
	}
	if cnf.Queue.InflightCommitQueue == "" {
		cnf.Queue.InflightCommitQueue = defaultQueue.InflightCommitQueue
	}
	if cnf.Queue.NumberOfQueues == 0 {
		cnf.Queue.NumberOfQueues = defaultQueue.NumberOfQueues
	}
	if cnf.Queue.HotQueueName == "" {
		cnf.Queue.HotQueueName = defaultQueue.HotQueueName
	}
	if cnf.Queue.HotQueueConcurrency == 0 {
		cnf.Queue.HotQueueConcurrency = defaultQueue.HotQueueConcurrency
	}
	if cnf.Queue.HotPairTTL == 0 {
		cnf.Queue.HotPairTTL = defaultQueue.HotPairTTL
	} else {
		cnf.Queue.HotPairTTL = cnf.Queue.HotPairTTL * time.Second
	}
	if cnf.Queue.HotPairLockContentionThreshold == 0 {
		cnf.Queue.HotPairLockContentionThreshold = defaultQueue.HotPairLockContentionThreshold
	}
	if cnf.Queue.MaxRetryAttempts == 0 {
		cnf.Queue.MaxRetryAttempts = defaultQueue.MaxRetryAttempts
	}
	if cnf.Queue.MonitoringPort == "" {
		cnf.Queue.MonitoringPort = defaultQueue.MonitoringPort
	}
	if cnf.Queue.WebhookConcurrency == 0 {
		cnf.Queue.WebhookConcurrency = defaultQueue.WebhookConcurrency
	}
	if cnf.Queue.TransactionWorkerConcurrency == 0 {
		cnf.Queue.TransactionWorkerConcurrency = defaultQueue.TransactionWorkerConcurrency
	}
	if cnf.Queue.BackpressureMemoryPercent == 0 {
		cnf.Queue.BackpressureMemoryPercent = defaultQueue.BackpressureMemoryPercent
	}
	if cnf.Queue.BackpressureCheckInterval == 0 {
		cnf.Queue.BackpressureCheckInterval = defaultQueue.BackpressureCheckInterval
	}
}

func (cnf *Configuration) setRedisDefaults() {
	if cnf.Redis.PoolSize == 0 {
		cnf.Redis.PoolSize = defaultRedis.PoolSize
	}
	if cnf.Redis.MinIdleConns == 0 {
		cnf.Redis.MinIdleConns = defaultRedis.MinIdleConns
	}
	if cnf.Redis.ConnMaxIdleTime == 0 {
		cnf.Redis.ConnMaxIdleTime = defaultRedis.ConnMaxIdleTime
	}
}

func (cnf *Configuration) setDatabaseDefaults() {
	if cnf.DataSource.MaxOpenConns == 0 {
		cnf.DataSource.MaxOpenConns = defaultDatabase.MaxOpenConns
	}
	if cnf.DataSource.MaxIdleConns == 0 {
		cnf.DataSource.MaxIdleConns = defaultDatabase.MaxIdleConns
	}
	if cnf.DataSource.ConnMaxLifetime == 0 {
		cnf.DataSource.ConnMaxLifetime = defaultDatabase.ConnMaxLifetime
	}
	if cnf.DataSource.ConnMaxIdleTime == 0 {
		cnf.DataSource.ConnMaxIdleTime = defaultDatabase.ConnMaxIdleTime
	}
}

func (cnf *Configuration) trimWhitespace() {
	cnf.ProjectName = strings.TrimSpace(cnf.ProjectName)
	cnf.Server.Port = strings.TrimSpace(cnf.Server.Port)
	cnf.DataSource.Dns = strings.TrimSpace(cnf.DataSource.Dns)
	cnf.Redis.Dns = strings.TrimSpace(cnf.Redis.Dns)
}

// UploadDomainWhitelistHosts returns the parsed, trimmed, de-duplicated, lowercase
// list of exact hostnames permitted as targets for URL-based reconciliation
// uploads. Entries may be supplied as bare hostnames ("example.com") or full
// URLs ("https://example.com/path"); the hostname is extracted either way.
// An empty/unset whitelist yields an empty slice, which the upload handler
// treats as deny-by-default.
func (cnf *Configuration) UploadDomainWhitelistHosts() []string {
	raw := strings.TrimSpace(cnf.Server.UploadDomainWhitelist)
	if raw == "" {
		return nil
	}

	seen := make(map[string]struct{})
	hosts := make([]string, 0, 4)
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		// Tolerate entries supplied as full URLs by extracting the hostname.
		var host string
		if strings.Contains(entry, "://") {
			if u, err := url.Parse(entry); err == nil {
				host = u.Hostname()
			}
		} else {
			host = entry
		}
		host = strings.ToLower(strings.TrimSpace(host))
		if host == "" {
			continue
		}
		if _, ok := seen[host]; ok {
			continue
		}
		seen[host] = struct{}{}
		hosts = append(hosts, host)
	}
	return hosts
}

func (cnf *Configuration) setupRateLimiting() {

	if cnf.RateLimit.RequestsPerSecond == nil && cnf.RateLimit.Burst == nil {
		defaultRPS := 5000000.0
		defaultBurst := 10000000

		cnf.RateLimit.RequestsPerSecond = &defaultRPS
		cnf.RateLimit.Burst = &defaultBurst

		logrus.WithFields(logrus.Fields{
			"rps":   defaultRPS,
			"burst": defaultBurst,
		}).Info("rate limiting not configured, using defaults")
	}

	if cnf.RateLimit.RequestsPerSecond != nil && cnf.RateLimit.Burst == nil {
		defaultBurst := 2 * int(*cnf.RateLimit.RequestsPerSecond)
		cnf.RateLimit.Burst = &defaultBurst
		logrus.WithField("burst", defaultBurst).Warn("rate limit burst not specified, setting default")
	}
	if cnf.RateLimit.RequestsPerSecond == nil && cnf.RateLimit.Burst != nil {
		defaultRPS := float64(*cnf.RateLimit.Burst) / 2
		cnf.RateLimit.RequestsPerSecond = &defaultRPS
		logrus.WithField("rps", defaultRPS).Warn("rate limit RPS not specified, setting default")
	}
	if cnf.RateLimit.CleanupIntervalSec == nil {
		defaultCleanup := DEFAULT_CLEANUP_SEC
		cnf.RateLimit.CleanupIntervalSec = &defaultCleanup
		logrus.WithField("cleanup_interval_sec", defaultCleanup).
			Warn("rate limit cleanup interval not specified, setting default")
	}
}

// MockConfig sets a mock configuration for testing purposes.
func MockConfig(mockConfig *Configuration) {
	err := mockConfig.validateAndAddDefaults()
	if err != nil {
		logrus.WithError(err).Error("error setting mock config")
		return
	}
	ConfigStore.Store(mockConfig)
}

func logger() {
	// Configure logrus defaults
	logrus.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
	})
}
