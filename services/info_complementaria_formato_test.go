package services

import (
	"reflect"
	"testing"
)

func TestValorPersistidoInfoComplementaria(t *testing.T) {
	direccion := map[string]any{"Via": "CALLE", "Direccion": "CALLE 10 # 20 - 30"}
	casos := []struct {
		nombre   string
		codigo   string
		grupo    string
		valor    any
		esperado any
	}{
		{"hijos verdadero", "HIJOS", "Grupo_9", true, map[string]any{"value": "Si"}},
		{"hijos falso", "HIJOS", "Grupo_9", false, map[string]any{"value": "No"}},
		{"personas a cargo", "PERSONAS_A_CARGO", "Grupo_9", false, map[string]any{"value": "No"}},
		{"numero hijos", "NUMERO_HIJOS", "Grupo_9", 2, map[string]any{"value": 2}},
		{"lugar residencia", "LUGAR_RESIDENCIA", "Grupo_10", 824, map[string]any{"value": "824"}},
		{"direccion", "DIRECCIÓN", "Grupo_10", direccion, map[string]any{"dato": direccion}},
		{"discapacidad", "DISCAPACIDAD", "INFO_BASICA", "NO APLICA", map[string]any{"value": "NO APLICA"}},
		{"eps", "EPS", "V", 429, map[string]any{"dato": 429}},
		{"autorizacion giro", "AUTORIZACION_GIRO", "PROVEEDOR_NATURAL", true, map[string]any{"dato": true}},
		{"aplica rup", "APLICA_RUP", "PROVEEDOR_NATURAL", false, map[string]any{"dato": false}},
		{"sitio web", "SITIO_WEB", "PROVEEDOR_NATURAL", "https://ejemplo.test", map[string]any{"dato": "https://ejemplo.test"}},
		{"tipo conformacion", "TIPO_CONF_CUENTA", "PROVEEDOR_JURIDICO", "INDIVIDUAL_PRINCIPAL", map[string]any{"dato": "INDIVIDUAL_PRINCIPAL"}},
		{"calidad gran contribuyente", "CALIDAD_GRAN_CONTRIB", "PROVEEDOR_JURIDICO", "NO", map[string]any{"dato": "NO"}},
		{"cargo representante", "CARGO_REPRESENTANTE", "PROVEEDOR_JURIDICO", 24, map[string]any{"dato": 24}},
		{"opcion", "MASCULINO", "Grupo_6", "", ""},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			obtenido := valorPersistidoInfoComplementaria(caso.codigo, caso.grupo, caso.valor)
			if !reflect.DeepEqual(obtenido, caso.esperado) {
				t.Fatalf("persistido = %#v, esperado %#v", obtenido, caso.esperado)
			}
		})
	}
}

func TestValorLogicoInfoComplementaria(t *testing.T) {
	direccion := map[string]any{"Via": "CALLE", "Direccion": "CALLE 10 # 20 - 30"}
	casos := []struct {
		nombre   string
		codigo   string
		grupo    string
		valor    any
		esperado any
	}{
		{"hijos no", "HIJOS", "Grupo_9", map[string]any{"value": "No"}, false},
		{"hijos si", "HIJOS", "Grupo_9", map[string]any{"value": "Si"}, true},
		{"hijos legado minuscula", "HIJOS", "Grupo_9", map[string]any{"value": "no"}, false},
		{"numero hijos", "NUMERO_HIJOS", "Grupo_9", map[string]any{"value": float64(2)}, int64(2)},
		{"lugar residencia", "LUGAR_RESIDENCIA", "Grupo_10", map[string]any{"value": "824"}, int64(824)},
		{"direccion envuelta", "DIRECCIÓN", "Grupo_10", map[string]any{"dato": direccion}, direccion},
		{"eps", "EPS", "V", map[string]any{"dato": float64(429)}, float64(429)},
		{"autorizacion giro", "AUTORIZACION_GIRO", "PROVEEDOR_NATURAL", map[string]any{"dato": true}, true},
		{"opcion", "MASCULINO", "Grupo_6", "", ""},
		{"direccion antigua", "DIRECCIÓN", "Grupo_10", map[string]any{"address": "Cl 24F 101B 15"}, map[string]any{"address": "Cl 24F 101B 15"}},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			obtenido := valorLogicoInfoComplementaria(caso.codigo, caso.grupo, caso.valor)
			if !reflect.DeepEqual(obtenido, caso.esperado) {
				t.Fatalf("logico = %#v, esperado %#v", obtenido, caso.esperado)
			}
		})
	}
}
