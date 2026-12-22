package models

// ConsultaProveedorRequest permite buscar un proveedor por TerceroId, por
// ProveedorId o por documento. Fields es opcional; si se omite se devuelve el
// árbol completo.
type ConsultaProveedorRequest struct {
	TerceroId       int64    `json:"TerceroId,omitempty"`
	ProveedorId     int64    `json:"ProveedorId,omitempty"`
	TipoDocumentoId int64    `json:"TipoDocumentoId,omitempty"`
	Numero          string   `json:"Numero,omitempty"`
	Fields          []string `json:"Fields,omitempty"`
}

// AvanceProveedor informa qué secciones del registro están presentes. Es un
// avance estructural: no reemplaza la validación campo a campo del MF.
type AvanceProveedor struct {
	Dominio1   bool            `json:"Dominio1"`
	Dominio2   bool            `json:"Dominio2"`
	Dominio3   bool            `json:"Dominio3"`
	Documentos *bool           `json:"Documentos"`
	Porcentaje int             `json:"Porcentaje"`
	Faltantes  []string        `json:"Faltantes"`
	Detalle    map[string]bool `json:"Detalle"`
}
