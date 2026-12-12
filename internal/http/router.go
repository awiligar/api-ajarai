package http

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"runtime/debug"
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
	r.Use(recoverJSON)
	r.Use(timeoutJSON(30 * time.Second))
	r.Use(cors(cfg.FrontendURL, cfg.FrontendDashboardURL))

	health := newHealthHandler(pool)
	r.Get("/healthz", health.ServeHTTP)

	workTypes := newWorkTypeHandler(pool)
	r.Route("/admin/work-types", func(r chi.Router) {
		r.Use(requireAdmin(pool))
		r.Get("/", workTypes.list)
		r.Post("/", workTypes.create)
	})

	tags := newTagHandler(pool)
	r.Route("/admin/tags", func(r chi.Router) {
		r.Use(requireAdmin(pool))
		r.Get("/", tags.listAdmin)
		r.Post("/", tags.create)
	})

	categories := newCategoryHandler(pool)
	r.Route("/admin/categories", func(r chi.Router) {
		r.Use(requireAdmin(pool))
		r.Get("/", categories.list)
		r.Get("/{slug}", categories.getAdmin)
		r.Post("/", categories.create)
		r.Patch("/{slug}", categories.update)
		r.Delete("/{slug}", categories.delete)
	})

	plans := newPlanHandler(pool)
	r.Route("/admin/plans", func(r chi.Router) {
		r.Use(requireAdmin(pool))
		r.Get("/", plans.list)
		r.Post("/", plans.create)
		r.Get("/{planID}", plans.get)
		r.Patch("/{planID}", plans.update)
		r.Delete("/{planID}", plans.delete)
	})

	articles := newArticleHandler(pool)
	r.Route("/admin/articles", func(r chi.Router) {
		r.Use(requireAdmin(pool))
		r.Get("/", articles.listAdmin)
		r.Get("/{kind}/{slug}", articles.getAdmin)
		r.Post("/{kind}", articles.create)
		r.Patch("/{kind}/{slug}", articles.update)
		r.Delete("/{kind}/{slug}", articles.delete)
	})

	aiVibeChecks := newAIVibeCheckHandler(pool, cfg)
	r.Route("/admin/ai-vibe-checks", func(r chi.Router) {
		r.Use(requireAdmin(pool))
		r.Get("/", aiVibeChecks.listAdmin)
		r.Get("/{checkID}", aiVibeChecks.getAdmin)
		r.Post("/", aiVibeChecks.create)
		r.Patch("/{checkID}", aiVibeChecks.update)
		r.Post("/{checkID}/publish", aiVibeChecks.publish)
		r.Delete("/{checkID}", aiVibeChecks.hide)
	})

	auth := newAuthHandler(pool, cfg, sender)
	plus := newPlusHandler(pool, cfg)
	r.Post("/plus/webhook", plus.webhook)
	r.Post("/payments/midtrans/notification", plus.webhook)

	platforms := newPlatformHandler(pool)
	r.Route("/admin/platforms", func(r chi.Router) {
		r.Use(requireAdmin(pool))
		r.Get("/", platforms.listAdmin)
		r.Get("/{slug}", platforms.getAdmin)
		r.Post("/", platforms.create)
		r.Patch("/{slug}", platforms.update)
		r.Delete("/{slug}", platforms.delete)
	})

	jobs := newJobHandler(pool)
	r.Route("/admin/jobs", func(r chi.Router) {
		r.Use(requireAdmin(pool))
		r.Get("/", jobs.listAdmin)
		r.Get("/{slug}", jobs.getAdmin)
		r.Post("/", jobs.create)
		r.Patch("/{slug}", jobs.update)
		r.Delete("/{slug}", jobs.delete)
	})

	social := newSocialHandler(pool)
	r.Route("/v1", func(v1 chi.Router) {
		v1.Get("/work-types", workTypes.list)
		v1.Get("/tags", tags.listPublic)
		v1.Get("/categories", categories.list)

		v1.Route("/ai-vibe-checks", func(r chi.Router) {
			r.Get("/resolve", aiVibeChecks.resolvePublic)
			r.Get("/{checkID}", aiVibeChecks.getPublic)
			r.Post("/{checkID}/votes", aiVibeChecks.vote)
		})

		v1.Route("/articles", func(r chi.Router) {
			r.Get("/", articles.listPublic("blog"))
			r.Get("/{slug}", articles.getPublic("blog"))
		})
		v1.Route("/academy", func(r chi.Router) {
			r.Get("/", articles.listPublic("academy"))
			r.Get("/{slug}", articles.getPublic("academy"))
		})
		v1.Route("/auth", func(r chi.Router) {
			r.Post("/magic-link", auth.requestMagicLink)
			r.Post("/verify", auth.verifyMagicLink)
			r.Get("/me", auth.currentUser)
			r.Post("/logout", auth.logout)
		})

		v1.Get("/plans", plus.listPlans)
		v1.Route("/plus", func(r chi.Router) {
			r.Group(func(r chi.Router) {
				r.Use(requireAuthenticatedUser(pool))
				r.Post("/checkout", plus.checkout)
				r.Get("/membership", plus.membership)
				r.Get("/orders/{orderID}", plus.order)
			})
		})

		v1.Route("/platforms", func(r chi.Router) {
			r.Get("/", platforms.listPublic)
			r.Get("/{slug}", platforms.getPublic)
		})
		v1.Route("/jobs", func(r chi.Router) {
			r.Get("/", jobs.listPublic)
			r.Get("/{slug}", jobs.getPublic)
		})

		v1.Route("/articles/{slug}", func(r chi.Router) {
			r.Get("/reviews", social.listArticleReviews("blog"))
			r.Get("/comments", social.listArticleComments("blog"))
			r.Group(func(r chi.Router) {
				r.Use(requireAuthenticatedUser(pool))
				r.Put("/reviews", social.upsertArticleReview("blog"))
				r.Delete("/reviews", social.deleteArticleReview("blog"))
				r.Post("/comments", social.createArticleComment("blog"))
				r.Patch("/comments/{commentID}", social.updateArticleComment("blog"))
				r.Delete("/comments/{commentID}", social.deleteArticleComment("blog"))
			})
		})
		v1.Route("/academy/{slug}", func(r chi.Router) {
			r.Get("/reviews", social.listArticleReviews("academy"))
			r.Get("/comments", social.listArticleComments("academy"))
			r.Group(func(r chi.Router) {
				r.Use(requireAuthenticatedUser(pool))
				r.Get("/progress", articles.getAcademyProgress)
				r.Put("/progress", articles.saveAcademyProgress)
				r.Put("/reviews", social.upsertArticleReview("academy"))
				r.Delete("/reviews", social.deleteArticleReview("academy"))
				r.Post("/comments", social.createArticleComment("academy"))
				r.Patch("/comments/{commentID}", social.updateArticleComment("academy"))
				r.Delete("/comments/{commentID}", social.deleteArticleComment("academy"))
			})
		})
		v1.Route("/platforms/{slug}/reviews", func(r chi.Router) {
			r.Get("/", social.listPlatformReviews)
			r.Group(func(r chi.Router) {
				r.Use(requireAuthenticatedUser(pool))
				r.Put("/", social.upsertPlatformReview)
				r.Delete("/", social.deletePlatformReview)
			})
		})
	})

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, "service-ready", map[string]string{"name": "api-ajarai"})
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "route-not-found")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, "method-not-allowed")
	})

	return r
}

