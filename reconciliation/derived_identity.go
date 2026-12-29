package reconciliation

// The identity of rows from a file that carries no transaction id: telling identical
// movements apart, and recognising rows stored under the id an older version gave them.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// numberRepeats gives the second and later of the identical rows of one file an id of
// their own. A statement that lists a movement twice counts it twice in its balance.
//
// The first keeps the plain derived id, so rows already stored are still recognised,
// and the others depend only on their position among their equals, so the same file read
// again gives the same ids. It must not be used on what is not a whole file: in a push or
// a pull a repeat may be a retry.
func numberRepeats(records []*Record) {
	seen := make(map[string]int, len(records))
	for _, r := range records {
		if !r.derivedID {
			continue
		}
		id := r.ExternalID
		seen[id]++
		if n := seen[id]; n > 1 {
			sum := sha256.Sum256([]byte(fmt.Sprintf("repeat|%s|%d", id, n)))
			r.ExternalID = hex.EncodeToString(sum[:16])
		}
	}
}

// anonymousID is the id a row had while its composite columns were not read, or "" when
// it is the one it has now.
func anonymousID(r *Record, composite map[string]bool) string {
	if !r.derivedID || !composite[FieldReference] && !composite[FieldDescription] {
		return ""
	}
	reference, description := r.Reference, r.Description
	if composite[FieldReference] {
		reference = ""
	}
	if composite[FieldDescription] {
		description = ""
	}
	if reference == r.Reference && description == r.Description {
		return ""
	}
	return DeriveExternalID(reference, r.Amount, r.OccurredAt, description)
}

// rowIdentity is what decides whether a row is already stored. For a record both ids are
// a seenKey, because each source has its own.
type rowIdentity struct {
	id string
	// anonymous is the id it may be stored under from before, or "".
	anonymous string
}

// storedAnonymously reports which rows are already stored under their anonymous id.
//
// That id is only a date and an amount, so several rows of a file may share it, while
// what is stored under it is one movement. It accounts for one row: the first that is
// not stored under its own id. The others are movements the old id had collapsed.
func storedAnonymously(rows []rowIdentity, known map[string]bool) []bool {
	spent := make(map[string]bool)
	for _, row := range rows {
		// A row whose own id is the anonymous one is what is stored under it.
		spent[row.id] = true
	}
	out := make([]bool, len(rows))
	for i, row := range rows {
		if row.anonymous == "" || !known[row.anonymous] || known[row.id] || spent[row.anonymous] {
			continue
		}
		spent[row.anonymous] = true
		out[i] = true
	}
	return out
}

// withoutStored drops the rows already stored under their anonymous id.
func withoutStored[T any](rows []T, ids []rowIdentity, known map[string]bool) []T {
	stored := storedAnonymously(ids, known)
	out := make([]T, 0, len(rows))
	for i, row := range rows {
		if !stored[i] {
			out = append(out, row)
		}
	}
	return out
}

func recordIdentities(records []*Record) []rowIdentity {
	out := make([]rowIdentity, len(records))
	for i, r := range records {
		out[i].id = seenKey(r.SourceID, r.ExternalID)
		if r.anonymousID != "" {
			out[i].anonymous = seenKey(r.SourceID, r.anonymousID)
		}
	}
	return out
}

func candidateIdentities(candidates []*StoredCandidate) []rowIdentity {
	out := make([]rowIdentity, len(candidates))
	for i, c := range candidates {
		if c != nil {
			out[i] = rowIdentity{id: c.ExternalID, anonymous: c.anonymousID}
		}
	}
	return out
}
