// Package server is the HTTP layer, built with the Gin web framework.
package server

import (
	"context"
	"embed"
	"errors"
	"html/template"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"

	"urlshortener/internal/shortener"
	"urlshortener/internal/store"
)

//go:embed templates/*.html
var templatesFS embed.FS

const requestTimeout = 5 * time.Second

type linkView struct {
	Code     string
	URL      string
	ShortURL string
	Clicks   int64
}

type pageData struct {
	Links   []linkView
	Created string
	Error   string
	BaseURL string
	Version string
	// Build/run facts shown in the "deployment panel" so every deploy is visibly different.
	Hostname string
	Started  string
}

type handler struct {
	store    store.Store
	version  string
	hostname string
	started  time.Time
}

// New builds the Gin router. All state lives behind the Store interface.
func New(s store.Store, version string) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), gin.Logger())
	// We sit behind Nginx; we read X-Forwarded-Proto ourselves, so no proxy trust is needed.
	_ = r.SetTrustedProxies(nil)
	r.SetHTMLTemplate(template.Must(template.ParseFS(templatesFS, "templates/*.html")))

	host, _ := os.Hostname() // inside Docker this is the container ID: it changes on every redeploy
	h := &handler{store: s, version: version, hostname: host, started: time.Now().UTC()}
	r.GET("/", h.index)
	r.GET("/api/info", h.info)
	r.POST("/shorten", h.shorten)
	r.GET("/health", h.health)
	r.GET("/api/links", h.apiList)
	r.POST("/api/links", h.apiCreate)
	r.GET("/:code", h.follow)
	return r
}

// baseURL is the public address as seen by the visitor (Nginx forwards Host and the scheme).
func baseURL(c *gin.Context) string {
	scheme := "http"
	if c.GetHeader("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + c.Request.Host
}

func (h *handler) recent(c *gin.Context, ctx context.Context, limit int) ([]linkView, error) {
	links, err := h.store.Recent(ctx, limit)
	if err != nil {
		return nil, err
	}
	base := baseURL(c)
	views := make([]linkView, 0, len(links))
	for _, l := range links {
		views = append(views, linkView{Code: l.Code, URL: l.URL, ShortURL: base + "/" + l.Code, Clicks: l.Clicks})
	}
	return views, nil
}

func (h *handler) render(c *gin.Context, status int, created, message string) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	links, err := h.recent(c, ctx, 10)
	if err != nil {
		c.String(http.StatusInternalServerError, "database error")
		return
	}
	c.Header("Cache-Control", "no-store") // always show the newest page after a change
	c.HTML(status, "index.html", pageData{
		Links: links, Created: created, Error: message, BaseURL: baseURL(c), Version: h.version,
		Hostname: h.hostname, Started: h.started.Format("2006-01-02 15:04:05 UTC"),
	})
}

func (h *handler) createLink(ctx context.Context, target string) (string, error) {
	for attempt := 0; attempt < 5; attempt++ { // retry in the (very unlikely) case of a code collision
		code, err := shortener.NewCode()
		if err != nil {
			return "", err
		}
		err = h.store.Create(ctx, code, target)
		if err == nil {
			return code, nil
		}
		if !errors.Is(err, store.ErrCodeTaken) {
			return "", err
		}
	}
	return "", errors.New("could not generate a unique code")
}

func (h *handler) index(c *gin.Context) {
	h.render(c, http.StatusOK, c.Query("created"), "")
}

func (h *handler) shorten(c *gin.Context) {
	target, err := shortener.ValidateURL(c.PostForm("url"))
	if err != nil {
		h.render(c, http.StatusBadRequest, "", err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	code, err := h.createLink(ctx, target)
	if err != nil {
		c.String(http.StatusInternalServerError, "could not save the link")
		return
	}
	c.Redirect(http.StatusSeeOther, "/?created="+code)
}

func (h *handler) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	if err := h.store.Ping(ctx); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "error", "detail": "database unreachable", "version": h.version})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "version": h.version})
}

// info tells the page (and you) exactly which build is running right now.
func (h *handler) info(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{
		"version":        h.version,
		"hostname":       h.hostname,
		"started_at":     h.started.Format(time.RFC3339),
		"uptime_seconds": int(time.Since(h.started).Seconds()),
	})
}

func (h *handler) apiList(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	links, err := h.recent(c, ctx, 50)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	out := make([]gin.H, 0, len(links))
	for _, l := range links {
		out = append(out, gin.H{"code": l.Code, "url": l.URL, "short_url": l.ShortURL, "clicks": l.Clicks})
	}
	c.JSON(http.StatusOK, out)
}

func (h *handler) apiCreate(c *gin.Context) {
	var req struct {
		URL string `json:"url"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "body must be JSON like {\"url\": \"https://...\"}"})
		return
	}
	target, err := shortener.ValidateURL(req.URL)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	code, err := h.createLink(ctx, target)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not save the link"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"code": code, "short_url": baseURL(c) + "/" + code})
}

func (h *handler) follow(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	target, err := h.store.Visit(ctx, c.Param("code"))
	if errors.Is(err, store.ErrNotFound) {
		h.render(c, http.StatusNotFound, "", "Unknown short code: "+c.Param("code"))
		return
	}
	if err != nil {
		c.String(http.StatusInternalServerError, "database error")
		return
	}
	c.Redirect(http.StatusFound, target)
}
