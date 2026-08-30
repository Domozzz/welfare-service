package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRedactingLogger_DoesNotLogRequestBody(t *testing.T) {
	var logOut bytes.Buffer
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(RedactingLogger(&logOut))
	r.POST("/echo", func(c *gin.Context) { c.Status(200) })

	req := httptest.NewRequest(http.MethodPost, "/echo", strings.NewReader(`{"otpCode":"123456"}`))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if strings.Contains(logOut.String(), "123456") {
		t.Fatalf("log output must not contain request body content: %s", logOut.String())
	}
}
