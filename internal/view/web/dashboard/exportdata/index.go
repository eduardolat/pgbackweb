package exportdata

import (
	"net/http"

	"github.com/eduardolat/pgbackweb/internal/util/echoutil"
	"github.com/eduardolat/pgbackweb/internal/util/pathutil"
	"github.com/eduardolat/pgbackweb/internal/view/reqctx"
	"github.com/eduardolat/pgbackweb/internal/view/web/component"
	"github.com/eduardolat/pgbackweb/internal/view/web/layout"
	"github.com/labstack/echo/v4"
	nodx "github.com/nodxdev/nodxgo"
	lucide "github.com/nodxdev/nodxgo-lucide"
)

func (h *handlers) indexPageHandler(c echo.Context) error {
	reqCtx := reqctx.GetCtx(c)
	return echoutil.RenderNodx(c, http.StatusOK, indexPage(reqCtx))
}

func indexPage(reqCtx reqctx.Ctx) nodx.Node {
	content := []nodx.Node{
		component.H1Text("Export data"),

		nodx.Div(
			nodx.Role("alert"),
			nodx.Class("alert alert-warning mt-4"),
			lucide.TriangleAlert(),
			nodx.Div(
				component.BText("All data is exported decrypted."),
				component.PText(`
					This includes database connection strings and destination
					access keys in plain text. Treat the exported file as a
					credential file: store it securely, share it with no one,
					and delete it after importing it into UFO Backup.
				`),
			),
		),

		component.CardBox(component.CardBoxParams{
			Class: "mt-4",
			Children: []nodx.Node{
				component.PText(`
					Download a JSON file with your databases, destinations,
					backup tasks and webhooks, ready to import into UFO Backup.
				`),
				nodx.Div(
					nodx.Class("mt-4"),
					nodx.A(
						nodx.Href(pathutil.BuildPath("/dashboard/export-data/download")),
						nodx.Class("btn btn-primary"),
						lucide.Download(),
						component.SpanText("Download export"),
					),
				),
			},
		}),
	}

	return layout.Dashboard(reqCtx, layout.DashboardParams{
		Title: "Export data",
		Body:  content,
	})
}
