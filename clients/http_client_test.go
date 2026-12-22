package clients

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPClientPropagaAuthorizationDesdeContexto(t *testing.T) {
	const token = "Bearer token-ficticio-prueba"

	var receivedAuthorization string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedAuthorization = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"resultado": "ok"})
	}))
	defer server.Close()

	ctx := context.WithValue(context.Background(), "Authorization", token)

	client := HTTPClient{
		Client: server.Client(),
	}

	var response map[string]string

	_, err := client.Get(ctx, server.URL, &response)
	if err != nil {
		t.Fatalf("la petición HTTP falló: %v", err)
	}

	if receivedAuthorization != token {
		t.Fatalf(
			"Authorization recibido incorrecto: esperado %q, recibido %q",
			token,
			receivedAuthorization,
		)
	}

	if response["resultado"] != "ok" {
		t.Fatalf("respuesta inesperada: %#v", response)
	}
}
