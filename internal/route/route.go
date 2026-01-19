package route

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi"
	"github.com/go-chi/chi/middleware"
	"github.com/go-chi/cors"
	"github.com/jmoiron/sqlx"
	log "github.com/sirupsen/logrus"

	"github.com/jordanknott/taskcafe/internal/db"
	"github.com/jordanknott/taskcafe/internal/frontend"
	"github.com/jordanknott/taskcafe/internal/graph"
	"github.com/jordanknott/taskcafe/internal/logger"
	"github.com/jordanknott/taskcafe/internal/utils"
)

// FrontendHandler serves an embed React client through chi
type FrontendHandler struct {
	staticPath string
	indexPath  string
	BasePrefix string
}

// IsDir checks if the given file is a directory
func IsDir(f http.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.IsDir()
}

// ServeHTTP attempts to serve a requested file for the embedded React client
func (h FrontendHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Get the path from chi's routing context (properly stripped of mount prefix)
	rctx := chi.RouteContext(r.Context())
	path := rctx.RoutePath
	if path == "" {
		path = r.URL.Path
	}

	// Handle root path
	if path == "" || path == "/" {
		index, err := frontend.Frontend.Open("index.html")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		h.serveIndexWithBasePrefix(w, r, index)
		return
	}

	// Try to open the file from the embedded filesystem
	// Try both with and without leading slash for compatibility
	var f http.File
	var err error

	// First try with the path as-is
	f, err = frontend.Frontend.Open(path)
	if err != nil {
		// Try without leading slash
		openPath := strings.TrimPrefix(path, "/")
		f, err = frontend.Frontend.Open(openPath)
	}

	// If file not found or is a directory, serve index.html (SPA fallback)
	if err != nil || IsDir(f) {
		if f != nil {
			f.Close()
		}
		index, err := frontend.Frontend.Open("index.html")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// Inject base prefix into index.html
		h.serveIndexWithBasePrefix(w, r, index)
		return
	}
	defer f.Close()

	// For CSS files, rewrite URLs to include base prefix
	if h.BasePrefix != "/" && strings.HasSuffix(path, ".css") {
		h.serveCSSWithBasePrefix(w, r, f)
		return
	}

	// Serve the static file with proper content type
	http.ServeContent(w, r, path, time.Now(), f)
}

// serveCSSWithBasePrefix rewrites URLs in CSS files to include the base prefix
func (h FrontendHandler) serveCSSWithBasePrefix(w http.ResponseWriter, r *http.Request, f http.File) {
	content, err := io.ReadAll(f)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	modifiedContent := string(content)
	prefix := strings.TrimSuffix(h.BasePrefix, "/")

	// Rewrite url(/static/...) to url(/prefix/static/...)
	modifiedContent = strings.ReplaceAll(modifiedContent, `url(/static/`, `url(`+prefix+`/static/`)

	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Write([]byte(modifiedContent))
}

// serveIndexWithBasePrefix reads index.html and injects the base prefix script
// and rewrites static asset paths to include the base prefix
func (h FrontendHandler) serveIndexWithBasePrefix(w http.ResponseWriter, r *http.Request, index http.File) {
	content, err := io.ReadAll(index)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	modifiedContent := string(content)

	// If base prefix is not root, rewrite asset paths
	if h.BasePrefix != "/" {
		// Remove trailing slash from base prefix for path replacement
		prefix := strings.TrimSuffix(h.BasePrefix, "/")

		// Rewrite static asset paths (href="/... and src="/...)
		// Handle both double and single quotes
		modifiedContent = strings.ReplaceAll(modifiedContent, `href="/static/`, `href="`+prefix+`/static/`)
		modifiedContent = strings.ReplaceAll(modifiedContent, `src="/static/`, `src="`+prefix+`/static/`)
		modifiedContent = strings.ReplaceAll(modifiedContent, `href='/static/`, `href='`+prefix+`/static/`)
		modifiedContent = strings.ReplaceAll(modifiedContent, `src='/static/`, `src='`+prefix+`/static/`)
		modifiedContent = strings.ReplaceAll(modifiedContent, `href="/favicon.ico"`, `href="`+prefix+`/favicon.ico"`)
		modifiedContent = strings.ReplaceAll(modifiedContent, `href="/manifest.json"`, `href="`+prefix+`/manifest.json"`)
		modifiedContent = strings.ReplaceAll(modifiedContent, `href="/logo`, `href="`+prefix+`/logo`)
	}

	// Inject scripts into <head>:
	// 1. Set webpack public path BEFORE any other scripts load (critical for chunk loading)
	// 2. Set window.TASKCAFE_BASE_PREFIX for the React app
	injectedScripts := fmt.Sprintf(`<script>__webpack_public_path__="%s";window.TASKCAFE_BASE_PREFIX="%s";</script>`, h.BasePrefix, h.BasePrefix)
	modifiedContent = strings.Replace(modifiedContent, "<head>", "<head>"+injectedScripts, 1)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(modifiedContent))
}

