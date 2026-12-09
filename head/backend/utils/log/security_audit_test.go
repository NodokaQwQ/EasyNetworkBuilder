package logger

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestGormLoggerParamsFilterRedactsBoundValues(t *testing.T) {
	l := NewGormLogger()
	sql, params := l.ParamsFilter(context.Background(), "SELECT * FROM clients WHERE token = ?", "super-secret-agent-token")
	if sql != "SELECT * FROM clients WHERE token = ?" {
		t.Fatalf("unexpected sql: %s", sql)
	}
	if params != nil {
		t.Fatalf("expected params to be redacted to nil, got %#v", params)
	}
}

func TestRequestLogPathUsesRedactedContextValue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/sub/secret-token-value", nil)
	c.Set(RedactedPathContextKey, "/sub/:redacted")
	if got := requestLogPath(c); got != "/sub/:redacted" {
		t.Fatalf("requestLogPath() = %q, want /sub/:redacted", got)
	}
}
