package services

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/udistrital/agora_mid/models"
)

func infoComplementariaPorInfoID(fake *fakeCaracterizacion, infoID int64) map[string]any {
	for _, registro := range fake.info {
		if idDeRelacion(registro["InfoComplementariaId"]) == infoID {
			return registro
		}
	}
	return nil
}

func tieneEntidad(entidades []models.EntidadId, entidad string, id int64) bool {
	for _, item := range entidades {
		if item.Entidad == entidad && item.Id == id {
			return true
		}
	}
	return false
}

func TestCaracterizacionNaturalPersisteFormatosHistoricos(t *testing.T) {
	fake := nuevoFakeCaracterizacion()
	fake.terceros[101] = map[string]any{
		"Id": 101, "Activo": true,
		"TipoContribuyenteId": map[string]any{"Id": 1},
	}
	fake.proveedores[77] = map[string]any{
		"Id": 77, "TerceroId": 101, "TipoProveedor": 1, "Activo": true,
	}
	catalogos := &catalogosCaracterizacionFake{
		codigos: map[string]int64{
			"HIJOS": 45, "NUMERO_HIJOS": 46, "LUGAR_RESIDENCIA": 55,
			"EPS": 308, "APLICA_RUP": 486, "SITIO_WEB": 484,
			"DIRECCIÓN": 51, "DISCAPACIDAD": 303,
		},
		grupos: map[int64]string{
			45: "Grupo_9", 46: "Grupo_9", 55: "Grupo_10",
			308: "V", 486: "PROVEEDOR_NATURAL", 484: "PROVEEDOR_NATURAL",
			51: "Grupo_10", 303: "INFO_BASICA", 7: "Grupo_1",
		},
		detalles: map[int64]InfoComplementariaResuelta{
			7: {Id: 7, Codigo: "NO APLICA", CodigoGrupo: "Grupo_1", Activo: true},
		},
	}
	servicio := servicioCaracterizacionPrueba(t, fake, catalogos, nil)

	direccion := `{"PaisId":48,"DepartamentoId":260,"CiudadId":824,"ViaId":128058,` +
		`"Via":"CALLE","DetalleVia":"10","NumeroCruce":"20","PlacaPuerta":"30",` +
		`"InteriorId":null,"Interior":"","DetalleInterior":"","Direccion":"CALLE 10 # 20 - 30"}`

	resultado, err := servicio.Registrar(
		context.Background(),
		models.RegistroCaracterizacionNatural{
			InfoComplementariaTercero: []models.InfoComplementariaTerceroInput{
				{CodigoInfoComplementaria: ptrString("HIJOS"), CodigoGrupoInfoComplementaria: ptrString("Grupo_9"), Dato: json.RawMessage(`true`)},
				{CodigoInfoComplementaria: ptrString("NUMERO_HIJOS"), CodigoGrupoInfoComplementaria: ptrString("Grupo_9"), Dato: json.RawMessage(`2`)},
				{CodigoInfoComplementaria: ptrString("LUGAR_RESIDENCIA"), CodigoGrupoInfoComplementaria: ptrString("Grupo_10"), Dato: json.RawMessage(`824`)},
				{CodigoInfoComplementaria: ptrString("EPS"), CodigoGrupoInfoComplementaria: ptrString("V"), Dato: json.RawMessage(`429`)},
				{CodigoInfoComplementaria: ptrString("APLICA_RUP"), CodigoGrupoInfoComplementaria: ptrString("PROVEEDOR_NATURAL"), Dato: json.RawMessage(`false`)},
				{CodigoInfoComplementaria: ptrString("SITIO_WEB"), CodigoGrupoInfoComplementaria: ptrString("PROVEEDOR_NATURAL"), Dato: json.RawMessage(`"https://ejemplo.test"`)},
				{CodigoInfoComplementaria: ptrString("DIRECCIÓN"), CodigoGrupoInfoComplementaria: ptrString("Grupo_10"), Dato: json.RawMessage(direccion)},
				{CodigoInfoComplementaria: ptrString("DISCAPACIDAD"), CodigoGrupoInfoComplementaria: ptrString("INFO_BASICA"), Dato: json.RawMessage(`7`)},
			},
		},
		101, "update",
	)
	if err != nil {
		t.Fatalf("Registrar no debe fallar: %v", err)
	}
	if resultado.Parcial {
		t.Fatalf("no se esperaba fallo parcial: %+v", resultado.Avisos)
	}

	casos := []struct {
		codigo   string
		infoID   int64
		esperado any
	}{
		{"HIJOS", 45, map[string]any{"value": "Si"}},
		{"NUMERO_HIJOS", 46, map[string]any{"value": float64(2)}},
		{"LUGAR_RESIDENCIA", 55, map[string]any{"value": "824"}},
		{"EPS", 308, map[string]any{"dato": float64(429)}},
		{"APLICA_RUP", 486, map[string]any{"dato": false}},
		{"SITIO_WEB", 484, map[string]any{"dato": "https://ejemplo.test"}},
		{"DISCAPACIDAD", 303, map[string]any{"value": "NO APLICA"}},
	}
	for _, caso := range casos {
		registro := infoComplementariaPorInfoID(fake, caso.infoID)
		if registro == nil {
			t.Fatalf("%s no se persistió", caso.codigo)
		}
		obtenido := decodificarDato(registro["Dato"])
		if !datoIgual(obtenido, caso.esperado) {
			t.Fatalf("%s persistido = %#v, esperado %#v", caso.codigo, obtenido, caso.esperado)
		}
	}

	registroDireccion := infoComplementariaPorInfoID(fake, 51)
	if registroDireccion == nil {
		t.Fatal("DIRECCIÓN no se persistió")
	}
	envoltorio, ok := decodificarDato(registroDireccion["Dato"]).(map[string]any)
	if !ok {
		t.Fatalf("DIRECCIÓN no usa envoltorio: %#v", registroDireccion["Dato"])
	}
	if _, ok := envoltorio["dato"].(map[string]any); !ok {
		t.Fatalf("DIRECCIÓN no tiene la clave dato: %#v", envoltorio)
	}

	var discapacidad models.InfoComplementariaTerceroRegistrada
	for _, registrada := range resultado.Data.InfoComplementariaTercero {
		if registrada.InfoComplementariaId == 303 {
			discapacidad = registrada
			break
		}
	}
	if discapacidad.Dato != "NO APLICA" {
		t.Fatalf("respuesta DISCAPACIDAD = %#v, esperada NO APLICA", discapacidad.Dato)
	}
}

