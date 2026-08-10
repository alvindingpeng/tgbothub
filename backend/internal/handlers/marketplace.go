package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/pluginruntime"
)

type MarketplaceHandler struct{ Root string }

func NewMarketplaceHandler() *MarketplaceHandler {
	return &MarketplaceHandler{Root: "/mnt/data/tbh/plugins"}
}

func (h *MarketplaceHandler) Submit(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionAdmin) {
		return
	}
	file, err := c.FormFile("artifact")
	if err != nil || file.Size > 20<<20 {
		Error(c, 400, "artifact required or too large")
		return
	}
	manifestRaw := []byte(c.PostForm("manifest"))
	publicKey, signature := c.PostForm("public_key"), c.PostForm("signature")
	var manifest pluginruntime.Manifest
	if json.Unmarshal(manifestRaw, &manifest) != nil || manifest.Slug == "" || manifest.Version == "" || manifest.Entrypoint == "" {
		Error(c, 400, "invalid manifest")
		return
	}
	id := uuid.NewString()
	dir := filepath.Join(h.Root, "quarantine")
	if os.MkdirAll(dir, 0700) != nil {
		Error(c, 500, "quarantine unavailable")
		return
	}
	path := filepath.Join(dir, id+".zip")
	if c.SaveUploadedFile(file, path) != nil {
		Error(c, 500, "save artifact failed")
		return
	}
	report, err := pluginruntime.ScanZip(path)
	if err != nil || !report.Safe {
		_ = os.Remove(path)
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "static scan failed", "report": report})
		return
	}
	if err = pluginruntime.Verify(manifestRaw, report.SHA256, publicKey, signature); err != nil {
		_ = os.Remove(path)
		Error(c, 400, err.Error())
		return
	}
	manifestJSON, _ := json.Marshal(manifest)
	reportJSON, _ := json.Marshal(report)
	_, err = database.Pool.Exec(context.Background(), `INSERT INTO marketplace_packages(id,publisher_tenant_id,slug,version,manifest,signature,public_key,artifact_sha256,scan_report,review_status) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'submitted')`, id, middleware.GetTenantID(c), manifest.Slug, manifest.Version, manifestJSON, signature, publicKey, report.SHA256, reportJSON)
	if err != nil {
		_ = os.Remove(path)
		Error(c, 500, "submit package failed")
		return
	}
	Audit(c, "marketplace.submit", "marketplace_package", id, map[string]interface{}{"sha256": report.SHA256})
	c.JSON(201, gin.H{"id": id, "status": "submitted", "scan_report": report})
}

func (h *MarketplaceHandler) Review(c *gin.Context) {
	if !middleware.IsAdmin(c) {
		Error(c, http.StatusForbidden, "admin required")
		return
	}
	var req struct {
		Status string `json:"status" binding:"required"`
	}
	if c.ShouldBindJSON(&req) != nil || (req.Status != "approved" && req.Status != "rejected" && req.Status != "suspended") {
		Error(c, 400, "invalid review")
		return
	}
	tag, err := database.Pool.Exec(context.Background(), `UPDATE marketplace_packages SET review_status=$2,reviewed_by=$3,reviewed_at=NOW() WHERE id=$1 AND review_status IN('submitted','approved')`, c.Param("id"), req.Status, middleware.GetUserID(c))
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, 404, "package not reviewable")
		return
	}
	Audit(c, "marketplace.review", "marketplace_package", c.Param("id"), map[string]interface{}{"status": req.Status})
	OKMessage(c, "ok")
}

func (h *MarketplaceHandler) ListReview(c *gin.Context) {
	if !middleware.IsAdmin(c) {
		Error(c, http.StatusForbidden, "admin required")
		return
	}
	rows, err := database.Pool.Query(context.Background(), `SELECT id,slug,version,manifest,artifact_sha256,scan_report,review_status,created_at FROM marketplace_packages ORDER BY created_at DESC LIMIT 200`)
	if err != nil {
		Error(c, 500, "query packages failed")
		return
	}
	defer rows.Close()
	out := make([]gin.H, 0)
	for rows.Next() {
		var id, slug, version, hash, status string
		var manifest, report json.RawMessage
		var created interface{}
		if rows.Scan(&id, &slug, &version, &manifest, &hash, &report, &status, &created) == nil {
			out = append(out, gin.H{"id": id, "slug": slug, "version": version, "manifest": manifest, "artifact_sha256": hash, "scan_report": report, "status": status, "created_at": created})
		}
	}
	c.JSON(http.StatusOK, out)
}
