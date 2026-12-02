package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/udistrital/agora_mid/helper"
	"github.com/udistrital/agora_mid/models"
)

// ---------------------------------------------------------------------------
// Catálogos y parámetros simulados
// ---------------------------------------------------------------------------

type parametroCuentaFake struct {
	id     int64
	codigo string
	tipo   string
	activo bool
}

type parametrosCuentaFake struct {
	porID     map[int64]parametroCuentaFake
	porCodigo map[string]parametroCuentaFake
}

func nuevoParametrosCuentaFake() *parametrosCuentaFake {
	p := &parametrosCuentaFake{
		porID:     map[int64]parametroCuentaFake{},
		porCodigo: map[string]parametroCuentaFake{},
	}
	p.agregar(7401, "AGRARIO", "EB")
	p.agregar(7939, "AHORROS", "TCB")
	p.agregar(8419, "EMAIL", "MED_COMUNICACION")
	p.agregar(8421, "TEL_MOVIL", "MED_COMUNICACION")
	return p
}

func (p *parametrosCuentaFake) agregar(id int64, codigo, tipo string) {
	parametro := parametroCuentaFake{id: id, codigo: codigo, tipo: tipo, activo: true}
	p.porID[id] = parametro
	p.porCodigo[strings.ToUpper(tipo)+"|"+strings.ToUpper(codigo)] = parametro
}

func (p *parametrosCuentaFake) ParametroDeTipo(
	_ context.Context,
	id int64,
	tipo string,
) (bool, error) {
	parametro, ok := p.porID[id]
	return ok && parametro.activo && strings.EqualFold(parametro.tipo, tipo), nil
}

func (p *parametrosCuentaFake) ResolverParametroPorCodigo(
	_ context.Context,
	codigo string,
	tipo string,
) (int64, bool, bool, error) {
	parametro, ok := p.porCodigo[strings.ToUpper(tipo)+"|"+strings.ToUpper(codigo)]
	if !ok || !parametro.activo {
		return 0, false, false, nil
	}
	return parametro.id, true, false, nil
}

func (p *parametrosCuentaFake) ParametroPorID(
	_ context.Context,
	id int64,
) (string, bool, error) {
	parametro, ok := p.porID[id]
	if !ok {
		return "", false, nil
	}
	return parametro.codigo, parametro.activo, nil
}

type catalogosCuentaFake struct {
	lugares map[int64]bool
	info    map[string]InfoComplementariaResuelta
}

func nuevoCatalogosCuentaFake() *catalogosCuentaFake {
	return &catalogosCuentaFake{
		lugares: map[int64]bool{149: true},
		info: map[string]InfoComplementariaResuelta{
			"AUTORIZACION_GIRO|PROVEEDOR_NATURAL": {
				Id: 500, Codigo: "AUTORIZACION_GIRO",
				CodigoGrupo: "PROVEEDOR_NATURAL", Activo: true,
			},
			"TIPO_CONF_CUENTA|PROVEEDOR_JURIDICO": {
				Id: 501, Codigo: "TIPO_CONF_CUENTA",
				CodigoGrupo: "PROVEEDOR_JURIDICO", Activo: true,
			},
			"PROFESIONAL|Grupo_5": {
				Id: 24, Codigo: "PROFESIONAL",
				CodigoGrupo: "Grupo_5", Activo: true,
			},
		},
	}
}

func (c *catalogosCuentaFake) InfoComplementariaPorID(
	_ context.Context,
	id int64,
) (InfoComplementariaResuelta, bool, error) {
	for _, detalle := range c.info {
		if detalle.Id == id {
			return detalle, true, nil
		}
	}
	return InfoComplementariaResuelta{}, false, nil
}

func (c *catalogosCuentaFake) LugarExiste(_ context.Context, id int64) (bool, error) {
	return c.lugares[id], nil
}

func (c *catalogosCuentaFake) ResolverInfoComplementaria(
	_ context.Context,
	codigo string,
	grupo string,
) (InfoComplementariaResuelta, bool, error) {
	detalle, ok := c.info[strings.ToUpper(codigo)+"|"+strings.ToUpper(grupo)]
	return detalle, ok, nil
}

