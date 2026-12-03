# Tasks

## 1. Configuración del host de cotizaciones

- [ ] 1.1 Añadir `CotizacionesCrudHost = ${COTIZACIONES_CRUD_SERVICE}` en `conf/app.conf` y `COTIZACIONES_CRUD_SERVICE` (URL de ejemplo) en `.env.example`, siguiendo el patrón de `GestionProveedoresCrudHost`. Verificar con `grep` que ambas claves existen y que el nombre coincide con el que leerá el service (cubre "Resolución de la URL base de cotizaciones").

## 2. Lectura: GetAll y GetOne del service de cotizaciones

- [ ] 2.1 Escribir en `services/cotizaciones_test.go` una prueba con `httptest.NewServer` que, usando `GetOne` y `GetAll`, afirme el verbo `GET`, que la ruta conserva el prefijo `/v1` del host, que `GetOne` consulta el recurso individual (`hist_mst_solicitud_cotizacion/1`) y `GetAll` el listado (`hist_mst_solicitud_cotizacion`), y que la respuesta se decodifica en el `target` (objeto vs. lista). Confirmar que la prueba falla porque el service no existe todavía (cubre "Obtención de un recurso individual con target" y "Listado de recursos con target y filtros opcionales"). Marcar la prueba con un comentario de prueba roja.
- [ ] 2.2 Escribir la prueba de filtros de `GetAll` con `httptest`: filtros de texto parcial, orden y paginación (`query=Titulo__icontains:obra`, `sortby=Id`, `order=desc`, `limit=10`, `offset=0`) más un parámetro previo en el endpoint; afirmar que se conserva el prefijo, el parámetro previo, los valores repetidos y que los caracteres especiales se escapan una sola vez. Confirmar que falla por ausencia del service (cubre "Listado de recursos con target y filtros opcionales").
- [ ] 2.3 Crear `services/cotizaciones.go` con `hostCotizaciones()` leyendo `CotizacionesCrudHost`, el identificador de log `cotizaciones`, los mensajes públicos neutros, y `GetAll`/`GetOne` que delegan en `construirURL` y `traducir` de `http_utils.go` y en `request.GetWithContext`. Verificar que `go test ./services/ -run 'Cotizaciones'` pasa las pruebas 2.1 y 2.2 y retirar el comentario de prueba roja.

## 3. Escritura: Post y Put del service de cotizaciones

- [ ] 3.1 Escribir en `services/cotizaciones_test.go` la prueba de `Post` con `httptest`: afirmar una sola petición `POST`, `Content-Type: application/json`, cuerpo recibido igual al enviado, decodificación de la 201 en un `target` distinto y retorno `(true, 201, nil)`; y un caso de payload no serializable (`make(chan int)`) que produce cero peticiones y `(false, 500, errPublico)`. Confirmar que falla por ausencia de `Post` (cubre "Creación de un recurso con target"). Marcar con comentario de prueba roja.
- [ ] 3.2 Escribir la prueba de `Put` con `httptest`: afirmar que el método HTTP es `PUT` y nunca `PATCH`, una sola petición, y decodificación de la respuesta en `target` con `(true, statusRemoto, nil)`. Confirmar que falla por ausencia de `Put` (cubre "Actualización de un recurso con PUT" y "La actualización no emite PATCH").
- [ ] 3.3 Implementar `Post` y `Put` en `services/cotizaciones.go` delegando en `request.PostWithContext`/`request.PutWithContext` y en `traducir`. Verificar que `go test ./services/ -run 'Cotizaciones'` pasa 3.1 y 3.2 y retirar los comentarios de prueba roja.

## 4. Aislamiento del host

- [ ] 4.1 Escribir una prueba con tres `httptest.NewServer` (terceros, proveedores, cotizaciones) que, al invocar una operación de cotizaciones, afirme que solo el servidor de cotizaciones recibe la petición y los otros dos no. Confirmar que falla antes de existir el service y luego pasa (cubre "Aislamiento del host por service").

## 5. Traducción de resultados, cancelación y registro

- [ ] 5.1 Escribir pruebas con `httptest` para la traducción de resultados de cotizaciones: 204 sin cuerpo → `(true, 204, nil)`; rechazo HTTP (400/404/500) → `(false, statusRemoto, errPublico)` sin poblar `target`; cuerpo truncado con éxito HTTP → `(false, statusRemoto, errPublico)`; servidor cerrado antes de la petición → `(false, 500, errPublico)`. Confirmar que fallan sin el service y luego pasan (cubre "Traducción de resultados compartida"). Marcar con comentario de prueba roja mientras estén rojas.
- [ ] 5.2 Escribir la prueba de cancelación: un `context` cancelado antes de completar devuelve `(false, 500, errPublico)`. Verificar con `go test ./services/ -run 'Cotizaciones'` (cubre "Propagación del contexto de cancelación").
- [ ] 5.3 Escribir la prueba de log y error público usando el capturador de logs sin variable global: ante un fallo, una sola entrada con `servicio=cotizaciones` y host presente, `err.Error()` sin host/puerto/URL, y la línea de log sin payloads ni valores de filtros. Verificar con `go test ./services/ -run 'Cotizaciones'` (cubre "Error público neutro y registro de la causa").

## 6. Verificación de que la spec de parámetros casa con el código

- [ ] 6.1 Cotejar `specs/parametros-crud-cliente/spec.md` contra `services/parametros.go` afirmando que cada requisito corresponde a comportamiento presente: existencia/vigencia (`ParametroExiste`), tipo (`ParametroDeTipo`), resolución por código y tipo con rechazo de `,`/`:` y desambiguación por menor Id (`ResolverParametroPorCodigo`), `404` como ausencia frente a error de dependencia como fallo, y caché con TTL positivo/negativo. Verificar que las pruebas existentes de parámetros siguen pasando con `go test ./services/ -run 'Parametro'` sin modificar el código; anotar cualquier requisito de la spec sin respaldo en el código para corregir la spec antes de cerrar.

## 7. Verificación de integración

- [ ] 7.1 Ejecutar `go build ./...`, `go test ./services/...` y `go vet ./services/...`; verificar que compila, que todas las pruebas de services (terceros, proveedores, cotizaciones y parámetros) pasan y que `vet` está limpio.
- [ ] 7.2 Ejecutar `openspec validate cotizaciones-cliente-crud --strict` y verificar que el change pasa sin errores.

## Workflow follow-up

- Archivar el change tras implementar y satisfacer la revisión del proyecto; publicar las specs en `openspec/specs/`.
- Corregir en `agora_documentacion:docs/issue-83` la descripción de `parametros-crud-cliente` (no es gemelo de terceros; es el servicio de catálogos existente) y registrar la cadena de configuración real.
