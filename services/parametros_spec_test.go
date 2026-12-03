package services

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/udistrital/agora_mid/clients"
)

// servidorParametros simula el CRUD de parámetros. Registra método y ruta de
// cada petición para verificar que solo se emiten lecturas y el número exacto
// de consultas HTTP.
type servidorParametros struct {
	mu         sync.Mutex
	peticiones []string
	metodos    []string
}

func (s *servidorParametros) registrar(r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.peticiones = append(s.peticiones, r.URL.Path)
	s.metodos = append(s.metodos, r.Method)
}

func (s *servidorParametros) total() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.peticiones)
}

func nuevoServidorParametros(t *testing.T, manejar func(w http.ResponseWriter, r *http.Request)) (*httptest.Server, *servidorParametros) {
	t.Helper()
	est := &servidorParametros{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		est.registrar(r)
		w.Header().Set("Content-Type", "application/json")
		manejar(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, est
}

// rutasParametros responde los recursos usados por las pruebas de existencia,
// tipo y caché.
func rutasParametros(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/v1/parametro/1":
		fmt.Fprint(w, `{"Data":{"Id":1,"CodigoAbreviacion":"ACT","Activo":true,"TipoParametroId":{"Id":10,"CodigoAbreviacion":"EB"}}}`)
	case "/v1/parametro/2":
		fmt.Fprint(w, `{"Data":{"Id":2,"CodigoAbreviacion":"INA","Activo":false,"TipoParametroId":{"Id":10,"CodigoAbreviacion":"EB"}}}`)
	case "/v1/parametro/3":
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"Data":null,"Success":false}`)
	case "/v1/parametro/4":
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"Data":null,"Success":false}`)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// Requisito: fuente de la URL base. Sin base no hay petición y hay error.
func TestParametrosBaseVaciaDevuelveError(t *testing.T) {
	srv, est := nuevoServidorParametros(t, rutasParametros)
	_ = srv
	servicio := NewParametrosService(clients.HTTPClient{}, "")
	ok, err := servicio.ParametroExiste(context.Background(), 1)
	if ok || err == nil {
		t.Fatalf("ok=%v err=%v, se esperaba false con error", ok, err)
	}
	if est.total() != 0 {
		t.Errorf("peticiones = %d, se esperaban 0", est.total())
	}
}

// Requisito: existencia y vigencia; identificador no positivo sin petición.
func TestParametrosExistenciaYVigencia(t *testing.T) {
	srv, est := nuevoServidorParametros(t, rutasParametros)
	servicio := NewParametrosService(clients.HTTPClient{}, srv.URL)
	ctx := context.Background()

	casos := []struct {
		id   int64
		want bool
	}{{1, true}, {2, false}, {3, false}}
	for _, c := range casos {
		got, err := servicio.ParametroExiste(ctx, c.id)
		if err != nil || got != c.want {
			t.Errorf("ParametroExiste(%d) = %v, %v; se esperaba %v, nil", c.id, got, err, c.want)
		}
	}

	antes := est.total()
	for _, id := range []int64{0, -5} {
		got, err := servicio.ParametroExiste(ctx, id)
		if err != nil || got {
			t.Errorf("ParametroExiste(%d) = %v, %v; se esperaba false, nil", id, got, err)
		}
	}
	if est.total() != antes {
		t.Errorf("identificadores no positivos emitieron %d peticiones", est.total()-antes)
	}
}

// Requisito: validación de tipo. Con tipo vacío solo valida existencia.
func TestParametrosDeTipo(t *testing.T) {
	srv, _ := nuevoServidorParametros(t, rutasParametros)
	servicio := NewParametrosService(clients.HTTPClient{}, srv.URL)
	ctx := context.Background()

	if ok, err := servicio.ParametroDeTipo(ctx, 1, "EB"); err != nil || !ok {
		t.Errorf("tipo esperado: ok=%v err=%v, se esperaba true", ok, err)
	}
	if ok, err := servicio.ParametroDeTipo(ctx, 1, "TCB"); err != nil || ok {
		t.Errorf("tipo distinto: ok=%v err=%v, se esperaba false", ok, err)
	}
	if ok, err := servicio.ParametroDeTipo(ctx, 1, ""); err != nil || !ok {
		t.Errorf("tipo vacío: ok=%v err=%v, se esperaba existencia", ok, err)
	}
	if ok, err := servicio.ParametroDeTipo(ctx, 2, "EB"); err != nil || ok {
		t.Errorf("inactivo: ok=%v err=%v, se esperaba false", ok, err)
	}
}

// Requisito: resolución por código y tipo con filtro y Activo:true, y
// desambiguación por menor Id con marca de ambiguo.
func TestParametrosResolverPorCodigoDesambigua(t *testing.T) {
	var query string
	srv, _ := nuevoServidorParametros(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/parametro" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		query = r.URL.Query().Get("query")
		fmt.Fprint(w, `{"Data":[
			{"Id":30,"CodigoAbreviacion":"X","Activo":true,"TipoParametroId":{"Id":10,"CodigoAbreviacion":"T"}},
			{"Id":20,"CodigoAbreviacion":"X","Activo":true,"TipoParametroId":{"Id":10,"CodigoAbreviacion":"T"}},
			{"Id":5,"CodigoAbreviacion":"X","Activo":false,"TipoParametroId":{"Id":10,"CodigoAbreviacion":"T"}}
		],"Success":true}`)
	})
	servicio := NewParametrosService(clients.HTTPClient{}, srv.URL)

	id, existe, ambiguo, err := servicio.ResolverParametroPorCodigo(context.Background(), "X", "T")
	if err != nil || !existe || !ambiguo || id != 20 {
		t.Fatalf("id=%d existe=%v ambiguo=%v err=%v; se esperaba 20/true/true/nil", id, existe, ambiguo, err)
	}
	for _, parte := range []string{"CodigoAbreviacion:X", "TipoParametroId.CodigoAbreviacion:T", "Activo:true"} {
		if !strings.Contains(query, parte) {
			t.Errorf("query = %q, falta %q", query, parte)
		}
	}
}

