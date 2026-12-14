package controller

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaydto "github.com/QuantumNous/new-api/relaykit/dto"

	"github.com/gin-gonic/gin"
)

const (
	seedanceAssetMaxBodyBytes = 32 << 20
	seedanceAssetTimeout      = 60 * time.Second
	// 火山素材接口是 OpenAPI 网关，不是视频任务用的 ark.cn-beijing.volces.com。
	seedanceAssetHost = "ark.cn-beijing.volcengineapi.com"
)

// ProxySeedanceAsset 把 Seedance 素材接口（POST /api/v3/asset?Action=...）原样
// 转发到火山 OpenAPI：用渠道配置的 AK/SK 做 HMAC-SHA256 签名，请求体与 query
// 透传，响应状态码和 body 原样返回。不解析 Action，也不计费。
func ProxySeedanceAsset(c *gin.Context) {
	started := time.Now()
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, seedanceAssetMaxBodyBytes+1))
	if err != nil || int64(len(body)) > seedanceAssetMaxBodyBytes {
		writeAssetProxyError(c, http.StatusRequestEntityTooLarge, "request body too large")
		return
	}

	group := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
	channels, err := model.GetEnabledDoubaoChannels(group)
	if err != nil {
		common.SysError(common.LogText("seedance asset proxy: resolve channel failed: %s", err.Error()))
		writeAssetProxyError(c, http.StatusInternalServerError, "failed to resolve channel")
		return
	}
	if len(channels) == 0 {
		writeAssetProxyError(c, http.StatusServiceUnavailable, "no doubao channel available")
		return
	}
	channel := channels[0]

	var otherSettings relaydto.ChannelOtherSettings
	if strings.TrimSpace(channel.OtherSettings) != "" {
		if unmarshalErr := common.Unmarshal([]byte(channel.OtherSettings), &otherSettings); unmarshalErr != nil {
			logger.LogWarn(c, common.LogText("seedance asset proxy: parse channel settings failed: %s", unmarshalErr.Error()))
		}
	}
	accessKey := strings.TrimSpace(otherSettings.AssetAccessKey)
	secretKey := strings.TrimSpace(otherSettings.AssetSecretKey)
	if accessKey == "" || secretKey == "" {
		writeAssetProxyError(c, http.StatusServiceUnavailable, "asset access key not configured on the doubao channel")
		return
	}

	query := c.Request.URL.Query()
	target := "https://" + seedanceAssetHost + "/"
	if encoded := query.Encode(); encoded != "" {
		target += "?" + encoded
	}

	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		writeAssetProxyError(c, http.StatusInternalServerError, "failed to build upstream request")
		return
	}
	signature := common.SignVolcOpenAPI(accessKey, secretKey, seedanceAssetHost, http.MethodPost, "/", url.Values(query), body, time.Now())
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Date", signature.XDate)
	req.Header.Set("X-Content-Sha256", signature.ContentSHA256)
	req.Header.Set("Authorization", signature.Authorization)

	client := &http.Client{Timeout: seedanceAssetTimeout}
	resp, err := client.Do(req)
	if err != nil {
		logger.LogWarn(c, common.LogText("seedance asset proxy: upstream request failed: %s", err.Error()))
		writeAssetProxyError(c, http.StatusBadGateway, "upstream request failed")
		return
	}
	defer resp.Body.Close()

	c.Header("Content-Type", resp.Header.Get("Content-Type"))
	c.Status(resp.StatusCode)
	if _, copyErr := io.Copy(c.Writer, resp.Body); copyErr != nil {
		logger.LogWarn(c, common.LogText("seedance asset proxy: copy response failed: %s", copyErr.Error()))
	}
	logger.LogDebug(c, "seedance asset proxy action=%q channel=%d status=%d elapsed_ms=%d",
		c.Query("Action"), channel.Id, resp.StatusCode, time.Since(started).Milliseconds())
}

// writeAssetProxyError 统一使用 OpenAI 风格错误体，与本平台其他错误一致。
func writeAssetProxyError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{
		"error": gin.H{
			"message": message,
			"type":    "invalid_request_error",
		},
	})
}
