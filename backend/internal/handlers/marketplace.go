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
	if json.Unmarshal(manifestRaw, &manifest) != nil || pluginruntime.ValidateManifest(manifest) != nil {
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

func (h *MarketplaceHandler) Catalog(c *gin.Context) {
	rows, err := database.Pool.Query(c.Request.Context(), `SELECT p.id,p.slug,p.version,p.manifest,p.price,p.compatible_core,COUNT(DISTINCT i.tenant_id),COALESCE(AVG(r.rating),0) FROM marketplace_packages p LEFT JOIN marketplace_installs i ON i.package_id=p.id LEFT JOIN marketplace_ratings r ON r.package_id=p.id WHERE p.review_status='approved' AND p.revoked_at IS NULL GROUP BY p.id ORDER BY COUNT(DISTINCT i.tenant_id) DESC,p.created_at DESC`)
	if err != nil {
		Error(c, 500, "query catalog failed")
		return
	}
	defer rows.Close()
	out := make([]gin.H, 0)
	for rows.Next() {
		var id, slug, version, compat string
		var manifest json.RawMessage
		var price, rating float64
		var installs int64
		if rows.Scan(&id, &slug, &version, &manifest, &price, &compat, &installs, &rating) == nil {
			out = append(out, gin.H{"id": id, "slug": slug, "version": version, "manifest": manifest, "price": price, "compatible_core": compat, "installs": installs, "rating": rating})
		}
	}
	c.JSON(200, out)
}

func (h *MarketplaceHandler) Install(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionAdmin) {
		return
	}
	var req struct {
		Permissions []string `json:"permissions"`
		AutoUpdate  bool     `json:"auto_update"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid install")
		return
	}
	var version string
	var price float64
	var manifestRaw []byte
	if database.Pool.QueryRow(c.Request.Context(), `SELECT version,manifest,price FROM marketplace_packages WHERE id=$1 AND review_status='approved' AND revoked_at IS NULL`, c.Param("id")).Scan(&version, &manifestRaw, &price) != nil {
		Error(c, 404, "package unavailable")
		return
	}
	if price > 0 {
		var paid bool
		_ = database.Pool.QueryRow(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM marketplace_revenue WHERE package_id=$1 AND tenant_id=$2)`, c.Param("id"), middleware.GetTenantID(c)).Scan(&paid)
		if !paid {
			Error(c, http.StatusPaymentRequired, "package purchase required")
			return
		}
	}
	var manifest pluginruntime.Manifest
	_ = json.Unmarshal(manifestRaw, &manifest)
	granted := map[string]bool{}
	for _, p := range req.Permissions {
		granted[p] = true
	}
	for _, required := range manifest.Permissions {
		if !granted[required] {
			Error(c, 400, "required permission not granted: "+required)
			return
		}
	}
	raw, _ := json.Marshal(req.Permissions)
	_, err := database.Pool.Exec(c.Request.Context(), `INSERT INTO marketplace_installs(tenant_id,package_id,installed_by,permissions,locked_version,auto_update,enabled) VALUES($1,$2,$3,$4,$5,$6,TRUE) ON CONFLICT(tenant_id,package_id) DO UPDATE SET permissions=EXCLUDED.permissions,locked_version=EXCLUDED.locked_version,auto_update=EXCLUDED.auto_update,enabled=TRUE`, middleware.GetTenantID(c), c.Param("id"), middleware.GetUserID(c), raw, version, req.AutoUpdate)
	if err != nil {
		Error(c, 500, "install failed")
		return
	}
	Audit(c, "marketplace.install", "marketplace_package", c.Param("id"), map[string]interface{}{"version": version})
	OKMessage(c, "installed")
}

