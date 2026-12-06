package services

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/udistrital/agora_mid/models"
	"github.com/udistrital/agora_mid/responses"
)

const (
	endpointDatosIdentificacionConsulta = "/v1/datos_identificacion"
	maxItemsConsultaProveedor           = 100
)

var camposConsultaProveedor = map[string]struct{}{
	"TerceroId":                   {},
	"TipoProveedor":               {},
	"DatosBasicos":                {},
	"DatosIdentificacion":         {},
	"Proveedor":                   {},
	"InfoComplementariaTercero":   {},
	"ProveedorNatural":            {},
	"ProveedorJuridico":           {},
	"Representacion":              {},
	"Representante":               {},
	"PerfilProveedor":             {},
	"Contacto":                    {},
	"ContactoPago":                {},
	"ActividadEconomicaProveedor": {},
	"CuentaBancaria":              {},
	"DescripcionPortafolio":       {},
	"Consentimiento":              {},
	"Avance":                      {},
}

// CatalogosConsultaProveedor resuelve códigos de info complementaria.
type CatalogosConsultaProveedor interface {
	InfoComplementariaPorID(ctx context.Context, id int64) (InfoComplementariaResuelta, bool, error)
}

// ParametrosConsultaProveedor resuelve códigos de parámetros.
type ParametrosConsultaProveedor interface {
	ParametroPorID(ctx context.Context, id int64) (codigo string, existe bool, err error)
}

type ConsultaProveedorConfig struct {
	TipoProveedorNatural  int
	TipoProveedorJuridico int
}

// ConsultaProveedorService arma la consulta agregada del proveedor.
type ConsultaProveedorService struct {
	Catalogos  CatalogosConsultaProveedor
	Parametros ParametrosConsultaProveedor
	Config     ConsultaProveedorConfig
}

// ConsultaProveedorResult agrupa el árbol agregado y los avisos.
type ConsultaProveedorResult struct {
	Data   map[string]any
	Avisos []responses.RelationError
}

type ConsultaProveedorError struct {
	StatusCode int
	Message    string
	Cause      error
}

func (e *ConsultaProveedorError) Error() string { return e.Message }
func (e *ConsultaProveedorError) Unwrap() error { return e.Cause }

func NewConsultaProveedorService(
	catalogos CatalogosConsultaProveedor,
	parametros ParametrosConsultaProveedor,
	config ConsultaProveedorConfig,
) ConsultaProveedorService {
	if config.TipoProveedorNatural <= 0 {
		config.TipoProveedorNatural = 1
	}
	if config.TipoProveedorJuridico <= 0 {
		config.TipoProveedorJuridico = 2
	}
	return ConsultaProveedorService{
		Catalogos:  catalogos,
		Parametros: parametros,
		Config:     config,
	}
}

