# Proposal

## Why

El middleware consumirá el CRUD de cotizaciones (`cotizaciones_crud`) para las
operaciones de negocio de solicitudes de cotización, pero hoy no existe un
service que hable con ese CRUD por HTTP. Falta además una capacidad que describa
el consumo de catálogos de `parametros`, que ya ocurre en el código
(`services/parametros.go`) sin especificación propia. Este cambio establece la
capa de transporte y la lectura de catálogos que las historias posteriores de
borrador y de consulta necesitan como base.

## What Changes

- Se crea el service del CRUD de cotizaciones en el paquete `services` con
  `GetAll`, `GetOne`, `Post` y `Put`, con las mismas firmas y convenciones que
  el service de proveedores: `context.Context` como primer parámetro,
  `target any`, retorno `(ok, statusCode, err)`, filtros por `url.Values`, y
  ejecución vía `utils_oas/v2/request`. Lee su URL base de una clave de
  configuración propia (`CotizacionesCrudHost`, expandida desde
  `COTIZACIONES_CRUD_SERVICE`).
- El service reutiliza sin cambios las utilidades HTTP compartidas de
  `services/http_utils.go` (`construirURL`, `traducir`, `registrarLogs`,
  `errPublico`, `esEOFDecodificacion`, `etapaSinRespuesta`, `hostPuerto`),
  parametrizando su identidad de service (`servicio=cotizaciones`) y sus
  mensajes públicos neutros.
- La actualización usa `PUT` con el objeto completo. No se expone `Patch`: el
  CRUD de cotizaciones no registra ruta `PATCH`, y la semántica de fusión por
  campo (campo omitido, `null`, cadena vacía) es responsabilidad de la capa de
  negocio de historias posteriores, no de este cliente de transporte.
- El service es transporte puro: no enriquece campos, no aplica auditoría y no
  conoce recursos concretos del dominio. Recibe el `endpoint` del recurso como
  parámetro (por ejemplo `hist_mst_solicitud_cotizacion` o
  `hist_mst_solicitud_cotizacion/1`) sobre los recursos genéricos
  `/v1/<recurso>/` del CRUD.
- Se documenta como capacidad el `ParametrosService` ya existente
  (`services/parametros.go`): lectura de catálogos para validar existencia y
  vigencia, resolución de un parámetro por código y tipo, desambiguación por
  menor Id y caché en memoria con vencimiento. No se crea código nuevo de
  parámetros ni una clave de configuración nueva para él; la URL base se inyecta
  en su construcción.

Fuera de alcance: rutas públicas y controladores del MID; modelos concretos de
solicitud de cotización; enriquecimiento y auditoría de borradores; el verbo
`DELETE`; cualquier operación de escritura sobre `parametros`.

## Capabilities

### New Capabilities
- `cotizaciones-crud-cliente`: consumo por HTTP del CRUD de cotizaciones desde la
  capa de servicios (`GetAll`, `GetOne`, `Post`, `Put`), con el contrato de
  terceros y proveedores (`target`, `(ok, statusCode, err)`, error público
  neutro, un registro por fallo), host propio `CotizacionesCrudHost`,
  actualización con `PUT`, y reutilización de las utilidades HTTP compartidas.
- `parametros-crud-cliente`: lectura de catálogos del CRUD de `parametros` para
  validar existencia y vigencia, resolver un parámetro por código y tipo con
  desambiguación por menor Id, y cachear resultados positivos y negativos con
  vencimiento. Capacidad descriptiva del `ParametrosService` ya implementado; no
  crea ni modifica parámetros.

### Modified Capabilities
<!-- Ninguna. La capacidad parametros-crud-cliente consolida un comportamiento
     ya existente sin cambiar el contrato de las capacidades de caracterización,
     que siguen validando catálogos contra parametros como requisito propio. El
     service de cotizaciones es código nuevo que no altera contratos previos. -->

## Impact

- **Código nuevo**: `services/cotizaciones.go` y `services/cotizaciones_test.go`.
- **Código existente documentado, sin cambios**: `services/parametros.go`
  (`ParametrosService`), descrito por la capacidad `parametros-crud-cliente`.
- **Configuración**: clave nueva `CotizacionesCrudHost`, expandida desde la
  variable `COTIZACIONES_CRUD_SERVICE`, en `conf/app.conf` y `.env.example`. La
  cadena de configuración de `parametros` ya existe
  (`PARAMETROS_CRUD_SERVICE` → clave en `conf/app.conf` → `config.Load` →
  `ServiceURLs["parametros"]` → inyección en `NewParametrosService`) y no cambia.
- **Dependencias**: sin cambios; se reutiliza `utils_oas/v2` y las utilidades de
  `services/http_utils.go`, ya presentes.
- **CRUD externo**: `cotizaciones_crud` expone recursos genéricos
  `/v1/<recurso>/` y `/v1/<recurso>/{id}` sin cambios previstos.
- **Pruebas**: se añaden las del service de cotizaciones con `httptest` (verbo,
  ruta, aislamiento del host, filtros, escrituras, traducción de resultados,
  logs y cancelación). Las pruebas existentes de parámetros siguen pasando.
