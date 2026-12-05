package services

import (
	"testing"

	"github.com/udistrital/agora_mid/models"
)

func TestProveedorNaturalIgualDistingueNULLDeFalseYCero(t *testing.T) {
	falso := false
	cero := int64(0)
	entrada := &models.ProveedorNaturalInput{
		Pensionado:         &falso,
		ExperienciaLaboral: &cero,
	}
	registro := map[string]any{
		"Pensionado":         nil,
		"ExperienciaLaboral": nil,
	}
	if proveedorNaturalIgual(registro, entrada) {
		t.Fatal("un NULL no debe considerarse igual a false/0 cuando llega un valor explícito")
	}
}

func TestProveedorJuridicoIgualDistingueNULLDeFalse(t *testing.T) {
	falso := false
	plan := &planProveedorJuridico{
		pyme: &falso,
	}
	registro := map[string]any{
		"Pyme": nil,
	}
	if proveedorJuridicoIgual(registro, plan) {
		t.Fatal("un NULL no debe considerarse igual a false cuando llega un valor explícito")
	}
}
