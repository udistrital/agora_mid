package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/udistrital/agora_mid/helper"
	"github.com/udistrital/agora_mid/models"
	"github.com/udistrital/agora_mid/responses"
)

const (
	endpointCuentaBancaria = "/v1/cuenta_bancaria"

	codigoInfoAutorizacionGiro = "AUTORIZACION_GIRO"
	codigoInfoTipoConfCuenta   = "TIPO_CONF_CUENTA"

	maxNumeroCuenta   = 50
	maxValorContacto  = 100
	maxNombreContacto = 100
	maxExtension      = 10
	maxNombreTitular  = 100
	maxMontoCapital   = 1e13
)

// CatalogosCuentaBancaria es la porción del catálogo de terceros que necesita
// el dominio 3.
type CatalogosCuentaBancaria interface {
	LugarExiste(ctx context.Context, id int64) (bool, error)
	ResolverInfoComplementaria(ctx context.Context, codigo, codigoGrupo string) (InfoComplementariaResuelta, bool, error)
}

// ParametrosCuentaBancaria es la porción de parametros_crud que usa el dominio 3.
type ParametrosCuentaBancaria interface {
	ParametroDeTipo(ctx context.Context, id int64, tipo string) (bool, error)
	ResolverParametroPorCodigo(ctx context.Context, codigo, tipo string) (id int64, existe bool, ambiguo bool, err error)
	ParametroPorID(ctx context.Context, id int64) (codigo string, existe bool, err error)
}

// CuentaBancariaConfig concentra los códigos estables del dominio 3. Los Ids
// cambian entre ambientes; los códigos no.
type CuentaBancariaConfig struct {
	TipoParametroEntidadBancaria string
	TipoParametroTipoCuenta      string
	TipoParametroCanalContacto   string
	CodigoCanalContactoPago      string
	PropositoContactoPago        string
	GrupoProveedorNatural        string
	GrupoProveedorJuridico       string
	TipoProveedorNatural         int
	TipoProveedorJuridico        int
	TipoContribuyenteNatural     int
	TipoContribuyenteJuridica    int
}

// CuentaBancariaService implementa el dominio 3 para natural y jurídica.
type CuentaBancariaService struct {
	Catalogos  CatalogosCuentaBancaria
	Parametros ParametrosCuentaBancaria
	Config     CuentaBancariaConfig
	mutex      *keyedMutex
}

// CuentaBancariaResult agrupa los datos materializados, los avisos
// informativos y si hubo fallo parcial.
type CuentaBancariaResult struct {
	Data    models.CuentaBancariaData
	Avisos  []responses.RelationError
	Parcial bool
}

// CuentaBancariaError describe un fallo del dominio 3 con su código HTTP.
type CuentaBancariaError struct {
	StatusCode int
	Message    string
	Cause      error
	Partial    bool
	Path       string
}

func (e *CuentaBancariaError) Error() string { return e.Message }

func (e *CuentaBancariaError) Unwrap() error { return e.Cause }

// NewCuentaBancariaService construye el servicio con defaults seguros.
func NewCuentaBancariaService(
	catalogos CatalogosCuentaBancaria,
	parametros ParametrosCuentaBancaria,
	config CuentaBancariaConfig,
) CuentaBancariaService {
	if strings.TrimSpace(config.TipoParametroEntidadBancaria) == "" {
		config.TipoParametroEntidadBancaria = "EB"
	}
	if strings.TrimSpace(config.TipoParametroTipoCuenta) == "" {
		config.TipoParametroTipoCuenta = "TCB"
	}
	if strings.TrimSpace(config.TipoParametroCanalContacto) == "" {
		config.TipoParametroCanalContacto = "MED_COMUNICACION"
	}
	if strings.TrimSpace(config.CodigoCanalContactoPago) == "" {
		config.CodigoCanalContactoPago = "EMAIL"
	}
	if strings.TrimSpace(config.PropositoContactoPago) == "" {
		config.PropositoContactoPago = "PAGOS"
	}
	if strings.TrimSpace(config.GrupoProveedorNatural) == "" {
		config.GrupoProveedorNatural = "PROVEEDOR_NATURAL"
	}
	if strings.TrimSpace(config.GrupoProveedorJuridico) == "" {
		config.GrupoProveedorJuridico = "PROVEEDOR_JURIDICO"
	}
	if config.TipoProveedorNatural <= 0 {
		config.TipoProveedorNatural = 1
	}
	if config.TipoProveedorJuridico <= 0 {
		config.TipoProveedorJuridico = 2
	}
	if config.TipoContribuyenteNatural <= 0 {
		config.TipoContribuyenteNatural = 1
	}
	if config.TipoContribuyenteJuridica <= 0 {
		config.TipoContribuyenteJuridica = 2
	}
	return CuentaBancariaService{
		Catalogos:  catalogos,
		Parametros: parametros,
		Config:     config,
		mutex:      newKeyedMutex(),
	}
}

func (s CuentaBancariaService) validarConfiguracion() error {
	if s.Catalogos == nil || s.Parametros == nil {
		return errorCuentaBancaria(500,
			"El servicio de cuentas bancarias no tiene configurados los catálogos", nil)
	}
	campos := map[string]string{
		"tipo de parámetro de entidad bancaria": s.Config.TipoParametroEntidadBancaria,
		"tipo de parámetro de tipo de cuenta":   s.Config.TipoParametroTipoCuenta,
		"tipo de parámetro de canal de pago":    s.Config.TipoParametroCanalContacto,
		"código de canal de pago":               s.Config.CodigoCanalContactoPago,
		"propósito del contacto de pago":        s.Config.PropositoContactoPago,
		"grupo de proveedor natural":            s.Config.GrupoProveedorNatural,
		"grupo de proveedor jurídico":           s.Config.GrupoProveedorJuridico,
	}
	for nombre, valor := range campos {
		if strings.TrimSpace(valor) == "" {
			return errorCuentaBancaria(500,
				"El servicio de cuentas bancarias no tiene configurado "+nombre, nil)
		}
	}
	return nil
}

