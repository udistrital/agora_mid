# consulta-proveedor Specification

## Purpose

Expone la consulta agregada del proveedor para que el MF pueda reanudar un
registro, cargar el formulario de edición y conocer el avance del registro.

```text
POST /v1/proveedores/consulta
```

La consulta es de solo lectura: no crea, actualiza ni desactiva registros.

## Alcance

| Incluido | Detalle |
|---|---|
| Búsqueda por `TerceroId` | Devuelve el árbol del tercero y su proveedor. |
| Búsqueda por `ProveedorId` | Devuelve el proveedor exacto y su tercero. |
| Búsqueda por documento | `TipoDocumentoId` + `Numero` sobre identificaciones activas. |
| `Fields` | Filtra las secciones devueltas. |
| Datos del dominio 1 | Tercero e identificaciones activas. |
| Datos del dominio 2 | Proveedor, natural/jurídico, representación, info, perfil, contactos y actividades. |
| Datos del dominio 3 | Cuenta bancaria y contacto `PAGOS`. |
| `Avance` | Indicadores por dominio y lista de faltantes. |
| Códigos | Resuelve códigos de perfil, canal, entidad bancaria y tipo de cuenta. |
| Avisos | Duplicados o datos ambiguos en `MetaData.Errors`. |

| Excluido | Motivo |
|---|---|
| Escrituras | La consulta es solo lectura. |
| Documentos | Los administra el MF / gestor documental. |
| Autenticación y ownership | Fase posterior. |
| Historial de estados | No se persiste; `Avance` es estructural. |
| `PATCH`/`DELETE` | No se usan. |

## Payload de referencia

### Búsqueda por `TerceroId`

```json
{
  "TerceroId": 320521,
  "Fields": [
    "DatosBasicos",
    "DatosIdentificacion",
    "InfoComplementariaTercero",
    "ProveedorNatural",
    "Contacto",
    "CuentaBancaria",
    "ContactoPago",
    "Avance"
  ]
}
```

### Búsqueda por `ProveedorId`

```json
{
  "ProveedorId": 1,
  "Fields": ["DatosBasicos", "Proveedor", "CuentaBancaria", "Avance"]
}
```

### Búsqueda por documento

```json
{
  "TipoDocumentoId": 3,
  "Numero": "990000001",
  "Fields": ["DatosBasicos", "Proveedor", "Avance"]
}
```

Reglas:

- Debe llegar exactamente un modo de búsqueda.
- `Fields` es opcional; si se omite se devuelve el árbol completo.
- `TerceroId`, `TipoProveedor` y `Avance` se devuelven siempre.

## Respuesta de referencia

