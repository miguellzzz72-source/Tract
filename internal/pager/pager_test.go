package pager

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const topic = "tract-a8f3kq92mzx7"

type phone struct {
	*httptest.Server
	mu       sync.Mutex
	messages []map[string]any
	answers  []int // what to answer first, before 200
}

func newPhone(t *testing.T, answers ...int) (*phone, *Pager) {
	t.Helper()
	f := &phone{answers: answers}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		m["path"] = r.URL.Path
		f.messages = append(f.messages, m)
		if len(f.answers) > 0 {
			w.WriteHeader(f.answers[0])
			f.answers = f.answers[1:]
		}
	}))
	t.Cleanup(f.Close)
	p, err := New(f.URL+"/"+topic, "https://app.example.com/app/", true)
	require.NoError(t, err)
	p.pause = func(int) time.Duration { return 0 }
	return f, p
}

func TestTheMessageReachesTheTopicAndLeadsToTheScreen(t *testing.T) {
	f, p := newPhone(t)
	p.Send("Pix para conferir", "R$ 497,00", "plano")
	p.Wait()
	assert.Equal(t, []map[string]any{{"path": "/", "topic": topic, "title": "Pix para conferir", "message": "R$ 497,00",
		"priority": float64(4), "click": "https://app.example.com/app/#/plano"}}, f.messages)
}

func TestItTriesAgainOnlyWhenThatCanHelp(t *testing.T) {
	for name, c := range map[string]struct {
		answers []int
		want    int
	}{
		"busy once":    {[]int{429}, 2},
		"down":         {[]int{500, 502, 503, 500}, tries},
		"not accepted": {[]int{403}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			f, p := newPhone(t, c.answers...)
			p.Send("x", "y", "")
			p.Wait()
			assert.Len(t, f.messages, c.want)
		})
	}
}

func TestNobodyCanFloodThePhone(t *testing.T) {
	f, p := newPhone(t)
	now := time.Now()
	p.now = func() time.Time { return now }
	for range perHour + 15 {
		p.Send("Conta nova", "", "")
	}
	p.Wait()
	assert.Len(t, f.messages, perHour)
	now = now.Add(time.Hour)
	p.Send("Conta nova", "", "")
	p.Wait()
	assert.Len(t, f.messages, perHour+1)
}

func TestTheAddress(t *testing.T) {
	none, err := New("  ", "", false)
	require.NoError(t, err)
	assert.Nil(t, none)
	none.Send("nothing", "happens", "")

	own, err := New("https://avisos.example.com/ntfy/"+topic, "", false)
	require.NoError(t, err)
	assert.Equal(t, "https://avisos.example.com/ntfy/", own.server)

	for _, bad := range []string{
		"ntfy.sh/" + topic, "http://ntfy.sh/" + topic, "https://ntfy.sh/", "https://ntfy.sh/tract", "https://ntfy.sh/com espaco no nome",
		"https://u:p@ntfy.sh/" + topic, "https://ntfy.sh/" + topic + "?a=1", "https://127.0.0.1/" + topic,
	} {
		_, err := New(bad, "", false)
		if assert.Error(t, err, bad) {
			assert.NotContains(t, err.Error(), topic, "the address is a secret")
		}
	}
}
