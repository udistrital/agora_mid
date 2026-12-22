package helper

import (
	"context"
	"errors"
	"testing"

	"github.com/udistrital/agora_mid/config"
)

type resolverFalloRelacionTest struct {
	recuperarErr      error
	materializarCount int
}

func (r *resolverFalloRelacionTest) Recuperar(
	ctx context.Context,
	rel config.RelationConfig,
	payload map[string]any,
	keys []string,
) (map[string]any, error) {
	if r.recuperarErr != nil {
		return nil, r.recuperarErr
	}
	return nil, nil
}

func (r *resolverFalloRelacionTest) Materialize(
	ctx context.Context,
	rel config.RelationConfig,
	payload map[string]any,
	keys []string,
) (map[string]any, error) {
	r.materializarCount++
	return map[string]any{"Id": 101}, nil
}

func (r *resolverFalloRelacionTest) Eliminar(
	ctx context.Context,
	rel config.RelationConfig,
	id any,
) error {
	return nil
}

func nuevoEscenarioFalloRecuperacionTest() (
	map[string]any,
	config.ServiceConfig,
	WriteResolverRegistry,
	*resolverFalloRelacionTest,
	*resolverFalloRelacionTest,
) {
	raiz := &resolverFalloRelacionTest{}
	hijo := &resolverFalloRelacionTest{
		recuperarErr: errors.New("error HTTP 500"),
	}

	relacion := config.RelationConfig{
		Name:           "contacto",
		RelatedService: "contactos",
		RelatedAPI:     "contactos",
		Direction:      config.DirectionLocalToRelated,
		LocalField:     "Id",
		RelatedField:   "ProveedorId",
		Cardinality:    config.CardinalityOne,
		MappedName:     "Contacto",
		AllowedFields:  []string{"Nombre"},
		Write: &config.WriteConfig{
			WritableFields: []string{"Nombre"},
			KeyPropagation: config.KeyPropagationFK,
			Policy: config.WriteVerbPolicy{
				Creatable: true,
				Updatable: true,
			},
		},
	}

	cfg := config.ServiceConfig{
		Service: "proveedores",
		Write: &config.WriteConfig{
			WritableFields: []string{"Nombre"},
		},
		Relations: []config.RelationConfig{relacion},
	}

	body := map[string]any{
		"Nombre": "Proveedor de prueba",
		"Contacto": map[string]any{
			"Nombre": "Contacto de prueba",
		},
	}

	registry := NewWriteResolverRegistry(raiz, map[string]WriteResolver{
		"contactos": hijo,
	})

	return body, cfg, registry, raiz, hijo
}

func TestWriteFalloRecuperacionRelacionNotifyOmiteMaterializacion(t *testing.T) {
	body, cfg, registry, raiz, hijo := nuevoEscenarioFalloRecuperacionTest()

	resultado, err := Write(
		context.Background(),
		body,
		cfg,
		registry,
		WriteOptions{OnRelationError: config.OnRelationErrorNotify},
	)
	if err != nil {
		t.Fatalf("Write() devolvió un error inesperado: %v", err)
	}

	if raiz.materializarCount != 1 {
		t.Errorf(
			"se esperaba una materialización de la raíz; se obtuvieron %d",
			raiz.materializarCount,
		)
	}

	if hijo.materializarCount != 0 {
		t.Errorf(
			"la relación omitida no debe materializarse; se obtuvieron %d escrituras",
			hijo.materializarCount,
		)
	}

	if len(resultado.Warnings) != 1 {
		t.Fatalf(
			"se esperaba un aviso por el fallo de la relación; se obtuvieron %d",
			len(resultado.Warnings),
		)
	}

	if resultado.Warnings[0].Path != "Contacto" {
		t.Errorf(
			"ruta del aviso incorrecta: se obtuvo %q",
			resultado.Warnings[0].Path,
		)
	}
}

func TestWriteFalloRecuperacionRelacionFailAbortaAntesDeEscribir(t *testing.T) {
	body, cfg, registry, raiz, hijo := nuevoEscenarioFalloRecuperacionTest()

	_, err := Write(
		context.Background(),
		body,
		cfg,
		registry,
		WriteOptions{OnRelationError: config.OnRelationErrorFail},
	)

	if err == nil {
		t.Fatal("se esperaba un error fatal por el fallo de recuperación de la relación")
	}

	if !EsErrorFatalEscritura(err) {
		t.Errorf("se esperaba errorFatalEscritura; se obtuvo: %T: %v", err, err)
	}

	if raiz.materializarCount != 0 {
		t.Errorf(
			"la raíz no debe materializarse tras el aborto del pre-pass; se obtuvieron %d escrituras",
			raiz.materializarCount,
		)
	}

	if hijo.materializarCount != 0 {
		t.Errorf(
			"la relación no debe materializarse tras el fallo de recuperación; se obtuvieron %d escrituras",
			hijo.materializarCount,
		)
	}
}
