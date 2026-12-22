package models

// RegistroCuentaBancaria es el cuerpo del dominio 3. El TerceroId viaja en el
// body del POST y es opcional en el PUT, donde se toma de la ruta.
type RegistroCuentaBancaria struct {
	TerceroId              int64                 `json:"TerceroId"`
	CuentaBancaria         []CuentaBancariaInput `json:"CuentaBancaria"`
	ContactoPago           *ContactoPagoInput    `json:"ContactoPago,omitempty"`
	AutorizacionGiro       *bool                 `json:"AutorizacionGiro,omitempty"`
	TipoConformacionCuenta string                `json:"TipoConformacionCuenta,omitempty"`
}

// CuentaBancariaInput describe una cuenta. En actualizaciones por Id los campos
// son opcionales: el MID conserva lo omitido. MontoCapitalAutorizado es
// puntero para distinguir "no enviado" de 0.
type CuentaBancariaInput struct {
	Id                     *int64   `json:"Id,omitempty"`
	EntidadBancariaId      int64    `json:"EntidadBancariaId,omitempty"`
	CodigoEntidadBancaria  string   `json:"CodigoEntidadBancaria,omitempty"`
	TipoCuentaId           int64    `json:"TipoCuentaId,omitempty"`
	CodigoTipoCuenta       string   `json:"CodigoTipoCuenta,omitempty"`
	NumeroCuenta           string   `json:"NumeroCuenta"`
	MontoCapitalAutorizado *float64 `json:"MontoCapitalAutorizado,omitempty"`
	ContactoId             *int64   `json:"ContactoId,omitempty"`
	// Campos capturados para una futura columna del CRUD. Hoy se aceptan y se
	// devuelven, pero no se persisten.
	NombreTitular    *string `json:"NombreTitular,omitempty"`
	CiudadAperturaId *int64  `json:"CiudadAperturaId,omitempty"`
	EsPrincipal      *bool   `json:"EsPrincipal,omitempty"`
	// Activo solo se usa con false para dar de baja lógica por Id.
	Activo *bool `json:"Activo,omitempty"`
}

// ContactoPagoInput describe el correo de tesorería. El MID fija el propósito
// PAGOS; el canal se resuelve por Id o por código y por defecto es EMAIL.
type ContactoPagoInput struct {
	TipoCanalContactoId     int64   `json:"TipoCanalContactoId,omitempty"`
	CodigoTipoCanalContacto string  `json:"CodigoTipoCanalContacto,omitempty"`
	ValorEspecifico         string  `json:"ValorEspecifico"`
	NombreContacto          *string `json:"NombreContacto,omitempty"`
	Extension               *string `json:"Extension,omitempty"`
}

// CuentaBancariaData es el contenido de Data en la respuesta.
type CuentaBancariaData struct {
	TerceroId                 int64                                 `json:"TerceroId"`
	ProveedorId               int64                                 `json:"ProveedorId"`
	ContactoPagoId            int64                                 `json:"ContactoPagoId"`
	CuentaBancaria            []CuentaBancariaRegistrada            `json:"CuentaBancaria"`
	InfoComplementariaTercero []InfoComplementariaTerceroRegistrada `json:"InfoComplementariaTercero,omitempty"`
	Resultado                 Resultado                             `json:"Resultado"`
}

// CuentaBancariaRegistrada devuelve los valores finales de la cuenta. Los
// campos no persistidos se devuelven tal como llegaron.
type CuentaBancariaRegistrada struct {
	Id                     int64   `json:"Id"`
	EntidadBancariaId      int64   `json:"EntidadBancariaId"`
	CodigoEntidadBancaria  string  `json:"CodigoEntidadBancaria,omitempty"`
	TipoCuentaId           int64   `json:"TipoCuentaId"`
	CodigoTipoCuenta       string  `json:"CodigoTipoCuenta,omitempty"`
	NumeroCuenta           string  `json:"NumeroCuenta"`
	MontoCapitalAutorizado float64 `json:"MontoCapitalAutorizado"`
	ContactoId             int64   `json:"ContactoId"`
	NombreTitular          *string `json:"NombreTitular,omitempty"`
	CiudadAperturaId       *int64  `json:"CiudadAperturaId,omitempty"`
	EsPrincipal            *bool   `json:"EsPrincipal,omitempty"`
}
