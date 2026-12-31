package api

// Whose each ledger, balance and identity is. A route with an id checks the owner before
// the handler runs, and a list asks for one owner. Nobody reads anybody else's, and that
// includes the operator: it runs the server, and a customer's book is the customer's.

import (
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	authz "github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/filter"
	"github.com/miguellzzz72-source/tract/model"
)

// How much of each an account may create. They keep one customer from filling a database
// that all of them share. The operator has no limit.
var ledgerLimits = map[model.Owned]int64{
	model.OwnedLedger:   100,
	model.OwnedBalance:  10_000,
	model.OwnedIdentity: 10_000,
}

// ledgerNotFound is the answer for an id that does not exist and for one that is somebody
// else's. It does not repeat the id, so that the two are the same.
var ledgerNotFound = map[model.Owned]struct {
	code    apierror.ErrorCode
	message string
}{
	model.OwnedLedger:   {apierror.ErrLgrNotFound, "Ledger not found"},
	model.OwnedBalance:  {apierror.ErrBalNotFound, "Balance not found"},
	model.OwnedIdentity: {apierror.ErrIdtNotFound, "Identity not found"},

	model.OwnedTransaction: {apierror.ErrTxnNotFound, "Transaction not found"},
}

// registerLedgerRoutes mounts ledgers, balances, identities and transactions.
func (a Api) registerLedgerRoutes(engine *gin.Engine) {
	router := engine.Group("", a.plainNames)
	ledger, balance, identity := a.owns(model.OwnedLedger, "id"), a.owns(model.OwnedBalance, "id"), a.owns(model.OwnedIdentity, "id")
	transaction := a.owns(model.OwnedTransaction, "id")

	router.POST("/ledgers", a.CreateLedger)
	router.GET("/ledgers/:id", ledger, a.GetLedger)
	router.GET("/ledgers", a.GetAllLedgers)
	router.POST("/ledgers/filter", a.FilterLedgers)
	router.PUT("/ledgers/:id", ledger, a.UpdateLedger)

	router.POST("/balances", a.CreateBalance)
	router.GET("/balances", a.GetBalances)
	router.POST("/balances/filter", a.FilterBalances)
	router.GET("/balances/:id", balance, a.GetBalance)
	router.GET("/balances/indicator/:indicator/currency/:currency", a.GetBalanceByIndicator)
	router.GET("/balances/:id/at", balance, a.GetBalanceAtTime)
	router.POST("/balances-snapshots", a.operatorOnly, a.TakeBalanceSnapshots)
	router.PUT("/balances/:id/identity", balance, a.UpdateBalanceIdentity)
	router.GET("/balances/:id/lineage", a.operatorOnly, balance, a.GetBalanceLineage)

	router.POST("/transactions", a.QueueTransaction)
	router.POST("/transactions/filter", a.FilterTransactions)
	router.GET("/transactions", a.GetAllTransactions)
	router.GET("/transactions/:id", transaction, a.GetTransaction)
	router.GET("/transactions/reference/:reference", a.GetTransactionByRef)
	router.POST("/refund-transaction/:id", transaction, a.RefundTransaction)
	router.PUT("/transactions/inflight/:txID", a.owns(model.OwnedTransaction, "txID"), a.UpdateInflightStatus)
	// A batch reports to the operator's webhook when it ends, and lineage keeps balances of its
	// own, so neither is an account's yet.
	router.POST("/transactions/bulk", a.operatorOnly, a.CreateBulkTransactions)
	router.POST("/transactions/inflight/bulk/void", a.operatorOnly, a.BulkVoidInflight)
	router.POST("/transactions/inflight/bulk/commit", a.operatorOnly, a.BulkCommitInflight)
	router.GET("/transactions/:id/lineage", a.operatorOnly, transaction, a.GetTransactionLineage)
	router.POST("/transactions/recover", a.operatorOnly, a.RecoverQueuedTransactions)

	router.POST("/identities", a.CreateIdentity)
	router.GET("/identities/:id", identity, a.GetIdentity)
	router.PUT("/identities/:id", identity, a.UpdateIdentity)
	router.GET("/identities", a.GetAllIdentities)
	router.DELETE("/identities/:id", identity, a.DeleteIdentity)
	router.POST("/identities/filter", a.FilterIdentities)
	// Tokens are made with the deployment's key, and undoing one shows what it hides. Reading
	// identities is not enough for that.
	router.GET("/identities/:id/tokenized-fields", a.operatorKeyOnly, identity, a.GetTokenizedFields)
	router.POST("/identities/:id/tokenize/:field", a.operatorKeyOnly, identity, a.TokenizeIdentityField)
	router.GET("/identities/:id/detokenize/:field", a.operatorKeyOnly, identity, a.DetokenizeIdentityField)
	router.POST("/identities/:id/tokenize", a.operatorKeyOnly, identity, a.TokenizeIdentity)
	router.POST("/identities/:id/detokenize", a.operatorKeyOnly, identity, a.DetokenizeIdentity)
}

