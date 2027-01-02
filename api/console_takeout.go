package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/takeout"
	"github.com/sirupsen/logrus"
)

// Takeout writes everything an account has into one file. See internal/takeout.
type Takeout interface {
	Write(ctx context.Context, w io.Writer, o takeout.Options) error
}

// takeoutTime is less than the server gives a whole answer, so that a file that takes too long
// ends in an error and not in half a download.
const takeoutTime = 4 * time.Minute

// takeoutTurn lets one file be written at a time: each reads the whole account.
var takeoutTurn = make(chan struct{}, 1)

// WithTakeout lets the owner of an account download everything it has.
func (a *Api) WithTakeout(t Takeout) *Api {
	a.takeout = t
	return a
}

// DownloadConsoleAccount answers with the whole account in one ZIP. The file is finished before
// the answer starts: a download that breaks halfway looks like a good one.
func (r consoleRoutes) DownloadConsoleAccount(c *gin.Context) {
	owner, _, ok := requireUserAdmin(c)
	if !ok {
		return
	}
	if r.takeout == nil {
		respondCode(c, apierror.ErrConUnavailable, "this deployment does not offer the download", nil)
		return
	}
	select {
	case takeoutTurn <- struct{}{}:
		defer func() { <-takeoutTurn }()
	default:
		respondCode(c, apierror.ErrConExportBusy, "another download is being prepared; try again in a minute", nil)
		return
	}
	since, err := r.activitySince(c.Request.Context(), owner)
	if err != nil {
		r.respondBillingError(c, err)
		return
	}
	fail := func(err error) {
		if errors.Is(c.Request.Context().Err(), context.Canceled) {
			c.Abort() // The person left.
			return
		}
		logrus.WithError(err).WithField("owner_id", owner).Error("takeout: the file was not written")
		respondCode(c, apierror.ErrGenInternal, sanitizedInternalMessage, nil)
	}
	file, err := os.CreateTemp("", "tract-dados-*.zip")
	if err != nil {
		fail(err)
		return
	}
	defer func() {
		_ = file.Close()
		_ = os.Remove(file.Name())
	}()
	ctx, cancel := context.WithTimeout(c.Request.Context(), takeoutTime)
	defer cancel()
	now := time.Now().UTC()
	if err := r.takeout.Write(ctx, file, takeout.Options{OwnerID: owner, ActivitySince: since, Now: now}); err != nil {
		fail(err)
		return
	}
	size, err := file.Seek(0, io.SeekEnd)
	if err == nil {
		_, err = file.Seek(0, io.SeekStart)
	}
	if err != nil {
		fail(err)
		return
	}
	c.DataFromReader(http.StatusOK, size, "application/zip", file, map[string]string{
		"Content-Disposition": fmt.Sprintf(`attachment; filename="tract-dados-%s.zip"`, now.Format(time.DateOnly)),
		"Cache-Control":       "no-store",
	})
}
