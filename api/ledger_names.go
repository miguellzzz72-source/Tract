package api

// What an account names is stored under the account's name (see model/owner.go). Names go on
// here, on the way in, and come off every answer, so that nobody using an account sees them.

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	model2 "github.com/miguellzzz72-source/tract/api/model"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/filter"
	"github.com/miguellzzz72-source/tract/model"
)

// plainAnswer holds an answer back so that the account's name can be taken off it.
type plainAnswer struct {
	gin.ResponseWriter
	body bytes.Buffer
}

func (w *plainAnswer) Write(b []byte) (int, error)       { return w.body.Write(b) }
func (w *plainAnswer) WriteString(s string) (int, error) { return w.body.WriteString(s) }
func (w *plainAnswer) Written() bool                     { return w.body.Len() > 0 || w.ResponseWriter.Written() }

// plainNames takes the account's name off what a route answers, errors included.
func (a Api) plainNames(c *gin.Context) {
	if a.isOperator(c) {
		return
	}
	held := &plainAnswer{ResponseWriter: c.Writer}
	c.Writer = held
	c.Next()
	c.Writer = held.ResponseWriter
	_, _ = c.Writer.Write(bytes.ReplaceAll(held.body.Bytes(), []byte(a.accountOwner(c)+":"), nil))
}

// nameFilters puts the account's name on what a list is asked for.
func (a Api) nameFilters(c *gin.Context, filters *filter.QueryFilterSet) {
	if filters == nil || a.isOperator(c) {
		return
	}
	owner := a.accountOwner(c)
	for i := range filters.Filters {
		f := &filters.Filters[i]
		if f.Field != "reference" {
			f.Value = nameIndicator(owner, f.Value)
			for j := range f.Values {
				f.Values[j] = nameIndicator(owner, f.Values[j])
			}
			continue
		}
		values := f.Values
		if f.Value != nil {
			values = append([]any{f.Value}, values...)
		}
		switch f.Operator {
		case filter.OpEqual, filter.OpIn:
			// The server's own references, as a refund's, have no name on them.
			f.Operator, f.Value, f.Values = filter.OpIn, nil, nil
			for _, v := range values {
				s, ok := v.(string)
				if !ok {
					f.Values = append(f.Values, v)
					continue
				}
				f.Values = append(f.Values, model.OwnReference(owner, s), s)
			}
		default:
			f.Value = nameReference(owner, f.Value)
			for j := range f.Values {
				f.Values[j] = nameReference(owner, f.Values[j])
			}
		}
	}
}

func nameIndicator(owner string, value any) any {
	if s, ok := value.(string); ok {
		return model.OwnIndicator(owner, s)
	}
	return value
}

// nameReference leaves alone a pattern that begins with anything at all.
func nameReference(owner string, value any) any {
	if s, ok := value.(string); ok && !strings.HasPrefix(s, "%") {
		return model.OwnReference(owner, s)
	}
	return value
}

// maxNameLen bounds what an account may name, because it is stored in an index.
const maxNameLen = 200

// ownTransaction checks what a new transaction points at, and puts the caller's name on it.
// It has answered the request when it returns false.
func (a Api) ownTransaction(c *gin.Context, txn *model2.RecordTransaction) bool {
	ids, ok := a.nameTransaction(c, txn, map[string]bool{})
	return ok && a.ownsBalances(c, ids) && (a.isOperator(c) || a.withinTransactionLimit(c))
}

