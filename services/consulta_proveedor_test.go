package services

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/udistrital/agora_mid/models"
)

func servicioConsultaPrueba(t *testing.T, crud *crudCuentaFake) ConsultaProveedorService {
	t.Helper()
	srv := httptest.NewServer(crud)
	t.Cleanup(srv.Close)
	fijarHost(t, srv.URL)
	fijarHostProveedores(t, srv.URL)
	return NewConsultaProveedorService(
		nuevoCatalogosCuentaFake(),
		nuevoParametrosCuentaFake(),
		ConsultaProveedorConfig{},
	)
}

func crudConsultaNaturalCompleto() *crudCuentaFake {
	crud := nuevoCrudCuentaFake(320521, 1, 1, 1)
	crud.tercero["NombreCompleto"] = "JUAN PRUEBA"
	crud.tercero["PrimerNombre"] = "JUAN"
	crud.tercero["PrimerApellido"] = "PRUEBA"
	crud.proveedor["DescripcionPortafolio"] = "Servicios de consultoría"
	crud.proveedor["Consentimiento"] = true
	crud.datosIdentificacion = []map[string]any{{
		"Id":                 900,
		"TerceroId":          map[string]any{"Id": 320521},
		"TipoDocumentoId":    map[string]any{"Id": 1, "CodigoAbreviacion": "CC"},
		"Numero":             "1012345678",
		"DigitoVerificacion": 0,
		"CiudadExpedicion":   149,
		"Activo":             true,
	}}
	crud.proveedorNatural = map[string]any{
		"Id":               1,
		"PaisNacimientoId": map[string]any{"Id": 48},
		"Activo":           true,
	}
	crud.info = []map[string]any{{
		"Id":        1001,
		"TerceroId": map[string]any{"Id": 320521},
		"InfoComplementariaId": map[string]any{
			"Id":                30,
			"CodigoAbreviacion": "MASCULINO",
			"TipoDeDato":        "",
			"GrupoInfoComplementariaId": map[string]any{
				"Id": 6, "CodigoAbreviacion": "Grupo_6",
			},
		},
		"Dato":   `""`,
		"Activo": true,
	}}
	crud.perfiles = []map[string]any{{
		"Id": 300, "ProveedorId": map[string]any{"Id": 1},
		"PerfilId": 24, "Activo": true,
	}}
	crud.contactos = []map[string]any{
		{
			"Id": 400, "ProveedorId": map[string]any{"Id": 1},
			"TipoCanalContactoId": 8419, "Proposito": "NOTIFICACIONES",
			"ValorEspecifico": "notificaciones@example.co",
			"NombreContacto":  "JUAN PRUEBA", "Extension": "", "Activo": true,
		},
		{
			"Id": 401, "ProveedorId": map[string]any{"Id": 1},
			"TipoCanalContactoId": 8419, "Proposito": "PAGOS",
			"ValorEspecifico": "pagos@example.co",
			"NombreContacto":  "JUAN PRUEBA", "Extension": "", "Activo": true,
		},
	}
	crud.actividades = []map[string]any{{
		"Id": 500, "ProveedorId": map[string]any{"Id": 1},
		"ActividadEconomicaId": 7778, "Activo": true,
	}}
	crud.cuentas = []map[string]any{{
		"Id": 600, "ProveedorId": map[string]any{"Id": 1},
		"EntidadBancariaId": 7401, "TipoCuentaId": 7939,
		"NumeroCuenta": "12345678", "MontoCapitalAutorizado": 1000000,
		"ContactoId": map[string]any{"Id": 401}, "Activo": true,
	}}
	return crud
}

func TestConsultaProveedorNaturalCompleta(t *testing.T) {
	crud := crudConsultaNaturalCompleto()
	servicio := servicioConsultaPrueba(t, crud)

	resultado, err := servicio.Consultar(context.Background(),
		models.ConsultaProveedorRequest{TerceroId: 320521})
	if err != nil {
		t.Fatalf("Consultar: %v", err)
	}
	if resultado.Data["TerceroId"] != int64(320521) {
		t.Errorf("TerceroId = %v", resultado.Data["TerceroId"])
	}
	if resultado.Data["TipoProveedor"] != "NATURAL" {
		t.Errorf("TipoProveedor = %v", resultado.Data["TipoProveedor"])
	}
	if len(resultado.Data["DatosIdentificacion"].([]map[string]any)) != 1 {
		t.Errorf("DatosIdentificacion = %+v", resultado.Data["DatosIdentificacion"])
	}
	if len(resultado.Data["InfoComplementariaTercero"].([]map[string]any)) != 1 {
		t.Errorf("InfoComplementariaTercero = %+v", resultado.Data["InfoComplementariaTercero"])
	}
	if resultado.Data["ProveedorNatural"] == nil {
		t.Errorf("ProveedorNatural ausente")
	}
	if len(resultado.Data["Contacto"].([]map[string]any)) != 1 {
		t.Errorf("Contacto = %+v", resultado.Data["Contacto"])
	}
	if resultado.Data["ContactoPago"] == nil {
		t.Errorf("ContactoPago ausente")
	}
	if len(resultado.Data["CuentaBancaria"].([]map[string]any)) != 1 {
		t.Errorf("CuentaBancaria = %+v", resultado.Data["CuentaBancaria"])
	}
	avance := resultado.Data["Avance"].(models.AvanceProveedor)
	if !avance.Dominio1 || !avance.Dominio2 || !avance.Dominio3 {
		t.Fatalf("avance inesperado: %+v", avance)
	}
	if avance.Porcentaje != 100 || len(avance.Faltantes) != 0 {
		t.Errorf("avance = %+v", avance)
	}
}

