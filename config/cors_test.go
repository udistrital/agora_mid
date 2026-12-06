package config

import (
	"reflect"
	"testing"
)

func TestCORSAllowedOriginsUsaDefaultsDeDesarrollo(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "")

	esperado := []string{
		"http://localhost:4200",
		"http://127.0.0.1:4200",
		"http://localhost:4203",
		"http://127.0.0.1:4203",
	}
	if obtenido := CORSAllowedOrigins("dev"); !reflect.DeepEqual(obtenido, esperado) {
		t.Fatalf("orígenes dev = %v, se esperaba %v", obtenido, esperado)
	}
}

func TestCORSAllowedOriginsUsaWildcardInstitucional(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "")

	esperado := []string{"*.udistrital.edu.co"}
	if obtenido := CORSAllowedOrigins("prod"); !reflect.DeepEqual(obtenido, esperado) {
		t.Fatalf("orígenes prod = %v, se esperaba %v", obtenido, esperado)
	}
}

func TestCORSAllowedOriginsLeeVariableDeEntorno(t *testing.T) {
	t.Setenv(
		"CORS_ALLOWED_ORIGINS",
		" http://localhost:4200 , https://agoracore.udistrital.edu.co ,, ",
	)

	esperado := []string{
		"http://localhost:4200",
		"https://agoracore.udistrital.edu.co",
	}
	if obtenido := CORSAllowedOrigins("prod"); !reflect.DeepEqual(obtenido, esperado) {
		t.Fatalf("orígenes configurados = %v, se esperaba %v", obtenido, esperado)
	}
}

func TestCORSAllowedOriginsPermiteWildcardExplicito(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "*")

	esperado := []string{"*"}
	if obtenido := CORSAllowedOrigins("prod"); !reflect.DeepEqual(obtenido, esperado) {
		t.Fatalf("orígenes = %v, se esperaba %v", obtenido, esperado)
	}
}

func TestCORSAllowedOriginsIgnoraVariableVaciaOInvalida(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", " , , ")

	esperado := []string{
		"http://localhost:4200",
		"http://127.0.0.1:4200",
		"http://localhost:4203",
		"http://127.0.0.1:4203",
	}
	if obtenido := CORSAllowedOrigins("dev"); !reflect.DeepEqual(obtenido, esperado) {
		t.Fatalf("orígenes dev = %v, se esperaba %v", obtenido, esperado)
	}
}