// ---------------------------------------------------------------------------
// CRUD simulado de gestion_proveedores_crud y terceros_crud
// ---------------------------------------------------------------------------

type crudCuentaFake struct {
	mu                  sync.Mutex
	nextID              int64
	tercero             map[string]any
	proveedor           map[string]any
	contactos           []map[string]any
	cuentas             []map[string]any
	info                []map[string]any
	datosIdentificacion []map[string]any
	perfiles            []map[string]any
	actividades         []map[string]any
	representaciones    []map[string]any
	proveedorNatural    map[string]any
	proveedorJuridico   map[string]any
	failCuentaPost      bool
	peticiones          []string
}

func nuevoCrudCuentaFake(terceroID, tipoContribuyente, proveedorID, tipoProveedor int64) *crudCuentaFake {
	return &crudCuentaFake{
		nextID: 1000,
		tercero: map[string]any{
			"Id":                  terceroID,
			"Activo":              true,
			"TipoContribuyenteId": tipoContribuyente,
			"NombreCompleto":      "Proveedor de prueba",
		},
		proveedor: map[string]any{
			"Id":            proveedorID,
			"TerceroId":     map[string]any{"Id": terceroID},
			"TipoProveedor": tipoProveedor,
			"Activo":        true,
		},
	}
}

func (f *crudCuentaFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.peticiones = append(f.peticiones, r.Method+" "+r.URL.Path)

	switch {
	case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("/v1/tercero/%d", idDeMapa(f.tercero)):
		escribirJSONCuenta(w, f.tercero)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/proveedor":
		escribirJSONCuenta(w, []map[string]any{f.proveedor})
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/proveedor/"):
		f.escribirDetalle(w, f.proveedor, r.URL.Path)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/contacto":
		// El CRUD real responde 404 cuando se combina un listado filtrado con
		// sortby/order. El MID no debe usar esos parámetros en contacto.
		if r.URL.Query().Get("sortby") != "" || r.URL.Query().Get("order") != "" {
			http.Error(w, "sortby/order no soportado en contacto", http.StatusNotFound)
			return
		}
		escribirJSONCuenta(w, filtrarCuentaRegistros(f.contactos, r.URL.Query().Get("query")))
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/contacto/"):
		f.escribirUno(w, f.contactos, r.URL.Path)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/contacto":
		f.crear(w, r, &f.contactos)
	case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/v1/contacto/"):
		f.actualizar(w, r, f.contactos, r.URL.Path)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/cuenta_bancaria":
		escribirJSONCuenta(w, filtrarCuentaRegistros(f.cuentas, r.URL.Query().Get("query")))
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/cuenta_bancaria/"):
		f.escribirUno(w, f.cuentas, r.URL.Path)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/cuenta_bancaria":
		if f.failCuentaPost {
			http.Error(w, "fallo simulado", http.StatusInternalServerError)
			return
		}
		f.crear(w, r, &f.cuentas)
	case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/v1/cuenta_bancaria/"):
		f.actualizar(w, r, f.cuentas, r.URL.Path)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/info_complementaria_tercero":
		escribirJSONCuenta(w, filtrarCuentaRegistros(f.info, r.URL.Query().Get("query")))
	case r.Method == http.MethodPost && r.URL.Path == "/v1/info_complementaria_tercero":
		f.crear(w, r, &f.info)
	case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/v1/info_complementaria_tercero/"):
		f.actualizar(w, r, f.info, r.URL.Path)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/datos_identificacion":
		escribirJSONCuenta(w, filtrarCuentaRegistros(f.datosIdentificacion, r.URL.Query().Get("query")))
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/proveedor_natural/"):
		f.escribirDetalle(w, f.proveedorNatural, r.URL.Path)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/proveedor_juridico/"):
		f.escribirDetalle(w, f.proveedorJuridico, r.URL.Path)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/perfil_proveedor":
		escribirJSONCuenta(w, filtrarCuentaRegistros(f.perfiles, r.URL.Query().Get("query")))
	case r.Method == http.MethodGet && r.URL.Path == "/v1/actividad_economica_proveedor":
		escribirJSONCuenta(w, filtrarCuentaRegistros(f.actividades, r.URL.Query().Get("query")))
	case r.Method == http.MethodGet && r.URL.Path == "/v1/representacion":
		escribirJSONCuenta(w, filtrarCuentaRegistros(f.representaciones, r.URL.Query().Get("query")))
	default:
		http.NotFound(w, r)
	}
}