// Registrar crea o actualiza la cuenta bancaria y el contacto de pago. El
// verbo distingue el POST (exige al menos una cuenta) del PUT (permite
// actualizaciones parciales).
func (s CuentaBancariaService) Registrar(
	ctx context.Context,
	terceroID int64,
	entrada models.RegistroCuentaBancaria,
	verbo string,
) (CuentaBancariaResult, error) {
	resultado := CuentaBancariaResult{
		Data:   nuevoResultadoCuenta(terceroID),
		Avisos: []responses.RelationError{},
	}
	fallar := func(err error) (CuentaBancariaResult, error) {
		var cuentaErr *CuentaBancariaError
		if errors.As(err, &cuentaErr) {
			copia := *cuentaErr
			copia.Partial = copia.Partial ||
				len(resultado.Data.Resultado.Creados)+len(resultado.Data.Resultado.Actualizados) > 0
			resultado.Parcial = copia.Partial
			return resultado, &copia
		}
		resultado.Parcial = len(resultado.Data.Resultado.Creados)+len(resultado.Data.Resultado.Actualizados) > 0
		return resultado, &CuentaBancariaError{
			StatusCode: 500,
			Message:    "Error interno al registrar la cuenta bancaria",
			Cause:      err,
			Partial:    resultado.Parcial,
		}
	}

	if err := s.validarConfiguracion(); err != nil {
		return fallar(err)
	}
	normalizarEntradaCuenta(&entrada)
	if err := validarEntradaCuentaBancaria(terceroID, entrada, verbo); err != nil {
		return fallar(err)
	}

	mutex := s.mutex
	if mutex == nil {
		mutex = newKeyedMutex()
	}
	unlock := mutex.lock(fmt.Sprintf("cuenta-bancaria:%d", terceroID))
	defer unlock()

	tercero, err := s.consultarTerceroCuenta(ctx, terceroID)
	if err != nil {
		return fallar(err)
	}

	proveedor, err := s.resolverProveedorCuenta(ctx, terceroID)
	if err != nil {
		return fallar(err)
	}
	proveedorID := idDeMapa(proveedor)
	resultado.Data.ProveedorId = proveedorID
	proveedorTipo := int(idDeRelacion(proveedor["TipoProveedor"]))
	if err := s.validarTipoProveedorCuenta(proveedorTipo, tercero); err != nil {
		return fallar(err)
	}

	nombreTercero := cadenaCuenta(tercero["NombreCompleto"])
	contactoPreparado, err := s.prepararContactoPago(ctx, entrada.ContactoPago, nombreTercero)
	if err != nil {
		return fallar(err)
	}

	catalogosCuentas := make([]catalogosCuenta, len(entrada.CuentaBancaria))
	for i, cuenta := range entrada.CuentaBancaria {
		resuelto, err := s.resolverCatalogosCuenta(ctx, cuenta)
		if err != nil {
			return fallar(err)
		}
		catalogosCuentas[i] = resuelto
	}

	planesInfo, err := s.prepararInfoCuenta(ctx, entrada, proveedorTipo)
	if err != nil {
		return fallar(err)
	}

	for i, cuenta := range entrada.CuentaBancaria {
		if cuenta.CiudadAperturaId == nil {
			continue
		}
		existe, err := s.Catalogos.LugarExiste(ctx, *cuenta.CiudadAperturaId)
		if err != nil {
			return fallar(errorDependenciaCuenta(ctx, err))
		}
		if !existe {
			return fallar(errorCuentaBancaria(400,
				fmt.Sprintf("CuentaBancaria[%d].CiudadAperturaId no existe o está inactivo", i), nil))
		}
	}

	resultado.Avisos = append(resultado.Avisos, avisosCamposNoPersistidos(entrada.CuentaBancaria)...)

	contactoPagoID := int64(0)
	if entrada.ContactoPago != nil {
		id, accion, aviso, err := s.materializarContactoPago(
			ctx, terceroID, proveedorID, contactoPreparado,
		)
		if id > 0 {
			contactoPagoID = id
			resultado.Data.ContactoPagoId = id
		}
		if aviso != nil {
			resultado.Avisos = append(resultado.Avisos, *aviso)
		}
		if err != nil {
			return fallar(err)
		}
		registrarResultado(&resultado.Data.Resultado, "Contacto", id, accion)
	}

	for i, cuenta := range entrada.CuentaBancaria {
		registrada, accion, aviso, err := s.materializarCuentaBancaria(
			ctx, terceroID, proveedorID, contactoPagoID, cuenta, catalogosCuentas[i],
		)
		if aviso != nil {
			resultado.Avisos = append(resultado.Avisos, *aviso)
		}
		if registrada.Id > 0 {
			resultado.Data.CuentaBancaria = append(resultado.Data.CuentaBancaria, registrada)
		}
		if err != nil {
			var cuentaErr *CuentaBancariaError
			if errors.As(err, &cuentaErr) {
				cuentaErr.Path = fmt.Sprintf("CuentaBancaria[%d]", i)
			}
			return fallar(err)
		}
		registrarResultado(&resultado.Data.Resultado, "CuentaBancaria", registrada.Id, accion)
	}

	for _, plan := range planesInfo {
		registrada, accion, aviso, err := s.escribirInfoCuenta(ctx, terceroID, plan)
		if aviso != nil {
			resultado.Avisos = append(resultado.Avisos, *aviso)
		}
		if registrada.Id > 0 {
			resultado.Data.InfoComplementariaTercero = append(
				resultado.Data.InfoComplementariaTercero, registrada,
			)
		}
		if err != nil {
			var cuentaErr *CuentaBancariaError
			if errors.As(err, &cuentaErr) {
				cuentaErr.Path = plan.codigo
			}
			return fallar(err)
		}
		registrarResultado(&resultado.Data.Resultado, plan.codigo, registrada.Id, accion)
	}

	return resultado, nil
}

func nuevoResultadoCuenta(terceroID int64) models.CuentaBancariaData {
	return models.CuentaBancariaData{
		TerceroId:      terceroID,
		CuentaBancaria: []models.CuentaBancariaRegistrada{},
		Resultado: models.Resultado{
			Creados:      []models.EntidadId{},
			Actualizados: []models.EntidadId{},
			Reutilizados: []models.EntidadId{},
		},
	}
}

func normalizarEntradaCuenta(entrada *models.RegistroCuentaBancaria) {
	entrada.TipoConformacionCuenta = strings.ToUpper(strings.TrimSpace(entrada.TipoConformacionCuenta))
	if entrada.ContactoPago != nil {
		entrada.ContactoPago.ValorEspecifico = strings.TrimSpace(entrada.ContactoPago.ValorEspecifico)
		entrada.ContactoPago.CodigoTipoCanalContacto = strings.ToUpper(strings.TrimSpace(entrada.ContactoPago.CodigoTipoCanalContacto))
		if entrada.ContactoPago.NombreContacto != nil {
			nombre := strings.TrimSpace(*entrada.ContactoPago.NombreContacto)
			entrada.ContactoPago.NombreContacto = &nombre
		}
		if entrada.ContactoPago.Extension != nil {
			extension := strings.TrimSpace(*entrada.ContactoPago.Extension)
			entrada.ContactoPago.Extension = &extension
		}
	}
	for i := range entrada.CuentaBancaria {
		cuenta := &entrada.CuentaBancaria[i]
		cuenta.NumeroCuenta = strings.TrimSpace(cuenta.NumeroCuenta)
		cuenta.CodigoEntidadBancaria = strings.ToUpper(strings.TrimSpace(cuenta.CodigoEntidadBancaria))
		cuenta.CodigoTipoCuenta = strings.ToUpper(strings.TrimSpace(cuenta.CodigoTipoCuenta))
		if cuenta.NombreTitular != nil {
			nombre := strings.TrimSpace(*cuenta.NombreTitular)
			cuenta.NombreTitular = &nombre
		}
	}
}

