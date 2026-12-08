package api

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"dnsmasq-webui/internal/confparser"
	"dnsmasq-webui/internal/leases"
	"dnsmasq-webui/internal/model"
	"dnsmasq-webui/internal/service"
	"dnsmasq-webui/internal/stats"
)

const (
	CodeOK           = 0
	CodeBadRequest   = 40001
	CodeSyntaxFailed = 40002
	CodeUnauthorized = 40101
	CodeNotFound     = 40401
	CodeConflict     = 40901
	CodeInternal     = 50001
)

type Server struct {
	confMgr  *confparser.Manager
	stats    *stats.Engine
	leases   *leases.Reader
	svc      *service.Controller
	hub      *LogHub
	password string

	tokenMu sync.RWMutex
	tokens  map[string]time.Time
}

func NewServer(
	confMgr *confparser.Manager,
	statsEng *stats.Engine,
	leaseReader *leases.Reader,
	svc *service.Controller,
	hub *LogHub,
	password string,
) *Server {
	return &Server{
		confMgr:  confMgr,
		stats:    statsEng,
		leases:   leaseReader,
		svc:      svc,
		hub:      hub,
		password: password,
		tokens:   make(map[string]time.Time),
	}
}

func (s *Server) Router(staticFS fs.FS) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(corsMiddleware())

	v1 := r.Group("/api/v1")
	v1.POST("/auth/login", s.handleLogin)

	protected := v1.Group("")
	protected.Use(s.authMiddleware())
	{
		// System
		protected.GET("/system/status", s.handleSystemStatus)
		protected.POST("/system/action", s.handleSystemAction)
		protected.POST("/system/enable-logging", s.handleEnableLogging)
		protected.POST("/system/diagnose", s.handleDiagnose)

		// Dashboard
		protected.GET("/dashboard/overview", s.handleDashboardOverview)
		protected.GET("/dashboard/timeseries", s.handleDashboardTimeseries)
		protected.GET("/dashboard/top", s.handleDashboardTop)

		// Logs
		protected.GET("/logs/queries", s.handleQueryLogs)
		protected.GET("/logs/stream", s.hub.HandleWS)

		// Config Bundle & One-Click Apply (Write -> Test -> Restart/Reload)
		protected.GET("/config/bundle", s.handleGetBundle)
		protected.PUT("/config/apply", s.handleApplyBundle)
		protected.GET("/config/raw", s.handleGetRawConfig)
		protected.POST("/config/validate", s.handleValidateRawConfig)
		protected.PUT("/config/raw", s.handlePutRawConfig)
		protected.POST("/config/rollback", s.handleRollbackConfig)

		// DNS
		protected.GET("/dns/settings", s.handleGetDnsSettings)
		protected.PUT("/dns/settings", s.handlePutDnsSettings)
		protected.GET("/dns/upstreams", s.handleListUpstreams)
		protected.POST("/dns/upstreams", s.handleCreateUpstream)
		protected.PUT("/dns/upstreams/:id", s.handleUpdateUpstream)
		protected.DELETE("/dns/upstreams/:id", s.handleDeleteUpstream)
		protected.POST("/dns/upstreams/test", s.handleTestUpstream)
		protected.GET("/dns/records", s.handleListRecords)
		protected.POST("/dns/records", s.handleCreateRecord)
		protected.PUT("/dns/records/:id", s.handleUpdateRecord)
		protected.DELETE("/dns/records/:id", s.handleDeleteRecord)

		// DHCP
		protected.GET("/dhcp/settings", s.handleGetDhcpSettings)
		protected.PUT("/dhcp/settings", s.handlePutDhcpSettings)
		protected.GET("/dhcp/ranges", s.handleListDhcpRanges)
		protected.POST("/dhcp/ranges", s.handleCreateDhcpRange)
		protected.PUT("/dhcp/ranges/:id", s.handleUpdateDhcpRange)
		protected.DELETE("/dhcp/ranges/:id", s.handleDeleteDhcpRange)
		protected.GET("/dhcp/hosts", s.handleListDhcpHosts)
		protected.POST("/dhcp/hosts", s.handleCreateDhcpHost)
		protected.PUT("/dhcp/hosts/:id", s.handleUpdateDhcpHost)
		protected.DELETE("/dhcp/hosts/:id", s.handleDeleteDhcpHost)
		protected.GET("/dhcp/options", s.handleListDhcpOptions)
		protected.POST("/dhcp/options", s.handleCreateDhcpOption)
		protected.PUT("/dhcp/options/:id", s.handleUpdateDhcpOption)
		protected.DELETE("/dhcp/options/:id", s.handleDeleteDhcpOption)
		protected.GET("/dhcp/leases", s.handleListLeases)
	}

	// Serve embedded Vue 3 SPA if provided
	if staticFS != nil {
		fileServer := http.FileServer(http.FS(staticFS))
		r.NoRoute(func(c *gin.Context) {
			if strings.HasPrefix(c.Request.URL.Path, "/api/") {
				fail(c, http.StatusNotFound, CodeNotFound, "api route not found")
				return
			}
			p := strings.TrimPrefix(c.Request.URL.Path, "/")
			if p == "" {
				p = "index.html"
			}
			if _, err := fs.Stat(staticFS, p); err != nil {
				// SPA fallback to index.html
				c.Request.URL.Path = "/"
			}
			fileServer.ServeHTTP(c.Writer, c.Request)
		})
	}

	return r
}