// owns lets a request through when the record in its path is the caller's.
func (a Api) owns(kind model.Owned, param string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !a.mustOwn(c, kind, c.Param(param)) {
			c.Abort()
		}
	}
}

// mustOwn answers "not found" unless the record is the caller's. For the operator, an id that
// does not exist goes on to the handler, which has always had an answer of its own for it.
func (a Api) mustOwn(c *gin.Context, kind model.Owned, id string) bool {
	owner, err := a.tract.OwnerOf(c.Request.Context(), kind, id)
	if err == nil && owner == a.accountOwner(c) {
		return true
	}
	if err != nil {
		var known apierror.APIError
		if !errors.As(err, &known) || apierror.Normalize(known.Code) != apierror.ErrGenNotFound {
			respondError(c, err)
			return false
		}
		if a.isOperator(c) {
			return true
		}
	}
	answer := ledgerNotFound[kind]
	respondCode(c, answer.code, answer.message, nil)
	return false
}

// ownList is how a list without options of its own asks for the caller's records.
func (a Api) ownList(c *gin.Context) *filter.QueryOptions {
	return &filter.QueryOptions{Owner: a.accountOwner(c)}
}

// withinLedgerLimit refuses an account that already has as many as it may.
func (a Api) withinLedgerLimit(c *gin.Context, kind model.Owned) bool {
	if a.isOperator(c) {
		return true
	}
	n, err := a.tract.CountOwned(c.Request.Context(), kind, a.accountOwner(c))
	if err != nil {
		respondError(c, err)
		return false
	}
	if limit := ledgerLimits[kind]; n >= limit {
		respondCode(c, apierror.ErrLgrAccountLimit, fmt.Sprintf("this account already has %d records of the kind %q, the most it may have", limit, kind), nil)
		return false
	}
	return true
}

// mustOwnAll checks what a new record points at. Empty ids point at nothing.
func (a Api) mustOwnAll(c *gin.Context, ledgerID, balanceID, identityID string) bool {
	return (ledgerID == "" || a.mustOwn(c, model.OwnedLedger, ledgerID)) &&
		(balanceID == "" || a.mustOwn(c, model.OwnedBalance, balanceID)) &&
		(identityID == "" || a.mustOwn(c, model.OwnedIdentity, identityID))
}

// mayCreateBalance says whether the caller may create this balance.
func (a Api) mayCreateBalance(c *gin.Context, balance model.Balance) bool {
	if !a.isOperator(c) && balance.TrackFundLineage {
		respondCode(c, apierror.ErrBalValidation, "track_fund_lineage is not available to this account yet", nil)
		return false
	}
	return a.mustOwnAll(c, balance.LedgerID, "", balance.IdentityID) && a.withinLedgerLimit(c, model.OwnedBalance)
}

// operatorKeyOnly refuses accounts, and people signed in to the console, on routes that
// only the operator's own systems call.
func (a Api) operatorKeyOnly(c *gin.Context) {
	if _, signedIn := authz.ConsoleSession(c); signedIn {
		respondCode(c, apierror.ErrAuthInsufficientPermissions, "this endpoint needs an API key of the operator", nil)
		c.Abort()
		return
	}
	a.operatorOnly(c)
}