// Consultar devuelve el árbol agregado y el avance estructural del proveedor.
func (s ConsultaProveedorService) Consultar(
	ctx context.Context,
	req models.ConsultaProveedorRequest,
) (ConsultaProveedorResult, error) {
	resultado := ConsultaProveedorResult{
		Data:   map[string]any{},
		Avisos: []responses.RelationError{},
	}
	fallar := func(err error) (ConsultaProveedorResult, error) {
		return resultado, err
	}

	if s.Catalogos == nil || s.Parametros == nil {
		return fallar(errorConsultaProveedor(500,
			"El servicio de consulta no tiene configurados los catálogos", nil))
	}
	buscarPorTercero := req.TerceroId > 0
	buscarPorProveedor := req.ProveedorId > 0
	buscarPorDocumento := req.TipoDocumentoId > 0 && strings.TrimSpace(req.Numero) != ""
	modos := 0
	if buscarPorTercero {
		modos++
	}
	if buscarPorProveedor {
		modos++
	}
	if buscarPorDocumento {
		modos++
	}
	if modos != 1 {
		return fallar(errorConsultaProveedor(400,
			"Debe indicar TerceroId, ProveedorId o la pareja TipoDocumentoId + Numero, pero solo una", nil))
	}
	if err := validarCamposConsulta(req.Fields); err != nil {
		return fallar(err)
	}

	var tercero map[string]any
	var proveedor map[string]any
	var avisoProveedor *responses.RelationError
	var terceroID int64
	var err error

	if buscarPorProveedor {
		encontrado, err := s.consultarProveedorPorID(ctx, req.ProveedorId)
		if err != nil {
			return fallar(err)
		}
		proveedor = encontrado
		terceroID = idDeRelacion(proveedor["TerceroId"])
		if terceroID <= 0 {
			return fallar(errorDependenciaConsulta(ctx,
				errors.New("el proveedor no contiene un TerceroId válido")))
		}
		encontradoTercero, err := s.consultarTerceroConsulta(ctx, terceroID)
		if err != nil {
			return fallar(err)
		}
		tercero = encontradoTercero
	} else {
		if buscarPorTercero {
			encontrado, err := s.consultarTerceroConsulta(ctx, req.TerceroId)
			if err != nil {
				return fallar(err)
			}
			tercero = encontrado
		} else {
			encontrado, aviso, err := s.resolverTerceroPorDocumento(ctx, req.TipoDocumentoId, req.Numero)
			if err != nil {
				return fallar(err)
			}
			tercero = encontrado
			if aviso != nil {
				resultado.Avisos = append(resultado.Avisos, *aviso)
			}
		}
		terceroID = idDeMapa(tercero)
		proveedor, avisoProveedor, err = s.resolverProveedorConsulta(ctx, terceroID)
		if err != nil {
			return fallar(err)
		}
		if avisoProveedor != nil {
			resultado.Avisos = append(resultado.Avisos, *avisoProveedor)
		}
	}

	resultado.Data["TerceroId"] = terceroID
	terceroActivo, _ := tercero["Activo"].(bool)
	resultado.Data["DatosBasicos"] = datosBasicosConsulta(tercero)

	identificaciones, err := s.listarIdentificaciones(ctx, terceroID)
	if err != nil {
		return fallar(err)
	}
	resultado.Data["DatosIdentificacion"] = identificaciones

	info, err := s.listarInfoComplementaria(ctx, terceroID)
	if err != nil {
		return fallar(err)
	}
	resultado.Data["InfoComplementariaTercero"] = info

	tipoProveedor := ""
	var proveedorNatural map[string]any
	var proveedorJuridico map[string]any
	var representacion map[string]any
	var representante map[string]any
	var perfiles []map[string]any
	var contactos []map[string]any
	var contactoPago map[string]any
	var actividades []map[string]any
	var cuentas []map[string]any

	if proveedor != nil {
		proveedorID := idDeMapa(proveedor)
		tipoID := int(idDeRelacion(proveedor["TipoProveedor"]))
		switch tipoID {
		case s.Config.TipoProveedorNatural:
			tipoProveedor = "NATURAL"
		case s.Config.TipoProveedorJuridico:
			tipoProveedor = "JURIDICA"
		}
		resultado.Data["Proveedor"] = proveedorConsulta(proveedor)

		switch tipoProveedor {
		case "NATURAL":
			proveedorNatural, err = s.consultarDetalleNatural(ctx, proveedorID)
			if err != nil {
				return fallar(err)
			}
		case "JURIDICA":
			proveedorJuridico, err = s.consultarDetalleJuridico(ctx, proveedorID)
			if err != nil {
				return fallar(err)
			}
		}

		perfiles, err = s.listarPerfiles(ctx, proveedorID)
		if err != nil {
			return fallar(err)
		}
		contactos, err = s.listarContactos(ctx, proveedorID)
		if err != nil {
			return fallar(err)
		}
		contactos, contactoPago = separarContactoPago(contactos)
		actividades, err = s.listarActividades(ctx, proveedorID)
		if err != nil {
			return fallar(err)
		}
		cuentas, err = s.listarCuentas(ctx, proveedorID)
		if err != nil {
			return fallar(err)
		}
		if tipoProveedor == "JURIDICA" {
			var avisoRep *responses.RelationError
			representacion, avisoRep, err = s.consultarRepresentacion(ctx, proveedorID)
			if err != nil {
				return fallar(err)
			}
			if avisoRep != nil {
				resultado.Avisos = append(resultado.Avisos, *avisoRep)
			}
			if representacion != nil {
				representante, err = s.consultarRepresentante(ctx, representacion)
				if err != nil {
					return fallar(err)
				}
			}
		}
	}

	resultado.Data["TipoProveedor"] = nil
	if tipoProveedor != "" {
		resultado.Data["TipoProveedor"] = tipoProveedor
	}
	if proveedor != nil {
		resultado.Data["Proveedor"] = proveedorConsulta(proveedor)
		resultado.Data["DescripcionPortafolio"] = cadenaCuenta(proveedor["DescripcionPortafolio"])
		resultado.Data["Consentimiento"] = proveedor["Consentimiento"]
	} else {
		resultado.Data["DescripcionPortafolio"] = nil
		resultado.Data["Consentimiento"] = nil
	}
	resultado.Data["ProveedorNatural"] = proveedorNatural
	resultado.Data["ProveedorJuridico"] = proveedorJuridico
	resultado.Data["Representacion"] = representacion
	resultado.Data["Representante"] = representante
	resultado.Data["PerfilProveedor"] = perfiles
	resultado.Data["Contacto"] = contactos
	resultado.Data["ContactoPago"] = contactoPago
	resultado.Data["ActividadEconomicaProveedor"] = actividades
	resultado.Data["CuentaBancaria"] = cuentas

	avance := calcularAvanceConsulta(
		terceroActivo,
		identificaciones,
		proveedor,
		tipoProveedor,
		proveedorNatural,
		proveedorJuridico,
		representacion,
		info,
		perfiles,
		contactos,
		actividades,
		cuentas,
		contactoPago,
		resultado.Data["DescripcionPortafolio"],
		resultado.Data["Consentimiento"],
	)
	resultado.Data["Avance"] = avance

	if len(req.Fields) > 0 {
		resultado.Data = filtrarCamposConsulta(resultado.Data, req.Fields)
	}
	return resultado, nil
}

