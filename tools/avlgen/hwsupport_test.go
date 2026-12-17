package main

import (
	"reflect"
	"testing"
)

func TestNormalizeModel(t *testing.T) {
	tests := []struct{ in, want string }{
		{"FMB920", "FMB920"},
		{" fmc640 ", "FMC640"},
		{"FM36M1", "FM36M1"},
		{"FMBXXX", ""},
		{"[Expand]", ""},
		{"Teltonika FMB", ""},
		{"", ""},
	}
	for _, tt := range tests {
		if got := normalizeModel(tt.in); got != tt.want {
			t.Errorf("normalizeModel(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestPageModel(t *testing.T) {
	if got := pageModel("FMB920 Teltonika Data Sending Parameters ID"); got != "FMB920" {
		t.Fatalf("pageModel = %q", got)
	}
	if got := pageModel("Teltonika Data Sending Parameters ID"); got != "" {
		t.Fatalf("a title without a model gave %q", got)
	}
}

func TestLinkedModels(t *testing.T) {
	doc := mustParse(t, `<p>FMBXXX <span><a title="FMB001" href="/view/FMB001">FMB001</a><br/>
<a href="/view/FMC001">fmc001</a> <a title="FMB001">FMB001</a> <a href="/x">Expand</a></span> [Expand]</p>`)
	got := linkedModels(findAll(doc, "p")[0])
	want := []string{"FMB001", "FMC001"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("linkedModels = %v, want %v", got, want)
	}
}

func TestAppliesTo(t *testing.T) {
	got := appliesTo("FMB920", []string{"FMB001", "FMB920", "FMC001"})
	want := []string{"FMB920", "FMB001", "FMC001"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("appliesTo = %v, want %v", got, want)
	}
	if got := appliesTo("FMC130", nil); !reflect.DeepEqual(got, []string{"FMC130"}) {
		t.Fatalf("an empty list must still include the page model, got %v", got)
	}
}