// nameTransaction is the part of ownTransaction that looks at one transaction alone. It returns
// the balances it names by id, for the caller to check together. known are the names that were
// looked up already.
func (a Api) nameTransaction(c *gin.Context, txn *model2.RecordTransaction, known map[string]bool) (ids []string, ok bool) {
	owner, operator := a.accountOwner(c), a.isOperator(c)
	places := []*string{&txn.Source, &txn.Destination}
	for i := range txn.Sources {
		places = append(places, &txn.Sources[i].Identifier)
	}
	for i := range txn.Destinations {
		places = append(places, &txn.Destinations[i].Identifier)
	}
	if !operator {
		if txn.Atomic {
			respondCode(c, apierror.ErrTxnValidation, "atomic is not available to this account yet", nil)
			return nil, false
		}
		if len(txn.Reference) > maxNameLen || strings.ContainsRune(txn.Reference, '%') {
			respondCode(c, apierror.ErrTxnValidation, fmt.Sprintf("reference must have at most %d characters and no %%", maxNameLen), nil)
			return nil, false
		}
		if len(places) > 100 {
			respondCode(c, apierror.ErrTxnValidation, "a transaction may be split among at most 100 balances", nil)
			return nil, false
		}
	}

	for _, place := range places {
		switch {
		case *place == "":
		case strings.HasPrefix(*place, "@"):
			if operator {
				if model.IndicatorOwner(*place) != "" {
					respondCode(c, apierror.ErrBalNotFound, "Balance not found", nil)
					return nil, false
				}
				continue
			}
			if len(*place) > maxNameLen || strings.ContainsAny(*place, ": \t\r\n") {
				respondCode(c, apierror.ErrTxnValidation, "a balance name must be short and have no spaces or colons, as in @caixa", nil)
				return nil, false
			}
			*place = model.OwnIndicator(owner, *place)
			if named := *place + " " + txn.Currency; !known[named] {
				if !a.mayNameBalance(c, *place, txn.Currency) {
					return nil, false
				}
				known[named] = true
			}
		default:
			ids = append(ids, *place)
		}
	}
	if !operator {
		txn.Reference = model.OwnReference(owner, txn.Reference)
	}
	return ids, true
}

// mayNameBalance refuses a name that would create one balance too many.
func (a Api) mayNameBalance(c *gin.Context, indicator, currency string) bool {
	if b, err := a.tract.GetBalanceByIndicator(c.Request.Context(), indicator, currency); err == nil && b != nil {
		return true
	}
	return a.withinLedgerLimit(c, model.OwnedBalance)
}

// ownsBalances answers "not found" unless every balance is the caller's. For the operator an
// id that does not exist goes on, as in mustOwn.
func (a Api) ownsBalances(c *gin.Context, ids []string) bool {
	owner := a.accountOwner(c)
	unknown := ids[:0:0]
	for _, id := range ids {
		if known, ok := a.owners.get(id); !ok {
			unknown = append(unknown, id)
		} else if known != owner {
			respondCode(c, apierror.ErrBalNotFound, "Balance not found", nil)
			return false
		}
	}
	if len(unknown) == 0 {
		return true
	}
	owners, err := a.tract.OwnersOfBalances(c.Request.Context(), unknown)
	if err != nil {
		respondError(c, err)
		return false
	}
	for _, id := range unknown {
		holder, exists := owners[id]
		if exists {
			a.owners.put(id, holder)
		}
		if exists && holder != owner || !exists && !a.isOperator(c) {
			respondCode(c, apierror.ErrBalNotFound, "Balance not found", nil)
			return false
		}
	}
	return true
}

// ownerCache remembers whose a balance is. It is never wrong, because an owner does not
// change, and it keeps the operator's busiest route from asking the database twice.
type ownerCache struct {
	mu     sync.RWMutex
	owners map[string]string
}

const ownerCacheSize = 100_000

func (o *ownerCache) get(id string) (string, bool) {
	if o == nil {
		return "", false
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	owner, ok := o.owners[id]
	return owner, ok
}

func (o *ownerCache) put(id, owner string) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.owners == nil || len(o.owners) >= ownerCacheSize {
		o.owners = make(map[string]string)
	}
	o.owners[id] = owner
}

// transactionLimit is how many transactions an account may keep in a deployment without
// plans. Counting them all each time would cost more than the transaction, so a count, and
// what the plan allows, serve for a minute.
var transactionLimit int64 = 100_000

const countLasts = time.Minute

type countCache struct {
	mu     sync.Mutex
	counts map[string]countedAt
}

type countedAt struct {
	n, most int64
	at      time.Time
}

func (a Api) withinTransactionLimit(c *gin.Context) bool {
	owner := a.accountOwner(c)
	n, most, ok := a.counts.next(owner)
	if !ok {
		limits, known := a.limits(c)
		if !known {
			return false
		}
		if most = transactionLimit; limits != nil {
			most = limits.Transactions
		}
		var err error
		if n, err = a.tract.CountOwned(c.Request.Context(), model.OwnedTransaction, owner); err != nil {
			respondError(c, err)
			return false
		}
		a.counts.start(owner, n+1, most)
	}
	if most >= 0 && n >= most {
		respondPlanLimit(c, "transactions", most)
		return false
	}
	return true
}