// --- Response & Middleware Helpers ---

func ok(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, gin.H{
		"code":    CodeOK,
		"message": "ok",
		"data":    data,
	})
}

func fail(c *gin.Context, httpStatus, code int, msg string, data ...interface{}) {
	var payload interface{}
	if len(data) > 0 {
		payload = data[0]
	}
	c.JSON(httpStatus, gin.H{
		"code":    code,
		"message": msg,
		"data":    payload,
	})
}

func handleConfError(c *gin.Context, err error, testOut string) {
	var valErr *confparser.ValidationError
	switch {
	case errors.As(err, &valErr):
		fail(c, http.StatusBadRequest, CodeSyntaxFailed, "dnsmasq syntax check failed", gin.H{"output": valErr.Output})
	case errors.Is(err, confparser.ErrNotFound):
		fail(c, http.StatusNotFound, CodeNotFound, err.Error())
	case errors.Is(err, confparser.ErrHashConflict):
		fail(c, http.StatusConflict, CodeConflict, err.Error())
	default:
		fail(c, http.StatusInternalServerError, CodeInternal, err.Error(), gin.H{"output": testOut})
	}
}

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func (s *Server) authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if s.password == "" {
			c.Next()
			return
		}
		token := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
		if token == "" {
			token = c.Query("token")
		}
		s.tokenMu.RLock()
		exp, exists := s.tokens[token]
		s.tokenMu.RUnlock()
		if !exists || time.Now().After(exp) {
			fail(c, http.StatusUnauthorized, CodeUnauthorized, "unauthorized")
			c.Abort()
			return
		}
		c.Next()
	}
}

func (s *Server) handleLogin(c *gin.Context) {
	if s.password == "" {
		ok(c, gin.H{"auth_enabled": false, "token": ""})
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Password != s.password {
		fail(c, http.StatusUnauthorized, CodeUnauthorized, "invalid password")
		return
	}
	buf := make([]byte, 24)
	_, _ = rand.Read(buf)
	token := hex.EncodeToString(buf)

	s.tokenMu.Lock()
	s.tokens[token] = time.Now().Add(24 * time.Hour)
	s.tokenMu.Unlock()

	ok(c, gin.H{"auth_enabled": true, "token": token})
}

// --- System Handlers ---

func (s *Server) handleSystemStatus(c *gin.Context) {
	ok(c, s.svc.Status(s.confMgr))
}

func (s *Server) handleSystemAction(c *gin.Context) {
	var req struct {
		Action string `json:"action" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	out, err := s.svc.Action(req.Action)
	if err != nil {
		fail(c, http.StatusInternalServerError, CodeInternal, err.Error(), gin.H{"output": out})
		return
	}
	ok(c, gin.H{"output": out})
}

func (s *Server) handleEnableLogging(c *gin.Context) {
	out, err := s.confMgr.EnableLogQueriesExtra()
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, gin.H{"output": out})
}

func (s *Server) handleDiagnose(c *gin.Context) {
	var req struct {
		Domain string `json:"domain" binding:"required"`
		Type   string `json:"type"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	port := 53
	if b, err := s.confMgr.ReadBundle(); err == nil && b.DnsSettings.Port > 0 {
		port = b.DnsSettings.Port
	}
	ok(c, s.svc.Diagnose(req.Domain, req.Type, port))
}

// --- Dashboard Handlers ---

func parseTimeRange(c *gin.Context) model.TimeRange {
	switch model.TimeRange(c.DefaultQuery("range", "1h")) {
	case model.Range15m, model.Range1h, model.Range6h, model.Range24h:
		return model.TimeRange(c.Query("range"))
	default:
		return model.Range1h
	}
}

func (s *Server) handleDashboardOverview(c *gin.Context) {
	rng := parseTimeRange(c)
	bundle, err := s.confMgr.ReadBundle()
	cacheLimit := 150
	leasePath := ""
	var staticHosts []model.DhcpHost
	if err == nil {
		cacheLimit = bundle.DnsSettings.CacheSize
		leasePath = bundle.DhcpSettings.LeaseFile
		staticHosts = bundle.DhcpHosts
	}
	leaseList, _ := s.leases.ListLeases(leasePath, staticHosts)
	ok(c, s.stats.Overview(rng, len(leaseList), cacheLimit))
}

func (s *Server) handleDashboardTimeseries(c *gin.Context) {
	ok(c, s.stats.Timeseries(parseTimeRange(c)))
}

func (s *Server) handleDashboardTop(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	ok(c, s.stats.TopStats(parseTimeRange(c), limit, s.leases.LookupHost))
}

// --- Query Logs Handler ---

func (s *Server) handleQueryLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "50"))
	minLat, _ := strconv.ParseFloat(c.DefaultQuery("min_latency_ms", "0"), 64)
	startTS, _ := strconv.ParseInt(c.DefaultQuery("start_ts", "0"), 10, 64)
	endTS, _ := strconv.ParseInt(c.DefaultQuery("end_ts", "0"), 10, 64)

	res := s.stats.QueryLogs(model.QueryLogsFilter{
		Page:         page,
		PageSize:     pageSize,
		Domain:       c.Query("domain"),
		Client:       c.Query("client"),
		QType:        c.Query("qtype"),
		Status:       c.Query("status"),
		MinLatencyMs: minLat,
		StartTS:      startTS,
		EndTS:        endTS,
	}, s.leases.LookupHost)
	ok(c, res)
}