// RecordSale is called only after a payment provider transaction has been verified.
func (h *MarketplaceHandler) RecordSale(c *gin.Context) {
	if !middleware.IsAdmin(c) {
		Error(c, http.StatusForbidden, "admin required")
		return
	}
	var req struct {
		TenantID    string `json:"tenant_id" binding:"required,uuid"`
		Provider    string `json:"provider" binding:"required"`
		Transaction string `json:"transaction_id" binding:"required"`
		Currency    string `json:"currency" binding:"required,len=3"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid verified sale")
		return
	}
	var gross float64
	if database.Pool.QueryRow(c.Request.Context(), `SELECT price FROM marketplace_packages WHERE id=$1 AND review_status='approved' AND revoked_at IS NULL`, c.Param("id")).Scan(&gross) != nil || gross <= 0 {
		Error(c, 404, "paid package unavailable")
		return
	}
	const publisherRatio = 0.8
	_, err := database.Pool.Exec(c.Request.Context(), `INSERT INTO marketplace_revenue(package_id,tenant_id,gross,publisher_share,platform_share,currency,provider,provider_transaction_id) VALUES($1,$2,$3,$4,$5,UPPER($6),$7,$8) ON CONFLICT DO NOTHING`, c.Param("id"), req.TenantID, gross, gross*publisherRatio, gross*(1-publisherRatio), req.Currency, req.Provider, req.Transaction)
	if err != nil {
		Error(c, 500, "record sale failed")
		return
	}
	Audit(c, "marketplace.sale.record", "marketplace_package", c.Param("id"), map[string]interface{}{"tenant_id": req.TenantID, "provider": req.Provider, "gross": gross})
	OKMessage(c, "sale recorded")
}

func (h *MarketplaceHandler) Earnings(c *gin.Context) {
	rows, err := database.Pool.Query(c.Request.Context(), `SELECT r.currency,COALESCE(SUM(r.publisher_share),0),COUNT(*) FROM marketplace_revenue r JOIN marketplace_packages p ON p.id=r.package_id WHERE p.publisher_tenant_id=$1 GROUP BY r.currency ORDER BY r.currency`, middleware.GetTenantID(c))
	if err != nil {
		Error(c, 500, "query earnings failed")
		return
	}
	defer rows.Close()
	out := make([]gin.H, 0)
	for rows.Next() {
		var currency string
		var amount float64
		var sales int64
		if rows.Scan(&currency, &amount, &sales) == nil {
			out = append(out, gin.H{"currency": currency, "publisher_share": amount, "sales": sales})
		}
	}
	c.JSON(200, out)
}

func (h *MarketplaceHandler) UpgradePreview(c *gin.Context) {
	var current, latest string
	err := database.Pool.QueryRow(c.Request.Context(), `SELECT i.locked_version,p.version FROM marketplace_installs i JOIN marketplace_packages cur ON cur.id=i.package_id JOIN marketplace_packages p ON p.slug=cur.slug AND p.review_status='approved' AND p.revoked_at IS NULL WHERE i.tenant_id=$1 AND i.package_id=$2 ORDER BY p.created_at DESC LIMIT 1`, middleware.GetTenantID(c), c.Param("id")).Scan(&current, &latest)
	if err != nil {
		Error(c, 404, "installation not found")
		return
	}
	c.JSON(200, gin.H{"current_version": current, "latest_version": latest, "upgrade_available": current != latest})
}

func (h *MarketplaceHandler) Rate(c *gin.Context) {
	var req struct {
		Rating int    `json:"rating" binding:"required,min=1,max=5"`
		Review string `json:"review" binding:"max=2000"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid rating")
		return
	}
	tag, err := database.Pool.Exec(c.Request.Context(), `INSERT INTO marketplace_ratings(tenant_id,package_id,rating,review) SELECT $1,$2,$3,$4 WHERE EXISTS(SELECT 1 FROM marketplace_installs WHERE tenant_id=$1 AND package_id=$2) ON CONFLICT(tenant_id,package_id) DO UPDATE SET rating=EXCLUDED.rating,review=EXCLUDED.review,updated_at=NOW()`, middleware.GetTenantID(c), c.Param("id"), req.Rating, req.Review)
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, 403, "install package before rating")
		return
	}
	OKMessage(c, "rated")
}

func (h *MarketplaceHandler) Revoke(c *gin.Context) {
	if !middleware.IsAdmin(c) {
		Error(c, 403, "admin required")
		return
	}
	var req struct {
		Reason string `json:"reason" binding:"required"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "reason required")
		return
	}
	tx, err := database.Pool.Begin(c.Request.Context())
	if err != nil {
		Error(c, 500, "revoke failed")
		return
	}
	defer tx.Rollback(c.Request.Context())
	tag, err := tx.Exec(c.Request.Context(), `UPDATE marketplace_packages SET review_status='suspended',revoked_at=NOW(),revoke_reason=$2 WHERE id=$1 AND revoked_at IS NULL`, c.Param("id"), req.Reason)
	if err == nil && tag.RowsAffected() == 1 {
		_, err = tx.Exec(c.Request.Context(), `UPDATE marketplace_installs SET enabled=FALSE WHERE package_id=$1`, c.Param("id"))
	}
	if err != nil || tag.RowsAffected() != 1 || tx.Commit(c.Request.Context()) != nil {
		Error(c, 404, "package not revocable")
		return
	}
	Audit(c, "marketplace.revoke", "marketplace_package", c.Param("id"), map[string]interface{}{"reason": req.Reason})
	OKMessage(c, "revoked")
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
