package sidequest

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSidequestFormFields(t *testing.T) {
	answer, dotted, nested, large, flag := "answer", "pet.name", "nested", "large", "flag"
	names := []*string{&answer, &dotted, &nested, &large, &flag}
	require.JSONEq(t, `{"answer":42,"pet.name":"Fido","flag":false}`,
		string(FormFields("application/json", `{"answer":42,"pet.name":"Fido","flag":false,"nested":["x"],"large":9007199254740992,"other":"omit"}`, names)))
	require.JSONEq(t, `{"answer":"42","pet.name":"Fido"}`,
		string(FormFields("application/x-www-form-urlencoded", "answer=42&pet.name=Fido&other=omit", names)))
	require.Nil(t, FormFields("application/x-www-form-urlencoded", "answer=42&other=a&other=b", names))
	require.Nil(t, FormFields("application/json", `["answer"]`, names))
	require.Nil(t, FormFields("application/json", `{"answer":"`+strings.Repeat("🐕", 513)+`"}`, names))
}

func TestSidequestDecoy(t *testing.T) {
	value := "untrusted framing"
	action := Action{Status: 201, BodyBase64: "AP8=", Headers: map[string]*string{
		"content-length": &value, "transfer-encoding": &value, "trailer": &value, "cache-control": &value,
	}}
	require.JSONEq(t, `{"action":"sidequest","status":201,"bodyBase64":"AP8=","headers":{"Cache-Control":"no-store"}}`, action.Decoy("GET"))
	require.JSONEq(t, `{"action":"sidequest","status":201,"bodyBase64":"","headers":{"Cache-Control":"no-store"}}`, action.Decoy("HEAD"))
	for _, status := range []int{199, 204, 205, 304, 600} {
		action.Status = status
		require.Empty(t, action.Decoy("GET"))
	}
	action.Status = 200
	action.Headers["Invalid Header"] = &value
	require.Empty(t, action.Decoy("GET"))
}
