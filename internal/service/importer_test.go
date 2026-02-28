package service

import "testing"

func TestSanitizeIdentifier(t *testing.T) {
	in := "Client FIO!!!"
	got := sanitizeIdentifier(in)
	if got != "client_fio" {
		t.Fatalf("expected client_fio, got %s", got)
	}
}

func TestUniqueTableName(t *testing.T) {
	n1 := uniqueTableName("clients")
	n2 := uniqueTableName("clients")
	if n1 == n2 {
		t.Fatal("expected different names")
	}
}

func TestTypeWidening(t *testing.T) {
	if widenType("BOOLEAN", "123") != "BIGINT" {
		t.Fatal("expected BIGINT")
	}
	if widenType("BIGINT", "12.5") != "NUMERIC" {
		t.Fatal("expected NUMERIC")
	}
	if widenType("NUMERIC", "2025-01-01") != "TIMESTAMPTZ" {
		t.Fatal("expected TIMESTAMPTZ")
	}
	if widenType("TIMESTAMPTZ", "abc") != "TEXT" {
		t.Fatal("expected TEXT")
	}
}
