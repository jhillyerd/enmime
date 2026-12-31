package enmime

import "testing"

func TestPartParseMediaTypeWithoutParser(t *testing.T) {
	var part Part
	mediaType, params, invalid, err := part.parseMediaType("text/plain; charset=utf-8")
	if err != nil {
		t.Fatal(err)
	}
	if mediaType != "text/plain" || params["charset"] != "utf-8" || len(invalid) != 0 {
		t.Fatalf("unexpected media type %q, parameters %v, invalid parameters %v", mediaType, params, invalid)
	}
}
