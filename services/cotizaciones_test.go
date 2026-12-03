package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
)

// fijarHostCotizaciones apunta CotizacionesCrudHost a la URL dada.
func fijarHostCotizaciones(t *testing.T, host string) {
	t.Helper()
	if err := beego.AppConfig.Set(claveHostCotizaciones, host); err != nil {
		t.Fatalf("no se pudo fijar %s: %v", claveHostCotizaciones, err)
	}
}

func TestCotizacionesGetOneVsGetAll(t *testing.T) {
	var rutas []string
	var metodos []string
	// El recurso individual responde un objeto; el listado responde un arreglo.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rutas = append(rutas, r.URL.Path)
		metodos = append(metodos, r.Method)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if strings.HasSuffix(r.URL.Path, "/hist_mst_solicitud_cotizacion/1") {
			_, _ = w.Write([]byte(`{"Id":1,"Titulo":"obra"}`))
		} else {
			_, _ = w.Write([]byte(`[{"Id":1,"Titulo":"obra"}]`))
		}
	}))
	defer srv.Close()
	fijarHostCotizaciones(t, srv.URL+"/v1")

	var individual map[string]any
	ok, status, err := GetOneCotizaciones(context.Background(), "hist_mst_solicitud_cotizacion/1", &individual)
	if !ok || status != http.StatusOK || err != nil {
		t.Fatalf("GetOne: ok=%v status=%d err=%v", ok, status, err)
	}
	if individual["Id"].(float64) != 1 {
		t.Errorf("GetOne target = %v, se esperaba Id 1", individual)
	}

	var lista []map[string]any
	ok, status, err = GetAllCotizaciones(context.Background(), "hist_mst_solicitud_cotizacion", nil, &lista)
	if !ok || status != http.StatusOK || err != nil {
		t.Fatalf("GetAll: ok=%v status=%d err=%v", ok, status, err)
	}
	if len(lista) != 1 || lista[0]["Titulo"] != "obra" {
		t.Errorf("GetAll target = %v, se esperaba una lista con un elemento", lista)
	}

	if len(rutas) != 2 || rutas[0] != "/v1/hist_mst_solicitud_cotizacion/1" || rutas[1] != "/v1/hist_mst_solicitud_cotizacion" {
		t.Errorf("rutas = %v, se esperaban [/v1/hist_mst_solicitud_cotizacion/1 /v1/hist_mst_solicitud_cotizacion]", rutas)
	}
	for _, m := range metodos {
		if m != http.MethodGet {
			t.Errorf("método = %s, se esperaba GET", m)
		}
	}
}

func TestCotizacionesGetAllFiltros(t *testing.T) {
	var vistoPath, vistoQuery string
	srv := servidor(t, http.StatusOK, `[]`, func(r *http.Request, _ []byte) {
		vistoPath = r.URL.Path
		vistoQuery = r.URL.RawQuery
	})
	defer srv.Close()
	fijarHostCotizaciones(t, srv.URL+"/v1")

	q := url.Values{}
	q.Set("query", "Titulo__icontains:obra & S.A.")
	q.Set("order", "desc")
	q.Set("limit", "10")
	q.Set("offset", "0")
	q.Add("sortby", "Id")
	q.Add("sortby", "Titulo")

	var lista []map[string]any
	ok, _, err := GetAllCotizaciones(context.Background(), "hist_mst_solicitud_cotizacion?activo=true", q, &lista)
	if !ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if vistoPath != "/v1/hist_mst_solicitud_cotizacion" {
		t.Errorf("path = %q, se esperaba /v1/hist_mst_solicitud_cotizacion", vistoPath)
	}

	valores, err := url.ParseQuery(vistoQuery)
	if err != nil {
		t.Fatalf("query %q no analizable: %v", vistoQuery, err)
	}
	if valores.Get("activo") != "true" {
		t.Errorf("se perdió el parámetro previo del endpoint: %q", vistoQuery)
	}
	if valores.Get("query") != "Titulo__icontains:obra & S.A." {
		t.Errorf("query = %q, se esperaba el valor original sin escapar dos veces", valores.Get("query"))
	}
	if valores.Get("order") != "desc" || valores.Get("limit") != "10" || valores.Get("offset") != "0" {
		t.Errorf("orden/paginación incorrectos: %q", vistoQuery)
	}
	if v := valores["sortby"]; len(v) != 2 || v[0] != "Id" || v[1] != "Titulo" {
		t.Errorf("sortby = %v, se esperaban los dos valores repetidos", v)
	}
	if strings.Contains(vistoQuery, "%25") {
		t.Errorf("el query crudo %q está escapado dos veces", vistoQuery)
	}
}

func TestCotizacionesHostVacioNoPeticion(t *testing.T) {
	fijarHostCotizaciones(t, "")

	var target map[string]any
	ok, status, err := GetOneCotizaciones(context.Background(), "hist_mst_solicitud_cotizacion/1", &target)
	if ok || status != http.StatusInternalServerError || err == nil {
		t.Fatalf("ok=%v status=%d err=%v, se esperaba false/500/error", ok, status, err)
	}
}
