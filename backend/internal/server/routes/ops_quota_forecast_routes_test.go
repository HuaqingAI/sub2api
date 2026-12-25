package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	servermiddleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestQuotaForecastRoutesUseAdminAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handlers := &handler.Handlers{Admin: &handler.AdminHandlers{Ops: adminhandler.NewOpsHandler(nil)}}
	auth := servermiddleware.AdminAuthMiddleware(func(c *gin.Context) {
		if c.GetHeader("Authorization") == "" {
			servermiddleware.AbortWithError(c, 401, "UNAUTHORIZED", "Authentication required")
			return
		}
		servermiddleware.AbortWithError(c, 403, "FORBIDDEN", "Admin access required")
	})
	RegisterAdminRoutes(router.Group("/api/v1"), handlers, auth,
		servermiddleware.AuditLogMiddleware(func(c *gin.Context) { c.Next() }),
		servermiddleware.StepUpAuthMiddleware(func(c *gin.Context) { c.Next() }), nil, nil)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/admin/ops/openai-quota-forecast"},
		{http.MethodGet, "/api/v1/admin/ops/openai-quota-forecast/settings"},
		{http.MethodPut, "/api/v1/admin/ops/openai-quota-forecast/settings"},
	} {
		for _, authenticated := range []bool{false, true} {
			request := httptest.NewRequest(route.method, route.path, nil)
			want := 401
			if authenticated {
				request.Header.Set("Authorization", "Bearer user-token")
				want = 403
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)
			require.Equal(t, want, recorder.Code)
		}
		require.False(t, adminaccess.RouteAllowed(adminaccess.Policy{GlobalPermissions: []string{"ops.read", "ops.alerts.write"}}, route.method, route.path))
		require.True(t, adminaccess.RouteAllowed(adminaccess.Policy{FullAccess: true}, route.method, route.path))
	}
}