func validarEntradaCuentaBancaria(
	terceroID int64,
	entrada models.RegistroCuentaBancaria,
	verbo string,
) error {
	if terceroID <= 0 {
		return errorCuentaBancaria(400, "TerceroId debe ser un entero positivo", nil)
	}
	if verbo != helper.WriteVerbCreate && verbo != helper.WriteVerbUpdate {
		return errorCuentaBancaria(500, "Verbo de escritura inválido", nil)
	}
	if verbo == helper.WriteVerbCreate && len(entrada.CuentaBancaria) == 0 {
		return errorCuentaBancaria(400, "Debe incluir al menos una cuenta bancaria", nil)
	}
	for _, cuenta := range entrada.CuentaBancaria {
		if verbo == helper.WriteVerbCreate && cuenta.Activo != nil && !*cuenta.Activo {
			return errorCuentaBancaria(400,
				"Para desactivar una cuenta bancaria use PUT con el Id", nil)
		}
	}
	if verbo == helper.WriteVerbUpdate &&
		len(entrada.CuentaBancaria) == 0 &&
		entrada.ContactoPago == nil &&
		entrada.AutorizacionGiro == nil &&
		entrada.TipoConformacionCuenta == "" {
		return errorCuentaBancaria(400,
			"Debe incluir al menos una cuenta, el contacto de pago, la autorización de giro o el tipo de conformación", nil)
	}
	if entrada.TipoConformacionCuenta != "" &&
		!esTipoConformacionCuentaValido(entrada.TipoConformacionCuenta) {
		return errorCuentaBancaria(400,
			"TipoConformacionCuenta debe ser INDIVIDUAL_PRINCIPAL, CONJUNTA_MANCOMUNADA o CONSORCIO_UT", nil)
	}

	for i, cuenta := range entrada.CuentaBancaria {
		prefijo := fmt.Sprintf("CuentaBancaria[%d]", i)
		if cuenta.Id != nil && *cuenta.Id <= 0 {
			return errorCuentaBancaria(400, prefijo+".Id debe ser un entero positivo", nil)
		}
		if cuenta.Id == nil {
			if cuenta.EntidadBancariaId <= 0 && cuenta.CodigoEntidadBancaria == "" {
				return errorCuentaBancaria(400,
					prefijo+" requiere EntidadBancariaId o CodigoEntidadBancaria", nil)
			}
			if cuenta.TipoCuentaId <= 0 && cuenta.CodigoTipoCuenta == "" {
				return errorCuentaBancaria(400,
					prefijo+" requiere TipoCuentaId o CodigoTipoCuenta", nil)
			}
			if cuenta.NumeroCuenta == "" {
				return errorCuentaBancaria(400, prefijo+".NumeroCuenta es obligatorio", nil)
			}
		}
		if cuenta.EntidadBancariaId < 0 || cuenta.TipoCuentaId < 0 {
			return errorCuentaBancaria(400,
				prefijo+" no admite Ids negativos", nil)
		}
		if err := validarTextoFiltro(prefijo+".CodigoEntidadBancaria", cuenta.CodigoEntidadBancaria, maxNumeroCuenta, false); err != nil {
			return err
		}
		if err := validarTextoFiltro(prefijo+".CodigoTipoCuenta", cuenta.CodigoTipoCuenta, maxNumeroCuenta, false); err != nil {
			return err
		}
		if cuenta.NumeroCuenta != "" {
			if err := validarTextoFiltro(prefijo+".NumeroCuenta", cuenta.NumeroCuenta, maxNumeroCuenta, true); err != nil {
				return err
			}
		}
		if cuenta.MontoCapitalAutorizado != nil {
			if *cuenta.MontoCapitalAutorizado < 0 {
				return errorCuentaBancaria(400,
					prefijo+".MontoCapitalAutorizado no puede ser negativo", nil)
			}
			if *cuenta.MontoCapitalAutorizado >= maxMontoCapital {
				return errorCuentaBancaria(400,
					prefijo+".MontoCapitalAutorizado excede el máximo permitido", nil)
			}
		}
		if cuenta.ContactoId != nil && *cuenta.ContactoId <= 0 {
			return errorCuentaBancaria(400, prefijo+".ContactoId debe ser un entero positivo", nil)
		}
		if cuenta.NombreTitular != nil {
			if err := validarTextoLibre(prefijo+".NombreTitular", *cuenta.NombreTitular, maxNombreTitular, true); err != nil {
				return err
			}
		}
		if cuenta.CiudadAperturaId != nil && *cuenta.CiudadAperturaId <= 0 {
			return errorCuentaBancaria(400,
				prefijo+".CiudadAperturaId debe ser un entero positivo", nil)
		}
	}

	if entrada.ContactoPago != nil {
		contacto := entrada.ContactoPago
		if contacto.TipoCanalContactoId < 0 {
			return errorCuentaBancaria(400,
				"ContactoPago.TipoCanalContactoId no puede ser negativo", nil)
		}
		if err := validarTextoFiltro("ContactoPago.ValorEspecifico", contacto.ValorEspecifico, maxValorContacto, true); err != nil {
			return err
		}
		if err := validarTextoFiltro("ContactoPago.CodigoTipoCanalContacto", contacto.CodigoTipoCanalContacto, maxNumeroCuenta, false); err != nil {
			return err
		}
		if contacto.NombreContacto != nil {
			if err := validarTextoLibre("ContactoPago.NombreContacto", *contacto.NombreContacto, maxNombreContacto, true); err != nil {
				return err
			}
		}
		if contacto.Extension != nil {
			if err := validarTextoLibre("ContactoPago.Extension", *contacto.Extension, maxExtension, true); err != nil {
				return err
			}
		}
	}
	return nil
}

func validarTextoFiltro(campo, valor string, maximo int, obligatorio bool) error {
	if valor == "" {
		if obligatorio {
			return errorCuentaBancaria(400, campo+" es obligatorio", nil)
		}
		return nil
	}
	if utf8.RuneCountInString(valor) > maximo {
		return errorCuentaBancaria(400,
			fmt.Sprintf("%s no puede superar %d caracteres", campo, maximo), nil)
	}
	if strings.ContainsAny(valor, ",:") || contieneControl(valor) {
		return errorCuentaBancaria(400,
			campo+" no admite ',' ni ':' ni caracteres de control", nil)
	}
	return nil
}

func validarTextoLibre(campo, valor string, maximo int, permitirVacio bool) error {
	if valor == "" && !permitirVacio {
		return errorCuentaBancaria(400, campo+" es obligatorio", nil)
	}
	if utf8.RuneCountInString(valor) > maximo {
		return errorCuentaBancaria(400,
			fmt.Sprintf("%s no puede superar %d caracteres", campo, maximo), nil)
	}
	if contieneControl(valor) {
		return errorCuentaBancaria(400, campo+" no admite caracteres de control", nil)
	}
	return nil
}

func (s CuentaBancariaService) consultarTerceroCuenta(
	ctx context.Context,
	terceroID int64,
) (map[string]any, error) {
	var tercero map[string]any
	ok, status, err := GetOne(ctx, fmt.Sprintf("/v1/tercero/%d", terceroID), &tercero)
	if err != nil {
		return nil, errorLecturaCuenta(ctx, status, "No fue posible consultar el tercero", err)
	}
	if !ok {
		return nil, errorLecturaCuenta(ctx, status, "No fue posible consultar el tercero", nil)
	}
	tercero = desenvolverData(tercero)
	if idDeMapa(tercero) != terceroID {
		return nil, errorDependenciaCuenta(ctx,
			errors.New("la respuesta del tercero no contiene el identificador esperado"))
	}
	activo, existeActivo := tercero["Activo"].(bool)
	if !existeActivo {
		return nil, errorDependenciaCuenta(ctx,
			errors.New("la respuesta del tercero no contiene Activo"))
	}
	if !activo {
		return nil, errorCuentaBancaria(409, "El tercero está inactivo", nil)
	}
	if idDeRelacion(tercero["TipoContribuyenteId"]) <= 0 {
		return nil, errorDependenciaCuenta(ctx,
			errors.New("la respuesta del tercero no contiene TipoContribuyenteId"))
	}
	return tercero, nil
}

func (s CuentaBancariaService) resolverProveedorCuenta(
	ctx context.Context,
	terceroID int64,
) (map[string]any, error) {
	filtros := url.Values{
		"query": {fmt.Sprintf("TerceroId:%d", terceroID)},
		"limit": {"2"},
	}
	var proveedores []map[string]any
	ok, status, err := GetAllProveedoresMapas(ctx, "/v1/proveedor", filtros, &proveedores)
	if err != nil {
		return nil, errorDependenciaCuenta(ctx, err)
	}
	if !ok {
		return nil, errorDependenciaCuenta(ctx,
			fmt.Errorf("consulta de proveedor con estado %d", status))
	}
	coincidencias := make([]map[string]any, 0, 2)
	for _, proveedor := range proveedores {
		proveedor = desenvolverData(proveedor)
		if idDeMapa(proveedor) <= 0 {
			continue
		}
		if _, existeTercero := proveedor["TerceroId"]; !existeTercero {
			return nil, errorDependenciaCuenta(ctx,
				errors.New("la respuesta del proveedor no contiene TerceroId"))
		}
		if idDeRelacion(proveedor["TerceroId"]) != terceroID {
			continue
		}
		coincidencias = append(coincidencias, proveedor)
	}
	if len(coincidencias) == 0 {
		return nil, errorCuentaBancaria(404, "No existe un proveedor asociado al tercero", nil)
	}
	if len(coincidencias) > 1 {
		return nil, errorCuentaBancaria(409,
			"El tercero tiene más de un proveedor asociado; no es posible resolverlo de forma segura", nil)
	}
	proveedor := coincidencias[0]
	activo, existeActivo := proveedor["Activo"].(bool)
	if !existeActivo {
		return nil, errorDependenciaCuenta(ctx,
			errors.New("la respuesta del proveedor no contiene Activo"))
	}
	if !activo {
		return nil, errorCuentaBancaria(409,
			"El proveedor asociado al tercero está inactivo", nil)
	}
	if idDeRelacion(proveedor["TipoProveedor"]) <= 0 {
		return nil, errorDependenciaCuenta(ctx,
			errors.New("la respuesta del proveedor no contiene TipoProveedor"))
	}
	return proveedor, nil
}

func (s CuentaBancariaService) validarTipoProveedorCuenta(
	proveedorTipo int,
	tercero map[string]any,
) error {
	tipoContribuyente := int(idDeRelacion(tercero["TipoContribuyenteId"]))
	switch proveedorTipo {
	case s.Config.TipoProveedorNatural:
		if tipoContribuyente != s.Config.TipoContribuyenteNatural {
			return errorCuentaBancaria(409,
				"El proveedor natural no corresponde al tipo de contribuyente del tercero", nil)
		}
	case s.Config.TipoProveedorJuridico:
		if tipoContribuyente != s.Config.TipoContribuyenteJuridica {
			return errorCuentaBancaria(409,
				"El proveedor jurídico no corresponde al tipo de contribuyente del tercero", nil)
		}
	default:
		return errorCuentaBancaria(409,
			"El tipo de proveedor no es natural ni jurídico", nil)
	}
	return nil
}

