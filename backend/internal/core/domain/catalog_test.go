package domain

import (
	"errors"
	"testing"
)

func TestParseCatalogQuery(t *testing.T) {
	tests := []struct {
		name               string
		limit, offset, srt string
		wantLimit          int // -1 = sem limite
		wantOffset         int
		wantSort           string
		wantErr            bool
	}{
		{name: "ausente = lista completa", wantLimit: -1, wantSort: "alpha-asc"},
		{name: "valor válido", limit: "30", offset: "60", srt: "price-asc", wantLimit: 30, wantOffset: 60, wantSort: "price-asc"},
		{name: "acima do teto vira teto", limit: "500", wantLimit: CatalogMaxLimit, wantSort: "alpha-asc"},
		{name: "limit zero", limit: "0", wantErr: true},
		{name: "limit negativo", limit: "-5", wantErr: true},
		{name: "limit não numérico", limit: "abc", wantErr: true},
		{name: "offset negativo", limit: "10", offset: "-1", wantErr: true},
		{name: "offset não numérico", offset: "x", wantErr: true},
		{name: "sort fora da whitelist", srt: "cp.name; DROP TABLE x", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q, err := ParseCatalogQuery(tt.limit, tt.offset, "  arroz ", " Mercearia ", tt.srt)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidCatalogQuery) {
					t.Fatalf("esperava ErrInvalidCatalogQuery, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			gotLimit := -1
			if q.Limit != nil {
				gotLimit = *q.Limit
			}
			if gotLimit != tt.wantLimit || q.Offset != tt.wantOffset || q.Sort != tt.wantSort {
				t.Fatalf("got limit=%d offset=%d sort=%q", gotLimit, q.Offset, q.Sort)
			}
			if q.Search != "arroz" || q.Category != "Mercearia" {
				t.Fatalf("esperava filtros aparados, got %q %q", q.Search, q.Category)
			}
		})
	}
}
