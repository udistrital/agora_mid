# cuenta-bancaria-proveedor Specification

## Purpose

Expone el **dominio 3** del MID para registrar y actualizar la cuenta bancaria
de un proveedor persona natural o persona jurídica:

```text
POST /v1/proveedores/cuenta-bancaria
PUT  /v1/proveedores/cuenta-bancaria/{terceroId}
```

El endpoint es común para ambas modalidades. Resuelve el proveedor por
`TerceroId`, escribe `cuenta_bancaria` y, si llega, el `contacto` de pagos en
`gestion_proveedores_crud`. También escribe `AUTORIZACION_GIRO` o
`TIPO_CONF_CUENTA` en `terceros.info_complementaria_tercero` cuando el cuerpo
los incluye.

No crea el tercero ni el proveedor: los recibe ya materializados por los
dominios 1 y 2. No administra el RUT, el RUP ni documentos.

## Alcance

| Incluido | Detalle |
|---|---|
| `POST /v1/proveedores/cuenta-bancaria` | Crea o continúa la cuenta bancaria. `TerceroId` en el body. |
| `PUT /v1/proveedores/cuenta-bancaria/{terceroId}` | Actualiza de forma parcial. `TerceroId` en la ruta. |
| `CuentaBancaria[]` | Una o varias cuentas; en `PUT` puede ser parcial. |
| `ContactoPago` | Opcional. Correo de tesorería con propósito `PAGOS`. |
| `AutorizacionGiro` | Opcional, solo persona natural. Se escribe en `info_complementaria_tercero`. |
| `TipoConformacionCuenta` | Opcional, solo persona jurídica. Se escribe en `info_complementaria_tercero`. |
| Catálogos `EB` / `TCB` / `MED_COMUNICACION` | Validación por Id o por código. |
| Idempotencia | Segundo envío idéntico no crea ni actualiza. |
| Fallo parcial | `206` con los Ids materializados y `MetaData.Errors`. |
| Auditoría | `UsuarioModificacionId = TerceroId` en `contacto` y `cuenta_bancaria`. |
| Envelope | `utils_oas` v2: `Success`, `Status` string, `Message`, `Data`, `MetaData.Errors`. |

| Excluido | Motivo |
|---|---|
| Crear tercero o proveedor | Dominios 1 y 2. |
| RUT, RUP y documentos | Gestor documental / MF. |
| Columnas `nombre_titular`, `ciudad_apertura_id`, `es_principal` | No existen en `gestion_proveedores_crud`; se capturan y se advierten como no persistidas. |
| Autenticación y ownership | Fase posterior. |
| `PATCH` y `DELETE` | No se usan. |
| Consulta agregada | Fase posterior. |

## Payload de referencia

### `POST /v1/proveedores/cuenta-bancaria`

```json
{
  "TerceroId": 320521,
  "CuentaBancaria": [
    {
      "Id": null,
      "EntidadBancariaId": 7401,
      "CodigoEntidadBancaria": "AGRARIO",
      "TipoCuentaId": 7939,
      "CodigoTipoCuenta": "AHORROS",
      "NumeroCuenta": "12345678901",
      "MontoCapitalAutorizado": 1000000,
      "ContactoId": null,
      "NombreTitular": "Juan Prueba",
      "CiudadAperturaId": 149,
      "EsPrincipal": true
    }
  ],
  "ContactoPago": {
    "TipoCanalContactoId": 8419,
    "CodigoTipoCanalContacto": "EMAIL",
    "ValorEspecifico": "pagos@example.co",
    "NombreContacto": "Tesorería",
    "Extension": null
  },
  "AutorizacionGiro": true
}
```

### `PUT /v1/proveedores/cuenta-bancaria/{terceroId}`

Mismo cuerpo. `TerceroId` es opcional; si llega, debe coincidir con la ruta.
Puede enviar solo una sección:

```json
{
  "CuentaBancaria": [
    {
      "Id": 1,
      "MontoCapitalAutorizado": 2000000
    }
  ]
}
```

### Códigos antes que Ids

| Campo | Id | Código | Catálogo |
|---|---|---|---|
| Entidad bancaria | `EntidadBancariaId` | `CodigoEntidadBancaria` | tipo `EB` |
| Tipo de cuenta | `TipoCuentaId` | `CodigoTipoCuenta` | tipo `TCB` |
| Canal de pago | `TipoCanalContactoId` | `CodigoTipoCanalContacto` | tipo `MED_COMUNICACION` |