```json
{
  "Success": true,
  "Status": "200",
  "Message": "Consulta de proveedor exitosa",
  "Data": {
    "TerceroId": 320521,
    "TipoProveedor": "NATURAL",
    "DatosBasicos": {
      "Id": 320521,
      "NombreCompleto": "JUAN PRUEBA",
      "TipoContribuyenteId": { "Id": 1, "CodigoAbreviacion": "P_NATURAL" },
      "Activo": true
    },
    "DatosIdentificacion": [
      {
        "Id": 859158,
        "TipoDocumentoId": { "Id": 3, "CodigoAbreviacion": "CC" },
        "Numero": "990000001",
        "Activo": true
      }
    ],
    "InfoComplementariaTercero": [
      {
        "Id": 1686598,
        "InfoComplementariaId": 8,
        "CodigoInfoComplementaria": "SOLTERO",
        "CodigoGrupoInfoComplementaria": "Grupo_2",
        "Dato": "",
        "Activo": true
      }
    ],
    "Proveedor": {
      "Id": 1,
      "TipoProveedor": 1,
      "DescripcionPortafolio": "Servicios de consultoría",
      "Consentimiento": true,
      "Activo": true
    },
    "ProveedorNatural": {
      "Id": 1,
      "Activo": true
    },
    "ProveedorJuridico": null,
    "Representacion": null,
    "Representante": null,
    "PerfilProveedor": [
      { "Id": 24, "PerfilId": 7, "CodigoPerfil": "PROFESIONAL", "Activo": true }
    ],
    "Contacto": [
      {
        "Id": 1,
        "TipoCanalContactoId": 8419,
        "CodigoTipoCanal": "EMAIL",
        "Proposito": "NOTIFICACIONES",
        "ValorEspecifico": "juan.prueba@example.com",
        "Activo": true
      }
    ],
    "ContactoPago": {
      "Id": 13,
      "TipoCanalContactoId": 8419,
      "CodigoTipoCanal": "EMAIL",
      "Proposito": "PAGOS",
      "ValorEspecifico": "pagos.natural@example.co",
      "Activo": true
    },
    "ActividadEconomicaProveedor": [
      { "Id": 500, "ActividadEconomicaId": 7778, "Activo": true }
    ],
    "CuentaBancaria": [
      {
        "Id": 2,
        "EntidadBancariaId": 7401,
        "CodigoEntidadBancaria": "AGRARIO",
        "TipoCuentaId": 7939,
        "CodigoTipoCuenta": "AHORROS",
        "NumeroCuenta": "12345678901",
        "MontoCapitalAutorizado": 1000000,
        "ContactoId": 13,
        "Activo": true
      }
    ],
    "DescripcionPortafolio": "Servicios de consultoría",
    "Consentimiento": true,
    "Avance": {
      "Dominio1": true,
      "Dominio2": true,
      "Dominio3": true,
      "Documentos": null,
      "Porcentaje": 100,
      "Faltantes": [],
      "Detalle": {
        "Tercero": true,
        "TerceroActivo": true,
        "DatosIdentificacion": true,
        "Proveedor": true,
        "ProveedorActivo": true,
        "ProveedorNatural": true,
        "ProveedorJuridico": false,
        "Representacion": false,
        "InfoComplementariaTercero": true,
        "PerfilProveedor": true,
        "Contacto": true,
        "ActividadEconomicaProveedor": true,
        "DescripcionPortafolio": true,
        "Consentimiento": true,
        "CuentaBancaria": true,
        "ContactoPago": true
      }
    }
  }
}
```

## Requirements

### Requirement: Modos de búsqueda

El sistema SHALL aceptar exactamente uno de estos modos: `TerceroId`,
`ProveedorId` o la pareja `TipoDocumentoId + Numero`. SHALL rechazar dos o más
modos al mismo tiempo, o ninguno.

#### Scenario: Búsqueda por TerceroId

- **WHEN** llega `TerceroId` positivo
- **THEN** el MID consulta el tercero por Id y arma el árbol.

#### Scenario: Búsqueda por ProveedorId

- **WHEN** llega `ProveedorId` positivo
- **THEN** el MID consulta el proveedor exacto por Id
- **AND** obtiene su `TerceroId`
- **AND** arma el árbol con ese proveedor, sin resolver por `TerceroId`.

#### Scenario: Proveedor inexistente

- **WHEN** el `ProveedorId` no existe
- **THEN** el MID responde `404`.

#### Scenario: Búsqueda por documento

- **WHEN** llegan `TipoDocumentoId` y `Numero`
- **THEN** el MID busca identificaciones activas, usa la de menor Id y
  resuelve el tercero.

#### Scenario: Sin criterio

- **WHEN** no llega `TerceroId`, `ProveedorId` ni `TipoDocumentoId + Numero`
- **THEN** el MID responde `400`.

#### Scenario: Criterios múltiples

- **WHEN** llegan dos o más de `TerceroId`, `ProveedorId` y
  `TipoDocumentoId + Numero`
- **THEN** el MID responde `400`.

#### Scenario: Documento inexistente

- **WHEN** no hay identificación activa para el documento
- **THEN** el MID responde `404`.

#### Scenario: Varias identificaciones activas

- **WHEN** hay más de una identificación activa para el documento
- **THEN** el MID usa la de menor Id y agrega un aviso `ambiguous_match`.

### Requirement: Fields

El sistema SHALL aceptar una lista opcional de secciones. Si se envía, SHALL
devolver solo esas secciones más `TerceroId`, `TipoProveedor` y `Avance`.

#### Scenario: Fields válidos

