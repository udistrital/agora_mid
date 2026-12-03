package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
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

func TestCotizacionesPostUnaPeticion(t *testing.T) {
	var peticiones int
	var metodo, contentType string
	var recibido map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peticiones++
		metodo = r.Method
		contentType = r.Header.Get("Content-Type")
		cuerpo, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(cuerpo, &recibido)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"Data":{"Id":7,"Titulo":"obra"},"Success":true}`))
	}))
	defer srv.Close()
	fijarHostCotizaciones(t, srv.URL+"/v1")

	enviado := map[string]any{"Titulo": "obra", "NumeroSolicitud": "N-1"}
	var creado map[string]any
	ok, status, err := PostCotizaciones(context.Background(), "hist_mst_solicitud_cotizacion", enviado, &creado)
	if !ok || status != http.StatusCreated || err != nil {
		t.Fatalf("ok=%v status=%d err=%v, se esperaba true/201/nil", ok, status, err)
	}
	if peticiones != 1 {
		t.Errorf("peticiones = %d, se esperaba 1", peticiones)
	}
	if metodo != http.MethodPost {
		t.Errorf("método = %s, se esperaba POST", metodo)
	}
	if contentType != "application/json" {
		t.Errorf("Content-Type = %q, se esperaba application/json", contentType)
	}
	if len(recibido) != len(enviado) || recibido["Titulo"] != "obra" || recibido["NumeroSolicitud"] != "N-1" {
		t.Errorf("cuerpo recibido = %v, se esperaba %v", recibido, enviado)
	}
	datos, _ := creado["Data"].(map[string]any)
	if datos == nil || datos["Id"].(float64) != 7 {
		t.Errorf("target = %v, se esperaba la respuesta decodificada con Id 7", creado)
	}
}

func TestCotizacionesPostPayloadNoSerializable(t *testing.T) {
	var peticiones int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peticiones++
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	fijarHostCotizaciones(t, srv.URL+"/v1")

	var creado map[string]any
	ok, status, err := PostCotizaciones(context.Background(), "hist_mst_solicitud_cotizacion", make(chan int), &creado)
	if ok || status != http.StatusInternalServerError {
		t.Fatalf("ok=%v status=%d, se esperaba false/500", ok, status)
	}
	if _, publico := err.(*errPublico); !publico {
		t.Fatalf("err = %T, se esperaba *errPublico", err)
	}
	if peticiones != 0 {
		t.Errorf("peticiones = %d, se esperaban 0", peticiones)
	}
}

func TestCotizacionesPutUnaPeticionSinPatch(t *testing.T) {
	var peticiones int
	var metodo string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peticiones++
		metodo = r.Method
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"Data":{"Id":1,"Titulo":"nuevo"},"Success":true}`))
	}))
	defer srv.Close()
	fijarHostCotizaciones(t, srv.URL+"/v1")

	enviado := map[string]any{"Id": 1, "Titulo": "nuevo"}
	var actualizado map[string]any
	ok, status, err := PutCotizaciones(context.Background(), "hist_mst_solicitud_cotizacion/1", enviado, &actualizado)
	if !ok || status != http.StatusOK || err != nil {
		t.Fatalf("ok=%v status=%d err=%v, se esperaba true/200/nil", ok, status, err)
	}
	if peticiones != 1 {
		t.Errorf("peticiones = %d, se esperaba 1", peticiones)
	}
	if metodo != http.MethodPut {
		t.Errorf("método = %s, se esperaba PUT (nunca PATCH)", metodo)
	}
	datos, _ := actualizado["Data"].(map[string]any)
	if datos == nil || datos["Titulo"] != "nuevo" {
		t.Errorf("target = %v, se esperaba la respuesta decodificada", actualizado)
	}
}

func TestCotizacionesAislamientoDelHost(t *testing.T) {
	var golpeTerceros, golpeProveedores, golpeCotizaciones int
	srvT := servidor(t, http.StatusOK, `{"id":1}`, func(*http.Request, []byte) { golpeTerceros++ })
	defer srvT.Close()
	srvP := servidor(t, http.StatusOK, `{"id":2}`, func(*http.Request, []byte) { golpeProveedores++ })
	defer srvP.Close()
	srvC := servidor(t, http.StatusOK, `{"Data":{"Id":3}}`, func(*http.Request, []byte) { golpeCotizaciones++ })
	defer srvC.Close()
	fijarHost(t, srvT.URL)
	fijarHostProveedores(t, srvP.URL)
	fijarHostCotizaciones(t, srvC.URL+"/v1")

	ctx := context.Background()
	var cot map[string]any
	if ok, _, err := GetOneCotizaciones(ctx, "hist_mst_solicitud_cotizacion/3", &cot); !ok || err != nil {
		t.Fatalf("cotizaciones: ok=%v err=%v", ok, err)
	}
	if golpeTerceros != 0 || golpeProveedores != 0 || golpeCotizaciones != 1 {
		t.Errorf("al invocar cotizaciones: terceros=%d proveedores=%d cotizaciones=%d, se esperaba 0/0/1",
			golpeTerceros, golpeProveedores, golpeCotizaciones)
	}

	// A la inversa: las operaciones de terceros y proveedores no deben alcanzar
	// el host de cotizaciones.
	var tt, pp map[string]any
	if _, _, err := GetOne(ctx, "tercero/1", &tt); err != nil {
		t.Fatalf("terceros err: %v", err)
	}
	if _, _, err := GetOneProveedores(ctx, "proveedor/2", &pp); err != nil {
		t.Fatalf("proveedores err: %v", err)
	}
	if golpeCotizaciones != 1 {
		t.Errorf("terceros o proveedores alcanzaron cotizaciones: golpes=%d, se esperaba 1", golpeCotizaciones)
	}
	if golpeTerceros != 1 || golpeProveedores != 1 {
		t.Errorf("terceros=%d proveedores=%d, se esperaba 1 y 1", golpeTerceros, golpeProveedores)
	}
}

