package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// 赞助作者弹窗：只在登录之后判定，且**每个账号只在第一次登录后自动弹一次**。
// 状态记在服务端（kb_user_flags），换浏览器 / 换设备 / 清缓存都不会重复弹；
// 未登录时前端根本不挂载组件，也不会请求这里。
const sponsorFlag = "sponsor_seen"

// accountKey 账号稳定标识：来源 + 用户 ID。
//   - 族谱账号（族谱反代注入的 SSO 令牌、用族谱账号登录）统一记 sso:<族谱 users.id>
//   - 知识库账号记 local:<kb_users.id>
//
// 两套账号的 id 各自从 1 开始，必须带来源前缀，否则会串号。
func (h *Handler) accountKey(c *gin.Context) string {
	id, _ := c.Get("user_id")
	uid, _ := id.(int64)
	src, _ := c.Get("user_source")
	source, _ := src.(string)
	if source == "" {
		// 老令牌没有 src：按当前运行模式兜底（standalone 即本地账号；集成模式即族谱身份）
		if mode, _, _ := h.resolveMode(); mode == "standalone" {
			source = "local"
		} else {
			source = "zupu"
		}
	}
	switch source {
	case "zupu", "sso":
		source = "sso"
	case "local", "kb":
		source = "local"
	}
	if uid > 0 {
		return source + ":" + strconv.FormatInt(uid, 10)
	}
	// 极端兜底：没有数字 id 时用账号名（如开发模式）
	name, _ := c.Get("user_name")
	if n, _ := name.(string); n != "" {
		return source + ":name:" + n
	}
	return ""
}

func (h *Handler) sponsorSeen(key string) bool {
	var n int
	if err := h.DB.QueryRow(
		`SELECT COUNT(*) FROM kb_user_flags WHERE user_key=? AND flag=?`,
		key, sponsorFlag,
	).Scan(&n); err != nil {
		return false // 查询失败按"没看过"处理，下次还能弹
	}
	return n > 0
}

// Sponsor GET /api/kb/sponsor：当前账号是否还需要自动弹赞助窗
func (h *Handler) Sponsor(c *gin.Context) {
	key := h.accountKey(c)
	if key == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录"})
		return
	}
	seen := h.sponsorSeen(key)
	c.JSON(http.StatusOK, gin.H{"show": !seen, "seen": seen})
}

// SponsorSeen POST /api/kb/sponsor/seen：记录该账号已看过（幂等）
func (h *Handler) SponsorSeen(c *gin.Context) {
	key := h.accountKey(c)
	if key == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录"})
		return
	}
	if _, err := h.DB.Exec(
		`INSERT OR IGNORE INTO kb_user_flags (user_key, flag, updated_at) VALUES (?, ?, datetime('now','localtime'))`,
		key, sponsorFlag,
	); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "记录失败，请稍后重试"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