Si llegan Id y código, deben coincidir. Si no llega ninguno para el canal, se
resuelve `EMAIL`.

## Requirements

### Requirement: Contrato de los endpoints

El sistema SHALL exponer `POST /v1/proveedores/cuenta-bancaria` y
`PUT /v1/proveedores/cuenta-bancaria/{terceroId}`.

El controlador SHALL:

- Leer y decodificar el JSON rechazando campos desconocidos.
- Exigir `TerceroId` positivo en el `POST`.
- Leer `terceroId` de la ruta en el `PUT`.
- Rechazar un `TerceroId` del body distinto al de la ruta.
- Responder con el envelope `utils_oas` v2.

#### Scenario: POST sin TerceroId

- **WHEN** el cliente envía `POST /v1/proveedores/cuenta-bancaria` sin `TerceroId`
- **THEN** el MID responde `400` y no escribe nada.

#### Scenario: PUT con TerceroId discordante

- **WHEN** el cliente envía `PUT /v1/proveedores/cuenta-bancaria/320521` con
  `"TerceroId": 320522`
- **THEN** el MID responde `400` y no escribe nada.

#### Scenario: PUT con ruta válida

- **WHEN** el cliente envía `PUT /v1/proveedores/cuenta-bancaria/320521`
- **THEN** el MID usa `320521` como tercero, aunque el body lo omita.

### Requirement: Resolución de tercero y proveedor

El sistema SHALL consultar el tercero y exigir que esté activo. SHALL resolver
un único proveedor activo por `TerceroId` y validar que su `TipoProveedor` sea
coherente con el `TipoContribuyenteId` del tercero.

#### Scenario: Tercero inexistente

- **WHEN** el `TerceroId` no existe en `terceros_crud`
- **THEN** el MID responde `404`.

#### Scenario: Tercero inactivo

- **WHEN** el tercero existe pero `Activo` es `false`
- **THEN** el MID responde `409`.

#### Scenario: Sin proveedor

- **WHEN** el tercero no tiene proveedor asociado
- **THEN** el MID responde `404`.

#### Scenario: Proveedor inactivo

- **WHEN** el proveedor existe pero `Activo` es `false`
- **THEN** el MID responde `409`.

#### Scenario: Varios proveedores

- **WHEN** el tercero tiene más de un proveedor
- **THEN** el MID responde `409` y no elige arbitrariamente.

#### Scenario: Tipo incoherente

- **WHEN** el tercero es natural y su proveedor es jurídico
- **THEN** el MID responde `409`.

### Requirement: Validación de catálogos

El sistema SHALL validar `EntidadBancariaId`/`CodigoEntidadBancaria` contra el
tipo `EB`, `TipoCuentaId`/`CodigoTipoCuenta` contra `TCB` y
`TipoCanalContactoId`/`CodigoTipoCanalContacto` contra `MED_COMUNICACION`.

#### Scenario: Código de entidad inexistente

- **WHEN** el cliente envía `"CodigoEntidadBancaria": "NO_EXISTE"`
- **THEN** el MID responde `400` antes de escribir.

#### Scenario: Id y código discordantes

- **WHEN** el cliente envía `EntidadBancariaId` de `BANCOLOMBIA` y
  `CodigoEntidadBancaria` `"AGRARIO"`
- **THEN** el MID responde `400`.

#### Scenario: Canal omitido

- **WHEN** `ContactoPago` llega sin `TipoCanalContactoId` ni
  `CodigoTipoCanalContacto`
- **THEN** el MID resuelve el canal `EMAIL` del catálogo `MED_COMUNICACION`.

### Requirement: Contacto de pago

El sistema SHALL tratar `ContactoPago` como opcional. Cuando llegue, SHALL
crear o actualizar el contacto con propósito `PAGOS` y usarlo como
`ContactoId` de las cuentas que no traigan uno.

La identidad del contacto es
`ProveedorId + TipoCanalContactoId + Proposito`.

#### Scenario: Alta del contacto

- **WHEN** el cliente envía un `ContactoPago` que no existe para el proveedor
- **THEN** el MID crea un `contacto` con `Proposito: "PAGOS"` y
  `UsuarioModificacionId = TerceroId`.

#### Scenario: Mismo correo con otro propósito

