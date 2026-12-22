package controllers_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/udistrital/agora_mid/controllers"
	"github.com/udistrital/agora_mid/helper"
	"github.com/udistrital/agora_mid/models"
	"github.com/udistrital/agora_mid/responses"
	"github.com/udistrital/agora_mid/services"
)

type escritorCuentaFake struct {
	resultado services.CuentaBancariaResult
	err       error
	llamado   bool
	terceroID int64
	verbo     string
	entrada   models.RegistroCuentaBancaria
}

func (f *escritorCuentaFake) Registrar(
	_ context.Context,
	terceroID int64,
	entrada models.RegistroCuentaBancaria,
	verbo string,
) (services.CuentaBancariaResult, error) {
	f.llamado = true
	f.terceroID = terceroID
	f.verbo = verbo
	f.entrada = entrada
	return f.resultado, f.err
}

func resultadoCuentaFake(creado bool) services.CuentaBancariaResult {
	data := models.CuentaBancariaData{
		TerceroId:      101,
		ProveedorId:    77,
		ContactoPagoId: 12,
		CuentaBancaria: []models.CuentaBancariaRegistrada{{
			Id:                     5,
			EntidadBancariaId:      7,
			CodigoEntidadBancaria:  "AGRARIO",
			TipoCuentaId:           1,
			CodigoTipoCuenta:       "AHORROS",
			NumeroCuenta:           "123456789",
			MontoCapitalAutorizado: 1000000,
			ContactoId:             12,
		}},
		Resultado: models.Resultado{
			Creados:      []models.EntidadId{},
			Actualizados: []models.EntidadId{},
			Reutilizados: []models.EntidadId{},
		},
	}
	if creado {
		data.Resultado.Creados = []models.EntidadId{{Entidad: "CuentaBancaria", Id: 5}}
	} else {
		data.Resultado.Reutilizados = []models.EntidadId{{Entidad: "CuentaBancaria", Id: 5}}
	}
	return services.CuentaBancariaResult{
		Data:   data,
		Avisos: []responses.RelationError{},
	}
}

const cuerpoCuentaBancaria = `{
  "TerceroId": 101,
  "CuentaBancaria": [{
    "CodigoEntidadBancaria": "AGRARIO",
    "CodigoTipoCuenta": "AHORROS",
    "NumeroCuenta": "123456789",
    "MontoCapitalAutorizado": 1000000
  }],
  "ContactoPago": {
    "CodigoTipoCanalContacto": "EMAIL",
    "ValorEspecifico": "pagos@example.co"
  }
}`

func TestPostCuentaBancariaCrea(t *testing.T) {
	fake := &escritorCuentaFake{resultado: resultadoCuentaFake(true)}
	controllers.ConfigurarCuentaBancariaWriter(fake)

	codigo, resp := peticion(t, http.MethodPost,
		"/v1/proveedores/cuenta-bancaria", cuerpoCuentaBancaria)
	if codigo != http.StatusCreated {
		t.Fatalf("status = %d, se esperaba 201; respuesta=%v", codigo, resp)
	}
	if resp["Status"] != "201" || resp["Success"] != true {
		t.Fatalf("envelope inesperado: %v", resp)
	}
	if !fake.llamado || fake.terceroID != 101 || fake.verbo != helper.WriteVerbCreate {
		t.Fatalf("llamada inesperada: %+v", fake)
	}
}

func TestPostCuentaBancariaReutiliza(t *testing.T) {
	fake := &escritorCuentaFake{resultado: resultadoCuentaFake(false)}
	controllers.ConfigurarCuentaBancariaWriter(fake)

	codigo, resp := peticion(t, http.MethodPost,
		"/v1/proveedores/cuenta-bancaria", cuerpoCuentaBancaria)
	if codigo != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200; respuesta=%v", codigo, resp)
	}
	if resp["Status"] != "200" || resp["Success"] != true {
		t.Fatalf("envelope inesperado: %v", resp)
	}
	if !fake.llamado || fake.verbo != helper.WriteVerbCreate {
		t.Fatalf("llamada inesperada: %+v", fake)
	}
}

