package http

import (
	"net/http"
	"net/url"
	"time"

	"github.com/awiligar/api-ajarai/internal/config"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewRouter(pool *pgxpool.Pool, cfg config.Config, sender MagicLinkSender) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(cors(cfg.FrontendURL))

	health := newHealthHandler(pool)
	r.Get("/healthz", health.ServeHTTP)

	workTypes := newWorkTypeHandler(pool)
	r.Get("/work-types", workTypes.list)

	articles := newArticleHandler(pool)
	r.Route("/articles", func(r chi.Router) {
		r.Get("/", articles.listPublic("blog"))
		r.Get("/{slug}", articles.getPublic("blog"))
	})
	r.Route("/academy", func(r chi.Router) {
		r.Get("/", articles.listPublic("academy"))
		r.Get("/{slug}", articles.getPublic("academy"))
	})
	r.Route("/admin/articles", func(r chi.Router) {
		r.Use(requireAdmin(pool))
		r.Get("/", articles.listAdmin)
		r.Get("/{kind}/{slug}", articles.getAdmin)
		r.Post("/{kind}", articles.create)
		r.Patch("/{kind}/{slug}", articles.update)
		r.Delete("/{kind}/{slug}", articles.delete)
	})

	auth := newAuthHandler(pool, cfg, sender)
	r.Route("/auth", func(r chi.Router) {
		r.Post("/magic-link", auth.requestMagicLink)
		r.Post("/verify", auth.verifyMagicLink)
		r.Get("/me", auth.currentUser)
		r.Post("/logout", auth.logout)
	})

	platforms := newPlatformHandler(pool)
	r.Route("/platforms", func(r chi.Router) {
		r.Get("/", platforms.listPublic)
		r.Get("/{slug}", platforms.getPublic)
		r.Group(func(r chi.Router) {
			r.Use(requireAdmin(pool))
			r.Post("/", platforms.create)
			r.Patch("/{slug}", platforms.update)
			r.Delete("/{slug}", platforms.delete)
		})
	})
	r.Route("/admin/platforms", func(r chi.Router) {
		r.Use(requireAdmin(pool))
		r.Get("/", platforms.listAdmin)
		r.Get("/{slug}", platforms.getAdmin)
	})

	jobs := newJobHandler(pool)
	r.Route("/jobs", func(r chi.Router) {
		r.Get("/", jobs.listPublic)
		r.Get("/{slug}", jobs.getPublic)
		r.Group(func(r chi.Router) {
			r.Use(requireAdmin(pool))
			r.Post("/", jobs.create)
			r.Patch("/{slug}", jobs.update)
			r.Delete("/{slug}", jobs.delete)
		})
	})
	r.Route("/admin/jobs", func(r chi.Router) {
		r.Use(requireAdmin(pool))
		r.Get("/", jobs.listAdmin)
		r.Get("/{slug}", jobs.getAdmin)
	})

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("Hello World!"))
	})

	return r
}

func cors(frontendURL string) func(http.Handler) http.Handler {
	parsed, _ := url.Parse(frontendURL)
	allowedOrigin := parsed.Scheme + "://" + parsed.Host

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			w.Header().Add("Vary", "Origin")
			if origin != "" && origin == allowedOrigin {
				w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			}

			if r.Method == http.MethodOptions {
				if origin != allowedOrigin {
					http.Error(w, "origin not allowed", http.StatusForbidden)
					return
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
