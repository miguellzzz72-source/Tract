
package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	backups "github.com/miguellzzz72-source/tract/internal/pg-backups"
)

// BackupDB creates a backup of the database and stores it on disk.
// It initializes a BackupManager and performs the backup operation.
// If any error occurs during backup creation, it responds with an error message.
//
// Parameters:
// - c: The Gin context containing the request and response.
//
// Responses:
// - 500 Internal Server Error: If there's an error in creating the backup or initializing the BackupManager.
// - 200 OK: If the backup is successfully created and stored on disk.
func (a Api) BackupDB(c *gin.Context) {
	backupManager, err := backups.NewBackupManager()
	if err != nil {
		respondNestedAPIError(c, apierror.NewAPIError(apierror.ErrInternalServer, "error creating backup", err), apierror.ErrAdminBackupFailed)
		return
	}
	_, err = backupManager.BackupToDisk(c.Request.Context())
	if err != nil {
		respondNestedAPIError(c, apierror.NewAPIError(apierror.ErrInternalServer, "error creating backup", err), apierror.ErrAdminBackupFailed)
		return
	}
	c.JSON(http.StatusOK, "backup successful")
}

// BackupDBS3 creates a backup of the database and stores it in S3.
// It initializes a BackupManager and performs the backup operation to S3.
// If any error occurs during backup creation, it responds with an error message.
//
// Parameters:
// - c: The Gin context containing the request and response.
//
// Responses:
// - 500 Internal Server Error: If there's an error in creating the backup or initializing the BackupManager.
// - 200 OK: If the backup is successfully created and stored in S3.
func (a Api) BackupDBS3(c *gin.Context) {
	backupManager, err := backups.NewBackupManager()
	if err != nil {
		respondNestedAPIError(c, apierror.NewAPIError(apierror.ErrInternalServer, "error creating backup", err), apierror.ErrAdminBackupFailed)
		return
	}
	err = backupManager.BackupToS3(c.Request.Context())
	if err != nil {
		respondNestedAPIError(c, apierror.NewAPIError(apierror.ErrInternalServer, "error creating backup", err), apierror.ErrAdminBackupFailed)
		return
	}
	c.JSON(http.StatusOK, "backup successful")
}
