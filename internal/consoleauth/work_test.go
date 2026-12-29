package consoleauth

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// Checking a password is a quarter of a second of CPU that anybody can ask for without
// being signed in, so it may not take the whole machine from the API.
func TestPasswordWorkLeavesRoomForTheAPI(t *testing.T) {
	svc, _, _ := bootstrapped(t, NewMemoryStore())
	var running, peak atomic.Int32
	svc.compare = func([]byte, []byte) error {
		n := running.Add(1)
		defer running.Add(-1)
		for old := peak.Load(); n > old && !peak.CompareAndSwap(old, n); old = peak.Load() {
		}
		time.Sleep(10 * time.Millisecond)
		return ErrInvalidCredentials
	}
	var wg sync.WaitGroup
	for range 8 * runtime.GOMAXPROCS(0) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.Login(t.Context(), "ana@empresa.com", "senha errada de teste")
			assert.ErrorIs(t, err, ErrInvalidCredentials)
		}()
	}
	wg.Wait()
	assert.LessOrEqual(t, int(peak.Load()), max(1, runtime.GOMAXPROCS(0)/2))
}

func TestPasswordWorkGivesUpWaiting(t *testing.T) {
	svc, _, ana := bootstrapped(t, NewMemoryStore())
	svc.workWait = 20 * time.Millisecond
	for range cap(svc.work) {
		svc.work <- struct{}{}
	}
	_, err := svc.Login(t.Context(), ana.Email, goodPassword)
	assert.ErrorIs(t, err, ErrBusy)
	assert.ErrorIs(t, svc.ChangePassword(t.Context(), ana, goodPassword, "outra senha bem longa"), ErrBusy)
	_, err = svc.CreateUser(t.Context(), DefaultOwner, NewUser{Email: "bia@empresa.com", Role: RoleViewer, Password: goodPassword})
	assert.ErrorIs(t, err, ErrBusy)
	<-svc.work
	_, err = svc.Login(t.Context(), ana.Email, goodPassword)
	assert.NoError(t, err)
	assert.Len(t, svc.work, cap(svc.work)-1, "a place is given back")
}
