package platform

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/geoip"
	"github.com/gin-gonic/gin"
	"golang.org/x/net/http/httpguts"
)

var agentReleaseTagPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

// GetRuntimeConfig 返回当前已发布的运行时配置。
func GetRuntimeConfig(instance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 1. 读取当前配置并返回统一的 API 响应。
		cfg := instance.GetRuntimeConfig()
		common.OKResp(c, runtimeConfigResponse(instance, cfg))
	}
}

// UpdateRuntimeConfig 校验、持久化并发布运行时配置。
func UpdateRuntimeConfig(instance app.Application) gin.HandlerFunc {
	var saves sync.Mutex
	return func(c *gin.Context) {
		// 1. 清洗请求头，并保留首次出现的顺序。
		req, err := common.GetProtoRequest[pb.UpdateRuntimeConfigRequest](c)
		if err != nil {
			common.ErrResp[pb.CommonResponse](c, nil, err.Error())
			return
		}
		cfg := models.RuntimeConfig{ClientIPHeaders: make([]string, 0, len(req.GetClientIpHeaders()))}
		seen := make(map[string]struct{}, len(req.GetClientIpHeaders()))
		for _, header := range req.GetClientIpHeaders() {
			header = strings.TrimSpace(header)
			if header == "" {
				continue
			}
			if !httpguts.ValidHeaderFieldName(header) {
				common.ErrResp[pb.CommonResponse](c, nil, fmt.Sprintf("invalid HTTP header field name: %q", header))
				return
			}
			key := strings.ToLower(header)
			if _, exists := seen[key]; !exists {
				seen[key] = struct{}{}
				cfg.ClientIPHeaders = append(cfg.ClientIPHeaders, header)
			}
		}

		// 2. 清理并校验下载标签。
		tag := strings.TrimSpace(req.GetAgentReleaseTag())
		if tag != "" && (!agentReleaseTagPattern.MatchString(tag) || strings.Contains(tag, "..")) {
			invalidRuntimeConfig(c, fmt.Sprintf("invalid Agent release tag: %q", tag))
			return
		}
		cfg.AgentReleaseTag = tag

		// 3. 校验本次提交的 GeoIP 下载地址。
		cfg.GeoIPDBURL = strings.TrimSpace(req.GetGeoipDbUrl())
		if cfg.GeoIPDBURL != "" && !geoip.IsPanelDBURLValid(cfg.GeoIPDBURL) {
			invalidRuntimeConfig(c, "invalid GeoIP database URL")
			return
		}

		// 4. 校验 SMTP 配置；未提交 smtp 字段时保留原配置，提交但未填新密码时沿用原密码。
		current := instance.GetRuntimeConfig()
		if req.Smtp == nil && current.Smtp != nil {
			inherited := *current.Smtp
			cfg.Smtp = &inherited
		}
		if req.Smtp != nil {
			host := strings.TrimSpace(req.Smtp.GetHost())
			if host != "" {
				port := int(req.Smtp.GetPort())
				from := strings.TrimSpace(req.Smtp.GetFromAddress())
				if port < 1 || port > 65535 || from == "" || !strings.Contains(from, "@") {
					invalidRuntimeConfig(c, "invalid SMTP port or from_address")
					return
				}
				password := req.Smtp.GetPassword()
				if req.Smtp.Password == nil && current.Smtp != nil {
					password = current.Smtp.Password
				}
				cfg.Smtp = &models.SmtpConfig{
					Host:        host,
					Port:        port,
					Username:    strings.TrimSpace(req.Smtp.GetUsername()),
					Password:    password,
					FromAddress: from,
					UseTLS:      req.Smtp.GetUseTls(),
				}
				if current.Smtp != nil {
					cfg.Smtp.Encryption = current.Smtp.Encryption
					cfg.Smtp.RegisterEmailCodeEnabled = current.Smtp.RegisterEmailCodeEnabled
				}
			}
		}
		// 管理后台维护的设置与签名密钥不受旧运行配置接口影响。
		if current.General != nil {
			general := *current.General
			cfg.General = &general
		}
		if current.Security != nil {
			security := *current.Security
			cfg.Security = &security
		}
		cfg.JWTSigningKey = current.JWTSigningKey
		cfg.JWTKeyVersion = current.JWTKeyVersion
		cfg.PermissionVersion = current.PermissionVersion

		// 5. 按保存顺序提交配置，省略下载地址时沿用原值。
		saves.Lock()
		defer saves.Unlock()
		if req.GeoipDbUrl == nil {
			cfg.GeoIPDBURL = current.GeoIPDBURL
		}
		ctx := app.NewContext(c, instance)
		if err := dao.NewMutation(ctx).SaveRuntimeConfig(c.Request.Context(), cfg); err != nil {
			common.ErrResp[pb.CommonResponse](c, nil, err.Error())
			return
		}
		// 5. 应用本次提交的下载地址并发布新配置。
		if req.GeoipDbUrl != nil {
			if resolver, ok := instance.GetGeoIPResolver().(*geoip.Resolver); ok {
				resolver.SetPanelDBURL(cfg.GeoIPDBURL)
			}
		}
		instance.SetRuntimeConfig(cfg)
		common.OKResp(c, runtimeConfigResponse(instance, cfg))
	}
}

// runtimeConfigResponse 编码配置和 API 成功状态。
func runtimeConfigResponse(instance app.Application, cfg models.RuntimeConfig) *pb.RuntimeConfigResponse {
	// 1. 读取已保存地址的下载状态。
	var geoIPDBStatus pb.GeoIPDBStatus
	if resolver, ok := instance.GetGeoIPResolver().(*geoip.Resolver); ok {
		geoIPDBStatus = resolver.GetPanelDBStatus(cfg.GeoIPDBURL)
	}

	// 2. 输出运行时配置和下载状态，SMTP 密码只返回是否已配置。
	resp := &pb.RuntimeConfigResponse{
		Status:                 &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
		ClientIpHeaders:        cfg.ClientIPHeaders,
		AgentReleaseTag:        cfg.AgentReleaseTag,
		DefaultAgentReleaseTag: conf.GetReleaseTag(),
		GeoipDbUrl:             cfg.GeoIPDBURL,
		GeoipDbStatus:          geoIPDBStatus,
	}
	if cfg.Smtp != nil {
		resp.Smtp = &pb.SmtpConfig{
			Host:        cfg.Smtp.Host,
			Port:        int32(cfg.Smtp.Port),
			Username:    cfg.Smtp.Username,
			FromAddress: cfg.Smtp.FromAddress,
			UseTls:      cfg.Smtp.UseTLS,
		}
		resp.SmtpPasswordConfigured = cfg.Smtp.Password != ""
	}
	return resp
}

// invalidRuntimeConfig 返回系统设置校验失败的响应。
func invalidRuntimeConfig(c *gin.Context, message string) {
	// 1. 按请求格式输出无效配置响应。
	if c.ContentType() == "application/x-protobuf" {
		c.ProtoBuf(http.StatusBadRequest, &pb.CommonResponse{
			Status: &pb.Status{Code: pb.RespCode_RESP_CODE_INVALID, Message: message},
		})
	} else {
		c.JSON(http.StatusBadRequest, &common.Result{Code: http.StatusBadRequest, Msg: message})
	}
}