type contactoPagoPreparado struct {
	canalID         int64
	canalCodigo     string
	valor           string
	nombre          string
	nombreExplicito bool
	extension       string
	tieneExtension  bool
}

func (s CuentaBancariaService) prepararContactoPago(
	ctx context.Context,
	entrada *models.ContactoPagoInput,
	nombreTercero string,
) (contactoPagoPreparado, error) {
	var preparado contactoPagoPreparado
	if entrada == nil {
		return preparado, nil
	}
	canalCodigo := entrada.CodigoTipoCanalContacto
	if entrada.TipoCanalContactoId <= 0 && canalCodigo == "" {
		canalCodigo = s.Config.CodigoCanalContactoPago
	}
	canalID, canalCodigo, err := s.resolverCatalogoCuenta(
		ctx,
		entrada.TipoCanalContactoId,
		canalCodigo,
		s.Config.TipoParametroCanalContacto,
		false,
	)
	if err != nil {
		return preparado, err
	}
	if canalID <= 0 || canalCodigo == "" {
		return preparado, errorCuentaBancaria(400,
			"ContactoPago requiere TipoCanalContactoId o CodigoTipoCanalContacto", nil)
	}
	if strings.EqualFold(canalCodigo, s.Config.CodigoCanalContactoPago) &&
		!emailValidoCuenta(entrada.ValorEspecifico) {
		return preparado, errorCuentaBancaria(400,
			"ContactoPago.ValorEspecifico no es un correo electrónico válido", nil)
	}
	nombre := nombreTercero
	nombreExplicito := false
	if entrada.NombreContacto != nil && strings.TrimSpace(*entrada.NombreContacto) != "" {
		nombre = *entrada.NombreContacto
		nombreExplicito = true
	}
	preparado = contactoPagoPreparado{
		canalID:         canalID,
		canalCodigo:     canalCodigo,
		valor:           entrada.ValorEspecifico,
		nombre:          nombre,
		nombreExplicito: nombreExplicito,
	}
	if entrada.Extension != nil {
		preparado.extension = *entrada.Extension
		preparado.tieneExtension = true
	}
	return preparado, nil
}

type catalogosCuenta struct {
	entidadID     int64
	entidadCodigo string
	tipoID        int64
	tipoCodigo    string
}

func (s CuentaBancariaService) resolverCatalogosCuenta(
	ctx context.Context,
	cuenta models.CuentaBancariaInput,
) (catalogosCuenta, error) {
	entidadID, entidadCodigo, err := s.resolverCatalogoCuenta(
		ctx,
		cuenta.EntidadBancariaId,
		cuenta.CodigoEntidadBancaria,
		s.Config.TipoParametroEntidadBancaria,
		cuenta.Id == nil,
	)
	if err != nil {
		return catalogosCuenta{}, err
	}
	tipoID, tipoCodigo, err := s.resolverCatalogoCuenta(
		ctx,
		cuenta.TipoCuentaId,
		cuenta.CodigoTipoCuenta,
		s.Config.TipoParametroTipoCuenta,
		cuenta.Id == nil,
	)
	if err != nil {
		return catalogosCuenta{}, err
	}
	return catalogosCuenta{
		entidadID:     entidadID,
		entidadCodigo: entidadCodigo,
		tipoID:        tipoID,
		tipoCodigo:    tipoCodigo,
	}, nil
}

func (s CuentaBancariaService) resolverCatalogoCuenta(
	ctx context.Context,
	id int64,
	codigo string,
	tipoParametro string,
	obligatorio bool,
) (int64, string, error) {
	codigo = strings.ToUpper(strings.TrimSpace(codigo))
	if id > 0 {
		existe, err := s.Parametros.ParametroDeTipo(ctx, id, tipoParametro)
		if err != nil {
			return 0, "", errorDependenciaCuenta(ctx, err)
		}
		if !existe {
			return 0, "", errorCuentaBancaria(400,
				fmt.Sprintf("El parámetro %d no existe, está inactivo o no es de tipo %s", id, tipoParametro), nil)
		}
		codigoParametro, activo, err := s.Parametros.ParametroPorID(ctx, id)
		if err != nil {
			return 0, "", errorDependenciaCuenta(ctx, err)
		}
		if !activo || codigoParametro == "" {
			return 0, "", errorCuentaBancaria(400,
				fmt.Sprintf("El parámetro %d no está activo o no tiene código", id), nil)
		}
		if codigo != "" && !strings.EqualFold(codigo, codigoParametro) {
			return 0, "", errorCuentaBancaria(400,
				fmt.Sprintf("El Id %d no corresponde al código %s", id, codigo), nil)
		}
		return id, codigoParametro, nil
	}
	if codigo == "" {
		if obligatorio {
			return 0, "", errorCuentaBancaria(400,
				fmt.Sprintf("Debe indicar un Id o código de tipo %s", tipoParametro), nil)
		}
		return 0, "", nil
	}
	idResuelto, existe, _, err := s.Parametros.ResolverParametroPorCodigo(ctx, codigo, tipoParametro)
	if err != nil {
		return 0, "", errorDependenciaCuenta(ctx, err)
	}
	if !existe {
		return 0, "", errorCuentaBancaria(400,
			fmt.Sprintf("El código %s no existe, está inactivo o no es de tipo %s", codigo, tipoParametro), nil)
	}
	return idResuelto, codigo, nil
}

func emailValidoCuenta(valor string) bool {
	valor = strings.TrimSpace(valor)
	if valor == "" {
		return false
	}
	direccion, err := mail.ParseAddress(valor)
	if err != nil || direccion.Address != valor {
		return false
	}
	partes := strings.Split(valor, "@")
	if len(partes) != 2 || partes[0] == "" {
		return false
	}
	return strings.Contains(partes[1], ".")
}

func (s CuentaBancariaService) materializarContactoPago(
	ctx context.Context,
	terceroID int64,
	proveedorID int64,
	entrada contactoPagoPreparado,
) (int64, string, *responses.RelationError, error) {
	// No se envían sortby/order: el CRUD de contacto responde 404 cuando se
	// combinan con un listado filtrado. GetAllProveedoresMapas ordena por Id.
	filtros := url.Values{
		"query": {
			fmt.Sprintf("ProveedorId:%d,TipoCanalContactoId:%d,Proposito:%s",
				proveedorID, entrada.canalID, s.Config.PropositoContactoPago),
		},
		"limit": {"10"},
	}
	var registros []map[string]any
	ok, status, err := GetAllProveedoresMapas(ctx, endpointContacto, filtros, &registros)
	if err != nil {
		return 0, "", nil, errorDependenciaCuenta(ctx, err)
	}
	if !ok {
		return 0, "", nil, errorDependenciaCuenta(ctx,
			fmt.Errorf("consulta de contacto con estado %d", status))
	}
	activos, inactivos := separarActivosProveedor(registros)
	var aviso *responses.RelationError
	if len(activos) > 1 {
		aviso = &responses.RelationError{
			Path:    "ContactoPago",
			Service: "gestion_proveedores_crud",
			Message: "Se encontraron varios contactos de pago activos para el mismo canal; se usó el primero",
			Kind:    "ambiguous_match",
		}
	}
	if len(activos) == 0 {
		if len(inactivos) > 0 {
			return 0, "", aviso, errorCuentaBancaria(409,
				"El contacto de pago está inactivo y no se puede reutilizar", nil)
		}
		payload := aplicarAuditoriaAlta(
			payloadContactoPago(terceroID, proveedorID, s.Config.PropositoContactoPago, entrada),
			terceroID,
		)
		payload["Activo"] = true
		var respuesta map[string]any
		ok, status, err := PostProveedores(ctx, endpointContacto, payload, &respuesta)
		if err != nil {
			return 0, "", aviso, errorEscrituraCuenta(ctx, status, err, "crear el contacto de pago")
		}
		if !ok {
			return 0, "", aviso, errorEscrituraCuenta(ctx, status,
				fmt.Errorf("el CRUD respondió con estado %d", status), "crear el contacto de pago")
		}
		id := idRespuestaCuenta(respuesta)
		if id <= 0 {
			return 0, "", aviso, errorCuentaBancaria(502,
				"La creación del contacto de pago no devolvió un Id utilizable",
				errors.New("la respuesta del CRUD no contiene Id"))
		}
		return id, "creado", aviso, nil
	}
	return s.actualizarContactoPago(
		ctx, terceroID, proveedorID, idDeMapa(activos[0]), s.Config.PropositoContactoPago, entrada, aviso,
	)
}