- **WHEN** llega `Fields: ["DatosBasicos", "CuentaBancaria"]`
- **THEN** `Data` contiene `TerceroId`, `TipoProveedor`, `Avance`,
  `DatosBasicos` y `CuentaBancaria`, y omite el resto.

#### Scenario: Campo no soportado

- **WHEN** `Fields` contiene un nombre desconocido
- **THEN** el MID responde `400`.

### Requirement: Árbol agregado

El sistema SHALL devolver, si existen:

- `DatosBasicos`.
- `DatosIdentificacion` activas.
- `InfoComplementariaTercero` activa, con código, grupo y `Dato` decodificado.
- `Proveedor`.
- `ProveedorNatural` o `ProveedorJuridico`.
- `Representacion` y `Representante` para jurídica.
- `PerfilProveedor` con `CodigoPerfil`.
- `Contacto` activo, separado de `ContactoPago`.
- `ActividadEconomicaProveedor` activa.
- `CuentaBancaria` activa con códigos de entidad y tipo.
- `DescripcionPortafolio` y `Consentimiento`.

#### Scenario: Proveedor natural

- **WHEN** el proveedor es natural
- **THEN** `TipoProveedor` es `"NATURAL"` y `ProveedorNatural` tiene el detalle.

#### Scenario: Proveedor jurídica

- **WHEN** el proveedor es jurídica
- **THEN** `TipoProveedor` es `"JURIDICA"` y se incluyen `ProveedorJuridico`,
  `Representacion` y `Representante`.

#### Scenario: Sin proveedor

- **WHEN** el tercero existe pero no tiene proveedor
- **THEN** el árbol se devuelve sin `Proveedor` y `Avance.Dominio2` es `false`.

#### Scenario: Contacto PAGOS

- **WHEN** el proveedor tiene un contacto con propósito `PAGOS`
- **THEN** se devuelve en `ContactoPago` y no en `Contacto`.

#### Scenario: Cuenta con códigos

- **WHEN** se devuelve una cuenta bancaria
- **THEN** incluye `CodigoEntidadBancaria` y `CodigoTipoCuenta` si el catálogo
  está disponible.

### Requirement: Avance estructural

El sistema SHALL calcular `Avance` con:

- `Dominio1`: tercero activo y al menos una identificación activa.
- `Dominio2`: proveedor activo y secciones mínimas de la modalidad.
- `Dominio3`: al menos una cuenta activa y un contacto `PAGOS`.
- `Documentos`: `null`; lo administra el MF.
- `Porcentaje`: 0, 33, 66 o 100.
- `Faltantes`: secciones no presentes.
- `Detalle`: mapa de secciones encontradas.

#### Scenario: Registro completo

- **WHEN** los tres dominios están completos
- **THEN** `Porcentaje` es `100` y `Faltantes` está vacío.

#### Scenario: Falta cuenta bancaria

- **WHEN** el dominio 2 está completo pero no hay cuenta
- **THEN** `Dominio3` es `false`, `Porcentaje` es `66` y `Faltantes` incluye
  `CuentaBancaria` y `ContactoPago`.

#### Scenario: Proveedor inactivo

- **WHEN** el proveedor existe pero `Activo` es `false`
- **THEN** `Detalle.ProveedorActivo` es `false` y `Dominio2` es `false`.

#### Scenario: Documentos

- **WHEN** se calcula el avance
- **THEN** `Documentos` es `null` y no se incluye en `Faltantes`.

### Requirement: Solo lectura

La consulta SHALL no escribir en ningún CRUD.

#### Scenario: Consulta repetida

- **WHEN** se ejecuta la misma consulta varias veces
- **THEN** los datos no cambian.

### Requirement: Errores

| Código | Caso |
|---|---|
| `200` | Consulta exitosa. |
| `400` | Criterio inválido o `Fields` no soportado. |
| `404` | Tercero, proveedor o documento inexistente. |
| `502` | Dependencia caída o respuesta inválida. |
| `504` | Timeout de dependencia. |

## Fuera de alcance

- Autenticación y ownership.
- Documentos.
- Historial de estados.
- Consulta de catálogos.
- Escrituras.
