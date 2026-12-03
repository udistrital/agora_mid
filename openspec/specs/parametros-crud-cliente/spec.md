# parametros-crud-cliente Specification

## Purpose

Permite a la capa de servicios del middleware leer catálogos del CRUD de
parámetros para validar su existencia y vigencia y para resolver un parámetro
por su código y tipo, enriqueciendo campos sin crear ni modificar parámetros.

## Requirements

### Requirement: Fuente de la URL base de parámetros
El service de parámetros SHALL recibir su URL base al construirse, resuelta
desde la configuración del middleware (variable `PARAMETROS_CRUD_SERVICE`). El
service SHALL anteponer esa base a la ruta `/v1/...` de cada consulta.

#### Scenario: URL base ausente
- **WHEN** el service se consulta con una URL base vacía
- **THEN** no realiza ninguna petición HTTP y devuelve un error que impide tratar el parámetro como válido

### Requirement: Validación de existencia y vigencia de un parámetro
El service SHALL confirmar que un parámetro existe y está activo. Un identificador
no positivo SHALL tratarse como ausencia sin consultar. Un parámetro inactivo
SHALL tratarse como no vigente.

#### Scenario: Parámetro activo
- **WHEN** se valida la existencia de un parámetro cuyo registro responde `Activo: true`
- **THEN** el service lo reporta como existente y vigente

#### Scenario: Parámetro inactivo
- **WHEN** el registro del parámetro responde `Activo: false`
- **THEN** el service lo reporta como no vigente

#### Scenario: Identificador no positivo
- **WHEN** se valida un parámetro con identificador menor o igual a cero
- **THEN** el service lo reporta como ausente sin realizar ninguna petición HTTP

### Requirement: Validación del tipo de un parámetro
El service SHALL confirmar que un parámetro existe, está activo y pertenece al
tipo indicado por el código de abreviación de su tipo. Con un tipo vacío SHALL
validar solo existencia y vigencia.

#### Scenario: Parámetro del tipo esperado
- **WHEN** se valida que un parámetro activo pertenece a un tipo cuyo código de abreviación coincide
- **THEN** el service lo reporta como válido para ese tipo

#### Scenario: Parámetro de otro tipo
- **WHEN** el parámetro activo pertenece a un tipo cuyo código no coincide con el indicado
- **THEN** el service lo reporta como no válido para ese tipo

### Requirement: Resolución de un parámetro por código y tipo
El service SHALL resolver el identificador de un parámetro activo a partir de su
código de abreviación y del código de su tipo, consultando el listado del CRUD
con esos filtros y `Activo:true`. El par (código, tipo) es estable entre
ambientes, a diferencia del identificador.

#### Scenario: Código y tipo presentes
- **WHEN** se resuelve un parámetro cuyo código y tipo corresponden a un único registro activo
- **THEN** el service devuelve su identificador y lo marca como existente

#### Scenario: Código o tipo vacío
- **WHEN** el código o el código de tipo recibido está vacío
- **THEN** el service devuelve ausencia sin realizar ninguna petición HTTP

#### Scenario: Código o tipo con caracteres de filtro reservados
- **WHEN** el código o el tipo contiene los caracteres `,` o `:` que estructuran el filtro del CRUD
- **THEN** el service rechaza la consulta con un error de validación sin realizar ninguna petición HTTP

### Requirement: Desambiguación por menor identificador
Cuando varias filas activas coincidan con un mismo código y tipo, el service
SHALL elegir la de menor identificador y SHALL marcar el resultado como ambiguo
para que el llamador no elija arbitrariamente.

#### Scenario: Varias coincidencias activas
- **WHEN** el CRUD devuelve más de un registro activo para el mismo código y tipo
- **THEN** el service devuelve el identificador de menor valor y marca el resultado como ambiguo

### Requirement: Una consulta fallida es un fallo y no una ausencia
El service SHALL distinguir un `404` del CRUD, que significa ausencia del
parámetro, de un error de dependencia (transporte, rechazo HTTP distinto de
`404` o respuesta no decodificable), que SHALL propagarse como fallo y NO SHALL
tratarse como ausencia.

#### Scenario: Recurso inexistente
- **WHEN** el CRUD responde `404` al consultar un parámetro
- **THEN** el service lo reporta como ausente

#### Scenario: Dependencia no disponible
- **WHEN** la consulta al CRUD falla por transporte, por un estado distinto de `404` o por una respuesta no decodificable
- **THEN** el service devuelve un error y no reporta el parámetro como ausente

### Requirement: Caché de resultados con vencimiento
El service SHALL cachear en memoria los resultados de las consultas con un
vencimiento: los positivos y los registros inactivos por un periodo mayor y las
ausencias (`404`) por un periodo menor. Los errores de dependencia NO SHALL
cachearse. Una entrada vencida SHALL descartarse y volver a consultarse.

#### Scenario: Reuso de un resultado vigente
- **WHEN** se consulta dos veces el mismo parámetro dentro del periodo de vigencia de la caché
- **THEN** la segunda consulta usa el valor cacheado y no realiza una nueva petición HTTP

#### Scenario: Ausencia cacheada por un periodo menor
- **WHEN** una consulta devuelve `404` y se repite dentro del periodo de la caché negativa
- **THEN** la segunda consulta usa la ausencia cacheada sin nueva petición HTTP

### Requirement: Solo lectura de catálogos
El service SHALL limitarse a leer catálogos para validar y enriquecer campos. NO
SHALL crear, actualizar ni eliminar parámetros.

#### Scenario: Enriquecimiento sin escritura
- **WHEN** el service resuelve o valida un parámetro para enriquecer un campo
- **THEN** solo emite peticiones de lectura y no crea ni modifica ningún parámetro