func (s CuentaBancariaService) actualizarContactoPago(
	ctx context.Context,
	terceroID int64,
	proveedorID int64,
	contactoID int64,
	proposito string,
	entrada contactoPagoPreparado,
	aviso *responses.RelationError,
) (int64, string, *responses.RelationError, error) {
	var registro map[string]any
	ok, status, err := GetOneProveedores(ctx, fmt.Sprintf("%s/%d", endpointContacto, contactoID), &registro)
	if err != nil {
		return contactoID, "", aviso, errorLecturaCuenta(ctx, status,
			"No fue posible consultar el contacto de pago", err)
	}
	if !ok {
		return contactoID, "", aviso, errorLecturaCuenta(ctx, status,
			"No fue posible consultar el contacto de pago", nil)
	}
	registro = desenvolverData(registro)
	if idDeMapa(registro) != contactoID {
		return contactoID, "", aviso, errorDependenciaCuenta(ctx,
			errors.New("la respuesta del contacto no contiene el identificador esperado"))
	}
	if idDeRelacion(registro["ProveedorId"]) != proveedorID {
		return contactoID, "", aviso, errorCuentaBancaria(409,
			"El contacto de pago no pertenece al proveedor asociado al tercero", nil)
	}
	activo, existeActivo := registro["Activo"].(bool)
	if !existeActivo {
		return contactoID, "", aviso, errorDependenciaCuenta(ctx,
			errors.New("la respuesta del contacto no contiene Activo"))
	}
	if !activo {
		return contactoID, "", aviso, errorCuentaBancaria(409,
			"El contacto de pago está inactivo", nil)
	}
	if !entrada.nombreExplicito {
		entrada.nombre = cadenaCuenta(registro["NombreContacto"])
	}
	if !entrada.tieneExtension {
		entrada.extension = cadenaCuenta(registro["Extension"])
		entrada.tieneExtension = true
	}
	if contactoPagoIgual(registro, proveedorID, proposito, entrada) &&
		idDeRelacion(registro["UsuarioModificacionId"]) == terceroID {
		return contactoID, "reutilizado", aviso, nil
	}
	payload := clonarPayload(registro)
	for clave, valor := range payloadContactoPago(terceroID, proveedorID, proposito, entrada) {
		payload[clave] = valor
	}
	aplicarUsuarioModificacion(payload, terceroID)
	var respuesta map[string]any
	ok, status, err = PutProveedores(ctx,
		fmt.Sprintf("%s/%d", endpointContacto, contactoID), payload, &respuesta)
	if err != nil {
		return contactoID, "", aviso, errorActualizacionCuenta(ctx, status, err,
			"el contacto de pago", "ContactoPago")
	}
	if !ok {
		return contactoID, "", aviso, errorActualizacionCuenta(ctx, status,
			fmt.Errorf("el CRUD respondió con estado %d", status),
			"el contacto de pago", "ContactoPago")
	}
	if id := idRespuestaCuenta(respuesta); id > 0 && id != contactoID {
		err := errorCuentaBancaria(502,
			"La respuesta de actualización del contacto de pago contiene un Id inesperado; no es posible confirmar el resultado",
			errors.New("el Id devuelto por el CRUD no coincide con el contacto solicitado"))
		err.Partial = true
		err.Path = "ContactoPago"
		return contactoID, "", aviso, err
	}
	return contactoID, "actualizado", aviso, nil
}

func payloadContactoPago(
	terceroID int64,
	proveedorID int64,
	proposito string,
	entrada contactoPagoPreparado,
) map[string]any {
	return aplicarUsuarioModificacion(map[string]any{
		"ProveedorId":         map[string]any{"Id": proveedorID},
		"TipoCanalContactoId": entrada.canalID,
		"Proposito":           proposito,
		"ValorEspecifico":     entrada.valor,
		"NombreContacto":      entrada.nombre,
		"Extension":           entrada.extension,
	}, terceroID)
}

func contactoPagoIgual(
	registro map[string]any,
	proveedorID int64,
	proposito string,
	entrada contactoPagoPreparado,
) bool {
	if idDeRelacion(registro["ProveedorId"]) != proveedorID ||
		idDeRelacion(registro["TipoCanalContactoId"]) != entrada.canalID ||
		cadenaCuenta(registro["Proposito"]) != proposito ||
		cadenaCuenta(registro["ValorEspecifico"]) != entrada.valor ||
		cadenaCuenta(registro["NombreContacto"]) != entrada.nombre {
		return false
	}
	if !entrada.tieneExtension {
		return cadenaCuenta(registro["Extension"]) == ""
	}
	return cadenaCuenta(registro["Extension"]) == entrada.extension
}

