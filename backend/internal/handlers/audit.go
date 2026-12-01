package handlers

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// auditAdmin records a successful admin action: who did it, what, to which
// target, and from where. Entries go through slog, so with the JSON handler
// set in main they land in the log stream as one structured line each.
//
// These are log lines, not a database table. A durable, queryable audit
// store is a larger change and is not part of this file.
func auditAdmin(c *gin.Context, action, target string) {
	actor := "unknown"
	if v, ok := c.Get("userID"); ok {
		if oid, ok := v.(primitive.ObjectID); ok {
			actor = oid.Hex()
		}
	}
	slog.Info("admin_action",
		"action", action,
		"target", target,
		"actor", actor,
		"ip", c.ClientIP(),
	)
}