- **WHEN** el proveedor ya tiene un contacto `NOTIFICACIONES` con el mismo
  correo del `ContactoPago`
- **THEN** el MID crea un contacto `PAGOS` distinto y no modifica el de
  `NOTIFICACIONES`.

#### Scenario: Cambio de correo

- **WHEN** el cliente envía un `ContactoPago` con el mismo canal y propósito
  pero otro `ValorEspecifico`
- **THEN** el MID actualiza el mismo contacto `PAGOS`.

#### Scenario: Contacto inactivo

- **WHEN** el contacto `PAGOS` existe pero `Activo` es `false`
- **THEN** el MID responde `409` y no lo reactiva.

#### Scenario: ContactoPago omitido

- **WHEN** el cliente envía solo `CuentaBancaria`
- **THEN** el MID crea la cuenta sin contacto y no escribe en `contacto`.

#### Scenario: Correo inválido

- **WHEN** el canal resuelto es `EMAIL` y `ValorEspecifico` no es un correo
  válido
- **THEN** el MID responde `400`.

### Requirement: Cuenta bancaria

El sistema SHALL crear o actualizar cada cuenta. Si llega `Id`, SHALL
actualizar esa cuenta validando que pertenezca al proveedor. Si no llega,
SHALL resolver por
`ProveedorId + EntidadBancariaId + TipoCuentaId + NumeroCuenta`.

#### Scenario: Alta de cuenta

- **WHEN** el cliente envía una cuenta nueva
- **THEN** el MID crea `cuenta_bancaria` con
  `UsuarioModificacionId = TerceroId`.

#### Scenario: Actualización por Id

- **WHEN** el cliente envía `"Id": 1` con un nuevo
  `MontoCapitalAutorizado`
- **THEN** el MID actualiza la cuenta `1` y no crea otra.

#### Scenario: Cambio de número con Id

- **WHEN** el cliente envía `Id` y un `NumeroCuenta` distinto
- **THEN** el MID actualiza la misma fila y no deja una cuenta anterior activa.

#### Scenario: Id de otro proveedor

- **WHEN** el `Id` de la cuenta pertenece a otro proveedor
- **THEN** el MID responde `409`.

#### Scenario: Cuenta inactiva

- **WHEN** la cuenta existe por identidad pero `Activo` es `false`
- **THEN** el MID responde `409` y no la reactiva.

#### Scenario: Duplicados activos

- **WHEN** hay varias cuentas activas con la misma identidad
- **THEN** el MID responde `409` y no elige una.

#### Scenario: ContactoId explícito

- **WHEN** una cuenta envía `ContactoId`
- **THEN** el MID valida que el contacto exista, esté activo y pertenezca al
  proveedor.

### Requirement: Baja lógica de la cuenta

El sistema SHALL permitir desactivar una cuenta con `Activo:false` y su `Id` en
un `PUT`. No SHALL borrar la fila.

#### Scenario: Desactivar cuenta

- **WHEN** el cliente envía `PUT` con `{"Id": 1, "Activo": false}`
- **THEN** el MID actualiza la cuenta `1` con `Activo:false` y auditoría.

#### Scenario: Desactivar en POST

- **WHEN** el cliente envía `Activo:false` en un `POST`
- **THEN** el MID responde `400`.

#### Scenario: Cuenta ya inactiva

- **WHEN** el cliente desactiva una cuenta que ya está inactiva
- **THEN** el MID responde `200` y la reporta como reutilizada.

### Requirement: Campos capturados no persistidos

El sistema SHALL aceptar `NombreTitular`, `CiudadAperturaId` y `EsPrincipal`
en `CuentaBancaria`, devolverlos en la respuesta y advertir que no se
persisten porque el CRUD no tiene esas columnas.

#### Scenario: NombreTitular

- **WHEN** el cliente envía `NombreTitular`
- **THEN** el MID lo devuelve en `Data.CuentaBancaria` y agrega un aviso
  `not_persisted` en `MetaData.Errors`.

#### Scenario: CiudadAperturaId inválido

- **WHEN** el cliente envía un `CiudadAperturaId` que no existe en
  `ubicaciones_crud`
- **THEN** el MID responde `400`.

#### Scenario: EsPrincipal

- **WHEN** el cliente envía `EsPrincipal`
- **THEN** el MID lo devuelve en la respuesta y advierte que no se persiste.