func (s CuentaBancariaService) materializarCuentaBancaria(
	ctx context.Context,
	terceroID int64,
	proveedorID int64,
	contactoPagoID int64,
	entrada models.CuentaBancariaInput,
	catalogos catalogosCuenta,
) (models.CuentaBancariaRegistrada, string, *responses.RelationError, error) {
	if entrada.Activo != nil && !*entrada.Activo {
		return s.desactivarCuentaBancaria(ctx, terceroID, proveedorID, entrada)
	}
	var registroExistente map[string]any
	var aviso *responses.RelationError

	if entrada.Id != nil {
		registro, err := s.consultarCuentaBancariaPorID(ctx, *entrada.Id, proveedorID)
		if err != nil {
			return models.CuentaBancariaRegistrada{}, "", nil, err
		}
		registroExistente = registro
	} else {
		if catalogos.entidadID <= 0 || catalogos.tipoID <= 0 || entrada.NumeroCuenta == "" {
			return models.CuentaBancariaRegistrada{}, "", nil, errorCuentaBancaria(400,
				"Cada cuenta requiere entidad, tipo y número válidos", nil)
		}
		filtros := url.Values{
			"query": {
				fmt.Sprintf("ProveedorId:%d,EntidadBancariaId:%d,TipoCuentaId:%d,NumeroCuenta:%s",
					proveedorID, catalogos.entidadID, catalogos.tipoID, entrada.NumeroCuenta),
			},
			"limit": {"2"},
		}
		var registros []map[string]any
		ok, status, err := GetAllProveedoresMapas(ctx, endpointCuentaBancaria, filtros, &registros)
		if err != nil {
			return models.CuentaBancariaRegistrada{}, "", nil, errorDependenciaCuenta(ctx, err)
		}
		if !ok {
			return models.CuentaBancariaRegistrada{}, "", nil, errorDependenciaCuenta(ctx,
				fmt.Errorf("consulta de cuenta bancaria con estado %d", status))
		}
		activos, inactivos := separarActivosProveedor(registros)
		if len(activos) > 1 {
			return models.CuentaBancariaRegistrada{}, "", nil, errorCuentaBancaria(409,
				"Hay varias cuentas bancarias con la misma identidad; no es posible resolverlas de forma segura", nil)
		}
		if len(activos) == 0 {
			if len(inactivos) > 0 {
				return models.CuentaBancariaRegistrada{}, "", nil, errorCuentaBancaria(409,
					"La cuenta bancaria existente está inactiva y no se puede reutilizar", nil)
			}
		} else {
			registro, err := s.consultarCuentaBancariaPorID(ctx, idDeMapa(activos[0]), proveedorID)
			if err != nil {
				return models.CuentaBancariaRegistrada{}, "", nil, err
			}
			registroExistente = registro
		}
	}

	entidadID := catalogos.entidadID
	entidadCodigo := catalogos.entidadCodigo
	tipoID := catalogos.tipoID
	tipoCodigo := catalogos.tipoCodigo
	numeroCuenta := entrada.NumeroCuenta
	monto := 0.0
	contactoID := int64(0)
	if registroExistente != nil {
		if entidadID <= 0 {
			entidadID = idDeRelacion(registroExistente["EntidadBancariaId"])
		}
		if tipoID <= 0 {
			tipoID = idDeRelacion(registroExistente["TipoCuentaId"])
		}
		if numeroCuenta == "" {
			numeroCuenta = cadenaCuenta(registroExistente["NumeroCuenta"])
		}
		if numero, ok := numeroFloat(registroExistente["MontoCapitalAutorizado"]); ok {
			monto = numero
		}
		contactoID = idDeRelacion(registroExistente["ContactoId"])
	}
	if entrada.MontoCapitalAutorizado != nil {
		monto = *entrada.MontoCapitalAutorizado
	}
	if entrada.ContactoId != nil {
		if *entrada.ContactoId != contactoPagoID {
			if err := s.validarContactoDeProveedor(ctx, *entrada.ContactoId, proveedorID); err != nil {
				return models.CuentaBancariaRegistrada{}, "", aviso, err
			}
		}
		contactoID = *entrada.ContactoId
	} else if contactoPagoID > 0 {
		contactoID = contactoPagoID
	}

	if entidadCodigo == "" && entidadID > 0 {
		codigo, err := s.completarCatalogoCuenta(ctx, entidadID, s.Config.TipoParametroEntidadBancaria)
		if err != nil {
			return models.CuentaBancariaRegistrada{}, "", aviso, err
		}
		entidadCodigo = codigo
	}
	if tipoCodigo == "" && tipoID > 0 {
		codigo, err := s.completarCatalogoCuenta(ctx, tipoID, s.Config.TipoParametroTipoCuenta)
		if err != nil {
			return models.CuentaBancariaRegistrada{}, "", aviso, err
		}
		tipoCodigo = codigo
	}
	if entidadID <= 0 || tipoID <= 0 {
		return models.CuentaBancariaRegistrada{}, "", aviso, errorCuentaBancaria(400,
			"Cada cuenta requiere una entidad bancaria y un tipo de cuenta válidos", nil)
	}
	if err := validarTextoFiltro("CuentaBancaria.NumeroCuenta", numeroCuenta, maxNumeroCuenta, true); err != nil {
		return models.CuentaBancariaRegistrada{}, "", aviso, err
	}
	if monto < 0 || monto >= maxMontoCapital {
		return models.CuentaBancariaRegistrada{}, "", aviso, errorCuentaBancaria(400,
			"El monto capital autorizado no es válido", nil)
	}

	registrada := models.CuentaBancariaRegistrada{
		EntidadBancariaId:      entidadID,
		CodigoEntidadBancaria:  entidadCodigo,
		TipoCuentaId:           tipoID,
		CodigoTipoCuenta:       tipoCodigo,
		NumeroCuenta:           numeroCuenta,
		MontoCapitalAutorizado: monto,
		ContactoId:             contactoID,
		NombreTitular:          entrada.NombreTitular,
		CiudadAperturaId:       entrada.CiudadAperturaId,
		EsPrincipal:            entrada.EsPrincipal,
	}

	if registroExistente != nil {
		if cuentaBancariaIgual(registroExistente, proveedorID, contactoID, entidadID, tipoID, numeroCuenta, monto) &&
			idDeRelacion(registroExistente["UsuarioModificacionId"]) == terceroID {
			registrada.Id = idDeMapa(registroExistente)
			return registrada, "reutilizado", aviso, nil
		}
		payload := clonarPayload(registroExistente)
		payload["ProveedorId"] = map[string]any{"Id": proveedorID}
		payload["EntidadBancariaId"] = entidadID
		payload["TipoCuentaId"] = tipoID
		payload["NumeroCuenta"] = numeroCuenta
		payload["MontoCapitalAutorizado"] = monto
		if contactoID > 0 {
			payload["ContactoId"] = map[string]any{"Id": contactoID}
		}
		aplicarUsuarioModificacion(payload, terceroID)
		id := idDeMapa(registroExistente)
		registrada.Id = id
		ok, status, err := PutProveedores(ctx,
			fmt.Sprintf("%s/%d", endpointCuentaBancaria, id), payload, &map[string]any{})
		if err != nil {
			return registrada, "", aviso, errorActualizacionCuenta(ctx, status, err,
				"la cuenta bancaria", "CuentaBancaria")
		}
		if !ok {
			return registrada, "", aviso, errorActualizacionCuenta(ctx, status,
				fmt.Errorf("el CRUD respondió con estado %d", status),
				"la cuenta bancaria", "CuentaBancaria")
		}
		return registrada, "actualizado", aviso, nil
	}

	payload := aplicarAuditoriaAlta(
		payloadCuentaBancaria(terceroID, proveedorID, contactoID, entrada),
		terceroID,
	)
	payload["EntidadBancariaId"] = entidadID
	payload["TipoCuentaId"] = tipoID
	payload["NumeroCuenta"] = numeroCuenta
	payload["MontoCapitalAutorizado"] = monto
	payload["Activo"] = true
	var respuesta map[string]any
	ok, status, err := PostProveedores(ctx, endpointCuentaBancaria, payload, &respuesta)
	if err != nil {
		return registrada, "", aviso, errorEscrituraCuenta(ctx, status, err, "crear la cuenta bancaria")
	}
	if !ok {
		return registrada, "", aviso, errorEscrituraCuenta(ctx, status,
			fmt.Errorf("el CRUD respondió con estado %d", status), "crear la cuenta bancaria")
	}
	id := idRespuestaCuenta(respuesta)
	if id <= 0 {
		return registrada, "", aviso, errorCuentaBancaria(502,
			"La creación de la cuenta bancaria no devolvió un Id utilizable",
			errors.New("la respuesta del CRUD no contiene Id"))
	}
	registrada.Id = id
	return registrada, "creado", aviso, nil
}

func (s CuentaBancariaService) desactivarCuentaBancaria(
	ctx context.Context,
	terceroID int64,
	proveedorID int64,
	entrada models.CuentaBancariaInput,
) (models.CuentaBancariaRegistrada, string, *responses.RelationError, error) {
	if entrada.Id == nil || *entrada.Id <= 0 {
		return models.CuentaBancariaRegistrada{}, "", nil, errorCuentaBancaria(400,
			"Para desactivar una cuenta bancaria se requiere Id", nil)
	}
	id := *entrada.Id
	var registro map[string]any
	ok, status, err := GetOneProveedores(ctx,
		fmt.Sprintf("%s/%d", endpointCuentaBancaria, id), &registro)
	if err != nil {
		return models.CuentaBancariaRegistrada{}, "", nil, errorLecturaCuenta(ctx, status,
			"No fue posible consultar la cuenta bancaria", err)
	}
	if !ok {
		return models.CuentaBancariaRegistrada{}, "", nil, errorLecturaCuenta(ctx, status,
			"No fue posible consultar la cuenta bancaria", nil)
	}
	registro = desenvolverData(registro)
	if idDeMapa(registro) != id {
		return models.CuentaBancariaRegistrada{}, "", nil, errorDependenciaCuenta(ctx,
			errors.New("la respuesta de la cuenta bancaria no contiene el Id esperado"))
	}
	if idDeRelacion(registro["ProveedorId"]) != proveedorID {
		return models.CuentaBancariaRegistrada{}, "", nil, errorCuentaBancaria(409,
			"La cuenta bancaria no pertenece al proveedor asociado al tercero", nil)
	}
	activo, existeActivo := registro["Activo"].(bool)
	if !existeActivo {
		return models.CuentaBancariaRegistrada{}, "", nil, errorDependenciaCuenta(ctx,
			errors.New("la respuesta de la cuenta bancaria no contiene Activo"))
	}
	monto := 0.0
	if numero, ok := numeroFloat(registro["MontoCapitalAutorizado"]); ok {
		monto = numero
	}
	registrada := models.CuentaBancariaRegistrada{
		Id:                     id,
		EntidadBancariaId:      idDeRelacion(registro["EntidadBancariaId"]),
		TipoCuentaId:           idDeRelacion(registro["TipoCuentaId"]),
		NumeroCuenta:           cadenaCuenta(registro["NumeroCuenta"]),
		MontoCapitalAutorizado: monto,
		ContactoId:             idDeRelacion(registro["ContactoId"]),
	}
	if !activo {
		return registrada, "reutilizado", nil, nil
	}
	payload := clonarPayload(registro)
	payload["Activo"] = false
	aplicarUsuarioModificacion(payload, terceroID)
	ok, status, err = PutProveedores(ctx,
		fmt.Sprintf("%s/%d", endpointCuentaBancaria, id), payload, &map[string]any{})
	if err != nil {
		return registrada, "", nil, errorEscrituraCuenta(ctx, status, err,
			"desactivar la cuenta bancaria")
	}
	if !ok {
		return registrada, "", nil, errorEscrituraCuenta(ctx, status,
			fmt.Errorf("el CRUD respondió con estado %d", status),
			"desactivar la cuenta bancaria")
	}
	return registrada, "actualizado", nil, nil
}

