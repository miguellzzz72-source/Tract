package apierror

import "net/http"

// Domain-prefixed error codes. These are the canonical, client-facing codes
// returned in the `error_detail.code` field of every error response.
// Each code maps to exactly one default HTTP status (see statusByCode).
//
// The six legacy codes in apierror.go (NOT_FOUND, CONFLICT, ...) remain valid
// for internal construction — they are normalized to their GEN_* equivalents
// at the response boundary via Normalize.
const (
	// GEN — generic / cross-cutting
	ErrGenMalformedRequest ErrorCode = "GEN_MALFORMED_REQUEST"
	ErrGenValidation       ErrorCode = "GEN_VALIDATION_ERROR"
	ErrGenMissingParameter ErrorCode = "GEN_MISSING_PARAMETER"
	ErrGenBadRequest       ErrorCode = "GEN_BAD_REQUEST"
	ErrGenNotFound         ErrorCode = "GEN_NOT_FOUND"
	ErrGenConflict         ErrorCode = "GEN_CONFLICT"
	ErrGenResourceLocked   ErrorCode = "GEN_RESOURCE_LOCKED"
	ErrGenPayloadTooLarge  ErrorCode = "GEN_PAYLOAD_TOO_LARGE"
	ErrGenRateLimited      ErrorCode = "GEN_RATE_LIMITED"
	ErrGenInternal         ErrorCode = "GEN_INTERNAL"

	// AUTH — authentication / authorization
	ErrAuthMissingAPIKey           ErrorCode = "AUTH_MISSING_API_KEY"
	ErrAuthInvalidAPIKey           ErrorCode = "AUTH_INVALID_API_KEY"
	ErrAuthExpiredAPIKey           ErrorCode = "AUTH_EXPIRED_API_KEY"
	ErrAuthMissingPrincipal        ErrorCode = "AUTH_MISSING_PRINCIPAL"
	ErrAuthInsufficientPermissions ErrorCode = "AUTH_INSUFFICIENT_PERMISSIONS"
	ErrAuthUnknownResource         ErrorCode = "AUTH_UNKNOWN_RESOURCE"
	ErrAuthMasterKeyRequired       ErrorCode = "AUTH_MASTER_KEY_REQUIRED"
	ErrAuthCrossOwnerAccess        ErrorCode = "AUTH_CROSS_OWNER_ACCESS"
	ErrAuthScopeEscalation         ErrorCode = "AUTH_SCOPE_ESCALATION"
	ErrAuthMetricsTokenRequired    ErrorCode = "AUTH_METRICS_TOKEN_REQUIRED"
	ErrAuthInvalidBearerToken      ErrorCode = "AUTH_INVALID_BEARER_TOKEN"
	ErrAuthMetricsDisabled         ErrorCode = "AUTH_METRICS_DISABLED"
	ErrAuthSessionExpired          ErrorCode = "AUTH_SESSION_EXPIRED"
	ErrAuthCSRFInvalid             ErrorCode = "AUTH_CSRF_INVALID"
	ErrAuthInvalidCredentials      ErrorCode = "AUTH_INVALID_CREDENTIALS"

	// CONSOLE — people who sign in with an email and a password
	ErrConUnavailable      ErrorCode = "CONSOLE_UNAVAILABLE"
	ErrConAlreadySetUp     ErrorCode = "CONSOLE_ALREADY_SET_UP"
	ErrConUserNotFound     ErrorCode = "CONSOLE_USER_NOT_FOUND"
	ErrConEmailTaken       ErrorCode = "CONSOLE_EMAIL_TAKEN"
	ErrConLastOwner        ErrorCode = "CONSOLE_LAST_OWNER"
	ErrConPasswordInvalid  ErrorCode = "CONSOLE_PASSWORD_INVALID"
	ErrConWrongPassword    ErrorCode = "CONSOLE_WRONG_PASSWORD"
	ErrConBusy             ErrorCode = "CONSOLE_BUSY"
	ErrConLinkInvalid      ErrorCode = "CONSOLE_LINK_INVALID"
	ErrConEmailUnavailable ErrorCode = "CONSOLE_EMAIL_UNAVAILABLE"
	ErrConEmailUnverified  ErrorCode = "CONSOLE_EMAIL_UNVERIFIED"
	ErrConCodeRequired     ErrorCode = "CONSOLE_CODE_REQUIRED"
	ErrConCodeInvalid      ErrorCode = "CONSOLE_CODE_INVALID"
	ErrConFactorOn         ErrorCode = "CONSOLE_SECOND_FACTOR_ON"
	ErrConSSONotFound      ErrorCode = "CONSOLE_SSO_NOT_FOUND"
	ErrConSSOUnavailable   ErrorCode = "CONSOLE_SSO_UNAVAILABLE"
	ErrConSSORequired      ErrorCode = "CONSOLE_SSO_REQUIRED"
	ErrConSSOProvider      ErrorCode = "CONSOLE_SSO_PROVIDER"
	ErrConSSOSecret        ErrorCode = "CONSOLE_SSO_SECRET_REQUIRED"
	ErrConSSOUntested      ErrorCode = "CONSOLE_SSO_UNTESTED"
	ErrConSSOChanged       ErrorCode = "CONSOLE_SSO_CHANGED"
	ErrConSSOLastWay       ErrorCode = "CONSOLE_SSO_LAST_WAY_IN"
	ErrConDomainPending    ErrorCode = "CONSOLE_DOMAIN_PENDING"
	ErrConDomainTaken      ErrorCode = "CONSOLE_DOMAIN_TAKEN"

	// WEBHOOK — where an account hears what happened in it
	ErrWhkNotFound    ErrorCode = "WEBHOOK_NOT_FOUND"
	ErrWhkLimit       ErrorCode = "WEBHOOK_LIMIT"
	ErrWhkUnavailable ErrorCode = "WEBHOOK_UNAVAILABLE"

	ErrConAssistantsOff        ErrorCode = "CONSOLE_ASSISTANTS_OFF"
	ErrConAssistantNotFound    ErrorCode = "CONSOLE_ASSISTANT_NOT_FOUND"
	ErrConAssistantUnknown     ErrorCode = "CONSOLE_ASSISTANT_UNKNOWN"
	ErrConAssistantUnreachable ErrorCode = "CONSOLE_ASSISTANT_UNREACHABLE"

	ErrConNoticesOff     ErrorCode = "CONSOLE_NOTICES_OFF"
	ErrConNoticeRefused  ErrorCode = "CONSOLE_NOTICE_REFUSED"
	ErrConDeviceNotFound ErrorCode = "CONSOLE_DEVICE_NOT_FOUND"
	ErrConDeviceGone     ErrorCode = "CONSOLE_DEVICE_GONE"
	ErrConDeviceLimit    ErrorCode = "CONSOLE_DEVICE_LIMIT"

	ErrConExportBusy ErrorCode = "CONSOLE_EXPORT_BUSY"

	// APIKEY — API-key resource management
	ErrAPIKeyNotFound      ErrorCode = "APIKEY_NOT_FOUND"
	ErrAPIKeyOwnerRequired ErrorCode = "APIKEY_OWNER_REQUIRED"
	ErrAPIKeyInvalid       ErrorCode = "APIKEY_INVALID"

	// TXN — transactions
	ErrTxnNotFound             ErrorCode = "TXN_NOT_FOUND"
	ErrTxnInsufficientFunds    ErrorCode = "TXN_INSUFFICIENT_FUNDS"
	ErrTxnInvalidAmount        ErrorCode = "TXN_INVALID_AMOUNT"
	ErrTxnPrecisionNotInteger  ErrorCode = "TXN_PRECISION_NOT_INTEGER"
	ErrTxnInvalidDistribution  ErrorCode = "TXN_INVALID_DISTRIBUTION"
	ErrTxnDuplicateReference   ErrorCode = "TXN_DUPLICATE_REFERENCE"
	ErrTxnNotInflight          ErrorCode = "TXN_NOT_INFLIGHT"
	ErrTxnAlreadyCommitted     ErrorCode = "TXN_ALREADY_COMMITTED"
	ErrTxnAlreadyVoided        ErrorCode = "TXN_ALREADY_VOIDED"
	ErrTxnAlreadyRefunded      ErrorCode = "TXN_ALREADY_REFUNDED"
	ErrTxnCommitAmountExceeded ErrorCode = "TXN_COMMIT_AMOUNT_EXCEEDED"
	ErrTxnInvalidStatusAction  ErrorCode = "TXN_INVALID_STATUS_ACTION"
	ErrTxnBulkEmpty            ErrorCode = "TXN_BULK_EMPTY"
	ErrTxnBulkLimitExceeded    ErrorCode = "TXN_BULK_LIMIT_EXCEEDED"
	ErrTxnValidation           ErrorCode = "TXN_VALIDATION_ERROR"

	// BAL — balances & monitors
	ErrBalNotFound         ErrorCode = "BAL_NOT_FOUND"
	ErrBalHistoryNotFound  ErrorCode = "BAL_HISTORY_NOT_FOUND"
	ErrBalInvalidTimestamp ErrorCode = "BAL_INVALID_TIMESTAMP"
	ErrBalValidation       ErrorCode = "BAL_VALIDATION_ERROR"
	ErrBalMonitorNotFound  ErrorCode = "BAL_MONITOR_NOT_FOUND"

	// LGR — ledgers
	ErrLgrNotFound  ErrorCode = "LGR_NOT_FOUND"
	ErrLgrDuplicate ErrorCode = "LGR_DUPLICATE"
	// ErrLgrAccountLimit: the account has as many records of the kind as it may.
	ErrLgrAccountLimit ErrorCode = "LGR_ACCOUNT_LIMIT"

	// ACC — accounts
	ErrAccNotFound         ErrorCode = "ACC_NOT_FOUND"
	ErrAccDuplicate        ErrorCode = "ACC_DUPLICATE"
	ErrAccGenerationFailed ErrorCode = "ACC_GENERATION_FAILED"

	// IDT — identities & tokenization
	ErrIdtNotFound              ErrorCode = "IDT_NOT_FOUND"
	ErrIdtValidation            ErrorCode = "IDT_VALIDATION_ERROR"
	ErrIdtFieldNotTokenizable   ErrorCode = "IDT_FIELD_NOT_TOKENIZABLE"
	ErrIdtFieldAlreadyTokenized ErrorCode = "IDT_FIELD_ALREADY_TOKENIZED"
	ErrIdtFieldNotTokenized     ErrorCode = "IDT_FIELD_NOT_TOKENIZED"
	ErrIdtFieldNotFound         ErrorCode = "IDT_FIELD_NOT_FOUND"
	ErrIdtTokenizationDisabled  ErrorCode = "IDT_TOKENIZATION_DISABLED"

	// RECON — reconciliation
	ErrReconNotFound               ErrorCode = "RECON_NOT_FOUND"
	ErrReconRuleNotFound           ErrorCode = "RECON_RULE_NOT_FOUND"
	ErrReconUploadFailed           ErrorCode = "RECON_UPLOAD_FAILED"
	ErrReconUploadProcessingFailed ErrorCode = "RECON_UPLOAD_PROCESSING_FAILED"
	ErrReconUploadURLInvalid       ErrorCode = "RECON_UPLOAD_URL_INVALID"
	ErrReconUploadHostNotAllowed   ErrorCode = "RECON_UPLOAD_HOST_NOT_ALLOWED"
	ErrReconRuleInvalid            ErrorCode = "RECON_RULE_INVALID"
	ErrReconMatchingRulesRequired  ErrorCode = "RECON_MATCHING_RULES_REQUIRED"
	ErrReconExternalTxnsRequired   ErrorCode = "RECON_EXTERNAL_TXNS_REQUIRED"
	ErrReconStartFailed            ErrorCode = "RECON_START_FAILED"
	ErrReconUnavailable            ErrorCode = "RECON_UNAVAILABLE"
	ErrReconSourceInactive         ErrorCode = "RECON_SOURCE_INACTIVE"
	ErrReconSourceKindMismatch     ErrorCode = "RECON_SOURCE_KIND_MISMATCH"
	ErrReconSourcePrecisionLocked  ErrorCode = "RECON_SOURCE_PRECISION_LOCKED"
	// A provider connector refused the credential, or could not be reached.
	ErrReconProviderRejected ErrorCode = "RECON_PROVIDER_REJECTED"
	// Webhook receiver outcomes. The status code decides whether the provider
	// retries, so these are chosen for the retry policy, not for aesthetics.
	ErrReconWebhookUnauthorized ErrorCode = "RECON_WEBHOOK_UNAUTHORIZED"
	ErrReconWebhookSignature    ErrorCode = "RECON_WEBHOOK_SIGNATURE"
	ErrReconWebhookUnavailable  ErrorCode = "RECON_WEBHOOK_UNAVAILABLE"
	// Payment webhook receiver outcomes. Same retry-policy reasoning as the
	// reconciliation codes above: 401 and 400 stop the provider from retrying,
	// 503 asks for the retry that succeeds once the deployment is configured, and
	// an unknown provider is terminal because a wrong URL will not start working.
	ErrPaymentWebhookUnauthorized    ErrorCode = "PAY_WEBHOOK_UNAUTHORIZED"
	ErrPaymentWebhookInvalid         ErrorCode = "PAY_WEBHOOK_INVALID"
	ErrPaymentWebhookUnavailable     ErrorCode = "PAY_WEBHOOK_UNAVAILABLE"
	ErrPaymentWebhookUnknownProvider ErrorCode = "PAY_WEBHOOK_UNKNOWN_PROVIDER"
	ErrReconProviderUnreachable      ErrorCode = "RECON_PROVIDER_UNREACHABLE"
	ErrReconPrecisionMismatch        ErrorCode = "RECON_PRECISION_MISMATCH"
	ErrReconInvalidDecision          ErrorCode = "RECON_INVALID_DECISION"
	ErrReconAlreadyReviewed          ErrorCode = "RECON_ALREADY_REVIEWED"
	ErrReconSelectionTooLarge        ErrorCode = "RECON_SELECTION_TOO_LARGE"
	// A self-serve account already has all it may keep.
	ErrReconAccountLimit ErrorCode = "RECON_ACCOUNT_LIMIT"
	// Adjustment preparation.
	ErrReconRuleAmbiguous        ErrorCode = "RECON_RULE_AMBIGUOUS"
	ErrReconAdjustmentNotAllowed ErrorCode = "RECON_ADJUSTMENT_NOT_ALLOWED"
	ErrReconAdjustmentTooLarge   ErrorCode = "RECON_ADJUSTMENT_TOO_LARGE"
	ErrReconAdjustmentExists     ErrorCode = "RECON_ADJUSTMENT_EXISTS"
	ErrReconNotAuthorized        ErrorCode = "RECON_NOT_AUTHORIZED"
	// Closing.
	ErrReconCloseNotFound  ErrorCode = "RECON_CLOSE_NOT_FOUND"
	ErrReconAlreadyClosed  ErrorCode = "RECON_ALREADY_CLOSED"
	ErrReconCloseBlocked   ErrorCode = "RECON_CLOSE_BLOCKED"
	ErrReconCloseNeedsNote ErrorCode = "RECON_CLOSE_NEEDS_NOTE"

	// META — entity metadata
	ErrMetaEntityNotFound    ErrorCode = "META_ENTITY_NOT_FOUND"
	ErrMetaUnsupportedEntity ErrorCode = "META_UNSUPPORTED_ENTITY"
	ErrMetaInvalidEntityID   ErrorCode = "META_INVALID_ENTITY_ID"

	// HOOK — webhook management
	ErrHookNotFound        ErrorCode = "HOOK_NOT_FOUND"
	ErrHookInvalid         ErrorCode = "HOOK_INVALID"
	ErrHookOperationFailed ErrorCode = "HOOK_OPERATION_FAILED"

	// QUEUE — async processing
	ErrQueueBackpressure ErrorCode = "QUEUE_BACKPRESSURE"

	// SRCH — search & reindex
	ErrSrchQueryInvalid      ErrorCode = "SRCH_QUERY_INVALID"
	ErrSrchFailed            ErrorCode = "SRCH_FAILED"
	ErrSrchReindexInProgress ErrorCode = "SRCH_REINDEX_IN_PROGRESS"
	ErrSrchReindexNotStarted ErrorCode = "SRCH_REINDEX_NOT_STARTED"

	// WFL — durable financial workflows
	ErrWflNotFound       ErrorCode = "WFL_NOT_FOUND"
	ErrWflInvalid        ErrorCode = "WFL_INVALID"
	ErrWflImmutable      ErrorCode = "WFL_IMMUTABLE"
	ErrWflNotPublished   ErrorCode = "WFL_NOT_PUBLISHED"
	ErrWflRunNotFound    ErrorCode = "WFL_RUN_NOT_FOUND"
	ErrWflRunTerminal    ErrorCode = "WFL_RUN_TERMINAL"
	ErrWflUnavailable    ErrorCode = "WFL_UNAVAILABLE"
	ErrWflNotExecutable  ErrorCode = "WFL_NOT_EXECUTABLE"
	ErrWflRunNotRunnable ErrorCode = "WFL_RUN_NOT_RUNNABLE"
	ErrWflConflict       ErrorCode = "WFL_CONFLICT"

	// BILL - billing, plans, usage and licenses
	ErrBillUnavailable            ErrorCode = "BILL_UNAVAILABLE"
	ErrBillInvalidRequest         ErrorCode = "BILL_INVALID_REQUEST"
	ErrBillNoRecurrence           ErrorCode = "BILL_NO_RECURRENCE"
	ErrBillNoCharge               ErrorCode = "BILL_CHARGE_NOT_FOUND"
	ErrBillClaimWaiting           ErrorCode = "BILL_CLAIM_WAITING"
	ErrBillLineUsed               ErrorCode = "BILL_LINE_USED"
	ErrBillStatementUnreadable    ErrorCode = "BILL_STATEMENT_UNREADABLE"
	ErrBillPlanUnavailable        ErrorCode = "BILL_PLAN_UNAVAILABLE"
	ErrBillTrialAlreadyUsed       ErrorCode = "BILL_TRIAL_ALREADY_USED"
	ErrBillEmailTaken             ErrorCode = "BILL_EMAIL_TAKEN"
	ErrBillQuotaExceeded          ErrorCode = "BILL_QUOTA_EXCEEDED"
	ErrBillPlanLimit              ErrorCode = "BILL_PLAN_LIMIT"
	ErrBillProviderUnavailable    ErrorCode = "BILL_PROVIDER_UNAVAILABLE"
	ErrBillProviderRejected       ErrorCode = "BILL_PROVIDER_REJECTED"
	ErrBillWebhookUnauthorized    ErrorCode = "BILL_WEBHOOK_UNAUTHORIZED"
	ErrBillWebhookInvalid         ErrorCode = "BILL_WEBHOOK_INVALID"
	ErrBillWebhookUnavailable     ErrorCode = "BILL_WEBHOOK_UNAVAILABLE"
	ErrBillWebhookUnknownProvider ErrorCode = "BILL_WEBHOOK_UNKNOWN_PROVIDER"
	ErrBillLicenseUnavailable     ErrorCode = "BILL_LICENSE_UNAVAILABLE"
	ErrBillLicenseNotActive       ErrorCode = "BILL_LICENSE_NOT_ACTIVE"

	// ADMIN - administrative operations
	ErrAdminBackupFailed ErrorCode = "ADMIN_BACKUP_FAILED"
)

