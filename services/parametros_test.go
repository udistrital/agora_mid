package services

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/udistrital/agora_mid/clients"
)

func TestParametroPorIDDevuelveCodigoYEstado(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/parametro/7401":
			fmt.Fprint(w, `{"Id":7401,"CodigoAbreviacion":"AGRARIO","Activo":true,"TipoParametroId":{"Id":194,"CodigoAbreviacion":"EB"}}`)
		case "/v1/parametro/7402":
			fmt.Fprint(w, `{"Id":7402,"CodigoAbreviacion":"INACTIVO","Activo":false,"TipoParametroId":{"Id":194,"CodigoAbreviacion":"EB"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	servicio := NewParametrosService(clients.HTTPClient{}, srv.URL)

	codigo, existe, err := servicio.ParametroPorID(context.Background(), 7401)
	if err != nil {
		t.Fatalf("ParametroPorID: %v", err)
	}
	if codigo != "AGRARIO" || !existe {
		t.Errorf("codigo=%q existe=%v, se esperaba AGRARIO/true", codigo, existe)
	}

	codigo, existe, err = servicio.ParametroPorID(context.Background(), 7402)
	if err != nil {
		t.Fatalf("ParametroPorID inactivo: %v", err)
	}
	if codigo != "INACTIVO" || existe {
		t.Errorf("codigo=%q existe=%v, se esperaba INACTIVO/false", codigo, existe)
	}

	codigo, existe, err = servicio.ParametroPorID(context.Background(), 9999)
	if err != nil {
		t.Fatalf("ParametroPorID 404: %v", err)
	}
	if codigo != "" || existe {
		t.Errorf("codigo=%q existe=%v, se esperaba vacío/false", codigo, existe)
	}
}
