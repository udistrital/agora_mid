package services

import "context"

// WithAuthorization incorpora el encabezado Authorization al contexto
// para que utils_oas lo propague en las peticiones HTTP hacia los CRUD.
//
// La clave "Authorization" se conserva por compatibilidad con utils_oas/v2.0.2.
func WithAuthorization(ctx context.Context, authorization string) context.Context {
	if authorization == "" {
		return ctx
	}

	return context.WithValue(ctx, "Authorization", authorization)
}
