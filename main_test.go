package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
	"github.com/udistrital/utils_oas/v2/auditoria"
)

var middlewareProbeExecuted bool

type middlewareProbeController struct {
	beego.Controller
}

func (c *middlewareProbeController) Get() {
	middlewareProbeExecuted = true
	c.Ctx.Output.Body([]byte("controller reached"))
}

func TestAuthMiddlewareRejectsMissingAuthorization(t *testing.T) {
	previousRunMode := beego.BConfig.RunMode
	beego.BConfig.RunMode = beego.PROD
	defer func() {
		beego.BConfig.RunMode = previousRunMode
	}()

	middlewareProbeExecuted = false

	auditoria.InitWithAuthEnforcer()

	const route = "/v1/__test_auth_enforcer"
	beego.Router(route, &middlewareProbeController{}, "get:Get")
	defer beego.UnregisterFixedRoute(route, "GET")

	req := httptest.NewRequest(http.MethodGet, route, nil)
	rec := httptest.NewRecorder()

	beego.BeeApp.Handlers.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf(
			"se esperaba HTTP %d sin Authorization; se recibió HTTP %d. Respuesta: %s",
			http.StatusUnauthorized,
			rec.Code,
			rec.Body.String(),
		)
	}

	if middlewareProbeExecuted {
		t.Fatal("el controlador se ejecutó pese a no existir Authorization")
	}
}
