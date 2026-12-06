package middleware

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/i18n"
	"github.com/gin-gonic/gin"
)

// PanicRecover is the server-wide panic recovery. It logs the panic and its
// stack through common.ErrorLogWriter so they reach the current log file. Gin's
// own recovery dumps the request headers in debug mode and for a broken
// connection, masking only Authorization, so cookies and API keys sent in
// other headers would be logged: this one logs the method and route only. The
// client gets no panic text, which can carry internal details.
func PanicRecover() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			err := recover()
			if err == nil {
				return
			}
			route := c.FullPath()
			if route == "" {
				route = "unmatched route"
			}
			// A client that went away is not a server fault: no stack, and
			// nothing can be written to the dead connection.
			var opErr *net.OpError
			var syscallErr *os.SyscallError
			if recovered, ok := err.(error); ok && errors.As(recovered, &opErr) && errors.As(opErr, &syscallErr) {
				message := strings.ToLower(syscallErr.Error())
				if strings.Contains(message, "broken pipe") || strings.Contains(message, "connection reset by peer") {
					_, _ = fmt.Fprintf(common.ErrorLogWriter, "[Recovery] %s connection lost: %s %s: %v\n",
						time.Now().Format(time.DateTime), c.Request.Method, route, err)
					_ = c.Error(recovered)
					c.Abort()
					return
				}
			}
			_, _ = fmt.Fprintf(common.ErrorLogWriter, "[Recovery] %s panic recovered: %s %s request_id=%s\n%v\n%s\n",
				time.Now().Format(time.DateTime), c.Request.Method, route, c.GetString(common.RequestIdKey), err, debug.Stack())
			common.SysLog(common.LogText("panic detected: %v", err))
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"error": gin.H{
					"message": common.TranslateMessage(c, i18n.MsgServerPanic),
					"type":    "supermind_panic",
				},
			})
		}()
		c.Next()
	}
}