func (f *crudCuentaFake) escribirUno(w http.ResponseWriter, registros []map[string]any, ruta string) {
	id := idDeRutaCuenta(ruta)
	for _, registro := range registros {
		if idDeMapa(registro) == id {
			escribirJSONCuenta(w, registro)
			return
		}
	}
	http.NotFound(w, nil)
}

func (f *crudCuentaFake) escribirDetalle(w http.ResponseWriter, registro map[string]any, ruta string) {
	if registro == nil || idDeMapa(registro) != idDeRutaCuenta(ruta) {
		http.NotFound(w, nil)
		return
	}
	escribirJSONCuenta(w, registro)
}

func (f *crudCuentaFake) crear(w http.ResponseWriter, r *http.Request, lista *[]map[string]any) {
	var cuerpo map[string]any
	if err := json.NewDecoder(r.Body).Decode(&cuerpo); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	f.nextID++
	cuerpo["Id"] = f.nextID
	if _, ok := cuerpo["Activo"]; !ok {
		cuerpo["Activo"] = true
	}
	*lista = append(*lista, cuerpo)
	escribirJSONCuenta(w, cuerpo)
}

func (f *crudCuentaFake) actualizar(
	w http.ResponseWriter,
	r *http.Request,
	lista []map[string]any,
	ruta string,
) {
	id := idDeRutaCuenta(ruta)
	var cuerpo map[string]any
	if err := json.NewDecoder(r.Body).Decode(&cuerpo); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	for i, registro := range lista {
		if idDeMapa(registro) != id {
			continue
		}
		cuerpo["Id"] = id
		if _, ok := cuerpo["Activo"]; !ok {
			cuerpo["Activo"] = registro["Activo"]
		}
		lista[i] = cuerpo
		escribirJSONCuenta(w, cuerpo)
		return
	}
	http.NotFound(w, nil)
}

func escribirJSONCuenta(w http.ResponseWriter, valor any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(valor)
}

func idDeRutaCuenta(ruta string) int64 {
	partes := strings.Split(strings.TrimRight(ruta, "/"), "/")
	if len(partes) == 0 {
		return 0
	}
	id, _ := strconv.ParseInt(partes[len(partes)-1], 10, 64)
	return id
}

func filtrarCuentaRegistros(registros []map[string]any, query string) []map[string]any {
	if strings.TrimSpace(query) == "" {
		return registros
	}
	salida := make([]map[string]any, 0, len(registros))
	for _, registro := range registros {
		if coincideQueryCuenta(registro, query) {
			salida = append(salida, registro)
		}
	}
	return salida
}

