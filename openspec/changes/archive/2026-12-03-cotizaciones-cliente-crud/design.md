# Design

## Context

Ver `proposal.md` - Why. Los services de terceros (`services/terceros.go`) y de
proveedores (`services/gestion_proveedores.go`) ya implementan `GetAll`,
`GetOne`, `Post`, `Put` delegando en `utils_oas/v2/request` y comparten las
utilidades HTTP de `services/http_utils.go`: `unirURL`, `construirURL`,
`traducir`, `esEOFDecodificacion`, `etapaSinRespuesta`, `registrarLogs`,
`hostPuerto` y el tipo `errPublico`. Cada service aporta su clave de host, su
identificador de log y sus mensajes públicos neutros.

El contrato compartido es `(ctx, endpoint[, payload], target) (ok, statusCode,
err)`, con filtros por `url.Values`, éxito 200–226, 204/EOF como éxito, rechazo
HTTP sin decodificar, error público neutro y un log por fallo.

El CRUD de cotizaciones (`cotizaciones_crud`, rama `feature/78-nuevo-modelo`)
expone recursos genéricos `/v1/<recurso>/` y `/v1/<recurso>/{id}` sobre sus
tablas. Comportamiento verificado contra el CRUD local el 2 de diciembre: el
`PUT` reemplaza el registro completo; no existe ruta `PATCH`; el listado admite
filtros exactos y de texto parcial (`__icontains`, `__contains`,
`__startswith`), `sortby`, `order`, `limit`, `offset` y devuelve `Total`; un
campo de filtro inexistente responde `500`; un id inexistente en `GET` responde
`404`.

El `ParametrosService` (`services/parametros.go`) ya existe y consume
`parametros` por otra vía: usa `clients.HTTPClient` y recibe su `BaseURL` por
inyección en `NewParametrosService`, no lee una clave de configuración. `main.go`
lo construye con `urls["parametros"]`, resuelto por la cadena
`PARAMETROS_CRUD_SERVICE` → `conf/app.conf` → `config.Load` →
`ServiceURLs["parametros"]`.

## Goals / Non-Goals

**Goals:**
- Service de cotizaciones con el mismo contrato y convenciones que proveedores,
  reutilizando `services/http_utils.go` sin modificarlo.
- Clave de configuración propia `CotizacionesCrudHost` para aislar el host.
- Documentar como capacidad el comportamiento observable del `ParametrosService`
  ya implementado, sin reescribir su código.

**Non-Goals:**
- Rutas, controladores y modelos concretos de solicitud de cotización.
- Enriquecimiento de campos y auditoría de borradores: pertenecen a las historias
  de borrador y de consulta, no a este cliente de transporte.
- Verbo `DELETE` y cualquier escritura sobre `parametros`.
- Cambiar el comportamiento observable de terceros, proveedores o del propio
  `ParametrosService`.

## Decisions

### Nuevo service `services/cotizaciones.go`, gemelo de proveedores
El service de cotizaciones replica la estructura de
`services/gestion_proveedores.go`: una constante de clave de host
(`CotizacionesCrudHost`), un identificador de log (`cotizaciones`), tres
mensajes públicos neutros, una función `hostCotizaciones()` que lee la clave con
`beego.AppConfig.String`, y `GetAll`, `GetOne`, `Post`, `Put` que delegan en
`construirURL`/`traducir` compartidas y en `request.*WithContext`. No se duplica
ninguna utilidad HTTP.

Alternativa considerada: un cliente genérico parametrizable por struct
(`clienteCRUD{servicio, host, msgs}`) que sirviera a los tres CRUD. El design
archivado de proveedores ya evaluó y pospuso esa abstracción para dos services;
con un tercero sigue siendo prematura y más intrusiva que añadir un archivo
análogo. Se mantiene el patrón por archivo; el struct queda como evolución
futura si crecen los CRUD consumidos.