func cors(frontendURLs ...string) func(http.Handler) http.Handler {
	allowedOrigins := make(map[string]struct{}, len(frontendURLs))
	for _, frontendURL := range frontendURLs {
		parsed, _ := url.Parse(frontendURL)
		allowedOrigins[parsed.Scheme+"://"+parsed.Host] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			w.Header().Add("Vary", "Origin")
			_, allowed := allowedOrigins[origin]
			if origin != "" && allowed {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			}

			if r.Method == http.MethodOptions {
				if !allowed {
					writeError(w, http.StatusForbidden, "origin-forbidden")
					return
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func recoverJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		responseWriter := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			if recovered == http.ErrAbortHandler {
				panic(recovered)
			}

			log.Printf("panic recovered (request_id=%s): %v\n%s", middleware.GetReqID(r.Context()), recovered, debug.Stack())
			if r.Header.Get("Connection") != "Upgrade" && responseWriter.Status() == 0 && responseWriter.BytesWritten() == 0 {
				writeError(responseWriter, http.StatusInternalServerError, "internal-error")
			}
		}()

		next.ServeHTTP(responseWriter, r)
	})
}

func timeoutJSON(timeout time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			defer cancel()

			responseWriter := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(responseWriter, r.WithContext(ctx))
			if ctx.Err() == context.DeadlineExceeded && responseWriter.Status() == 0 && responseWriter.BytesWritten() == 0 {
				writeError(responseWriter, http.StatusGatewayTimeout, "request-timeout")
			}
		})
	}
}