func validarCamposConsulta(fields []string) error {
	for _, campo := range fields {
		if _, ok := camposConsultaProveedor[campo]; !ok {
			return errorConsultaProveedor(400,
				fmt.Sprintf("El campo %q no está soportado en la consulta", campo), nil)
		}
	}
	return nil
}

func filtrarCamposConsulta(data map[string]any, fields []string) map[string]any {
	filtrado := map[string]any{
		"TerceroId":     data["TerceroId"],
		"TipoProveedor": data["TipoProveedor"],
		"Avance":        data["Avance"],
	}
	for _, campo := range fields {
		if campo == "TerceroId" || campo == "TipoProveedor" || campo == "Avance" {
			continue
		}
		if valor, ok := data[campo]; ok {
			filtrado[campo] = valor
		}
	}
	return filtrado
}

func (s ConsultaProveedorService) consultarTerceroConsulta(
	ctx context.Context,
	terceroID int64,
) (map[string]any, error) {
	if terceroID <= 0 {
		return nil, errorConsultaProveedor(400, "TerceroId debe ser positivo", nil)
	}
	var tercero map[string]any
	ok, status, err := GetOne(ctx, fmt.Sprintf("/v1/tercero/%d", terceroID), &tercero)
	if err != nil {
		return nil, errorLecturaConsulta(ctx, status, "No fue posible consultar el tercero", err)
	}
	if !ok {
		return nil, errorLecturaConsulta(ctx, status, "No fue posible consultar el tercero", nil)
	}
	tercero = desenvolverData(tercero)
	if idDeMapa(tercero) != terceroID {
		return nil, errorDependenciaConsulta(ctx,
			errors.New("la respuesta del tercero no contiene el Id esperado"))
	}
	return tercero, nil
}

func (s ConsultaProveedorService) consultarProveedorPorID(
	ctx context.Context,
	proveedorID int64,
) (map[string]any, error) {
	if proveedorID <= 0 {
		return nil, errorConsultaProveedor(400,
			"ProveedorId debe ser un entero positivo", nil)
	}
	var proveedor map[string]any
	ok, status, err := GetOneProveedores(ctx,
		fmt.Sprintf("%s/%d", endpointProveedor, proveedorID), &proveedor)
	if err != nil {
		if status == 404 {
			return nil, errorConsultaProveedor(404,
				"No existe un proveedor con el Id indicado", nil)
		}
		return nil, errorLecturaConsulta(ctx, status,
			"No fue posible consultar el proveedor", err)
	}
	if !ok {
		if status == 404 {
			return nil, errorConsultaProveedor(404,
				"No existe un proveedor con el Id indicado", nil)
		}
		return nil, errorLecturaConsulta(ctx, status,
			"No fue posible consultar el proveedor", nil)
	}
	proveedor = desenvolverData(proveedor)
	if idDeMapa(proveedor) != proveedorID {
		return nil, errorDependenciaConsulta(ctx,
			errors.New("la respuesta del proveedor no contiene el Id esperado"))
	}
	return proveedor, nil
}