func coincideQueryCuenta(registro map[string]any, query string) bool {
	for _, condicion := range strings.Split(query, ",") {
		partes := strings.SplitN(condicion, ":", 2)
		if len(partes) != 2 {
			continue
		}
		campo, valor := partes[0], partes[1]
		switch campo {
		case "TerceroId", "ProveedorId", "TipoCanalContactoId",
			"EntidadBancariaId", "TipoCuentaId", "InfoComplementariaId", "ContactoId", "TipoDocumentoId":
			esperado, _ := strconv.ParseInt(valor, 10, 64)
			if idDeRelacion(registro[campo]) != esperado {
				return false
			}
		default:
			if fmt.Sprint(registro[campo]) != valor {
				return false
			}
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Utilidades de prueba
// ---------------------------------------------------------------------------

func servicioCuentaPrueba(
	t *testing.T,
	crud *crudCuentaFake,
	parametros *parametrosCuentaFake,
	catalogos *catalogosCuentaFake,
) CuentaBancariaService {
	t.Helper()
	srv := httptest.NewServer(crud)
	t.Cleanup(srv.Close)
	fijarHost(t, srv.URL)
	fijarHostProveedores(t, srv.URL)
	return NewCuentaBancariaService(catalogos, parametros, CuentaBancariaConfig{})
}

func entradaCuentaNatural() models.RegistroCuentaBancaria {
	monto := 1000000.0
	nombre := "Juan Titular"
	ciudad := int64(149)
	principal := true
	autorizacion := true
	return models.RegistroCuentaBancaria{
		TerceroId: 320521,
		CuentaBancaria: []models.CuentaBancariaInput{{
			CodigoEntidadBancaria:  "AGRARIO",
			CodigoTipoCuenta:       "AHORROS",
			NumeroCuenta:           "12345678901",
			MontoCapitalAutorizado: &monto,
			NombreTitular:          &nombre,
			CiudadAperturaId:       &ciudad,
			EsPrincipal:            &principal,
		}},
		ContactoPago: &models.ContactoPagoInput{
			CodigoTipoCanalContacto: "EMAIL",
			ValorEspecifico:         "pagos@example.co",
		},
		AutorizacionGiro: &autorizacion,
	}
}

func buscarContactoCuenta(contactos []map[string]any, proposito string) map[string]any {
	for _, contacto := range contactos {
		if cadenaCuenta(contacto["Proposito"]) == proposito {
			return contacto
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Pruebas
// ---------------------------------------------------------------------------

func TestCuentaBancariaRegistraNaturalConContactoPagos(t *testing.T) {
	crud := nuevoCrudCuentaFake(320521, 1, 1, 1)
	servicio := servicioCuentaPrueba(t, crud, nuevoParametrosCuentaFake(), nuevoCatalogosCuentaFake())

	resultado, err := servicio.Registrar(
		context.Background(), 320521, entradaCuentaNatural(), helper.WriteVerbCreate,
	)
	if err != nil {
		t.Fatalf("Registrar: %v", err)
	}
	if resultado.Data.ProveedorId != 1 || resultado.Data.ContactoPagoId <= 0 {
		t.Fatalf("resultado inesperado: %+v", resultado.Data)
	}
	if len(resultado.Data.CuentaBancaria) != 1 {
		t.Fatalf("cuentas = %d, se esperaba 1", len(resultado.Data.CuentaBancaria))
	}
	contacto := buscarContactoCuenta(crud.contactos, "PAGOS")
	if contacto == nil {
		t.Fatalf("no se creó el contacto PAGOS: %+v", crud.contactos)
	}
	if cadenaCuenta(contacto["ValorEspecifico"]) != "pagos@example.co" {
		t.Errorf("ValorEspecifico = %q", contacto["ValorEspecifico"])
	}
	if idDeRelacion(contacto["UsuarioModificacionId"]) != 320521 {
		t.Errorf("auditoría del contacto = %v", contacto["UsuarioModificacionId"])
	}
	if idDeRelacion(contacto["UsuarioCreacionId"]) != 320521 {
		t.Errorf("creación del contacto = %v", contacto["UsuarioCreacionId"])
	}
	cuenta := crud.cuentas[0]
	if idDeRelacion(cuenta["ProveedorId"]) != 1 ||
		idDeRelacion(cuenta["ContactoId"]) != idDeMapa(contacto) {
		t.Errorf("cuenta mal relacionada: %+v", cuenta)
	}
	if idDeRelacion(cuenta["UsuarioModificacionId"]) != 320521 {
		t.Errorf("auditoría de la cuenta = %v", cuenta["UsuarioModificacionId"])
	}
	if idDeRelacion(cuenta["UsuarioCreacionId"]) != 320521 {
		t.Errorf("creación de la cuenta = %v", cuenta["UsuarioCreacionId"])
	}
	if len(resultado.Data.InfoComplementariaTercero) != 1 {
		t.Fatalf("info complementaria = %+v", resultado.Data.InfoComplementariaTercero)
	}
	if len(crud.info) != 1 || crud.info[0]["Dato"] != `{"dato":true}` {
		t.Errorf("info complementaria persistida = %+v", crud.info)
	}
	if len(resultado.Avisos) != 3 {
		t.Fatalf("avisos = %+v, se esperaban 3 campos no persistidos", resultado.Avisos)
	}
	for _, aviso := range resultado.Avisos {
		if aviso.Kind != "not_persisted" {
			t.Errorf("aviso inesperado: %+v", aviso)
		}
	}
}

func TestCuentaBancariaNoReutilizaContactoDeOtroProposito(t *testing.T) {
	crud := nuevoCrudCuentaFake(320521, 1, 1, 1)
	crud.contactos = []map[string]any{{
		"Id":                    10,
		"ProveedorId":           map[string]any{"Id": 1},
		"TipoCanalContactoId":   8419,
		"Proposito":             "NOTIFICACIONES",
		"ValorEspecifico":       "pagos@example.co",
		"NombreContacto":        "Notificaciones",
		"Extension":             "",
		"Activo":                true,
		"UsuarioModificacionId": 320521,
	}}
	servicio := servicioCuentaPrueba(t, crud, nuevoParametrosCuentaFake(), nuevoCatalogosCuentaFake())

	entrada := entradaCuentaNatural()
	entrada.AutorizacionGiro = nil
	entrada.CuentaBancaria[0].NombreTitular = nil
	entrada.CuentaBancaria[0].CiudadAperturaId = nil
	entrada.CuentaBancaria[0].EsPrincipal = nil

	if _, err := servicio.Registrar(
		context.Background(), 320521, entrada, helper.WriteVerbCreate,
	); err != nil {
		t.Fatalf("Registrar: %v", err)
	}
	if len(crud.contactos) != 2 {
		t.Fatalf("contactos = %d, se esperaban 2", len(crud.contactos))
	}
	if cadenaCuenta(crud.contactos[0]["Proposito"]) != "NOTIFICACIONES" {
		t.Errorf("se modificó el contacto de notificaciones: %+v", crud.contactos[0])
	}
	if buscarContactoCuenta(crud.contactos, "PAGOS") == nil {
		t.Errorf("no se creó el contacto PAGOS: %+v", crud.contactos)
	}
}

func TestCuentaBancariaActualizaPorIdSinDuplicar(t *testing.T) {
	crud := nuevoCrudCuentaFake(320521, 1, 1, 1)
	servicio := servicioCuentaPrueba(t, crud, nuevoParametrosCuentaFake(), nuevoCatalogosCuentaFake())

	inicial, err := servicio.Registrar(
		context.Background(), 320521, entradaCuentaNatural(), helper.WriteVerbCreate,
	)
	if err != nil {
		t.Fatalf("Registrar inicial: %v", err)
	}
	idCuenta := inicial.Data.CuentaBancaria[0].Id
	monto := 2000000.0
	actualizacion := models.RegistroCuentaBancaria{
		TerceroId: 320521,
		CuentaBancaria: []models.CuentaBancariaInput{{
			Id:                     &idCuenta,
			MontoCapitalAutorizado: &monto,
		}},
	}
	resultado, err := servicio.Registrar(
		context.Background(), 320521, actualizacion, helper.WriteVerbUpdate,
	)
	if err != nil {
		t.Fatalf("Registrar actualización: %v", err)
	}
	if len(crud.cuentas) != 1 {
		t.Fatalf("cuentas = %d, se esperaba 1", len(crud.cuentas))
	}
	if resultado.Data.CuentaBancaria[0].Id != idCuenta {
		t.Errorf("Id devuelto = %d, se esperaba %d", resultado.Data.CuentaBancaria[0].Id, idCuenta)
	}
	valor, _ := numeroFloat(crud.cuentas[0]["MontoCapitalAutorizado"])
	if valor != 2000000 {
		t.Errorf("monto persistido = %v", crud.cuentas[0]["MontoCapitalAutorizado"])
	}
	if len(resultado.Data.Resultado.Actualizados) != 1 {
		t.Errorf("resultado = %+v, se esperaba una actualización", resultado.Data.Resultado)
	}
}

func TestCuentaBancariaContactoPagoOpcional(t *testing.T) {
	crud := nuevoCrudCuentaFake(320521, 1, 1, 1)
	servicio := servicioCuentaPrueba(t, crud, nuevoParametrosCuentaFake(), nuevoCatalogosCuentaFake())

	entrada := entradaCuentaNatural()
	entrada.ContactoPago = nil
	entrada.AutorizacionGiro = nil
	entrada.CuentaBancaria[0].NombreTitular = nil
	entrada.CuentaBancaria[0].CiudadAperturaId = nil
	entrada.CuentaBancaria[0].EsPrincipal = nil

	resultado, err := servicio.Registrar(
		context.Background(), 320521, entrada, helper.WriteVerbCreate,
	)
	if err != nil {
		t.Fatalf("Registrar: %v", err)
	}
	if len(crud.contactos) != 0 {
		t.Errorf("se crearon contactos sin ContactoPago: %+v", crud.contactos)
	}
	if resultado.Data.ContactoPagoId != 0 {
		t.Errorf("ContactoPagoId = %d, se esperaba 0", resultado.Data.ContactoPagoId)
	}
	if len(crud.cuentas) != 1 {
		t.Fatalf("cuentas = %d", len(crud.cuentas))
	}
	if idDeRelacion(crud.cuentas[0]["ContactoId"]) != 0 {
		t.Errorf("la cuenta quedó con contacto: %+v", crud.cuentas[0])
	}
}

func TestCuentaBancariaRechazaCatalogoInexistente(t *testing.T) {
	crud := nuevoCrudCuentaFake(320521, 1, 1, 1)
	servicio := servicioCuentaPrueba(t, crud, nuevoParametrosCuentaFake(), nuevoCatalogosCuentaFake())

	entrada := entradaCuentaNatural()
	entrada.CuentaBancaria[0].CodigoEntidadBancaria = "NO_EXISTE"

	_, err := servicio.Registrar(
		context.Background(), 320521, entrada, helper.WriteVerbCreate,
	)
	var cuentaErr *CuentaBancariaError
	if !errorsAsCuenta(err, &cuentaErr) || cuentaErr.StatusCode != 400 {
		t.Fatalf("err = %v, se esperaba 400", err)
	}
	if len(crud.contactos) != 0 || len(crud.cuentas) != 0 {
		t.Errorf("se escribió algo con catálogo inválido: %+v %+v", crud.contactos, crud.cuentas)
	}
}

func TestCuentaBancariaRechazaProveedorDeOtroTipo(t *testing.T) {
	crud := nuevoCrudCuentaFake(320521, 1, 1, 2)
	servicio := servicioCuentaPrueba(t, crud, nuevoParametrosCuentaFake(), nuevoCatalogosCuentaFake())

	_, err := servicio.Registrar(
		context.Background(), 320521, entradaCuentaNatural(), helper.WriteVerbCreate,
	)
	var cuentaErr *CuentaBancariaError
	if !errorsAsCuenta(err, &cuentaErr) || cuentaErr.StatusCode != 409 {
		t.Fatalf("err = %v, se esperaba 409", err)
	}
}

func TestCuentaBancariaJuridicaEscribeTipoConformacion(t *testing.T) {
	crud := nuevoCrudCuentaFake(320522, 2, 6, 2)
	servicio := servicioCuentaPrueba(t, crud, nuevoParametrosCuentaFake(), nuevoCatalogosCuentaFake())

	monto := 1500000.0
	entrada := models.RegistroCuentaBancaria{
		TerceroId: 320522,
		CuentaBancaria: []models.CuentaBancariaInput{{
			CodigoEntidadBancaria:  "AGRARIO",
			CodigoTipoCuenta:       "AHORROS",
			NumeroCuenta:           "12345678",
			MontoCapitalAutorizado: &monto,
		}},
		ContactoPago: &models.ContactoPagoInput{
			CodigoTipoCanalContacto: "EMAIL",
			ValorEspecifico:         "pagos@juridica.co",
		},
		TipoConformacionCuenta: "INDIVIDUAL_PRINCIPAL",
	}
	resultado, err := servicio.Registrar(
		context.Background(), 320522, entrada, helper.WriteVerbCreate,
	)
	if err != nil {
		t.Fatalf("Registrar: %v", err)
	}
	if len(resultado.Data.InfoComplementariaTercero) != 1 {
		t.Fatalf("info = %+v", resultado.Data.InfoComplementariaTercero)
	}
	if len(crud.info) != 1 ||
		crud.info[0]["Dato"] != `{"dato":"INDIVIDUAL_PRINCIPAL"}` {
		t.Errorf("info persistida = %+v", crud.info)
	}
}

func TestCuentaBancariaEsIdempotente(t *testing.T) {
	crud := nuevoCrudCuentaFake(320521, 1, 1, 1)
	servicio := servicioCuentaPrueba(t, crud, nuevoParametrosCuentaFake(), nuevoCatalogosCuentaFake())

	entrada := entradaCuentaNatural()
	entrada.AutorizacionGiro = nil
	entrada.CuentaBancaria[0].NombreTitular = nil
	entrada.CuentaBancaria[0].CiudadAperturaId = nil
	entrada.CuentaBancaria[0].EsPrincipal = nil

	if _, err := servicio.Registrar(
		context.Background(), 320521, entrada, helper.WriteVerbCreate,
	); err != nil {
		t.Fatalf("primer Registrar: %v", err)
	}
	resultado, err := servicio.Registrar(
		context.Background(), 320521, entrada, helper.WriteVerbCreate,
	)
	if err != nil {
		t.Fatalf("segundo Registrar: %v", err)
	}
	if len(resultado.Data.Resultado.Creados) != 0 {
		t.Errorf("se creó algo en el segundo envío: %+v", resultado.Data.Resultado)
	}
	if len(resultado.Data.Resultado.Reutilizados) != 2 {
		t.Errorf("reutilizados = %+v, se esperaban contacto y cuenta", resultado.Data.Resultado.Reutilizados)
	}
	if len(crud.contactos) != 1 || len(crud.cuentas) != 1 {
		t.Errorf("duplicados: contactos=%d cuentas=%d", len(crud.contactos), len(crud.cuentas))
	}
}

func TestCuentaBancariaFalloParcialConservaContacto(t *testing.T) {
	crud := nuevoCrudCuentaFake(320521, 1, 1, 1)
	crud.failCuentaPost = true
	servicio := servicioCuentaPrueba(t, crud, nuevoParametrosCuentaFake(), nuevoCatalogosCuentaFake())

	entrada := entradaCuentaNatural()
	entrada.AutorizacionGiro = nil
	entrada.CuentaBancaria[0].NombreTitular = nil
	entrada.CuentaBancaria[0].CiudadAperturaId = nil
	entrada.CuentaBancaria[0].EsPrincipal = nil

	resultado, err := servicio.Registrar(
		context.Background(), 320521, entrada, helper.WriteVerbCreate,
	)
	var cuentaErr *CuentaBancariaError
	if !errorsAsCuenta(err, &cuentaErr) || !cuentaErr.Partial {
		t.Fatalf("err = %v, se esperaba parcial", err)
	}
	if resultado.Data.ContactoPagoId <= 0 {
		t.Errorf("no se conservó el contacto materializado: %+v", resultado.Data)
	}
	if len(resultado.Data.Resultado.Creados) != 1 {
		t.Errorf("creados = %+v, se esperaba el contacto", resultado.Data.Resultado.Creados)
	}
	if !resultado.Parcial {
		t.Errorf("resultado.Parcial = false")
	}
}

func TestCuentaBancariaContactoInactivoDevuelve409(t *testing.T) {
	crud := nuevoCrudCuentaFake(320521, 1, 1, 1)
	crud.contactos = []map[string]any{{
		"Id":                    10,
		"ProveedorId":           map[string]any{"Id": 1},
		"TipoCanalContactoId":   8419,
		"Proposito":             "PAGOS",
		"ValorEspecifico":       "pagos@example.co",
		"NombreContacto":        "Tesoreria",
		"Extension":             "",
		"Activo":                false,
		"UsuarioModificacionId": 320521,
	}}
	servicio := servicioCuentaPrueba(t, crud, nuevoParametrosCuentaFake(), nuevoCatalogosCuentaFake())

	entrada := entradaCuentaNatural()
	entrada.AutorizacionGiro = nil
	entrada.CuentaBancaria[0].NombreTitular = nil
	entrada.CuentaBancaria[0].CiudadAperturaId = nil
	entrada.CuentaBancaria[0].EsPrincipal = nil

	_, err := servicio.Registrar(
		context.Background(), 320521, entrada, helper.WriteVerbCreate,
	)
	var cuentaErr *CuentaBancariaError
	if !errorsAsCuenta(err, &cuentaErr) || cuentaErr.StatusCode != 409 {
		t.Fatalf("err = %v, se esperaba 409", err)
	}
}

func TestCuentaBancariaDesactivaPorId(t *testing.T) {
	crud := nuevoCrudCuentaFake(320521, 1, 1, 1)
	crud.cuentas = []map[string]any{{
		"Id": 600, "ProveedorId": map[string]any{"Id": 1},
		"EntidadBancariaId": 7401, "TipoCuentaId": 7939,
		"NumeroCuenta": "12345678", "MontoCapitalAutorizado": 1000000,
		"Activo": true, "UsuarioModificacionId": 320521,
	}}
	servicio := servicioCuentaPrueba(t, crud, nuevoParametrosCuentaFake(), nuevoCatalogosCuentaFake())

	id := int64(600)
	activo := false
	resultado, err := servicio.Registrar(
		context.Background(),
		320521,
		models.RegistroCuentaBancaria{
			CuentaBancaria: []models.CuentaBancariaInput{{
				Id: &id, Activo: &activo,
			}},
		},
		helper.WriteVerbUpdate,
	)
	if err != nil {
		t.Fatalf("Registrar: %v", err)
	}
	if activoPersistido, _ := crud.cuentas[0]["Activo"].(bool); activoPersistido {
		t.Errorf("la cuenta no se desactivó: %+v", crud.cuentas[0])
	}
	if len(resultado.Data.Resultado.Actualizados) != 1 {
		t.Errorf("resultado = %+v, se esperaba una actualización", resultado.Data.Resultado)
	}
}

func TestCuentaBancariaRechazaDesactivarEnPost(t *testing.T) {
	crud := nuevoCrudCuentaFake(320521, 1, 1, 1)
	servicio := servicioCuentaPrueba(t, crud, nuevoParametrosCuentaFake(), nuevoCatalogosCuentaFake())

	id := int64(600)
	activo := false
	_, err := servicio.Registrar(
		context.Background(),
		320521,
		models.RegistroCuentaBancaria{
			CuentaBancaria: []models.CuentaBancariaInput{{
				Id: &id, Activo: &activo,
			}},
		},
		helper.WriteVerbCreate,
	)
	var cuentaErr *CuentaBancariaError
	if !errorsAsCuenta(err, &cuentaErr) || cuentaErr.StatusCode != 400 {
		t.Fatalf("err = %v, se esperaba 400", err)
	}
}

func TestCuentaBancariaPutSinSeccionesDevuelve400(t *testing.T) {
	crud := nuevoCrudCuentaFake(320521, 1, 1, 1)
	servicio := servicioCuentaPrueba(t, crud, nuevoParametrosCuentaFake(), nuevoCatalogosCuentaFake())

	_, err := servicio.Registrar(
		context.Background(), 320521, models.RegistroCuentaBancaria{}, helper.WriteVerbUpdate,
	)
	var cuentaErr *CuentaBancariaError
	if !errorsAsCuenta(err, &cuentaErr) || cuentaErr.StatusCode != 400 {
		t.Fatalf("err = %v, se esperaba 400", err)
	}
}

func errorsAsCuenta(err error, destino **CuentaBancariaError) bool {
	if err == nil {
		return false
	}
	cuentaErr, ok := err.(*CuentaBancariaError)
	if ok {
		*destino = cuentaErr
	}
	return ok
}