func (s CuentaBancariaService) consultarCuentaBancariaPorID(
	ctx context.Context,
	id int64,
	proveedorID int64,
) (map[string]any, error) {
	var registro map[string]any
	ok, status, err := GetOneProveedores(ctx,
		fmt.Sprintf("%s/%d", endpointCuentaBancaria, id), &registro)
	if err != nil {
		return nil, errorLecturaCuenta(ctx, status,
			"No fue posible consultar la cuenta bancaria", err)
	}
	if !ok {
		return nil, errorLecturaCuenta(ctx, status,
			"No fue posible consultar la cuenta bancaria", nil)
	}
	registro = desenvolverData(registro)
	if idDeMapa(registro) != id {
		return nil, errorDependenciaCuenta(ctx,
			errors.New("la respuesta de la cuenta bancaria no contiene el identificador esperado"))
	}
	if idDeRelacion(registro["ProveedorId"]) != proveedorID {
		return nil, errorCuentaBancaria(409,
			"La cuenta bancaria no pertenece al proveedor asociado al tercero", nil)
	}
	activo, existeActivo := registro["Activo"].(bool)
	if !existeActivo {
		return nil, errorDependenciaCuenta(ctx,
			errors.New("la respuesta de la cuenta bancaria no contiene Activo"))
	}
	if !activo {
		return nil, errorCuentaBancaria(409, "La cuenta bancaria existente está inactiva", nil)
	}
	return registro, nil
}

func (s CuentaBancariaService) validarContactoDeProveedor(
	ctx context.Context,
	contactoID int64,
	proveedorID int64,
) error {
	var registro map[string]any
	ok, status, err := GetOneProveedores(ctx,
		fmt.Sprintf("%s/%d", endpointContacto, contactoID), &registro)
	if err != nil {
		return errorLecturaCuenta(ctx, status,
			"No fue posible consultar el contacto de la cuenta", err)
	}
	if !ok {
		return errorCuentaBancaria(400,
			"El ContactoId de la cuenta no existe", nil)
	}
	registro = desenvolverData(registro)
	if idDeMapa(registro) != contactoID {
		return errorDependenciaCuenta(ctx,
			errors.New("la respuesta del contacto no contiene el identificador esperado"))
	}
	if idDeRelacion(registro["ProveedorId"]) != proveedorID {
		return errorCuentaBancaria(409,
			"El ContactoId de la cuenta no pertenece al proveedor", nil)
	}
	activo, existeActivo := registro["Activo"].(bool)
	if !existeActivo {
		return errorDependenciaCuenta(ctx,
			errors.New("la respuesta del contacto no contiene Activo"))
	}
	if !activo {
		return errorCuentaBancaria(409,
			"El ContactoId de la cuenta está inactivo", nil)
	}
	return nil
}

func (s CuentaBancariaService) completarCatalogoCuenta(
	ctx context.Context,
	id int64,
	tipoParametro string,
) (string, error) {
	existe, err := s.Parametros.ParametroDeTipo(ctx, id, tipoParametro)
	if err != nil {
		return "", errorDependenciaCuenta(ctx, err)
	}
	if !existe {
		return "", errorCuentaBancaria(400,
			fmt.Sprintf("El parámetro %d no está activo o no es de tipo %s", id, tipoParametro), nil)
	}
	codigo, activo, err := s.Parametros.ParametroPorID(ctx, id)
	if err != nil {
		return "", errorDependenciaCuenta(ctx, err)
	}
	if !activo || codigo == "" {
		return "", errorCuentaBancaria(400,
			fmt.Sprintf("El parámetro %d no está activo o no tiene código", id), nil)
	}
	return codigo, nil
}

func payloadCuentaBancaria(
	terceroID int64,
	proveedorID int64,
	contactoID int64,
	entrada models.CuentaBancariaInput,
) map[string]any {
	payload := aplicarUsuarioModificacion(map[string]any{
		"ProveedorId":            map[string]any{"Id": proveedorID},
		"EntidadBancariaId":      entrada.EntidadBancariaId,
		"TipoCuentaId":           entrada.TipoCuentaId,
		"NumeroCuenta":           entrada.NumeroCuenta,
		"MontoCapitalAutorizado": 0.0,
	}, terceroID)
	if contactoID > 0 {
		payload["ContactoId"] = map[string]any{"Id": contactoID}
	}
	return payload
}

func cuentaBancariaIgual(
	registro map[string]any,
	proveedorID int64,
	contactoID int64,
	entidadID int64,
	tipoID int64,
	numeroCuenta string,
	monto float64,
) bool {
	return idDeRelacion(registro["ProveedorId"]) == proveedorID &&
		idDeRelacion(registro["ContactoId"]) == contactoID &&
		idDeRelacion(registro["EntidadBancariaId"]) == entidadID &&
		idDeRelacion(registro["TipoCuentaId"]) == tipoID &&
		cadenaCuenta(registro["NumeroCuenta"]) == numeroCuenta &&
		numeroCuentaIgual(registro["MontoCapitalAutorizado"], monto)
}

type infoCuentaPlan struct {
	codigo   string
	grupo    string
	dato     any
	datoJSON string
	infoID   int64
}

func (s CuentaBancariaService) prepararInfoCuenta(
	ctx context.Context,
	entrada models.RegistroCuentaBancaria,
	proveedorTipo int,
) ([]infoCuentaPlan, error) {
	var planes []infoCuentaPlan
	switch proveedorTipo {
	case s.Config.TipoProveedorNatural:
		if entrada.TipoConformacionCuenta != "" {
			return nil, errorCuentaBancaria(400,
				"TipoConformacionCuenta solo aplica a proveedores jurídicos", nil)
		}
		if entrada.AutorizacionGiro != nil {
			planes = append(planes, infoCuentaPlan{
				codigo: codigoInfoAutorizacionGiro,
				grupo:  s.Config.GrupoProveedorNatural,
				dato:   *entrada.AutorizacionGiro,
			})
		}
	case s.Config.TipoProveedorJuridico:
		if entrada.AutorizacionGiro != nil {
			return nil, errorCuentaBancaria(400,
				"AutorizacionGiro solo aplica a proveedores naturales", nil)
		}
		if entrada.TipoConformacionCuenta != "" {
			planes = append(planes, infoCuentaPlan{
				codigo: codigoInfoTipoConfCuenta,
				grupo:  s.Config.GrupoProveedorJuridico,
				dato:   entrada.TipoConformacionCuenta,
			})
		}
	default:
		return nil, errorCuentaBancaria(409,
			"El tipo de proveedor no es natural ni jurídico", nil)
	}
	for i := range planes {
		detalle, existe, err := s.Catalogos.ResolverInfoComplementaria(
			ctx, planes[i].codigo, planes[i].grupo,
		)
		if err != nil {
			return nil, errorDependenciaCuenta(ctx, err)
		}
		if !existe || !detalle.Activo {
			return nil, errorCuentaBancaria(500,
				fmt.Sprintf("El catálogo de info_complementaria no tiene activo %s en el grupo %s",
					planes[i].codigo, planes[i].grupo), nil)
		}
		planes[i].infoID = detalle.Id
		datoPersistido := valorPersistidoInfoComplementaria(
			planes[i].codigo, planes[i].grupo, planes[i].dato,
		)
		bytes, err := json.Marshal(datoPersistido)
		if err != nil {
			return nil, errorCuentaBancaria(400,
				"No fue posible serializar el dato de "+planes[i].codigo, err)
		}
		planes[i].datoJSON = string(bytes)
	}
	return planes, nil
}