func TestPostCuentaBancariaSinTerceroDevuelve400(t *testing.T) {
	fake := &escritorCuentaFake{resultado: resultadoCuentaFake(true)}
	controllers.ConfigurarCuentaBancariaWriter(fake)

	codigo, _ := peticion(t, http.MethodPost,
		"/v1/proveedores/cuenta-bancaria", `{"CuentaBancaria":[]}`)
	if codigo != http.StatusBadRequest {
		t.Fatalf("status = %d, se esperaba 400", codigo)
	}
	if fake.llamado {
		t.Fatalf("no se debía llamar al servicio")
	}
}

func TestPutCuentaBancaria(t *testing.T) {
	fake := &escritorCuentaFake{resultado: resultadoCuentaFake(false)}
	controllers.ConfigurarCuentaBancariaWriter(fake)

	codigo, resp := peticion(t, http.MethodPut,
		"/v1/proveedores/cuenta-bancaria/101", cuerpoCuentaBancaria)
	if codigo != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200; respuesta=%v", codigo, resp)
	}
	if !fake.llamado || fake.terceroID != 101 || fake.verbo != helper.WriteVerbUpdate {
		t.Fatalf("llamada inesperada: %+v", fake)
	}
}

func TestPutCuentaBancariaTerceroDiscordanteDevuelve400(t *testing.T) {
	fake := &escritorCuentaFake{resultado: resultadoCuentaFake(false)}
	controllers.ConfigurarCuentaBancariaWriter(fake)

	cuerpo := `{"TerceroId":202,"CuentaBancaria":[]}`
	codigo, _ := peticion(t, http.MethodPut,
		"/v1/proveedores/cuenta-bancaria/101", cuerpo)
	if codigo != http.StatusBadRequest {
		t.Fatalf("status = %d, se esperaba 400", codigo)
	}
	if fake.llamado {
		t.Fatalf("no se debía llamar al servicio")
	}
}

func TestCuentaBancariaParcialDevuelve206(t *testing.T) {
	resultado := resultadoCuentaFake(true)
	resultado.Data.Resultado.Creados = []models.EntidadId{{Entidad: "Contacto", Id: 12}}
	resultado.Avisos = []responses.RelationError{{
		Path: "CuentaBancaria[0].NombreTitular", Service: "gestion_proveedores_crud",
		Message: "Se capturó pero no se persiste", Kind: "not_persisted",
	}}
	fake := &escritorCuentaFake{
		resultado: resultado,
		err: &services.CuentaBancariaError{
			StatusCode: http.StatusBadGateway,
			Message:    "fallo simulado",
			Partial:    true,
			Path:       "CuentaBancaria[0]",
		},
	}
	controllers.ConfigurarCuentaBancariaWriter(fake)

	codigo, resp := peticion(t, http.MethodPost,
		"/v1/proveedores/cuenta-bancaria", cuerpoCuentaBancaria)
	if codigo != http.StatusPartialContent {
		t.Fatalf("status = %d, se esperaba 206; respuesta=%v", codigo, resp)
	}
	if resp["Status"] != "206" || resp["Success"] != false {
		t.Fatalf("envelope inesperado: %v", resp)
	}
	meta, ok := resp["MetaData"].(map[string]any)
	if !ok {
		t.Fatalf("MetaData ausente: %v", resp)
	}
	errores, ok := meta["Errors"].([]any)
	if !ok || len(errores) != 2 {
		t.Fatalf("Errors = %v, se esperaban el aviso y el fallo", meta["Errors"])
	}
}

func TestCuentaBancariaAvisosNoPersistidos(t *testing.T) {
	resultado := resultadoCuentaFake(false)
	resultado.Avisos = []responses.RelationError{
		{Path: "CuentaBancaria[0].NombreTitular", Kind: "not_persisted"},
		{Path: "CuentaBancaria[0].CiudadAperturaId", Kind: "not_persisted"},
		{Path: "CuentaBancaria[0].EsPrincipal", Kind: "not_persisted"},
	}
	fake := &escritorCuentaFake{resultado: resultado}
	controllers.ConfigurarCuentaBancariaWriter(fake)

	codigo, resp := peticion(t, http.MethodPost,
		"/v1/proveedores/cuenta-bancaria", cuerpoCuentaBancaria)
	if codigo != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200; respuesta=%v", codigo, resp)
	}
	meta, ok := resp["MetaData"].(map[string]any)
	if !ok {
		t.Fatalf("MetaData ausente: %v", resp)
	}
	errores, ok := meta["Errors"].([]any)
	if !ok || len(errores) != 3 {
		t.Fatalf("Errors = %v, se esperaban 3 avisos", meta["Errors"])
	}
}