### Requirement: Autorización de giro y tipo de conformación

El sistema SHALL aceptar `AutorizacionGiro` para persona natural y
`TipoConformacionCuenta` para persona jurídica. SHALL escribirlos en
`terceros.info_complementaria_tercero` con los grupos `PROVEEDOR_NATURAL` y
`PROVEEDOR_JURIDICO` respectivamente.

El dominio 3 es la fuente canónica. El dominio 2 SHALL rechazar
`AUTORIZACION_GIRO` y `TIPO_CONF_CUENTA` en `InfoComplementariaTercero` con
`400`.

Valores de `TipoConformacionCuenta`:

```text
INDIVIDUAL_PRINCIPAL
CONJUNTA_MANCOMUNADA
CONSORCIO_UT
```

#### Scenario: Natural con autorización

- **WHEN** el proveedor es natural y llega `"AutorizacionGiro": true`
- **THEN** el MID crea o actualiza `AUTORIZACION_GIRO` con `Dato: true`.

#### Scenario: Jurídica con tipo de conformación

- **WHEN** el proveedor es jurídico y llega
  `"TipoConformacionCuenta": "INDIVIDUAL_PRINCIPAL"`
- **THEN** el MID crea o actualiza `TIPO_CONF_CUENTA` con ese valor.

#### Scenario: Campo de la otra modalidad

- **WHEN** el proveedor es natural y llega `TipoConformacionCuenta`
- **THEN** el MID responde `400`.

#### Scenario: Registro inactivo

- **WHEN** el registro de info complementaria existe pero `Activo` es `false`
- **THEN** el MID responde `409` y no lo reactiva.

### Requirement: Actualización parcial

El sistema SHALL escribir solo las secciones enviadas y SHALL conservar los
campos omitidos. No SHALL borrar cuentas ni contactos.

#### Scenario: PUT solo con cuenta

- **WHEN** el cliente envía solo `CuentaBancaria`
- **THEN** el MID no modifica el `ContactoPago` ni la info complementaria.

#### Scenario: PUT solo con contacto

- **WHEN** el cliente envía solo `ContactoPago`
- **THEN** el MID no modifica las cuentas.

#### Scenario: PUT sin secciones

- **WHEN** el cliente envía `{}` en el `PUT`
- **THEN** el MID responde `400`.

#### Scenario: POST sin cuentas

- **WHEN** el cliente envía `POST` sin `CuentaBancaria`
- **THEN** el MID responde `400`.

### Requirement: Formato persistido de autorización de giro y tipo de conformación

`AUTORIZACION_GIRO` SHALL persistirse como `{"dato": bool}`.
`TIPO_CONF_CUENTA` SHALL persistirse como `{"dato": "<valor>"}`.

`consulta_proveedor` SHALL devolver ambos valores desenvueltos.

#### Scenario: Autorización de giro

- **WHEN** llega `AutorizacionGiro: true`
- **THEN** `terceros_crud` guarda `{"dato": true}`

#### Scenario: Tipo de conformación

- **WHEN** llega `TipoConformacionCuenta: "INDIVIDUAL_PRINCIPAL"`
- **THEN** `terceros_crud` guarda `{"dato": "INDIVIDUAL_PRINCIPAL"}`

### Requirement: Idempotencia

El sistema SHALL comparar los valores persistidos y la auditoría antes de
escribir. Si no hay cambios, SHALL reutilizar.

#### Scenario: Segundo POST idéntico

- **WHEN** el cliente repite el mismo `POST`
- **THEN** el MID responde `200`, no crea ni actualiza y reporta los registros
  en `Resultado.Reutilizados`.

#### Scenario: Solo cambia un campo

- **WHEN** el cliente cambia únicamente el monto
- **THEN** el MID actualiza solo la cuenta y conserva contacto y auditoría.

### Requirement: Fallo parcial

El sistema SHALL responder `206` cuando haya al menos una escritura
materializada y falle una escritura posterior. SHALL conservar en `Data` los
Ids ya creados o actualizados.

#### Scenario: Contacto creado y cuenta fallida

- **WHEN** el contacto se crea y la cuenta falla
- **THEN** el MID responde `206` con `ContactoPagoId` y el aviso en
  `MetaData.Errors`.

#### Scenario: Cuenta 1 creada y cuenta 2 fallida