// next counts one more, and says how many there were and how many may be. It does not know an account that was
// not counted in the last minute.
func (k *countCache) next(owner string) (n, most int64, ok bool) {
	if k == nil {
		return 0, 0, false
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	last, ok := k.counts[owner]
	if !ok || time.Since(last.at) > countLasts {
		return 0, 0, false
	}
	k.counts[owner] = countedAt{n: last.n + 1, most: last.most, at: last.at}
	return last.n, last.most, true
}

func (k *countCache) start(owner string, n, most int64) {
	if k == nil {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.counts == nil || len(k.counts) > 10_000 {
		k.counts = map[string]countedAt{}
	}
	k.counts[owner] = countedAt{n: n, most: most, at: time.Now()}
}

// inGeneralLedger puts a balance with a name in the ledger where the account's names live.
func (a Api) inGeneralLedger(c *gin.Context, balance *model.Balance) bool {
	if len(balance.Indicator) > maxNameLen || strings.Contains(balance.Indicator, ":") {
		respondCode(c, apierror.ErrBalValidation, "a balance name must be short and have no colons, as in @caixa", nil)
		return false
	}
	owner := a.accountOwner(c)
	if err := a.tract.EnsureGeneralLedger(c.Request.Context(), owner); err != nil {
		respondError(c, err)
		return false
	}
	balance.LedgerID, balance.Indicator = model.GeneralLedgerOf(owner), model.OwnIndicator(owner, balance.Indicator)
	return true
}

// transactionByRef looks for the reference an account gave, and then for one the server made
// up, as a refund's.
func (a Api) transactionByRef(c *gin.Context, reference string) (model.Transaction, error) {
	ctx, own := c.Request.Context(), model.OwnReference(a.accountOwner(c), reference)
	txn, err := a.tract.GetTransactionByRef(ctx, own)
	if err != nil && own != reference && model.IsGeneratedReference(reference) {
		return a.tract.GetTransactionByRef(ctx, reference)
	}
	return txn, err
}

func (a Api) listTransactions(c *gin.Context, limit, offset int) ([]model.Transaction, error) {
	if a.isOperator(c) {
		return a.tract.GetAllTransactions(limit, offset)
	}
	out, _, err := a.tract.GetAllTransactionsWithFilterAndOptions(c.Request.Context(), nil, a.ownList(c), limit, offset)
	return out, err
}

// maxAccountBatch is how many transactions an account may send at once. It is enough for a day
// of sales, and little enough for the others not to notice.
const maxAccountBatch = 1000

// ownBatch is ownTransaction for many.
func (a Api) ownBatch(c *gin.Context, txns []*model2.RecordTransaction) bool {
	if len(txns) > maxAccountBatch {
		respondCode(c, apierror.ErrTxnBulkLimitExceeded, fmt.Sprintf("too many transactions; max is %d", maxAccountBatch), nil)
		return false
	}
	known, ids := map[string]bool{}, []string{}
	for _, txn := range txns {
		named, ok := a.nameTransaction(c, txn, known)
		if !ok {
			return false
		}
		for _, id := range named {
			if !known[id] {
				known[id] = true
				ids = append(ids, id)
			}
		}
	}
	if !a.ownsBalances(c, ids) {
		return false
	}
	for range txns {
		if !a.withinTransactionLimit(c) {
			return false
		}
	}
	return true
}

// ownsTransactions answers "not found" unless every transaction is the caller's.
func (a Api) ownsTransactions(c *gin.Context, ids []string) bool {
	if a.isOperator(c) {
		return true
	}
	for _, id := range ids {
		if !a.mustOwn(c, model.OwnedTransaction, id) {
			return false
		}
	}
	return true
}

// ownBulk keeps the operator's batches off the balances of customers, and an account's on its own.
func (a Api) ownBulk(c *gin.Context, txns []*model2.RecordTransaction) bool {
	if !a.isOperator(c) {
		return a.ownBatch(c, txns)
	}
	seen, ids := map[string]bool{}, []string{}
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, txn := range txns {
		add(txn.Source)
		add(txn.Destination)
		for _, d := range txn.Sources {
			add(d.Identifier)
		}
		for _, d := range txn.Destinations {
			add(d.Identifier)
		}
	}
	for _, id := range ids {
		if model.IndicatorOwner(id) != "" {
			respondCode(c, apierror.ErrBalNotFound, "Balance not found", nil)
			return false
		}
	}
	return a.ownsBalances(c, ids)
}
