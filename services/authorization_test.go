package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/udistrital/utils_oas/v2/request"
)

func TestAuthorizationPropagation(t *testing.T) {
	const expectedAuthorization = "Bearer test-token"

	tests := []struct {
		name string
		call func(context.Context, string, any) (int, error)
	}{
		{
			name: "GET",
			call: func(ctx context.Context, url string, target any) (int, error) {
				return request.GetWithContext(ctx, url, target)
			},
		},
		{
			name: "POST",
			call: func(ctx context.Context, url string, target any) (int, error) {
				return request.PostWithContext(ctx, url, map[string]string{
					"test": "payload",
				}, target)
			},
		},
		{
			name: "PUT",
			call: func(ctx context.Context, url string, target any) (int, error) {
				return request.PutWithContext(ctx, url, map[string]string{
					"test": "payload",
				}, target)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					if got := r.Header.Get("Authorization"); got != expectedAuthorization {
						t.Errorf(
							"Authorization incorrecto: esperado %q, recibido %q",
							expectedAuthorization,
							got,
						)
					}

					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(`{"success":true}`))
				},
			))
			defer server.Close()

			// La clave coincide con la clave privada utilizada por utils_oas/v2.0.2.
			ctx := context.WithValue(
				context.Background(),
				"Authorization",
				expectedAuthorization,
			)

			var response map[string]bool

			status, err := tt.call(ctx, server.URL, &response)

			if err != nil {
				t.Fatalf("Error en la petición: %v", err)
			}

			if status != http.StatusOK {
				t.Errorf("Status esperado %d, recibido %d", http.StatusOK, status)
			}

			if !response["success"] {
				t.Errorf("Respuesta inesperada: %+v", response)
			}
		})
	}
}