func (s CuentaBancariaService) escribirInfoCuenta(
	ctx context.Context,
	terceroID int64,
	plan infoCuentaPlan,
) (models.InfoComplementariaTerceroRegistrada, string, *responses.RelationError, error) {
	registrada := models.InfoComplementariaTerceroRegistrada{
		InfoComplementariaId:          plan.infoID,
		CodigoInfoComplementaria:      plan.codigo,
		CodigoGrupoInfoComplementaria: plan.grupo,
		Dato:                          plan.dato,
	}
	filtros := url.Values{
		"query":  {fmt.Sprintf("TerceroId:%d,InfoComplementariaId:%d", terceroID, plan.infoID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"10"},
	}
	var registros []map[string]any
	ok, status, err := GetAll(ctx, endpointInfoComplementariaTercero, filtros, &registros)
	if err != nil {
		return registrada, "", nil, errorDependenciaCuenta(ctx, err)
	}
	if !ok {
		return registrada, "", nil, errorDependenciaCuenta(ctx,
			fmt.Errorf("consulta de info_complementaria_tercero con estado %d", status))
	}
	activos, inactivos := separarRegistrosInfo(registros)
	var aviso *responses.RelationError
	if len(activos) > 1 {
		aviso = &responses.RelationError{
			Path:    plan.codigo,
			Service: "terceros_crud",
			Message: "Se encontraron varios registros activos para el mismo InfoComplementariaId; se usó el primero",
			Kind:    "ambiguous_match",
		}
	}
	if len(activos) == 0 {
		if len(inactivos) > 0 {
			return registrada, "", aviso, errorCuentaBancaria(409,
				"El registro de "+plan.codigo+" está inactivo y no se puede reutilizar", nil)
		}
		payload := map[string]any{
			"TerceroId":            map[string]any{"Id": terceroID},
			"InfoComplementariaId": map[string]any{"Id": plan.infoID},
			"Dato":                 plan.datoJSON,
			"Activo":               true,
		}
		var respuesta map[string]any
		ok, status, err := Post(ctx, endpointInfoComplementariaTercero, payload, &respuesta)
		if err != nil {
			return registrada, "", aviso, errorEscrituraCuenta(ctx, status, err,
				"crear "+plan.codigo)
		}
		if !ok {
			return registrada, "", aviso, errorEscrituraCuenta(ctx, status,
				fmt.Errorf("el CRUD respondió con estado %d", status), "crear "+plan.codigo)
		}
		registrada.Id = idRespuestaCuenta(respuesta)
		if registrada.Id <= 0 {
			return registrada, "", aviso, errorCuentaBancaria(502,
				"La creación de "+plan.codigo+" no devolvió un Id utilizable", nil)
		}
		return registrada, "creado", aviso, nil
	}

	existente := activos[0]
	id := idDeMapa(existente)
	registrada.Id = id
	if id <= 0 {
		return registrada, "", aviso, errorDependenciaCuenta(ctx,
			errors.New("el registro de info_complementaria_tercero no contiene Id"))
	}
	datoExistenteRaw := decodificarDato(existente["Dato"])
	datoExistente := valorLogicoInfoComplementaria(plan.codigo, plan.grupo, datoExistenteRaw)
	datoPersistido := valorPersistidoInfoComplementaria(plan.codigo, plan.grupo, plan.dato)
	if datoInfoComplementariaIgual(datoExistenteRaw, datoExistente, plan.dato, datoPersistido) {
		registrada.Dato = datoExistente
		return registrada, "reutilizado", aviso, nil
	}
	payload := clonarPayload(existente)
	payload["TerceroId"] = map[string]any{"Id": terceroID}
	payload["InfoComplementariaId"] = map[string]any{"Id": plan.infoID}
	payload["Dato"] = plan.datoJSON
	ok, status, err = Put(ctx,
		fmt.Sprintf("%s/%d", endpointInfoComplementariaTercero, id), payload, &map[string]any{})
	if err != nil {
		return registrada, "", aviso, errorEscrituraCuenta(ctx, status, err,
			"actualizar "+plan.codigo)
	}
	if !ok {
		return registrada, "", aviso, errorEscrituraCuenta(ctx, status,
			fmt.Errorf("el CRUD respondió con estado %d", status), "actualizar "+plan.codigo)
	}
	return registrada, "actualizado", aviso, nil
}

func avisosCamposNoPersistidos(cuentas []models.CuentaBancariaInput) []responses.RelationError {
	var avisos []responses.RelationError
	for i, cuenta := range cuentas {
		prefijo := fmt.Sprintf("CuentaBancaria[%d]", i)
		if cuenta.NombreTitular != nil {
			avisos = append(avisos, responses.RelationError{
				Path:    prefijo + ".NombreTitular",
				Service: "gestion_proveedores_crud",
				Message: "Se capturó pero no se persiste: la columna aún no existe en el CRUD",
				Kind:    "not_persisted",
			})
		}
		if cuenta.CiudadAperturaId != nil {
			avisos = append(avisos, responses.RelationError{
				Path:    prefijo + ".CiudadAperturaId",
				Service: "gestion_proveedores_crud",
				Message: "Se capturó pero no se persiste: la columna aún no existe en el CRUD",
				Kind:    "not_persisted",
			})
		}
		if cuenta.EsPrincipal != nil {
			avisos = append(avisos, responses.RelationError{
				Path:    prefijo + ".EsPrincipal",
				Service: "gestion_proveedores_crud",
				Message: "Se capturó pero no se persiste: la columna aún no existe en el CRUD",
				Kind:    "not_persisted",
			})
		}
	}
	return avisos
}

func registrarResultado(resultado *models.Resultado, entidad string, id int64, accion string) {
	elemento := models.EntidadId{Entidad: entidad, Id: id}
	switch accion {
	case "creado":
		resultado.Creados = append(resultado.Creados, elemento)
	case "actualizado":
		resultado.Actualizados = append(resultado.Actualizados, elemento)
	default:
		resultado.Reutilizados = append(resultado.Reutilizados, elemento)
	}
}

func idRespuestaCuenta(registro map[string]any) int64 {
	registro = desenvolverData(registro)
	return idDeMapa(registro)
}

func cadenaCuenta(valor any) string {
	if texto, ok := valor.(string); ok {
		return texto
	}
	if numero, ok := numeroFloat(valor); ok {
		return strconv.FormatFloat(numero, 'f', -1, 64)
	}
	return ""
}

func numeroCuentaIgual(valor any, esperado float64) bool {
	numero, ok := numeroFloat(valor)
	return ok && numero == esperado
}

func errorCuentaBancaria(status int, mensaje string, causa error) *CuentaBancariaError {
	return &CuentaBancariaError{StatusCode: status, Message: mensaje, Cause: causa}
}

func errorLecturaCuenta(
	ctx context.Context,
	status int,
	mensaje string,
	causa error,
) *CuentaBancariaError {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errorCuentaBancaria(504,
			"La consulta al servicio CRUD excedió el tiempo de espera", ctx.Err())
	}
	if status == 404 {
		return errorCuentaBancaria(404, mensaje, causa)
	}
	if causa == nil {
		causa = fmt.Errorf("servicio CRUD respondió con estado %d", status)
	}
	return errorCuentaBancaria(502, mensaje, causa)
}

func errorDependenciaCuenta(ctx context.Context, causa error) *CuentaBancariaError {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errorCuentaBancaria(504,
			"La consulta al servicio CRUD excedió el tiempo de espera", ctx.Err())
	}
	return errorCuentaBancaria(502,
		"No fue posible completar la consulta al servicio CRUD", causa)
}

func errorEscrituraCuenta(
	ctx context.Context,
	status int,
	causa error,
	operacion string,
) *CuentaBancariaError {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errorCuentaBancaria(504,
			"La operación para "+operacion+" excedió el tiempo de espera", ctx.Err())
	}
	if status == 400 || status == 409 {
		mensaje := "El servicio CRUD rechazó la operación para " + operacion
		if causa != nil {
			mensaje += ": " + causa.Error()
		}
		return errorCuentaBancaria(status, mensaje, causa)
	}
	mensaje := "No fue posible completar la operación para " + operacion
	if causa != nil {
		mensaje += ": " + causa.Error()
	}
	return errorCuentaBancaria(502, mensaje, causa)
}

func errorActualizacionCuenta(
	ctx context.Context,
	status int,
	causa error,
	entidad string,
	path string,
) *CuentaBancariaError {
	err := errorEscrituraCuenta(ctx, status, causa, "actualizar "+entidad)
	err.Partial = true
	err.Path = path
	return err
}