// --- Config Bundle & Raw Config Handlers ---

func (s *Server) handleGetBundle(c *gin.Context) {
	bundle, err := s.confMgr.ReadBundle()
	if err != nil {
		fail(c, http.StatusInternalServerError, CodeInternal, err.Error())
		return
	}
	ok(c, bundle)
}

// handleApplyBundle performs the full Save workflow: write lock -> partial update -> dnsmasq --test -> atomic rename -> restart dnsmasq.
func (s *Server) handleApplyBundle(c *gin.Context) {
	var req model.ManagedConfigBundle
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	updated, testOut, err := s.confMgr.ApplyBundle(req)
	if err != nil {
		handleConfError(c, err, testOut)
		return
	}
	s.svc.MarkConfigWritten()

	restartOut, restartErr := s.svc.Action("restart")
	if restartErr != nil {
		fail(c, http.StatusInternalServerError, CodeInternal, "config saved & validated, but service restart failed: "+restartErr.Error(), gin.H{
			"test_output":    testOut,
			"restart_output": restartOut,
			"bundle":         updated,
		})
		return
	}
	ok(c, gin.H{
		"bundle":         updated,
		"test_output":    testOut,
		"restart_output": restartOut,
	})
}

func (s *Server) handleGetRawConfig(c *gin.Context) {
	raw, err := s.confMgr.ReadRaw()
	if err != nil {
		fail(c, http.StatusInternalServerError, CodeInternal, err.Error())
		return
	}
	ok(c, raw)
}

func (s *Server) handleValidateRawConfig(c *gin.Context) {
	var req struct {
		Content string `json:"content" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	out, err := s.confMgr.ValidateText(req.Content)
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	ok(c, gin.H{"output": out})
}

func (s *Server) handlePutRawConfig(c *gin.Context) {
	var req struct {
		Content  string `json:"content" binding:"required"`
		BaseHash string `json:"base_hash"`
		Restart  bool   `json:"restart"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	raw, testOut, err := s.confMgr.WriteRaw(req.Content, req.BaseHash)
	if err != nil {
		handleConfError(c, err, testOut)
		return
	}
	s.svc.MarkConfigWritten()

	restartOut := ""
	if req.Restart {
		var rErr error
		restartOut, rErr = s.svc.Action("restart")
		if rErr != nil {
			fail(c, http.StatusInternalServerError, CodeInternal, rErr.Error(), gin.H{"raw": raw, "test_output": testOut})
			return
		}
	}
	ok(c, gin.H{"raw": raw, "test_output": testOut, "restart_output": restartOut})
}

func (s *Server) handleRollbackConfig(c *gin.Context) {
	raw, testOut, err := s.confMgr.RollbackFromBackup()
	if err != nil {
		handleConfError(c, err, testOut)
		return
	}
	s.svc.MarkConfigWritten()
	restartOut, rErr := s.svc.Action("restart")
	if rErr != nil {
		fail(c, http.StatusInternalServerError, CodeInternal, rErr.Error())
		return
	}
	ok(c, gin.H{"raw": raw, "test_output": testOut, "restart_output": restartOut})
}

// --- DNS Individual Endpoints ---

func (s *Server) handleGetDnsSettings(c *gin.Context) {
	b, err := s.confMgr.ReadBundle()
	if err != nil {
		fail(c, http.StatusInternalServerError, CodeInternal, err.Error())
		return
	}
	ok(c, b.DnsSettings)
}

func (s *Server) handlePutDnsSettings(c *gin.Context) {
	var req model.DnsSettings
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		bundle.DnsSettings = req
		return nil
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.DnsSettings)
}