// TaskcafeHandler contains all the route handlers
type TaskcafeHandler struct {
	repo           db.Repository
	SecurityConfig utils.SecurityConfig
	BasePrefix     string
}

type Config struct {
	Email      utils.EmailConfig
	Security   utils.SecurityConfig
	BasePrefix string
}

// NormalizeBasePrefix ensures the base prefix starts and ends with a slash
func NormalizeBasePrefix(prefix string) string {
	if prefix == "" {
		return "/"
	}
	// Ensure starts with /
	if prefix[0] != '/' {
		prefix = "/" + prefix
	}
	// Ensure ends with /
	if prefix[len(prefix)-1] != '/' {
		prefix = prefix + "/"
	}
	return prefix
}

// NewRouter creates a new router for chi
func NewRouter(dbConnection *sqlx.DB, cfg Config) (chi.Router, error) {
	formatter := new(log.TextFormatter)
	formatter.TimestampFormat = "02-01-2006 15:04:05"
	formatter.FullTimestamp = true

	routerLogger := log.New()
	routerLogger.SetLevel(log.InfoLevel)
	routerLogger.Formatter = formatter

	basePrefix := NormalizeBasePrefix(cfg.BasePrefix)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(logger.NewStructuredLogger(routerLogger))
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(60 * time.Second))

	r.Use(cors.Handler(cors.Options{
		// AllowedOrigins:   []string{"https://foo.com"}, // Use this to allow specific origin hosts
		AllowedOrigins: []string{"https://*", "http://*"},
		// AllowOriginFunc:  func(r *http.Request, origin string) bool { return true },
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Cookie", "Content-Type", "X-CSRF-Token"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300, // Maximum value not ignored by any of major browsers
	}))

	repository := db.NewRepository(dbConnection)
	taskcafeHandler := TaskcafeHandler{
		repo:           *repository,
		SecurityConfig: cfg.Security,
		BasePrefix:     basePrefix,
	}

	var imgServer = http.FileServer(http.Dir("./uploads/"))

	// Create a sub-router for the base prefix
	subRouter := chi.NewRouter()

	subRouter.Group(func(mux chi.Router) {
		mux.Mount("/auth", authResource{}.Routes(taskcafeHandler))
		mux.Handle("/__graphql", graph.NewPlaygroundHandler(basePrefix+"graphql"))
		// StripPrefix only needs to strip /uploads/ since the base prefix is already handled by chi.Mount
		mux.Mount("/uploads/", http.StripPrefix("/uploads/", imgServer))
		mux.Post("/auth/confirm", taskcafeHandler.ConfirmUser)
		mux.Post("/auth/register", taskcafeHandler.RegisterUser)
		mux.Get("/settings", taskcafeHandler.PublicSettings)
	})
	auth := AuthenticationMiddleware{*repository}
	subRouter.Group(func(mux chi.Router) {
		mux.Use(auth.Middleware)
		mux.Post("/users/me/avatar", taskcafeHandler.ProfileImageUpload)
		mux.Handle("/graphql", graph.NewHandler(*repository, cfg.Email, basePrefix))
	})

	frontendHandler := FrontendHandler{staticPath: "build", indexPath: "index.html", BasePrefix: basePrefix}
	subRouter.Handle("/*", frontendHandler)

	// Mount the sub-router at the base prefix
	if basePrefix == "/" {
		return subRouter, nil
	}
	r.Mount(strings.TrimSuffix(basePrefix, "/"), subRouter)

	return r, nil
}
