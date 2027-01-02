package main

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/internal/push"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/robfig/cron/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheNoticeGoesOutAtEightInBrazil(t *testing.T) {
	schedule, err := cron.ParseStandard(push.DailySchedule)
	require.NoError(t, err)
	tokyo := time.FixedZone("JST", 9*60*60)
	next := schedule.Next(time.Date(2027, 1, 4, 3, 0, 0, 0, tokyo))
	assert.Equal(t, time.Date(2027, 1, 4, 11, 0, 0, 0, time.UTC), next.UTC())
}

// A day goes to who has something to hear, once, whatever happens to the others.
func TestDailyNotices(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	var arrived []string
	broken := true
	company := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/b" && broken {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		arrived = append(arrived, r.URL.Path)
		w.WriteHeader(http.StatusCreated)
	}))
	defer company.Close()
	service := push.NewService(push.NewMemoryStore(), push.Config{Host: strings.TrimPrefix(company.URL, "http://"), Client: company.Client()})
	stores := reconciliation.NewMemoryStores()

	for _, name := range []string{"a", "b", "quiet"} {
		key, err := ecdh.P256().GenerateKey(rand.Reader)
		require.NoError(t, err)
		sub := push.Subscription{Endpoint: company.URL + "/" + name}
		sub.Keys.P256dh = base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())
		sub.Keys.Auth = base64.RawURLEncoding.EncodeToString(make([]byte, 16))
		_, err = service.Add(ctx, "acct_"+name, "usr_"+name, "", true, sub)
		require.NoError(t, err)
		if name == "quiet" {
			continue
		}
		store := stores.For("acct_" + name)
		svc := &reconciliation.Service{Store: store}
		src := &reconciliation.Source{ID: "src_" + name, Name: "Banco", Kind: reconciliation.KindPush, Currency: "BRL", Precision: 100, Active: true}
		require.NoError(t, store.SaveSource(ctx, src))
		ing, err := svc.IngestPush(ctx, src, []byte(`[{"external_id":"1","amount":"10.00","date":"2026-12-05"}]`))
		require.NoError(t, err)
		_, err = svc.MatchRun(ctx, src, ing.ID, reconciliation.RunConfig{}, reconciliation.ERPCandidates{Store: store})
		require.NoError(t, err)
	}

	assert.ErrorIs(t, dailyNotices(ctx, service, stores, now), push.ErrRefused, "so the queue tries again")
	assert.Equal(t, []string{"/a"}, arrived)
	broken = false
	require.NoError(t, dailyNotices(ctx, service, stores, now))
	require.NoError(t, dailyNotices(ctx, service, stores, now))
	assert.Equal(t, []string{"/a", "/b"}, arrived, "nobody hears twice, and a quiet day is quiet")
}