- **WHEN** la primera cuenta se crea y la segunda falla
- **THEN** el MID responde `206` con la primera cuenta en `Data` y en
  `Resultado.Creados`.

### Requirement: Auditoría

El sistema SHALL enviar `UsuarioModificacionId = TerceroId` del proveedor en
`contacto` y `cuenta_bancaria`, tanto en `POST` como en `PUT`.

#### Scenario: Alta natural

- **WHEN** se registra la cuenta del tercero `320521`
- **THEN** `contacto.usuario_modificacion_id` y
  `cuenta_bancaria.usuario_modificacion_id` valen `320521`.

#### Scenario: Alta jurídica

- **WHEN** se registra la cuenta del tercero `320522`
- **THEN** ambos campos valen `320522`, no el tercero del representante.

### Requirement: Errores y envelope

El sistema SHALL usar el envelope `utils_oas` v2 y los siguientes códigos:

| Código | Caso |
|---|---|
| `200` | Solo actualizaciones o reutilización. |
| `201` | Al menos una creación. |
| `206` | Fallo parcial con `MetaData.Errors`. |
| `400` | Validación, catálogo inválido, sección incompleta. |
| `404` | Tercero, proveedor o cuenta por Id inexistente. |
| `409` | Inactivo, duplicado, tipo incoherente, pertenencia. |
| `500` | Configuración o catálogo incompleto. |
| `502/504` | Dependencia caída o timeout. |

#### Scenario: Error de catálogo

- **WHEN** el catálogo `EB`, `TCB` o `MED_COMUNICACION` no está configurado
- **THEN** el MID responde `500` con un mensaje neutro.

#### Scenario: Timeout

- **WHEN** `terceros_crud` o `gestion_proveedores_crud` excede el tiempo
- **THEN** el MID responde `504`.

### Requirement: Concurrencia

El sistema SHALL serializar las escrituras del mismo tercero para evitar
contactos o cuentas duplicadas.

#### Scenario: Dos POST simultáneos

- **WHEN** dos solicitudes del mismo tercero llegan al mismo tiempo
- **THEN** solo una crea el contacto y la cuenta; la otra los reutiliza.

## Escenarios E2E

| Escenario | Tercero | Proveedor | Resultado esperado |
|---|---|---:|---|
| Alta natural | `320521` | `1` | `201`, contacto `PAGOS`, cuenta nueva, `AUTORIZACION_GIRO`. |
| Reenvío natural | `320521` | `1` | `200`, todo reutilizado. |
| Alta jurídica | `320522` | `6` | `201/200`, cuenta y `TIPO_CONF_CUENTA`. |
| Actualización por Id | `320522` | `6` | `200`, misma cuenta. |
| Cambio de correo | `320522` | `6` | `200`, mismo contacto `PAGOS`. |
| Colisión de correo | `320522` | `6` | Contacto `PAGOS` separado de `NOTIFICACIONES`. |
| Cuenta inactiva | — | — | `409`. |
| Contacto inactivo | — | — | `409`. |
| Catálogo inválido | — | — | `400`. |
| Fallo parcial | — | — | `206` con Ids materializados. |

## Configuración

```bash
MID_TIPO_PARAMETRO_ENTIDAD_BANCARIA=EB
MID_TIPO_PARAMETRO_TIPO_CUENTA=TCB
MID_TIPO_PARAMETRO_CANAL_CONTACTO=MED_COMUNICACION
MID_CODIGO_CANAL_CONTACTO_PAGO=EMAIL
MID_PROPOSITO_CONTACTO_PAGO=PAGOS
MID_GRUPO_PROVEEDOR_NATURAL=PROVEEDOR_NATURAL
MID_GRUPO_PROVEEDOR_JURIDICO=PROVEEDOR_JURIDICO
MID_TIPO_PROVEEDOR_NATURAL=1
MID_TIPO_PROVEEDOR_JURIDICO=2
MID_TIPO_CONTRIBUYENTE_NATURAL=1
MID_TIPO_CONTRIBUYENTE_JURIDICA=2
```

## Fuera de alcance

- No se modifica `gestion_proveedores_crud`.
- No se agregan columnas `nombre_titular`, `ciudad_apertura_id` ni
  `es_principal`.
- No se agregan índices únicos ni checks de base de datos.
- No se crean catálogos nuevos.
- No se implementa la consulta agregada.
- No se modifica el MF.
