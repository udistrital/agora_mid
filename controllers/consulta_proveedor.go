package controllers

import (
	"context"
	"errors"
	"net/http"

	"github.com/beego/beego/v2/core/logs"
	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/agora_mid/models"
	"github.com/udistrital/agora_mid/services"
	"github.com/udistrital/agora_mid/utils"
)

type ConsultaProveedorReader interface {
	Consultar(ctx context.Context, req models.ConsultaProveedorRequest) (services.ConsultaProveedorResult, error)
}

var consultaProveedorReader ConsultaProveedorReader

func ConfigurarConsultaProveedorService(reader ConsultaProveedorReader) {
	consultaProveedorReader = reader
}

type ConsultaProveedorController struct {
	beego.Controller
}

// Post devuelve el árbol agregado del proveedor. Es POST porque el cuerpo
// incluye el criterio de búsqueda y la lista opcional de Fields.
func (c *ConsultaProveedorController) Post() {
	var entrada models.ConsultaProveedorRequest
	if !decodificarCuerpo(&c.Controller, &entrada) {
		return
	}
	if consultaProveedorReader == nil {
		utils.AbortWithError(&c.Controller, http.StatusInternalServerError,
			"El servicio de consulta de proveedores no está configurado", nil)
		return
	}
	ctx := c.Ctx.Request.Context()
	if authorization := c.Ctx.Request.Header.Get("Authorization"); authorization != "" {
		ctx = context.WithValue(ctx, "Authorization", authorization)
	}
	resultado, err := consultaProveedorReader.Consultar(ctx, entrada)
	if err != nil {
		responderErrorConsultaProveedor(&c.Controller, err)
		return
	}
	utils.WriteSuccessWithWarnings(&c.Controller, http.StatusOK,
		"Consulta de proveedor exitosa", resultado.Data, resultado.Avisos)
}

func responderErrorConsultaProveedor(c *beego.Controller, err error) {
	var consultaErr *services.ConsultaProveedorError
	if !errors.As(err, &consultaErr) {
		utils.AbortWithError(c, http.StatusInternalServerError,
			"Error interno al consultar el proveedor", err)
		return
	}
	switch consultaErr.StatusCode {
	case http.StatusBadRequest, http.StatusNotFound, http.StatusConflict,
		http.StatusInternalServerError, http.StatusBadGateway:
		utils.AbortWithError(c, consultaErr.StatusCode, consultaErr.Message, consultaErr.Cause)
	case http.StatusGatewayTimeout:
		logs.Error("status=%d mensaje=%s causa=%v",
			consultaErr.StatusCode, consultaErr.Message, consultaErr.Cause)
		utils.WriteError(c, consultaErr.StatusCode, consultaErr.Message, nil)
	default:
		utils.AbortWithError(c, http.StatusInternalServerError,
			"Error interno al consultar el proveedor", err)
	}
}