func TestCaracterizacionNaturalMigraFormatoYReutiliza(t *testing.T) {
	fake := nuevoFakeCaracterizacion()
	fake.terceros[101] = map[string]any{
		"Id": 101, "Activo": true,
		"TipoContribuyenteId": map[string]any{"Id": 1},
	}
	fake.proveedores[77] = map[string]any{
		"Id": 77, "TerceroId": 101, "TipoProveedor": 1, "Activo": true,
	}
	fake.info[200] = map[string]any{
		"Id": 200, "TerceroId": map[string]any{"Id": 101},
		"InfoComplementariaId": map[string]any{"Id": 21},
		"Dato":                 `false`, "Activo": true,
	}
	catalogos := &catalogosCaracterizacionFake{
		detalles: map[int64]InfoComplementariaResuelta{
			21: {Id: 21, Codigo: "HIJOS", CodigoGrupo: "Grupo_9", Activo: true},
		},
	}
	servicio := servicioCaracterizacionPrueba(t, fake, catalogos, nil)
	entrada := models.RegistroCaracterizacionNatural{
		InfoComplementariaTercero: []models.InfoComplementariaTerceroInput{{
			InfoComplementariaId: ptrInt64(21),
			Dato:                 json.RawMessage(`false`),
		}},
	}

	primero, err := servicio.Registrar(context.Background(), entrada, 101, "update")
	if err != nil {
		t.Fatalf("primer Registrar: %v", err)
	}
	if fake.info[200]["Dato"] != `{"value":"No"}` {
		t.Fatalf("no migró el formato: %+v", fake.info[200])
	}
	if !tieneEntidad(primero.Data.Resultado.Actualizados, "InfoComplementariaTercero", 200) {
		t.Fatalf("se esperaba actualización: %+v", primero.Data.Resultado)
	}

	segundo, err := servicio.Registrar(context.Background(), entrada, 101, "update")
	if err != nil {
		t.Fatalf("segundo Registrar: %v", err)
	}
	if fake.info[200]["Dato"] != `{"value":"No"}` {
		t.Fatalf("el segundo guardado cambió el formato: %+v", fake.info[200])
	}
	if !tieneEntidad(segundo.Data.Resultado.Reutilizados, "InfoComplementariaTercero", 200) {
		t.Fatalf("se esperaba reutilización: %+v", segundo.Data.Resultado)
	}
}