// statusByCode is the single source of truth for the default HTTP status of
// every error code, including the six legacy codes.
var statusByCode = map[ErrorCode]int{
	ErrGenMalformedRequest: http.StatusBadRequest,
	ErrGenValidation:       http.StatusBadRequest,
	ErrGenMissingParameter: http.StatusBadRequest,
	ErrGenBadRequest:       http.StatusBadRequest,
	ErrGenNotFound:         http.StatusNotFound,
	ErrGenConflict:         http.StatusConflict,
	ErrGenResourceLocked:   http.StatusLocked,
	ErrGenPayloadTooLarge:  http.StatusRequestEntityTooLarge,
	ErrGenRateLimited:      http.StatusTooManyRequests,
	ErrGenInternal:         http.StatusInternalServerError,

	ErrAuthMissingAPIKey:           http.StatusUnauthorized,
	ErrAuthInvalidAPIKey:           http.StatusUnauthorized,
	ErrAuthExpiredAPIKey:           http.StatusUnauthorized,
	ErrAuthMissingPrincipal:        http.StatusUnauthorized,
	ErrAuthInsufficientPermissions: http.StatusForbidden,
	ErrAuthUnknownResource:         http.StatusForbidden,
	ErrAuthMasterKeyRequired:       http.StatusForbidden,
	ErrAuthCrossOwnerAccess:        http.StatusForbidden,
	ErrAuthScopeEscalation:         http.StatusForbidden,
	ErrAuthMetricsTokenRequired:    http.StatusUnauthorized,
	ErrAuthInvalidBearerToken:      http.StatusUnauthorized,
	ErrAuthMetricsDisabled:         http.StatusForbidden,
	ErrAuthSessionExpired:          http.StatusUnauthorized,
	ErrAuthCSRFInvalid:             http.StatusForbidden,
	ErrAuthInvalidCredentials:      http.StatusUnauthorized,

	ErrConUnavailable:      http.StatusServiceUnavailable,
	ErrConAlreadySetUp:     http.StatusConflict,
	ErrConUserNotFound:     http.StatusNotFound,
	ErrConEmailTaken:       http.StatusConflict,
	ErrConLastOwner:        http.StatusConflict,
	ErrConPasswordInvalid:  http.StatusBadRequest,
	ErrConWrongPassword:    http.StatusForbidden,
	ErrConBusy:             http.StatusServiceUnavailable,
	ErrConLinkInvalid:      http.StatusBadRequest,
	ErrConEmailUnavailable: http.StatusServiceUnavailable,
	ErrConEmailUnverified:  http.StatusForbidden,
	ErrConSSONotFound:      http.StatusNotFound,
	ErrConSSOUnavailable:   http.StatusServiceUnavailable,
	ErrConSSORequired:      http.StatusForbidden,
	ErrConSSOProvider:      http.StatusBadGateway,
	ErrConSSOSecret:        http.StatusBadRequest,
	ErrConSSOUntested:      http.StatusConflict,
	ErrConSSOChanged:       http.StatusConflict,
	ErrConSSOLastWay:       http.StatusConflict,
	ErrConDomainPending:    http.StatusConflict,
	ErrConDomainTaken:      http.StatusConflict,

	ErrWhkNotFound:    http.StatusNotFound,
	ErrWhkLimit:       http.StatusConflict,
	ErrWhkUnavailable: http.StatusServiceUnavailable,

	ErrConAssistantsOff:        http.StatusNotFound,
	ErrConAssistantNotFound:    http.StatusNotFound,
	ErrConAssistantUnknown:     http.StatusBadRequest,
	ErrConAssistantUnreachable: http.StatusBadGateway,
	ErrConNoticesOff:           http.StatusNotFound,
	ErrConNoticeRefused:        http.StatusBadGateway,
	ErrConDeviceNotFound:       http.StatusNotFound,
	ErrConDeviceGone:           http.StatusGone,
	ErrConDeviceLimit:          http.StatusConflict,
	ErrConExportBusy:           http.StatusConflict,
	ErrConCodeRequired:         http.StatusForbidden,
	ErrConCodeInvalid:          http.StatusForbidden,
	ErrConFactorOn:             http.StatusConflict,

	ErrAPIKeyNotFound:      http.StatusNotFound,
	ErrAPIKeyOwnerRequired: http.StatusBadRequest,
	ErrAPIKeyInvalid:       http.StatusBadRequest,

	ErrTxnNotFound:             http.StatusNotFound,
	ErrTxnInsufficientFunds:    http.StatusBadRequest,
	ErrTxnInvalidAmount:        http.StatusBadRequest,
	ErrTxnPrecisionNotInteger:  http.StatusBadRequest,
	ErrTxnInvalidDistribution:  http.StatusBadRequest,
	ErrTxnDuplicateReference:   http.StatusConflict,
	ErrTxnNotInflight:          http.StatusBadRequest,
	ErrTxnAlreadyCommitted:     http.StatusConflict,
	ErrTxnAlreadyVoided:        http.StatusConflict,
	ErrTxnAlreadyRefunded:      http.StatusConflict,
	ErrTxnCommitAmountExceeded: http.StatusBadRequest,
	ErrTxnInvalidStatusAction:  http.StatusBadRequest,
	ErrTxnBulkEmpty:            http.StatusBadRequest,
	ErrTxnBulkLimitExceeded:    http.StatusBadRequest,
	ErrTxnValidation:           http.StatusBadRequest,

	ErrBalNotFound:         http.StatusNotFound,
	ErrBalHistoryNotFound:  http.StatusNotFound,
	ErrBalInvalidTimestamp: http.StatusBadRequest,
	ErrBalValidation:       http.StatusBadRequest,
	ErrBalMonitorNotFound:  http.StatusNotFound,

	ErrLgrNotFound:  http.StatusNotFound,
	ErrLgrDuplicate: http.StatusConflict,

	ErrLgrAccountLimit: http.StatusUnprocessableEntity,

	ErrAccNotFound:         http.StatusNotFound,
	ErrAccDuplicate:        http.StatusConflict,
	ErrAccGenerationFailed: http.StatusInternalServerError,

	ErrIdtNotFound:              http.StatusNotFound,
	ErrIdtValidation:            http.StatusBadRequest,
	ErrIdtFieldNotTokenizable:   http.StatusBadRequest,
	ErrIdtFieldAlreadyTokenized: http.StatusConflict,
	ErrIdtFieldNotTokenized:     http.StatusBadRequest,
	ErrIdtFieldNotFound:         http.StatusBadRequest,
	ErrIdtTokenizationDisabled:  http.StatusForbidden,

	ErrReconNotFound:               http.StatusNotFound,
	ErrReconRuleNotFound:           http.StatusNotFound,
	ErrReconUploadFailed:           http.StatusBadRequest,
	ErrReconUploadProcessingFailed: http.StatusInternalServerError,
	ErrReconUploadURLInvalid:       http.StatusBadRequest,
	ErrReconUploadHostNotAllowed:   http.StatusBadRequest,
	ErrReconRuleInvalid:            http.StatusBadRequest,
	ErrReconMatchingRulesRequired:  http.StatusBadRequest,
	ErrReconExternalTxnsRequired:   http.StatusBadRequest,
	ErrReconStartFailed:            http.StatusInternalServerError,
	ErrReconUnavailable:            http.StatusServiceUnavailable,
	ErrReconSourceInactive:         http.StatusConflict,
	ErrReconSourceKindMismatch:     http.StatusBadRequest,
	ErrReconSourcePrecisionLocked:  http.StatusConflict,
	ErrReconProviderRejected:       http.StatusUnprocessableEntity,
	// 401 and not 403: the provider retries nothing on 4xx, which is what a wrong
	// secret deserves — but the code tells the operator it is a credential, not a
	// malformed request.
	ErrReconWebhookUnauthorized: http.StatusUnauthorized,
	ErrReconWebhookSignature:    http.StatusUnauthorized,
	// 503 so a deployment with no secret configured asks for a retry: once the
	// secret is set, the same delivery succeeds. Answering 4xx here would drop a
	// real payment permanently.
	ErrReconWebhookUnavailable:       http.StatusServiceUnavailable,
	ErrPaymentWebhookUnauthorized:    http.StatusUnauthorized,
	ErrPaymentWebhookInvalid:         http.StatusBadRequest,
	ErrPaymentWebhookUnavailable:     http.StatusServiceUnavailable,
	ErrPaymentWebhookUnknownProvider: http.StatusNotFound,
	ErrReconProviderUnreachable:      http.StatusBadGateway,
	ErrReconPrecisionMismatch:        http.StatusUnprocessableEntity,
	ErrReconInvalidDecision:          http.StatusBadRequest,
	ErrReconAlreadyReviewed:          http.StatusConflict,
	ErrReconSelectionTooLarge:        http.StatusUnprocessableEntity,
	ErrReconAccountLimit:             http.StatusUnprocessableEntity,
	ErrReconRuleAmbiguous:            http.StatusConflict,
	ErrReconAdjustmentNotAllowed:     http.StatusConflict,
	ErrReconAdjustmentTooLarge:       http.StatusUnprocessableEntity,
	ErrReconAdjustmentExists:         http.StatusConflict,
	ErrReconNotAuthorized:            http.StatusForbidden,
	ErrReconCloseNotFound:            http.StatusNotFound,
	ErrReconAlreadyClosed:            http.StatusConflict,
	ErrReconCloseBlocked:             http.StatusConflict,
	ErrReconCloseNeedsNote:           http.StatusUnprocessableEntity,

	ErrMetaEntityNotFound:    http.StatusNotFound,
	ErrMetaUnsupportedEntity: http.StatusBadRequest,
	ErrMetaInvalidEntityID:   http.StatusBadRequest,

	ErrHookNotFound:        http.StatusNotFound,
	ErrHookInvalid:         http.StatusBadRequest,
	ErrHookOperationFailed: http.StatusInternalServerError,

	ErrQueueBackpressure: http.StatusServiceUnavailable,

	ErrSrchQueryInvalid:      http.StatusBadRequest,
	ErrSrchFailed:            http.StatusInternalServerError,
	ErrSrchReindexInProgress: http.StatusConflict,
	ErrSrchReindexNotStarted: http.StatusNotFound,

	ErrWflNotFound:       http.StatusNotFound,
	ErrWflInvalid:        http.StatusBadRequest,
	ErrWflImmutable:      http.StatusConflict,
	ErrWflNotPublished:   http.StatusConflict,
	ErrWflRunNotFound:    http.StatusNotFound,
	ErrWflRunTerminal:    http.StatusConflict,
	ErrWflUnavailable:    http.StatusServiceUnavailable,
	ErrWflNotExecutable:  http.StatusConflict,
	ErrWflRunNotRunnable: http.StatusConflict,
	ErrWflConflict:       http.StatusConflict,

	// 402: the account hit its plan quota. Distinct from a 403 - credentials are
	// fine, the plan is the limit - so clients can send the user to upgrade.
	ErrBillQuotaExceeded:          http.StatusPaymentRequired,
	ErrBillPlanLimit:              http.StatusPaymentRequired,
	ErrBillUnavailable:            http.StatusServiceUnavailable,
	ErrBillInvalidRequest:         http.StatusBadRequest,
	ErrBillNoRecurrence:           http.StatusNotFound,
	ErrBillNoCharge:               http.StatusNotFound,
	ErrBillClaimWaiting:           http.StatusConflict,
	ErrBillLineUsed:               http.StatusConflict,
	ErrBillStatementUnreadable:    http.StatusBadRequest,
	ErrBillPlanUnavailable:        http.StatusBadRequest,
	ErrBillTrialAlreadyUsed:       http.StatusConflict,
	ErrBillEmailTaken:             http.StatusConflict,
	ErrBillProviderUnavailable:    http.StatusServiceUnavailable,
	ErrBillProviderRejected:       http.StatusBadGateway,
	ErrBillWebhookUnauthorized:    http.StatusUnauthorized,
	ErrBillWebhookInvalid:         http.StatusBadRequest,
	ErrBillWebhookUnavailable:     http.StatusServiceUnavailable,
	ErrBillWebhookUnknownProvider: http.StatusNotFound,
	ErrBillLicenseUnavailable:     http.StatusServiceUnavailable,
	ErrBillLicenseNotActive:       http.StatusConflict,

	ErrAdminBackupFailed: http.StatusInternalServerError,

	// Legacy codes — same statuses MapErrorToHTTPStatus implied, with the
	// BAD_REQUEST omission fixed (it previously fell through to 500).
	ErrNotFound:       http.StatusNotFound,
	ErrConflict:       http.StatusConflict,
	ErrBadRequest:     http.StatusBadRequest,
	ErrInvalidInput:   http.StatusBadRequest,
	ErrInternalServer: http.StatusInternalServerError,
	ErrRateLimited:    http.StatusTooManyRequests,
}

// legacyToCanonical maps the pre-catalog generic codes to their canonical
// GEN_* replacements. Internal layers (notably database/) keep constructing
// errors with the legacy codes; responses always surface canonical ones.
var legacyToCanonical = map[ErrorCode]ErrorCode{
	ErrNotFound:       ErrGenNotFound,
	ErrConflict:       ErrGenConflict,
	ErrBadRequest:     ErrGenBadRequest,
	ErrInvalidInput:   ErrGenValidation,
	ErrInternalServer: ErrGenInternal,
	ErrRateLimited:    ErrGenRateLimited,
}

// Normalize converts a legacy error code to its canonical equivalent.
// Canonical codes pass through unchanged.
func Normalize(code ErrorCode) ErrorCode {
	if canonical, ok := legacyToCanonical[code]; ok {
		return canonical
	}
	return code
}

// StatusForCode returns the default HTTP status for an error code.
// Unknown codes default to 500.
func StatusForCode(code ErrorCode) int {
	if status, ok := statusByCode[code]; ok {
		return status
	}
	return http.StatusInternalServerError
}
