package handlers

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestAPIKeyDoesNotImplyWorkspacePrivileges(t *testing.T) {
	for _, role := range []string{"", "viewer", "operator"} {
		for _, permission := range []string{PermissionView, PermissionOperate, PermissionAdmin} {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest("GET", "/", nil)
			c.Set("api_key_id", "fixture")
			c.Set("workspace_role", role)
			want := role != "" && (permission == PermissionView || role == "operator" && permission == PermissionOperate)
			if AuthorizeWorkspace(c, permission) != want || (!want && recorder.Code != 403) {
				t.Fatalf("role=%q permission=%q expected allowed=%v, status=%d", role, permission, want, recorder.Code)
			}
		}
	}
}
