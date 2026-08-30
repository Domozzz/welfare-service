package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const maxBodyBytes = 1 << 20 // 1 MiB for JSON endpoints

// LimitBody is a Gin middleware that caps request body size before parsing,
// per the global constraint. Registered via r.Use in NewRouter so it applies
// to every route uniformly.
func LimitBody(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	c.Next()
}

// LimitBodyN caps request body size to maxBytes instead of the global
// maxBodyBytes. Attach it per-route (after the global LimitBody) for
// endpoints that need a larger cap, e.g. document uploads.
func LimitBodyN(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		c.Next()
	}
}

// RedactingLogger is a Gin middleware that replaces gin.Logger()/gin.Default()
// to avoid leaking request/response bodies (e.g. OTP codes) into logs. It
// only logs method, path, status, and latency.
func RedactingLogger(out io.Writer) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		fmt.Fprintf(out, "%s %s %d %s\n", c.Request.Method, c.Request.URL.Path, c.Writer.Status(), time.Since(start))
	}
}

// BindStrictJSON decodes JSON rejecting unknown fields, returning false (and
// writing a 422) if decoding fails.
func BindStrictJSON(c *gin.Context, dst interface{}) bool {
	body, err := c.GetRawData()
	if err != nil {
		c.JSON(422, gin.H{"error": "INVALID_BODY"})
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		c.JSON(422, gin.H{"error": "INVALID_BODY", "message": err.Error()})
		return false
	}
	return true
}