### Transporte puro: `endpoint` por parámetro, sin conocimiento de dominio
El service recibe el `endpoint` del recurso como cadena
(`hist_mst_solicitud_cotizacion`, `hist_mst_solicitud_cotizacion/1`) en lugar de
exponer una función por recurso. Mantiene el cliente agnóstico de los 20 recursos
del CRUD y traslada la composición por recurso a la capa de negocio. Es el mismo
enfoque que proveedores (`proveedor`, `proveedor/15`).

### Actualización con `PUT` y objeto completo, sin `PATCH`
El CRUD no registra ruta `PATCH` y su `PUT` reemplaza el registro completo. El
service expone `Put` y no `Patch`. La semántica de fusión por campo (campo
omitido que no cambia, `null` que borra, cadena vacía que reemplaza) es
responsabilidad de la capa de negocio: esa capa leerá el registro, fusionará los
campos recibidos y enviará el objeto completo con `Put`. Este cliente no
implementa esa fusión.

### Configuración: clave propia `CotizacionesCrudHost`
Se añade `CotizacionesCrudHost = ${COTIZACIONES_CRUD_SERVICE}` en `conf/app.conf`
y `COTIZACIONES_CRUD_SERVICE` en `.env.example`, siguiendo el patrón de
`GestionProveedoresCrudHost`/`GESTION_PROVEEDORES_CRUD_SERVICE`. El service lee la
clave con `beego.AppConfig.String("CotizacionesCrudHost")`, igual que
proveedores, sin pasar por el struct `config.Config`.

### `parametros-crud-cliente` es descriptivo del código existente
La capacidad documenta el comportamiento observable de `ParametrosService` tal
como está: validación de existencia y vigencia, validación por tipo, resolución
por código y tipo con desambiguación por menor Id, distinción entre `404`
(ausencia) y error de dependencia (fallo), caché con vencimiento positivo y
negativo, y solo lectura. La spec no afirma que el service lea una clave de
configuración, porque recibe la `BaseURL` por inyección. No se toca el código ni
la configuración de parámetros.

Alternativa descartada: crear un cliente de parámetros gemelo de proveedores con
host `ParametrosCrudHost` y `GetAll/GetOne` sobre `utils_oas/v2/request`. Sería
un segundo cliente de parámetros, duplicado y sin consumidores, en contra de
YAGNI y del patrón de centralización ya adoptado.

### Las capacidades de caracterización no cambian
Las specs `caracterizacion-proveedor-natural` y `caracterizacion-proveedor-juridica`
mencionan que validan catálogos contra `parametros`/`PARAMETROS_CRUD_SERVICE`.
Esa mención es un requisito de esas capacidades (el consumidor) y sigue siendo
cierta; la nueva capacidad describe el servicio de catálogos (el proveedor del
dato). No se contradicen, así que no hay capacidades modificadas.

## Risks / Trade-offs

- [El filtro con un campo inexistente devuelve `500` en el CRUD] → El cliente no
  valida los nombres de los campos de filtro; esa validación corresponde a la
  capa de negocio antes de invocar `GetAll`. El cliente traduce ese `500` como
  rechazo HTTP, que es el comportamiento correcto para transporte.
- [El `PUT` reemplaza el registro completo] → Un consumidor que envíe un objeto
  parcial borraría campos. El cliente no puede evitarlo porque es transporte; la
  mitigación (leer, fusionar y enviar completo) vive en la capa de negocio y se
  documentará en la historia de borrador, no aquí.
- [Describir código existente en una spec puede desalinearse del código] → La
  spec se verifica contra `services/parametros.go` en las tareas, afirmando solo
  comportamiento presente; no se añaden requisitos que el código no cumpla.
- [Un tercer service que repite el patrón acentúa la duplicación por archivo] →
  Aceptado por ahora; la abstracción por struct queda registrada como evolución
  futura si aparece un cuarto CRUD.
