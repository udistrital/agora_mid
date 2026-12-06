package controllers_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/udistrital/agora_mid/controllers"
	"github.com/udistrital/agora_mid/models"
	"github.com/udistrital/agora_mid/responses"
	"github.com/udistrital/agora_mid/services"
)

type lectorConsultaFake struct {
	resultado services.ConsultaProveedorResult
	err       error
	llamado   bool
	request   models.ConsultaProveedorRequest
}

func (f *lectorConsultaFake) Consultar(
	_ context.Context,
	req models.ConsultaProveedorRequest,
) (services.ConsultaProveedorResult, error) {
	f.llamado = true
	f.request = req
	return f.resultado, f.err
}

func TestPostConsultaProveedor(t *testing.T) {
	fake := &lectorConsultaFake{resultado: services.ConsultaProveedorResult{
		Data: map[string]any{
			"TerceroId":     int64(320521),
			"TipoProveedor": "NATURAL",
			"Avance": models.AvanceProveedor{
				Dominio1: true, Dominio2: true, Dominio3: true, Porcentaje: 100,
			},
		},
		Avisos: []responses.RelationError{{
			Path: "Proveedor", Kind: "ambiguous_match",
		}},
	}}
	controllers.ConfigurarConsultaProveedorService(fake)

	codigo, resp := peticion(t, http.MethodPost,
		"/v1/proveedores/consulta", `{"TerceroId":320521}`)
	if codigo != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200; respuesta=%v", codigo, resp)
	}
	if resp["Status"] != "200" || resp["Success"] != true {
		t.Fatalf("envelope inesperado: %v", resp)
	}
	if !fake.llamado || fake.request.TerceroId != 320521 {
		t.Fatalf("llamada inesperada: %+v", fake)
	}
	meta, ok := resp["MetaData"].(map[string]any)
	if !ok {
		t.Fatalf("MetaData ausente: %v", resp)
	}
	if _, ok := meta["Errors"].([]any); !ok {
		t.Fatalf("Errors ausente: %v", meta)
	}
}

func TestPostConsultaProveedorError(t *testing.T) {
	fake := &lectorConsultaFake{err: &services.ConsultaProveedorError{
		StatusCode: http.StatusNotFound,
		Message:    "No existe el proveedor",
	}}
	controllers.ConfigurarConsultaProveedorService(fake)

	codigo, resp := peticion(t, http.MethodPost,
		"/v1/proveedores/consulta", `{"TerceroId":999999}`)
	if codigo != http.StatusNotFound {
		t.Fatalf("status = %d, se esperaba 404; respuesta=%v", codigo, resp)
	}
	if resp["Status"] != "404" || resp["Success"] != false {
		t.Fatalf("envelope inesperado: %v", resp)
	}
}

func TestPostConsultaProveedorBodyInvalido(t *testing.T) {
	fake := &lectorConsultaFake{}
	controllers.ConfigurarConsultaProveedorService(fake)

	codigo, _ := peticion(t, http.MethodPost,
		"/v1/proveedores/consulta", `{"CampoDesconocido":1}`)
	if codigo != http.StatusBadRequest {
		t.Fatalf("status = %d, se esperaba 400", codigo)
	}
	if fake.llamado {
		t.Fatalf("no se debía llamar al servicio")
	}
}
