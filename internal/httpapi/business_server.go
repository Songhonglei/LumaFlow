package httpapi

import (
	"context"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"

	"agentflow/internal/engine"
	"agentflow/internal/knowledge"
	"agentflow/internal/repo"
	webassets "agentflow/web"
	"github.com/gin-gonic/gin"
)

// NewBusinessServer starts the workbench without booting the development
// platform, its issue tracker, SOP scheduler, chat jobs or MR synchronizer.
func NewBusinessServer(ctx context.Context, s *repo.Store, e *engine.Engine, basicUser, basicPass string, opts BackgroundOptions) (*gin.Engine, *Background) {
	bg := &Background{recoveryGate: opts.RecoveryGate, sopDetectionContext: ctx}
	return newBusinessRouter(s, e, basicUser, basicPass, strings.TrimRight(os.Getenv("AGENTFLOW_PUBLIC_URL"), "/"), bg), bg
}

func newBusinessRouter(s *repo.Store, e *engine.Engine, basicUser, basicPass, publicURL string, bg *Background) *gin.Engine {
	d := newServerDeps(s, e, nil)
	d.businessMode = true
	controls := configureRunnerTransport(d, bg)
	api := &Server{
		know:            &knowledgeHandlers{deps: d, svc: knowledge.NewService(d.repo, randomID), activity: &knowledgeActivityLog{}},
		deps:            d,
		auth:            &authHandlers{deps: d},
		github:          newGitHubHandlers(d),
		tokens:          &tokenHandlers{deps: d},
		platformSetting: &platformSettingsHandlers{deps: d, envPublicURL: func() string { return publicURL }},
		projects:        &projectsHandlers{deps: d},
		catalog:         &catalogHandlers{deps: d},
		mcp:             &mcpHandlers{deps: d},
		market:          &marketHandlers{deps: d},
		runners:         &runnersHandlers{deps: d, runnerWaiters: newRunnerWaiterRegistry(), runnerControls: controls, runnerBindCodes: map[string]runnerBindCode{}},
	}
	configureRunnerDispatch(api, bg)
	g := gin.New()
	g.HandleMethodNotAllowed = true
	g.RedirectTrailingSlash = false
	registerCommonMiddleware(g, api, basicUser, basicPass)
	business := registerBusinessWorkflow(g, d, api.platformSetting)
	workbench, _ := fs.Sub(webassets.Files, "workbench")
	redirectToWork := func(c *gin.Context) {
		target := url.URL{Path: "/work/", RawQuery: c.Request.URL.RawQuery}
		c.Redirect(http.StatusTemporaryRedirect, target.String())
	}
	g.GET("/work", redirectToWork)
	g.GET("/", redirectToWork)
	g.StaticFS("/work", http.FS(workbench))
	files := studioFileServer(webassets.Files)
	g.GET("/studio", func(c *gin.Context) {
		if !d.isPlatformAdmin(c.Request) {
			c.Status(http.StatusForbidden)
			return
		}
		c.Request.URL.Path = "/"
		files.ServeHTTP(c.Writer, c.Request)
	})
	if bg != nil && bg.sopDetectionContext != nil {
		go business.recoverBusinessWork(bg.sopDetectionContext, bg.gate())
		go business.outboundHandlers.recoverBusinessDeliveries(bg.sopDetectionContext, bg.gate())
		go business.monitorHandlers.recover(bg.sopDetectionContext, bg.gate())
	}
	registerAccountRoutes(g, api)
	registerPublicURLRoutes(g, api)
	registerResourceRoutes(g, api)
	g.GET("/api/projects", api.projects.projects)
	registerRunnerRoutes(g, api)
	registerCheckpointRoutes(g, api)
	d.api = g
	// No development API fallback or wildcard dispatch into the full server.
	g.NoRoute(func(c *gin.Context) {
		name := path.Clean(c.Request.URL.Path)
		if strings.HasPrefix(name, "/api/") || strings.HasPrefix(name, "/internal/") ||
			strings.HasPrefix(name, "/vscode.") || name == "/vscode-web" || strings.HasPrefix(name, "/vscode-web/") ||
			name == "/extensions" || strings.HasPrefix(name, "/extensions/") {
			c.Status(http.StatusNotFound)
			return
		}
		c.Status(http.StatusOK)
		files.ServeHTTP(c.Writer, c.Request)
	})
	return g
}