func (s *Server) handleListUpstreams(c *gin.Context) {
	b, err := s.confMgr.ReadBundle()
	if err != nil {
		fail(c, http.StatusInternalServerError, CodeInternal, err.Error())
		return
	}
	ok(c, b.Upstreams)
}

func (s *Server) handleCreateUpstream(c *gin.Context) {
	var req model.UpstreamServer
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	req.ID = ""
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		bundle.Upstreams = append(bundle.Upstreams, req)
		return nil
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.Upstreams)
}

func (s *Server) handleUpdateUpstream(c *gin.Context) {
	id := c.Param("id")
	var req model.UpstreamServer
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		for i := range bundle.Upstreams {
			if bundle.Upstreams[i].ID == id {
				req.ID = id
				bundle.Upstreams[i] = req
				return nil
			}
		}
		return confparser.ErrNotFound
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.Upstreams)
}

func (s *Server) handleDeleteUpstream(c *gin.Context) {
	id := c.Param("id")
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		for i := range bundle.Upstreams {
			if bundle.Upstreams[i].ID == id {
				bundle.Upstreams = append(bundle.Upstreams[:i], bundle.Upstreams[i+1:]...)
				return nil
			}
		}
		return confparser.ErrNotFound
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.Upstreams)
}

func (s *Server) handleTestUpstream(c *gin.Context) {
	var req struct {
		Server string `json:"server" binding:"required"`
		Port   int    `json:"port"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	lat, err := s.svc.TestUpstream(req.Server, req.Port)
	if err != nil {
		ok(c, gin.H{"ok": false, "latency_ms": lat, "error": err.Error()})
		return
	}
	ok(c, gin.H{"ok": true, "latency_ms": lat})
}

func (s *Server) handleListRecords(c *gin.Context) {
	b, err := s.confMgr.ReadBundle()
	if err != nil {
		fail(c, http.StatusInternalServerError, CodeInternal, err.Error())
		return
	}
	ok(c, b.DnsRecords)
}

func (s *Server) handleCreateRecord(c *gin.Context) {
	var req model.DnsRecord
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	req.ID = ""
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		bundle.DnsRecords = append(bundle.DnsRecords, req)
		return nil
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.DnsRecords)
}

func (s *Server) handleUpdateRecord(c *gin.Context) {
	id := c.Param("id")
	var req model.DnsRecord
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		for i := range bundle.DnsRecords {
			if bundle.DnsRecords[i].ID == id {
				req.ID = id
				bundle.DnsRecords[i] = req
				return nil
			}
		}
		return confparser.ErrNotFound
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.DnsRecords)
}

func (s *Server) handleDeleteRecord(c *gin.Context) {
	id := c.Param("id")
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		for i := range bundle.DnsRecords {
			if bundle.DnsRecords[i].ID == id {
				bundle.DnsRecords = append(bundle.DnsRecords[:i], bundle.DnsRecords[i+1:]...)
				return nil
			}
		}
		return confparser.ErrNotFound
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.DnsRecords)
}

// --- DHCP Individual Endpoints ---

func (s *Server) handleGetDhcpSettings(c *gin.Context) {
	b, err := s.confMgr.ReadBundle()
	if err != nil {
		fail(c, http.StatusInternalServerError, CodeInternal, err.Error())
		return
	}
	ok(c, b.DhcpSettings)
}

func (s *Server) handlePutDhcpSettings(c *gin.Context) {
	var req model.DhcpSettings
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		bundle.DhcpSettings = req
		return nil
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.DhcpSettings)
}

func (s *Server) handleListDhcpRanges(c *gin.Context) {
	b, err := s.confMgr.ReadBundle()
	if err != nil {
		fail(c, http.StatusInternalServerError, CodeInternal, err.Error())
		return
	}
	ok(c, b.DhcpRanges)
}

func (s *Server) handleCreateDhcpRange(c *gin.Context) {
	var req model.DhcpRange
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	req.ID = ""
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		bundle.DhcpRanges = append(bundle.DhcpRanges, req)
		return nil
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.DhcpRanges)
}

func (s *Server) handleUpdateDhcpRange(c *gin.Context) {
	id := c.Param("id")
	var req model.DhcpRange
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		for i := range bundle.DhcpRanges {
			if bundle.DhcpRanges[i].ID == id {
				req.ID = id
				bundle.DhcpRanges[i] = req
				return nil
			}
		}
		return confparser.ErrNotFound
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.DhcpRanges)
}

func (s *Server) handleDeleteDhcpRange(c *gin.Context) {
	id := c.Param("id")
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		for i := range bundle.DhcpRanges {
			if bundle.DhcpRanges[i].ID == id {
				bundle.DhcpRanges = append(bundle.DhcpRanges[:i], bundle.DhcpRanges[i+1:]...)
				return nil
			}
		}
		return confparser.ErrNotFound
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.DhcpRanges)
}

func (s *Server) handleListDhcpHosts(c *gin.Context) {
	b, err := s.confMgr.ReadBundle()
	if err != nil {
		fail(c, http.StatusInternalServerError, CodeInternal, err.Error())
		return
	}
	ok(c, b.DhcpHosts)
}

func (s *Server) handleCreateDhcpHost(c *gin.Context) {
	var req model.DhcpHost
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	req.ID = ""
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		bundle.DhcpHosts = append(bundle.DhcpHosts, req)
		return nil
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.DhcpHosts)
}

func (s *Server) handleUpdateDhcpHost(c *gin.Context) {
	id := c.Param("id")
	var req model.DhcpHost
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		for i := range bundle.DhcpHosts {
			if bundle.DhcpHosts[i].ID == id {
				req.ID = id
				bundle.DhcpHosts[i] = req
				return nil
			}
		}
		return confparser.ErrNotFound
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.DhcpHosts)
}

func (s *Server) handleDeleteDhcpHost(c *gin.Context) {
	id := c.Param("id")
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		for i := range bundle.DhcpHosts {
			if bundle.DhcpHosts[i].ID == id {
				bundle.DhcpHosts = append(bundle.DhcpHosts[:i], bundle.DhcpHosts[i+1:]...)
				return nil
			}
		}
		return confparser.ErrNotFound
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.DhcpHosts)
}

func (s *Server) handleListDhcpOptions(c *gin.Context) {
	b, err := s.confMgr.ReadBundle()
	if err != nil {
		fail(c, http.StatusInternalServerError, CodeInternal, err.Error())
		return
	}
	ok(c, b.DhcpOptions)
}

func (s *Server) handleCreateDhcpOption(c *gin.Context) {
	var req model.DhcpOption
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	req.ID = ""
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		bundle.DhcpOptions = append(bundle.DhcpOptions, req)
		return nil
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.DhcpOptions)
}

func (s *Server) handleUpdateDhcpOption(c *gin.Context) {
	id := c.Param("id")
	var req model.DhcpOption
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		for i := range bundle.DhcpOptions {
			if bundle.DhcpOptions[i].ID == id {
				req.ID = id
				bundle.DhcpOptions[i] = req
				return nil
			}
		}
		return confparser.ErrNotFound
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.DhcpOptions)
}

func (s *Server) handleDeleteDhcpOption(c *gin.Context) {
	id := c.Param("id")
	b, out, err := s.confMgr.MutateBundle(func(bundle *model.ManagedConfigBundle) error {
		for i := range bundle.DhcpOptions {
			if bundle.DhcpOptions[i].ID == id {
				bundle.DhcpOptions = append(bundle.DhcpOptions[:i], bundle.DhcpOptions[i+1:]...)
				return nil
			}
		}
		return confparser.ErrNotFound
	})
	if err != nil {
		handleConfError(c, err, out)
		return
	}
	s.svc.MarkConfigWritten()
	ok(c, b.DhcpOptions)
}

func (s *Server) handleListLeases(c *gin.Context) {
	b, err := s.confMgr.ReadBundle()
	leasePath := ""
	var staticHosts []model.DhcpHost
	if err == nil {
		leasePath = b.DhcpSettings.LeaseFile
		staticHosts = b.DhcpHosts
	}
	list, err := s.leases.ListLeases(leasePath, staticHosts)
	if err != nil {
		fail(c, http.StatusInternalServerError, CodeInternal, err.Error())
		return
	}
	ok(c, list)
}