// Requisito: código o tipo vacío es ausencia sin petición; caracteres
// reservados se rechazan sin petición.
func TestParametrosResolverValidacionSinPeticion(t *testing.T) {
	srv, est := nuevoServidorParametros(t, rutasParametros)
	servicio := NewParametrosService(clients.HTTPClient{}, srv.URL)
	ctx := context.Background()

	if _, existe, _, err := servicio.ResolverParametroPorCodigo(ctx, "", "T"); err != nil || existe {
		t.Errorf("código vacío: existe=%v err=%v, se esperaba ausencia", existe, err)
	}
	if _, existe, _, err := servicio.ResolverParametroPorCodigo(ctx, "X", "  "); err != nil || existe {
		t.Errorf("tipo vacío: existe=%v err=%v, se esperaba ausencia", existe, err)
	}
	for _, c := range [][2]string{{"A,B", "T"}, {"X", "T:1"}} {
		if _, _, _, err := servicio.ResolverParametroPorCodigo(ctx, c[0], c[1]); err == nil {
			t.Errorf("ResolverParametroPorCodigo(%q,%q) no devolvió error de validación", c[0], c[1])
		}
	}
	if est.total() != 0 {
		t.Errorf("peticiones = %d, se esperaban 0", est.total())
	}
}

// Requisito: un 404 es ausencia; un 500 o una respuesta no decodificable es
// fallo y no ausencia.
func TestParametrosFalloNoEsAusencia(t *testing.T) {
	srv, _ := nuevoServidorParametros(t, rutasParametros)
	servicio := NewParametrosService(clients.HTTPClient{}, srv.URL)
	ctx := context.Background()

	if ok, err := servicio.ParametroExiste(ctx, 3); err != nil || ok {
		t.Errorf("404: ok=%v err=%v, se esperaba ausencia sin error", ok, err)
	}
	if ok, err := servicio.ParametroExiste(ctx, 4); err == nil || ok {
		t.Errorf("500: ok=%v err=%v, se esperaba fallo", ok, err)
	}

	noDecodificable, _ := nuevoServidorParametros(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"Data": `)
	})
	servicioRoto := NewParametrosService(clients.HTTPClient{}, noDecodificable.URL)
	if ok, err := servicioRoto.ParametroExiste(ctx, 1); err == nil || ok {
		t.Errorf("respuesta no decodificable: ok=%v err=%v, se esperaba fallo", ok, err)
	}
}

// Requisito: fallo de transporte se propaga como error.
func TestParametrosFalloDeTransporteEsError(t *testing.T) {
	srv, _ := nuevoServidorParametros(t, rutasParametros)
	base := srv.URL
	srv.Close()
	servicio := NewParametrosService(clients.HTTPClient{}, base)
	if ok, err := servicio.ParametroExiste(context.Background(), 1); err == nil || ok {
		t.Errorf("transporte: ok=%v err=%v, se esperaba error", ok, err)
	}
}

// Requisito: caché con vencimiento. Los positivos se reutilizan; la ausencia
// 404 se cachea; los errores no se cachean; tras vencer se vuelve a consultar.
func TestParametrosCacheConVencimiento(t *testing.T) {
	srv, est := nuevoServidorParametros(t, rutasParametros)
	servicio := NewParametrosService(clients.HTTPClient{}, srv.URL)
	ctx := context.Background()
	reloj := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	servicio.ahora = func() time.Time { return reloj }

	_, _ = servicio.ParametroExiste(ctx, 1)
	_, _ = servicio.ParametroExiste(ctx, 1)
	if est.total() != 1 {
		t.Errorf("positivo: peticiones = %d, se esperaba 1", est.total())
	}

	_, _ = servicio.ParametroExiste(ctx, 3)
	_, _ = servicio.ParametroExiste(ctx, 3)
	if est.total() != 2 {
		t.Errorf("ausencia 404 cacheada: peticiones = %d, se esperaba 2", est.total())
	}

	_, _ = servicio.ParametroExiste(ctx, 4)
	_, _ = servicio.ParametroExiste(ctx, 4)
	if est.total() != 4 {
		t.Errorf("error 500 no debe cachearse: peticiones = %d, se esperaban 4", est.total())
	}

	reloj = reloj.Add(servicio.ttlNegativo + time.Second)
	_, _ = servicio.ParametroExiste(ctx, 3)
	if est.total() != 5 {
		t.Errorf("ausencia vencida: peticiones = %d, se esperaba 5", est.total())
	}

	reloj = reloj.Add(servicio.ttlPositivo + time.Second)
	_, _ = servicio.ParametroExiste(ctx, 1)
	if est.total() != 6 {
		t.Errorf("positivo vencido: peticiones = %d, se esperaba 6", est.total())
	}
}

// Requisito: caché de periodo mayor para registros inactivos y menor para
// ausencias.
func TestParametrosTTLDeInactivosMayorQueAusencias(t *testing.T) {
	servicio := NewParametrosService(clients.HTTPClient{}, "")
	if servicio.ttlPositivo <= servicio.ttlNegativo {
		t.Errorf("ttlPositivo=%v debe ser mayor que ttlNegativo=%v", servicio.ttlPositivo, servicio.ttlNegativo)
	}
}

// Requisito: solo lectura. Todas las consultas son GET.
func TestParametrosSoloLectura(t *testing.T) {
	srv, est := nuevoServidorParametros(t, rutasParametros)
	servicio := NewParametrosService(clients.HTTPClient{}, srv.URL)
	ctx := context.Background()
	_, _ = servicio.ParametroExiste(ctx, 1)
	_, _ = servicio.ParametroDeTipo(ctx, 1, "EB")
	_, _, _, _ = servicio.ResolverParametroPorCodigo(ctx, "X", "T")
	est.mu.Lock()
	defer est.mu.Unlock()
	for _, m := range est.metodos {
		if m != http.MethodGet {
			t.Errorf("método = %s, se esperaba solo GET", m)
		}
	}
}