func (s ConsultaProveedorService) resolverTerceroPorDocumento(
	ctx context.Context,
	tipoDocumentoID int64,
	numero string,
) (map[string]any, *responses.RelationError, error) {
	numero = strings.TrimSpace(numero)
	if tipoDocumentoID <= 0 || numero == "" {
		return nil, nil, errorConsultaProveedor(400,
			"TipoDocumentoId y Numero son obligatorios para buscar por documento", nil)
	}
	filtros := url.Values{
		"query": {
			fmt.Sprintf("Numero:%s,TipoDocumentoId:%d,Activo:true", numero, tipoDocumentoID),
		},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"10"},
	}
	var registros []map[string]any
	ok, status, err := GetAll(ctx, endpointDatosIdentificacionConsulta, filtros, &registros)
	if err != nil {
		return nil, nil, errorDependenciaConsulta(ctx, err)
	}
	if !ok {
		return nil, nil, errorDependenciaConsulta(ctx,
			fmt.Errorf("consulta de datos_identificacion con estado %d", status))
	}
	activos := make([]map[string]any, 0, len(registros))
	for _, registro := range registros {
		registro = desenvolverData(registro)
		if activo, ok := registro["Activo"].(bool); ok && activo {
			activos = append(activos, registro)
		}
	}
	if len(activos) == 0 {
		return nil, nil, errorConsultaProveedor(404,
			"No existe un tercero con el documento indicado", nil)
	}
	var aviso *responses.RelationError
	if len(activos) > 1 {
		aviso = &responses.RelationError{
			Path:    "DatosIdentificacion",
			Service: "terceros_crud",
			Message: "Se encontraron varias identificaciones activas; se usó la de menor Id",
			Kind:    "ambiguous_match",
		}
	}
	terceroID := idDeRelacion(activos[0]["TerceroId"])
	if terceroID <= 0 {
		return nil, nil, errorDependenciaConsulta(ctx,
			errors.New("la identificación no contiene TerceroId"))
	}
	tercero, err := s.consultarTerceroConsulta(ctx, terceroID)
	if err != nil {
		return nil, nil, err
	}
	return tercero, aviso, nil
}