func TestConsultaProveedorDesenvuelveDatoHistorico(t *testing.T) {
	crud := crudConsultaNaturalCompleto()
	crud.info = append(crud.info,
		map[string]any{
			"Id": 1002, "TerceroId": map[string]any{"Id": 320521},
			"InfoComplementariaId": map[string]any{
				"Id": 45, "CodigoAbreviacion": "HIJOS", "TipoDeDato": "",
				"GrupoInfoComplementariaId": map[string]any{
					"Id": 9, "CodigoAbreviacion": "Grupo_9",
				},
			},
			"Dato": `{"value":"Si"}`, "Activo": true,
		},
		map[string]any{
			"Id": 1003, "TerceroId": map[string]any{"Id": 320521},
			"InfoComplementariaId": map[string]any{
				"Id": 55, "CodigoAbreviacion": "LUGAR_RESIDENCIA", "TipoDeDato": "",
				"GrupoInfoComplementariaId": map[string]any{
					"Id": 10, "CodigoAbreviacion": "Grupo_10",
				},
			},
			"Dato": `{"value":"824"}`, "Activo": true,
		},
		map[string]any{
			"Id": 1004, "TerceroId": map[string]any{"Id": 320521},
			"InfoComplementariaId": map[string]any{
				"Id": 308, "CodigoAbreviacion": "EPS", "TipoDeDato": "",
				"GrupoInfoComplementariaId": map[string]any{
					"Id": 50, "CodigoAbreviacion": "V",
				},
			},
			"Dato": `{"dato":429}`, "Activo": true,
		},
	)
	servicio := servicioConsultaPrueba(t, crud)

	resultado, err := servicio.Consultar(context.Background(),
		models.ConsultaProveedorRequest{TerceroId: 320521})
	if err != nil {
		t.Fatalf("Consultar: %v", err)
	}
	info := resultado.Data["InfoComplementariaTercero"].([]map[string]any)
	porCodigo := map[string]any{}
	for _, item := range info {
		codigo, _ := item["CodigoInfoComplementaria"].(string)
		porCodigo[codigo] = item["Dato"]
	}
	if porCodigo["HIJOS"] != true {
		t.Errorf("HIJOS = %#v, esperado true", porCodigo["HIJOS"])
	}
	if porCodigo["LUGAR_RESIDENCIA"] != int64(824) {
		t.Errorf("LUGAR_RESIDENCIA = %#v, esperado 824", porCodigo["LUGAR_RESIDENCIA"])
	}
	if porCodigo["EPS"] != float64(429) {
		t.Errorf("EPS = %#v, esperado 429", porCodigo["EPS"])
	}
}

func TestConsultaProveedorPorDocumento(t *testing.T) {
	crud := crudConsultaNaturalCompleto()
	servicio := servicioConsultaPrueba(t, crud)

	resultado, err := servicio.Consultar(context.Background(),
		models.ConsultaProveedorRequest{
			TipoDocumentoId: 1,
			Numero:          "1012345678",
		})
	if err != nil {
		t.Fatalf("Consultar: %v", err)
	}
	if resultado.Data["TerceroId"] != int64(320521) {
		t.Errorf("TerceroId = %v", resultado.Data["TerceroId"])
	}
}

func TestConsultaProveedorFields(t *testing.T) {
	crud := crudConsultaNaturalCompleto()
	servicio := servicioConsultaPrueba(t, crud)

	resultado, err := servicio.Consultar(context.Background(),
		models.ConsultaProveedorRequest{
			TerceroId: 320521,
			Fields:    []string{"DatosBasicos", "CuentaBancaria"},
		})
	if err != nil {
		t.Fatalf("Consultar: %v", err)
	}
	if _, ok := resultado.Data["DatosBasicos"]; !ok {
		t.Errorf("falta DatosBasicos")
	}
	if _, ok := resultado.Data["CuentaBancaria"]; !ok {
		t.Errorf("falta CuentaBancaria")
	}
	if _, ok := resultado.Data["Contacto"]; ok {
		t.Errorf("Contacto no debía estar en el filtro")
	}
	if _, ok := resultado.Data["Avance"]; !ok {
		t.Errorf("Avance siempre debe estar")
	}
}

func TestConsultaProveedorCampoNoSoportado(t *testing.T) {
	crud := crudConsultaNaturalCompleto()
	servicio := servicioConsultaPrueba(t, crud)

	_, err := servicio.Consultar(context.Background(),
		models.ConsultaProveedorRequest{
			TerceroId: 320521,
			Fields:    []string{"NoExiste"},
		})
	consultaErr, ok := err.(*ConsultaProveedorError)
	if !ok || consultaErr.StatusCode != 400 {
		t.Fatalf("err = %v, se esperaba 400", err)
	}
}

