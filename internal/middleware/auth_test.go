package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"antrian-api/internal/util"

	"github.com/gin-gonic/gin"
)

type stubPermissionChecker struct {
	allow map[string]map[string]bool
}

func (s stubPermissionChecker) Can(_ context.Context, role, permission string) (bool, error) {
	return s.allow[role][permission], nil
}

func TestAuthAndPermission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	secret := []byte("test-secret")
	userToken, err := util.GenerateToken(secret, 1, "customer")
	if err != nil {
		t.Fatal(err)
	}
	adminToken, err := util.GenerateToken(secret, 2, "admin")
	if err != nil {
		t.Fatal(err)
	}

	checker := stubPermissionChecker{allow: map[string]map[string]bool{
		"admin": {"ticket:manage": true},
	}}

	r := gin.New()
	r.POST("/admin/next",
		Auth(secret),
		RequirePermission(checker, "ticket:manage"),
		func(c *gin.Context) {
			c.Status(http.StatusOK)
		},
	)

	cases := map[string]struct {
		header string
		want   int
	}{
		"tanpa token": {"", 401},
		"token rusak": {"Bearer abc", 401},
		"role salah":  {"Bearer " + userToken, 403},
		"admin":       {"Bearer " + adminToken, 200},
	}

	for name, tc := range cases {
		req := httptest.NewRequest("POST", "/admin/next", nil)
		req.Header.Set("Authorization", tc.header)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("%s: got %d, want %d", name, rec.Code, tc.want)
		}
	}
}
