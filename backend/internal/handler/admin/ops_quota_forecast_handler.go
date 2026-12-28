package admin

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *OpsHandler) GetOpenAIQuotaForecastSettings(c *gin.Context) {
	if h.opsService == nil {
		response.Error(c, http.StatusServiceUnavailable, "Ops service not available")
		return
	}
	settings, err := h.opsService.GetOpenAIQuotaForecastSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, settings)
}

func (h *OpsHandler) UpdateOpenAIQuotaForecastSettings(c *gin.Context) {
	if h.opsService == nil {
		response.Error(c, http.StatusServiceUnavailable, "Ops service not available")
		return
	}
	if err := h.opsService.RequireMonitoringEnabled(c.Request.Context()); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	var input service.QuotaForecastSettings
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid quota forecast settings")
		return
	}
	settings, err := h.opsService.UpdateOpenAIQuotaForecastSettings(c.Request.Context(), input)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, settings)
}

func (h *OpsHandler) GetOpenAIQuotaForecast(c *gin.Context) {
	if h.opsService == nil {
		response.Error(c, http.StatusServiceUnavailable, "Ops service not available")
		return
	}
	detail := c.Query("detail")
	if detail != "" && detail != "0" && detail != "1" {
		response.BadRequest(c, "detail must be 0 or 1")
		return
	}
	report, err := h.opsService.GetOpenAIQuotaForecast(c.Request.Context(), detail == "1")
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, report)
}

func (h *OpsHandler) GetOpenAIQuotaForecastDiagnostics(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if h.opsService == nil {
		response.Error(c, http.StatusServiceUnavailable, "Ops service not available")
		return
	}
	report, err := h.opsService.GetOpenAIQuotaForecastDiagnostics(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, report)
}