func TestConsultaProveedorPorProveedorId(t *testing.T) {
	crud := crudConsultaNaturalCompleto()
	servicio := servicioConsultaPrueba(t, crud)

	resultado, err := servicio.Consultar(context.Background(),
		models.ConsultaProveedorRequest{ProveedorId: 1})
	if err != nil {
		t.Fatalf("Consultar: %v", err)
	}
	if resultado.Data["TerceroId"] != int64(320521) {
		t.Errorf("TerceroId = %v", resultado.Data["TerceroId"])
	}
	if resultado.Data["TipoProveedor"] != "NATURAL" {
		t.Errorf("TipoProveedor = %v", resultado.Data["TipoProveedor"])
	}
	proveedor, ok := resultado.Data["Proveedor"].(map[string]any)
	if !ok || idDeMapa(proveedor) != 1 {
		t.Errorf("Proveedor = %+v", resultado.Data["Proveedor"])
	}
}

func TestConsultaProveedorPorProveedorIdNoExiste(t *testing.T) {
	crud := crudConsultaNaturalCompleto()
	servicio := servicioConsultaPrueba(t, crud)

	_, err := servicio.Consultar(context.Background(),
		models.ConsultaProveedorRequest{ProveedorId: 999})
	consultaErr, ok := err.(*ConsultaProveedorError)
	if !ok || consultaErr.StatusCode != 404 {
		t.Fatalf("err = %v, se esperaba 404", err)
	}
}

func TestConsultaProveedorRechazaModosMultiples(t *testing.T) {
	crud := crudConsultaNaturalCompleto()
	servicio := servicioConsultaPrueba(t, crud)

	casos := []models.ConsultaProveedorRequest{
		{TerceroId: 320521, ProveedorId: 1},
		{ProveedorId: 1, TipoDocumentoId: 1, Numero: "1012345678"},
		{TerceroId: 320521, TipoDocumentoId: 1, Numero: "1012345678"},
	}
	for i, caso := range casos {
		_, err := servicio.Consultar(context.Background(), caso)
		consultaErr, ok := err.(*ConsultaProveedorError)
		if !ok || consultaErr.StatusCode != 400 {
			t.Fatalf("caso %d: err = %v, se esperaba 400", i, err)
		}
	}
}

func TestConsultaProveedorSinProveedor(t *testing.T) {
	crud := nuevoCrudCuentaFake(320521, 1, 1, 1)
	crud.proveedor = nil
	crud.datosIdentificacion = []map[string]any{{
		"Id": 900, "TerceroId": map[string]any{"Id": 320521},
		"TipoDocumentoId": map[string]any{"Id": 1}, "Numero": "1012345678", "Activo": true,
	}}
	servicio := servicioConsultaPrueba(t, crud)

	resultado, err := servicio.Consultar(context.Background(),
		models.ConsultaProveedorRequest{TerceroId: 320521})
	if err != nil {
		t.Fatalf("Consultar: %v", err)
	}
	avance := resultado.Data["Avance"].(models.AvanceProveedor)
	if avance.Dominio1 != true || avance.Dominio2 || avance.Dominio3 {
		t.Errorf("avance = %+v", avance)
	}
	if !contieneFaltante(avance.Faltantes, "Proveedor") {
		t.Errorf("faltantes = %+v", avance.Faltantes)
	}
}

func TestConsultaProveedorJuridica(t *testing.T) {
	crud := nuevoCrudCuentaFake(320522, 2, 6, 2)
	crud.proveedorJuridico = map[string]any{
		"Id": 6, "Activo": true, "Pyme": true,
	}
	crud.datosIdentificacion = []map[string]any{{
		"Id": 901, "TerceroId": map[string]any{"Id": 320522},
		"TipoDocumentoId": map[string]any{"Id": 7, "CodigoAbreviacion": "NIT"},
		"Numero":          "900123456", "Activo": true,
	}}
	servicio := servicioConsultaPrueba(t, crud)

	resultado, err := servicio.Consultar(context.Background(),
		models.ConsultaProveedorRequest{TerceroId: 320522})
	if err != nil {
		t.Fatalf("Consultar: %v", err)
	}
	if resultado.Data["TipoProveedor"] != "JURIDICA" {
		t.Errorf("TipoProveedor = %v", resultado.Data["TipoProveedor"])
	}
	if resultado.Data["ProveedorJuridico"] == nil {
		t.Errorf("ProveedorJuridico ausente")
	}
	avance := resultado.Data["Avance"].(models.AvanceProveedor)
	if avance.Dominio2 {
		t.Errorf("Dominio2 no debe estar completo sin representación: %+v", avance)
	}
}

func contieneFaltante(faltantes []string, buscado string) bool {
	for _, faltante := range faltantes {
		if faltante == buscado {
			return true
		}
	}
	return false
}
