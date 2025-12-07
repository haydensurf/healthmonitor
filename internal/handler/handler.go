package handler

import (
	"context"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/healtmonitor/internal/register"
	"github.com/healtmonitor/model"
)

type Handler struct {
	// Add fields as necessary
	reg    register.RegisterService
	logger *log.Logger
}

func NewHandler(reg register.RegisterService, logger *log.Logger) *Handler {
	return &Handler{
		reg:    reg,
		logger: logger,
	}
}

func (h *Handler) ListenAndStart(ctx context.Context, bind string) error {
	server := gin.New()

	httpServer := &http.Server{
		Addr:    bind,
		Handler: server,
	}

	server.POST("/devices", h.AddDevice)
	server.GET("/devices/:address", h.GetDevice)

	//graceful shutdown
	go func() {
		<-ctx.Done()
		h.logger.Printf("Shutting down HTTP server...")
		if err := httpServer.Shutdown(context.Background()); err != nil {
			h.logger.Printf("Error shutting down server: %v", err)
		}
	}()

	return httpServer.ListenAndServe()
}

func (h *Handler) AddDevice(ctx *gin.Context) {
	var input struct {
		Addr string `json:"address"`
	}
	err := ctx.BindJSON(&input)
	if err != nil {
		_ = ctx.AbortWithError(400, err)
		return
	}
	newDev := model.DeviceInfo{
		Addr:         input.Addr,
		OnlineStatus: false,
	}
	err = h.reg.AddDevice(newDev)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"status": "device added"})
}

func (h *Handler) GetDevice(ctx *gin.Context) {
	addr := ctx.Param("address")
	dev, err := h.reg.GetDevice(addr)
	if err != nil {
		ctx.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
		return
	}
	payload := struct {
		Status     string `json:"status"`
		Latency_ms string `json:"latency_ms"`
		Last_check string `json:"last_check"`
	}{
		Status:     dev.Status(),
		Latency_ms: dev.Latency.String(),
		Last_check: dev.LastCheck.String(),
	}
	ctx.JSON(http.StatusOK, &payload)
}
