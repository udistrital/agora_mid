package services

import (
	"fmt"
	"strconv"
	"strings"
)

// Los formatos de Dato no son uniformes en terceros_crud. Cada grupo histórico
// usa un envoltorio distinto y los consumidores externos dependen de él. Este
// archivo centraliza la traducción entre el valor lógico que usa el MID y la
// forma persistida que espera terceros_crud.

const (
	grupoInfoSocioeconomico = "GRUPO_9"
	grupoInfoResidencia     = "GRUPO_10"
	grupoInfoVacunacion     = "V"
)

func normalizarCodigoInfoComplementaria(valor string) string {
	return strings.ToUpper(strings.TrimSpace(valor))
}

func esCodigoBooleanoGrupo9(codigo string) bool {
	switch normalizarCodigoInfoComplementaria(codigo) {
	case "HIJOS", "CABEZA_FAMILIA", "PERSONAS_A_CARGO", "DECLARANTE_RENTA",
		"MIGRANTE", "VICTIMA_CONFLICTO", "PERSONA_PEP", "CUENTA_AFC",
		"REINCORPORADO", "PRIMERA_VINCULACIÓN":
		return true
	default:
		return false
	}
}

func esCodigoDireccion(codigo string) bool {
	switch normalizarCodigoInfoComplementaria(codigo) {
	case "DIRECCIÓN", "DIRECCION":
		return true
	default:
		return false
	}
}

// valorPersistidoInfoComplementaria devuelve el valor que se serializa en la
// columna dato de terceros_crud. No devuelve el string JSON: el llamador lo
// marshalea.
func valorPersistidoInfoComplementaria(codigo, grupo string, valor any) any {
	codigoNormalizado := normalizarCodigoInfoComplementaria(codigo)
	grupoNormalizado := normalizarCodigoInfoComplementaria(grupo)

	// Las opciones de selección única se guardan con Dato vacío.
	if esGrupoOpcionInfoComplementaria(strings.TrimSpace(grupo)) {
		return ""
	}

	switch codigoNormalizado {
	case "DISCAPACIDAD":
		// El valor lógico ya debe ser el código de la opción, por ejemplo
		// "NO APLICA" o "FISICA".
		return map[string]any{"value": valor}
	case "LUGAR_RESIDENCIA":
		// El histórico guarda el Id como string dentro de value.
		return map[string]any{"value": textoDeValor(valor)}
	case "DIRECCIÓN", "DIRECCION":
		return map[string]any{"dato": valor}
	}

	switch grupoNormalizado {
	case grupoInfoSocioeconomico:
		if esCodigoBooleanoGrupo9(codigoNormalizado) {
			if booleano, ok := valor.(bool); ok {
				if booleano {
					return map[string]any{"value": "Si"}
				}
				return map[string]any{"value": "No"}
			}
		}
		return map[string]any{"value": valor}
	case grupoInfoResidencia:
		return map[string]any{"value": valor}
	case grupoInfoVacunacion:
		return map[string]any{"dato": valor}
	default:
		// Los grupos nuevos del proveedor y los códigos no clasificados usan
		// el envoltorio dato.
		return map[string]any{"dato": valor}
	}
}

// valorLogicoInfoComplementaria desenvuelve un Dato almacenado en
// terceros_crud. Es tolerante con los formatos históricos y con los escalares
// que escribió el MID antes de este ajuste.
func valorLogicoInfoComplementaria(codigo, grupo string, valor any) any {
	mapa, ok := valor.(map[string]any)
	if !ok {
		return valor
	}

	if interno, ok := mapa["dato"]; ok {
		return interno
	}

	interno, ok := mapa["value"]
	if !ok {
		// Formatos históricos como {"address": "..."} no tienen envoltorio
		// conocido; se conservan tal cual.
		return mapa
	}

	codigoNormalizado := normalizarCodigoInfoComplementaria(codigo)
	switch {
	case esCodigoBooleanoGrupo9(codigoNormalizado):
		if booleano, ok := booleanoDesdeValor(interno); ok {
			return booleano
		}
		return interno
	case codigoNormalizado == "NUMERO_HIJOS", codigoNormalizado == "LUGAR_RESIDENCIA":
		if entero, ok := enteroDesdeValor(interno); ok {
			return entero
		}
		return interno
	default:
		return interno
	}
}

// datoEnvueltoConClave indica si el Dato ya usa un envoltorio con la clave
// indicada. Se usa para decidir si un objeto se puede fusionar sin perder el
// formato histórico.
func datoEnvueltoConClave(valor any, clave string) bool {
	mapa, ok := valor.(map[string]any)
	if !ok {
		return false
	}
	_, ok = mapa[clave]
	return ok
}

// valorFinalInfoComplementaria calcula el valor lógico y el valor persistido de
// una actualización. Solo DIRECCIÓN fusiona objetos, y solo cuando el registro
// existente ya usa el envoltorio dato.
func valorFinalInfoComplementaria(
	item planInfoComplementaria,
	registro map[string]any,
) (any, any) {
	existenteRaw := decodificarDato(registro["Dato"])
	existenteLogico := valorLogicoInfoComplementaria(item.codigo, item.codigoGrupo, existenteRaw)
	finalLogico := item.dato
	if esCodigoDireccion(item.codigo) && datoEnvueltoConClave(existenteRaw, "dato") {
		nuevoMapa, nuevoEsMapa := item.dato.(map[string]any)
		esExterior, _ := nuevoMapa["EsExterior"].(bool)
		if nuevoEsMapa && esExterior {
			// Una dirección del exterior reemplaza la anterior: no debe
			// conservar ciudad/vía colombianas de un registro previo.
			finalLogico = item.dato
		} else {
			finalLogico = fusionarDato(existenteLogico, item.dato)
		}
	}
	finalPersistido := valorPersistidoInfoComplementaria(item.codigo, item.codigoGrupo, finalLogico)
	return finalLogico, finalPersistido
}

// datoInfoComplementariaIgual exige que coincidan el valor lógico y la forma
// persistida. Así se migran los registros viejos que tienen el mismo valor pero
// otro formato.
func datoInfoComplementariaIgual(
	existenteRaw any,
	existenteLogico any,
	finalLogico any,
	finalPersistido any,
) bool {
	return datoIgual(existenteLogico, finalLogico) && datoIgual(existenteRaw, finalPersistido)
}

// padreInfoComplementariaDe lee el nombre que usa terceros_crud y, por
// compatibilidad, el nombre anterior del MID.
func padreInfoComplementariaDe(registro map[string]any) int64 {
	if padre, ok := registro["InfoCompleTerceroPadreId"]; ok && padre != nil {
		return idDeRelacion(padre)
	}
	if padre, ok := registro["InfoComplementariaTerceroPadreId"]; ok && padre != nil {
		return idDeRelacion(padre)
	}
	return 0
}

func textoDeValor(valor any) string {
	if texto, ok := valor.(string); ok {
		return strings.TrimSpace(texto)
	}
	return fmt.Sprint(valor)
}

func enteroDesdeValor(valor any) (int64, bool) {
	if entero, ok := datoEntero(valor); ok {
		return entero, true
	}
	if texto, ok := valor.(string); ok {
		entero, err := strconv.ParseInt(strings.TrimSpace(texto), 10, 64)
		if err == nil {
			return entero, true
		}
	}
	return 0, false
}

func booleanoDesdeValor(valor any) (bool, bool) {
	switch v := valor.(type) {
	case bool:
		return v, true
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "si", "sí", "true", "1":
			return true, true
		case "no", "false", "0":
			return false, true
		}
	}
	return false, false
}
