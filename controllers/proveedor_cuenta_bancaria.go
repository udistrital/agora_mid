package controllers

import (
	"context"
	"errors"
	"net/http"

	"github.com/beego/beego/v2/core/logs"
	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/agora_mid/helper"
	"github.com/udistrital/agora_mid/models"
	"github.com/udistrital/agora_mid/responses"
	"github.com/udistrital/agora_mid/services"
	"github.com/udistrital/agora_mid/utils"
)

type CuentaBancariaWriter interface {
	Registrar(
		ctx context.Context,
		terceroID int64,
		entrada models.RegistroCuentaBancaria,
		verbo string,
	) (services.CuentaBancariaResult, error)
}

var cuentaBancariaWriter CuentaBancariaWriter

func ConfigurarCuentaBancariaWriter(writer CuentaBancariaWriter) {
	cuentaBancariaWriter = writer
}

type ProveedorCuentaBancariaController struct {
	beego.Controller
}

// Post registra o continúa la cuenta bancaria. El TerceroId viaja en el body.
func (c *ProveedorCuentaBancariaController) Post() {
	var entrada models.RegistroCuentaBancaria
	if !decodificarCuerpo(&c.Controller, &entrada) {
		return
	}
	if entrada.TerceroId <= 0 {
		utils.AbortWithError(&c.Controller, http.StatusBadRequest,
			"TerceroId debe ser un entero positivo", nil)
		return
	}
	c.registrar(entrada.TerceroId, entrada, helper.WriteVerbCreate)
}

// Put actualiza la cuenta bancaria. El TerceroId va al final de la ruta.
func (c *ProveedorCuentaBancariaController) Put() {
	terceroID, ok := leerTerceroID(&c.Controller)
	if !ok {
		return
	}
	var entrada models.RegistroCuentaBancaria
	if !decodificarCuerpo(&c.Controller, &entrada) {
		return
	}
	if entrada.TerceroId > 0 && entrada.TerceroId != terceroID {
		utils.AbortWithError(&c.Controller, http.StatusBadRequest,
			"El TerceroId del cuerpo no coincide con el de la ruta", nil)
		return
	}
	entrada.TerceroId = terceroID
	c.registrar(terceroID, entrada, helper.WriteVerbUpdate)
}

func (c *ProveedorCuentaBancariaController) registrar(
	terceroID int64,
	entrada models.RegistroCuentaBancaria,
	verbo string,
) {
	if cuentaBancariaWriter == nil {
		utils.AbortWithError(&c.Controller, http.StatusInternalServerError,
			"El servicio de cuentas bancarias no está configurado", nil)
		return
	}

	resultado, err := cuentaBancariaWriter.Registrar(
		c.Ctx.Request.Context(), terceroID, entrada, verbo,
	)
	if err != nil {
		responderErrorCuentaBancaria(&c.Controller, resultado, err)
		return
	}
	escribirExitoCuentaBancaria(&c.Controller, resultado)
}

func escribirExitoCuentaBancaria(
	c *beego.Controller,
	resultado services.CuentaBancariaResult,
) {
	if len(resultado.Data.Resultado.Creados) > 0 {
		utils.WriteSuccessWithWarnings(c, http.StatusCreated,
			"Cuenta bancaria y contacto de pago registrados", resultado.Data, resultado.Avisos)
		return
	}
	utils.WriteSuccessWithWarnings(c, http.StatusOK,
		"Cuenta bancaria y contacto de pago actualizados o reutilizados",
		resultado.Data, resultado.Avisos)
}

func responderErrorCuentaBancaria(
	c *beego.Controller,
	resultado services.CuentaBancariaResult,
	err error,
) {
	var cuentaErr *services.CuentaBancariaError
	if !errors.As(err, &cuentaErr) {
		utils.AbortWithError(c, http.StatusInternalServerError,
			"Error interno al registrar la cuenta bancaria", err)
		return
	}
	if cuentaErr.Partial {
		logs.Error("status=206 mensaje=%s causa=%v", cuentaErr.Message, err)
		path := cuentaErr.Path
		if path == "" {
			path = "CuentaBancaria"
		}
		avisos := append([]responses.RelationError{}, resultado.Avisos...)
		avisos = append(avisos, responses.RelationError{
			Path:    path,
			Service: "gestion_proveedores",
			Message: cuentaErr.Message,
			Kind:    "dependency_failure",
		})
		utils.WritePartial(c, "Registro parcial", resultado.Data, avisos)
		return
	}

	switch cuentaErr.StatusCode {
	case http.StatusBadRequest, http.StatusNotFound, http.StatusConflict,
		http.StatusInternalServerError, http.StatusBadGateway:
		utils.AbortWithError(c, cuentaErr.StatusCode, cuentaErr.Message, cuentaErr.Cause)
	case http.StatusGatewayTimeout:
		logs.Error("status=%d mensaje=%s causa=%v",
			cuentaErr.StatusCode, cuentaErr.Message, cuentaErr.Cause)
		utils.WriteError(c, cuentaErr.StatusCode, cuentaErr.Message, nil)
	default:
		utils.AbortWithError(c, http.StatusInternalServerError,
			"Error interno al registrar la cuenta bancaria", err)
	}
}