func TestCotizacionesTraduccionDeResultados(t *testing.T) {
	ctx := context.Background()

	t.Run("204 sin contenido es éxito", func(t *testing.T) {
		srv := servidor(t, http.StatusNoContent, "", nil)
		defer srv.Close()
		fijarHostCotizaciones(t, srv.URL+"/v1")
		var target map[string]any
		ok, status, err := PutCotizaciones(ctx, "hist_mst_solicitud_cotizacion/1", map[string]any{"Id": 1}, &target)
		if !ok || status != http.StatusNoContent || err != nil {
			t.Fatalf("ok=%v status=%d err=%v, se esperaba true/204/nil", ok, status, err)
		}
	})

	for _, estado := range []int{http.StatusBadRequest, http.StatusNotFound, http.StatusInternalServerError} {
		t.Run(fmt.Sprintf("rechazo HTTP %d no puebla target", estado), func(t *testing.T) {
			srv := servidor(t, estado, `{"Data":{"Id":9},"Success":false}`, nil)
			defer srv.Close()
			fijarHostCotizaciones(t, srv.URL+"/v1")
			var target map[string]any
			ok, status, err := GetOneCotizaciones(ctx, "hist_mst_solicitud_cotizacion/1", &target)
			if ok || status != estado || err == nil {
				t.Fatalf("ok=%v status=%d err=%v, se esperaba false/%d/err", ok, status, err, estado)
			}
			if _, publico := err.(*errPublico); !publico {
				t.Errorf("err = %T, se esperaba *errPublico", err)
			}
			if len(target) != 0 {
				t.Errorf("target poblado con rechazo: %v", target)
			}
		})
	}

	t.Run("cuerpo truncado con éxito HTTP conserva el status remoto", func(t *testing.T) {
		srv := servidor(t, http.StatusOK, `{"Data": `, nil)
		defer srv.Close()
		fijarHostCotizaciones(t, srv.URL+"/v1")
		var target map[string]any
		ok, status, err := GetOneCotizaciones(ctx, "hist_mst_solicitud_cotizacion/1", &target)
		if ok || status != http.StatusOK || err == nil {
			t.Fatalf("ok=%v status=%d err=%v, se esperaba false/200/err", ok, status, err)
		}
		if _, publico := err.(*errPublico); !publico {
			t.Errorf("err = %T, se esperaba *errPublico", err)
		}
	})

	t.Run("servidor cerrado devuelve 500", func(t *testing.T) {
		srv := servidor(t, http.StatusOK, `{}`, nil)
		host := srv.URL
		srv.Close()
		fijarHostCotizaciones(t, host+"/v1")
		var target map[string]any
		ok, status, err := GetOneCotizaciones(ctx, "hist_mst_solicitud_cotizacion/1", &target)
		if ok || status != http.StatusInternalServerError || err == nil {
			t.Fatalf("ok=%v status=%d err=%v, se esperaba false/500/err", ok, status, err)
		}
	})
}

func TestCotizacionesContextoCancelado(t *testing.T) {
	srv := servidor(t, http.StatusOK, `{}`, nil)
	defer srv.Close()
	fijarHostCotizaciones(t, srv.URL+"/v1")

	ctx, cancelar := context.WithCancel(context.Background())
	cancelar()

	var target map[string]any
	ok, status, err := GetAllCotizaciones(ctx, "hist_mst_solicitud_cotizacion", nil, &target)
	if ok || status != http.StatusInternalServerError || err == nil {
		t.Fatalf("ok=%v status=%d err=%v, se esperaba false/500/err", ok, status, err)
	}
}

func TestCotizacionesLogYErrorPublico(t *testing.T) {
	leerLogs := capturarLogs(t)
	srv := servidor(t, http.StatusOK, `{}`, nil)
	host := srv.URL
	addr := srv.Listener.Addr().String()
	srv.Close()
	fijarHostCotizaciones(t, host+"/v1")

	var target map[string]any
	// El filtro lleva un valor sensible que no debe aparecer en el log.
	q := url.Values{"query": {"Titulo__icontains:SECRETO-85"}}
	_, _, err := GetAllCotizaciones(context.Background(), "hist_mst_solicitud_cotizacion", q, &target)
	if err == nil {
		t.Fatal("se esperaba error")
	}
	if strings.Contains(err.Error(), addr) || strings.Contains(err.Error(), "localhost") {
		t.Errorf("el error público expone el host: %q", err.Error())
	}

	entradas := leerLogs()
	if len(entradas) != 1 {
		t.Fatalf("se esperaba una sola entrada de log, got %d", len(entradas))
	}
	e := entradas[0]
	if e.servicio != servicioCotizaciones {
		t.Errorf("servicio = %q, se esperaba %q", e.servicio, servicioCotizaciones)
	}
	if e.host == "" || e.etapa == "" {
		t.Errorf("el log debe incluir etapa y host: %q", e.linea)
	}
	if strings.Contains(e.linea, "SECRETO-85") {
		t.Errorf("el log expone un valor de filtro: %q", e.linea)
	}
}