func (s ConsultaProveedorService) listarIdentificaciones(
	ctx context.Context,
	terceroID int64,
) ([]map[string]any, error) {
	filtros := url.Values{
		"query":  {fmt.Sprintf("TerceroId:%d,Activo:true", terceroID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {fmt.Sprintf("%d", maxItemsConsultaProveedor)},
	}
	var registros []map[string]any
	ok, status, err := GetAll(ctx, endpointDatosIdentificacionConsulta, filtros, &registros)
	if err != nil {
		return nil, errorDependenciaConsulta(ctx, err)
	}
	if !ok {
		return nil, errorDependenciaConsulta(ctx,
			fmt.Errorf("consulta de datos_identificacion con estado %d", status))
	}
	salida := make([]map[string]any, 0, len(registros))
	for _, registro := range registros {
		registro = desenvolverData(registro)
		if activo, ok := registro["Activo"].(bool); ok && activo {
			salida = append(salida, map[string]any{
				"Id":                 idDeMapa(registro),
				"TipoDocumentoId":    registro["TipoDocumentoId"],
				"Numero":             registro["Numero"],
				"DigitoVerificacion": registro["DigitoVerificacion"],
				"CiudadExpedicion":   registro["CiudadExpedicion"],
				"FechaExpedicion":    registro["FechaExpedicion"],
				"Activo":             true,
			})
		}
	}
	return salida, nil
}

func (s ConsultaProveedorService) listarInfoComplementaria(
	ctx context.Context,
	terceroID int64,
) ([]map[string]any, error) {
	filtros := url.Values{
		"query":  {fmt.Sprintf("TerceroId:%d,Activo:true", terceroID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {fmt.Sprintf("%d", maxItemsConsultaProveedor)},
	}
	var registros []map[string]any
	ok, status, err := GetAll(ctx, endpointInfoComplementariaTercero, filtros, &registros)
	if err != nil {
		return nil, errorDependenciaConsulta(ctx, err)
	}
	if !ok {
		return nil, errorDependenciaConsulta(ctx,
			fmt.Errorf("consulta de info_complementaria_tercero con estado %d", status))
	}
	salida := make([]map[string]any, 0, len(registros))
	for _, registro := range registros {
		registro = desenvolverData(registro)
		if activo, ok := registro["Activo"].(bool); !ok || !activo {
			continue
		}
		info := map[string]any{}
		codigo := ""
		grupo := ""
		if objeto, ok := registro["InfoComplementariaId"].(map[string]any); ok {
			info["InfoComplementariaId"] = idDeRelacion(objeto["Id"])
			codigo, _ = objeto["CodigoAbreviacion"].(string)
			info["CodigoInfoComplementaria"] = codigo
			info["TipoDeDato"] = objeto["TipoDeDato"]
			if grupoObjeto, ok := objeto["GrupoInfoComplementariaId"].(map[string]any); ok {
				grupo, _ = grupoObjeto["CodigoAbreviacion"].(string)
				info["CodigoGrupoInfoComplementaria"] = grupo
			}
		} else {
			info["InfoComplementariaId"] = idDeRelacion(registro["InfoComplementariaId"])
		}
		info["Id"] = idDeMapa(registro)
		info["Dato"] = valorLogicoInfoComplementaria(
			codigo, grupo, decodificarDato(registro["Dato"]),
		)
		info["Activo"] = true
		if padre := padreInfoComplementariaDe(registro); padre > 0 {
			info["InfoComplementariaTerceroPadreId"] = padre
		}
		salida = append(salida, info)
	}
	return salida, nil
}

func (s ConsultaProveedorService) resolverProveedorConsulta(
	ctx context.Context,
	terceroID int64,
) (map[string]any, *responses.RelationError, error) {
	filtros := url.Values{
		"query": {fmt.Sprintf("TerceroId:%d", terceroID)},
		"limit": {"10"},
	}
	var proveedores []map[string]any
	ok, status, err := GetAllProveedoresMapas(ctx, endpointProveedor, filtros, &proveedores)
	if err != nil {
		return nil, nil, errorDependenciaConsulta(ctx, err)
	}
	if !ok {
		return nil, nil, errorDependenciaConsulta(ctx,
			fmt.Errorf("consulta de proveedor con estado %d", status))
	}
	coincidencias := make([]map[string]any, 0, len(proveedores))
	for _, proveedor := range proveedores {
		proveedor = desenvolverData(proveedor)
		if idDeMapa(proveedor) <= 0 {
			continue
		}
		if idDeRelacion(proveedor["TerceroId"]) == terceroID {
			coincidencias = append(coincidencias, proveedor)
		}
	}
	if len(coincidencias) == 0 {
		return nil, nil, nil
	}
	var aviso *responses.RelationError
	if len(coincidencias) > 1 {
		aviso = &responses.RelationError{
			Path:    "Proveedor",
			Service: "gestion_proveedores_crud",
			Message: "El tercero tiene varios proveedores; se usó el de menor Id",
			Kind:    "ambiguous_match",
		}
	}
	return coincidencias[0], aviso, nil
}

func (s ConsultaProveedorService) consultarDetalleNatural(
	ctx context.Context,
	proveedorID int64,
) (map[string]any, error) {
	return s.consultarDetalleProveedor(ctx, endpointProveedorNatural, proveedorID)
}

func (s ConsultaProveedorService) consultarDetalleJuridico(
	ctx context.Context,
	proveedorID int64,
) (map[string]any, error) {
	return s.consultarDetalleProveedor(ctx, endpointProveedorJuridico, proveedorID)
}

func (s ConsultaProveedorService) consultarDetalleProveedor(
	ctx context.Context,
	endpoint string,
	proveedorID int64,
) (map[string]any, error) {
	var registro map[string]any
	ok, status, err := GetOneProveedores(ctx,
		fmt.Sprintf("%s/%d", endpoint, proveedorID), &registro)
	if err != nil && status != 404 {
		return nil, errorLecturaConsulta(ctx, status,
			"No fue posible consultar el detalle del proveedor", err)
	}
	if !ok {
		return nil, nil
	}
	registro = desenvolverData(registro)
	if idDeMapa(registro) != proveedorID {
		return nil, errorDependenciaConsulta(ctx,
			errors.New("la respuesta del detalle del proveedor no contiene el Id esperado"))
	}
	return registro, nil
}

func (s ConsultaProveedorService) listarPerfiles(
	ctx context.Context,
	proveedorID int64,
) ([]map[string]any, error) {
	registros, err := s.listarActivosProveedor(ctx, endpointPerfilProveedor, proveedorID)
	if err != nil {
		return nil, err
	}
	salida := make([]map[string]any, 0, len(registros))
	for _, registro := range registros {
		perfilID := idDeRelacion(registro["PerfilId"])
		item := map[string]any{
			"Id":       idDeMapa(registro),
			"PerfilId": perfilID,
			"Activo":   true,
		}
		if perfilID > 0 {
			if detalle, ok, err := s.Catalogos.InfoComplementariaPorID(ctx, perfilID); err == nil && ok {
				item["CodigoPerfil"] = detalle.Codigo
			}
		}
		salida = append(salida, item)
	}
	return salida, nil
}

func (s ConsultaProveedorService) listarContactos(
	ctx context.Context,
	proveedorID int64,
) ([]map[string]any, error) {
	registros, err := s.listarActivosProveedor(ctx, endpointContacto, proveedorID)
	if err != nil {
		return nil, err
	}
	salida := make([]map[string]any, 0, len(registros))
	for _, registro := range registros {
		canalID := idDeRelacion(registro["TipoCanalContactoId"])
		item := map[string]any{
			"Id":                  idDeMapa(registro),
			"TipoCanalContactoId": canalID,
			"Proposito":           registro["Proposito"],
			"ValorEspecifico":     registro["ValorEspecifico"],
			"NombreContacto":      registro["NombreContacto"],
			"Extension":           registro["Extension"],
			"Activo":              true,
		}
		if canalID > 0 {
			if codigo, ok, err := s.Parametros.ParametroPorID(ctx, canalID); err == nil && ok {
				item["CodigoTipoCanal"] = codigo
			}
		}
		salida = append(salida, item)
	}
	return salida, nil
}

func separarContactoPago(contactos []map[string]any) ([]map[string]any, map[string]any) {
	restantes := make([]map[string]any, 0, len(contactos))
	var pago map[string]any
	for _, contacto := range contactos {
		if strings.EqualFold(cadenaCuenta(contacto["Proposito"]), "PAGOS") {
			if pago == nil {
				pago = contacto
			}
			continue
		}
		restantes = append(restantes, contacto)
	}
	return restantes, pago
}

func (s ConsultaProveedorService) listarActividades(
	ctx context.Context,
	proveedorID int64,
) ([]map[string]any, error) {
	registros, err := s.listarActivosProveedor(ctx, endpointActividadEconomica, proveedorID)
	if err != nil {
		return nil, err
	}
	salida := make([]map[string]any, 0, len(registros))
	for _, registro := range registros {
		salida = append(salida, map[string]any{
			"Id":                   idDeMapa(registro),
			"ActividadEconomicaId": idDeRelacion(registro["ActividadEconomicaId"]),
			"Activo":               true,
		})
	}
	return salida, nil
}

func (s ConsultaProveedorService) listarCuentas(
	ctx context.Context,
	proveedorID int64,
) ([]map[string]any, error) {
	registros, err := s.listarActivosProveedor(ctx, endpointCuentaBancaria, proveedorID)
	if err != nil {
		return nil, err
	}
	salida := make([]map[string]any, 0, len(registros))
	for _, registro := range registros {
		entidadID := idDeRelacion(registro["EntidadBancariaId"])
		tipoID := idDeRelacion(registro["TipoCuentaId"])
		monto, _ := numeroFloat(registro["MontoCapitalAutorizado"])
		item := map[string]any{
			"Id":                     idDeMapa(registro),
			"EntidadBancariaId":      entidadID,
			"TipoCuentaId":           tipoID,
			"NumeroCuenta":           registro["NumeroCuenta"],
			"MontoCapitalAutorizado": monto,
			"ContactoId":             idDeRelacion(registro["ContactoId"]),
			"Activo":                 true,
		}
		if entidadID > 0 {
			if codigo, ok, err := s.Parametros.ParametroPorID(ctx, entidadID); err == nil && ok {
				item["CodigoEntidadBancaria"] = codigo
			}
		}
		if tipoID > 0 {
			if codigo, ok, err := s.Parametros.ParametroPorID(ctx, tipoID); err == nil && ok {
				item["CodigoTipoCuenta"] = codigo
			}
		}
		salida = append(salida, item)
	}
	return salida, nil
}

func (s ConsultaProveedorService) consultarRepresentacion(
	ctx context.Context,
	proveedorID int64,
) (map[string]any, *responses.RelationError, error) {
	registros, err := s.listarActivosProveedor(ctx, endpointRepresentacion, proveedorID)
	if err != nil {
		return nil, nil, err
	}
	if len(registros) == 0 {
		return nil, nil, nil
	}
	var aviso *responses.RelationError
	if len(registros) > 1 {
		aviso = &responses.RelationError{
			Path:    "Representacion",
			Service: "gestion_proveedores_crud",
			Message: "Se encontraron varias representaciones activas; se usó la de menor Id",
			Kind:    "ambiguous_match",
		}
	}
	registro := registros[0]
	return map[string]any{
		"Id":              idDeMapa(registro),
		"RepresentanteId": idDeRelacion(registro["RepresentanteId"]),
		"Activo":          true,
	}, aviso, nil
}

func (s ConsultaProveedorService) consultarRepresentante(
	ctx context.Context,
	representacion map[string]any,
) (map[string]any, error) {
	representanteID := idDeRelacion(representacion["RepresentanteId"])
	if representanteID <= 0 {
		return nil, nil
	}
	tercero, err := s.consultarTerceroConsulta(ctx, representanteID)
	if err != nil {
		return nil, err
	}
	identificaciones, err := s.listarIdentificaciones(ctx, representanteID)
	if err != nil {
		return nil, err
	}
	proveedor, _, err := s.resolverProveedorConsulta(ctx, representanteID)
	if err != nil {
		return nil, err
	}
	var natural map[string]any
	if proveedor != nil {
		natural, err = s.consultarDetalleNatural(ctx, idDeMapa(proveedor))
		if err != nil {
			return nil, err
		}
	}
	return map[string]any{
		"Tercero":             datosBasicosConsulta(tercero),
		"DatosIdentificacion": identificaciones,
		"Proveedor":           proveedorConsulta(proveedor),
		"ProveedorNatural":    natural,
	}, nil
}

func (s ConsultaProveedorService) listarActivosProveedor(
	ctx context.Context,
	endpoint string,
	proveedorID int64,
) ([]map[string]any, error) {
	filtros := url.Values{
		"query": {fmt.Sprintf("ProveedorId:%d,Activo:true", proveedorID)},
		"limit": {fmt.Sprintf("%d", maxItemsConsultaProveedor)},
	}
	var registros []map[string]any
	ok, status, err := GetAllProveedoresMapas(ctx, endpoint, filtros, &registros)
	if err != nil {
		return nil, errorDependenciaConsulta(ctx, err)
	}
	if !ok {
		return nil, errorDependenciaConsulta(ctx,
			fmt.Errorf("consulta de %s con estado %d", endpoint, status))
	}
	activos, _ := separarActivosProveedor(registros)
	return activos, nil
}

func datosBasicosConsulta(tercero map[string]any) map[string]any {
	if tercero == nil {
		return nil
	}
	return map[string]any{
		"Id":                  idDeMapa(tercero),
		"NombreCompleto":      tercero["NombreCompleto"],
		"PrimerNombre":        tercero["PrimerNombre"],
		"SegundoNombre":       tercero["SegundoNombre"],
		"PrimerApellido":      tercero["PrimerApellido"],
		"SegundoApellido":     tercero["SegundoApellido"],
		"LugarOrigen":         tercero["LugarOrigen"],
		"FechaNacimiento":     tercero["FechaNacimiento"],
		"Activo":              tercero["Activo"],
		"TipoContribuyenteId": tercero["TipoContribuyenteId"],
		"FechaCreacion":       tercero["FechaCreacion"],
		"FechaModificacion":   tercero["FechaModificacion"],
	}
}

func proveedorConsulta(proveedor map[string]any) map[string]any {
	if proveedor == nil {
		return nil
	}
	return map[string]any{
		"Id":                    idDeMapa(proveedor),
		"TipoProveedor":         idDeRelacion(proveedor["TipoProveedor"]),
		"DescripcionPortafolio": proveedor["DescripcionPortafolio"],
		"Consentimiento":        proveedor["Consentimiento"],
		"Activo":                proveedor["Activo"],
		"UsuarioCreacionId":     proveedor["UsuarioCreacionId"],
		"UsuarioModificacionId": proveedor["UsuarioModificacionId"],
		"FechaCreacion":         proveedor["FechaCreacion"],
		"FechaModificacion":     proveedor["FechaModificacion"],
	}
}

func calcularAvanceConsulta(
	terceroActivo bool,
	identificaciones []map[string]any,
	proveedor map[string]any,
	tipoProveedor string,
	proveedorNatural map[string]any,
	proveedorJuridico map[string]any,
	representacion map[string]any,
	info []map[string]any,
	perfiles []map[string]any,
	contactos []map[string]any,
	actividades []map[string]any,
	cuentas []map[string]any,
	contactoPago map[string]any,
	descripcion any,
	consentimiento any,
) models.AvanceProveedor {
	proveedorActivo := false
	if proveedor != nil {
		proveedorActivo, _ = proveedor["Activo"].(bool)
	}
	naturalActivo := false
	if proveedorNatural != nil {
		naturalActivo, _ = proveedorNatural["Activo"].(bool)
	}
	juridicoActivo := false
	if proveedorJuridico != nil {
		juridicoActivo, _ = proveedorJuridico["Activo"].(bool)
	}
	descripcionTexto := cadenaCuenta(descripcion)
	consentimientoValor, _ := consentimiento.(bool)

	detalle := map[string]bool{
		"Tercero":                     true,
		"TerceroActivo":               terceroActivo,
		"DatosIdentificacion":         len(identificaciones) > 0,
		"Proveedor":                   proveedor != nil,
		"ProveedorActivo":             proveedorActivo,
		"ProveedorNatural":            naturalActivo,
		"ProveedorJuridico":           juridicoActivo,
		"Representacion":              representacion != nil,
		"InfoComplementariaTercero":   len(info) > 0,
		"PerfilProveedor":             len(perfiles) > 0,
		"Contacto":                    len(contactos) > 0,
		"ActividadEconomicaProveedor": len(actividades) > 0,
		"DescripcionPortafolio":       descripcionTexto != "",
		"Consentimiento":              consentimientoValor,
		"CuentaBancaria":              len(cuentas) > 0,
		"ContactoPago":                contactoPago != nil,
	}

	dominio1 := detalle["TerceroActivo"] && detalle["DatosIdentificacion"]
	dominio2 := false
	faltantes := make([]string, 0, 12)
	agregarFaltante := func(clave string) {
		if !detalle[clave] {
			faltantes = append(faltantes, clave)
		}
	}
	agregarFaltante("TerceroActivo")
	agregarFaltante("DatosIdentificacion")
	agregarFaltante("Proveedor")
	agregarFaltante("ProveedorActivo")

	switch tipoProveedor {
	case "NATURAL":
		agregarFaltante("ProveedorNatural")
		agregarFaltante("InfoComplementariaTercero")
		agregarFaltante("PerfilProveedor")
		agregarFaltante("Contacto")
		agregarFaltante("ActividadEconomicaProveedor")
		agregarFaltante("DescripcionPortafolio")
		agregarFaltante("Consentimiento")
		dominio2 = detalle["ProveedorActivo"] && detalle["ProveedorNatural"] &&
			detalle["InfoComplementariaTercero"] && detalle["PerfilProveedor"] &&
			detalle["Contacto"] && detalle["ActividadEconomicaProveedor"] &&
			detalle["DescripcionPortafolio"] && detalle["Consentimiento"]
	case "JURIDICA":
		agregarFaltante("ProveedorJuridico")
		agregarFaltante("Representacion")
		agregarFaltante("InfoComplementariaTercero")
		agregarFaltante("Contacto")
		agregarFaltante("ActividadEconomicaProveedor")
		agregarFaltante("DescripcionPortafolio")
		agregarFaltante("Consentimiento")
		dominio2 = detalle["ProveedorActivo"] && detalle["ProveedorJuridico"] &&
			detalle["Representacion"] && detalle["InfoComplementariaTercero"] &&
			detalle["Contacto"] && detalle["ActividadEconomicaProveedor"] &&
			detalle["DescripcionPortafolio"] && detalle["Consentimiento"]
	default:
		agregarFaltante("TipoProveedor")
	}

	agregarFaltante("CuentaBancaria")
	agregarFaltante("ContactoPago")
	dominio3 := detalle["CuentaBancaria"] && detalle["ContactoPago"]

	completos := 0
	if dominio1 {
		completos++
	}
	if dominio2 {
		completos++
	}
	if dominio3 {
		completos++
	}
	return models.AvanceProveedor{
		Dominio1:   dominio1,
		Dominio2:   dominio2,
		Dominio3:   dominio3,
		Documentos: nil,
		Porcentaje: completos * 100 / 3,
		Faltantes:  faltantes,
		Detalle:    detalle,
	}
}

func errorConsultaProveedor(status int, mensaje string, causa error) *ConsultaProveedorError {
	return &ConsultaProveedorError{StatusCode: status, Message: mensaje, Cause: causa}
}

func errorLecturaConsulta(
	ctx context.Context,
	status int,
	mensaje string,
	causa error,
) *ConsultaProveedorError {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errorConsultaProveedor(504,
			"La consulta al servicio CRUD excedió el tiempo de espera", ctx.Err())
	}
	if status == 404 {
		return errorConsultaProveedor(404, mensaje, causa)
	}
	if causa == nil {
		causa = fmt.Errorf("servicio CRUD respondió con estado %d", status)
	}
	return errorConsultaProveedor(502, mensaje, causa)
}

func errorDependenciaConsulta(ctx context.Context, causa error) *ConsultaProveedorError {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errorConsultaProveedor(504,
			"La consulta al servicio CRUD excedió el tiempo de espera", ctx.Err())
	}
	return errorConsultaProveedor(502,
		"No fue posible completar la consulta al servicio CRUD", causa)
}
