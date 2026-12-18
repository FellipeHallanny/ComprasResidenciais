package domain

import (
	"errors"
	"testing"
)

func TestParsePurchaseListQuery(t *testing.T) {
	tests := []struct {
		name                  string
		limit, offset, status string
		wantLimit, wantOffset int
		wantStatus            PurchaseStatus
		wantErr               bool
	}{
		{name: "ausente usa padrão", wantLimit: 20},
		{name: "valores válidos", limit: "50", offset: "100", status: "DRAFT", wantLimit: 50, wantOffset: 100, wantStatus: PurchaseStatusDraft},
		{name: "faixas ficam para o serviço", limit: "-3", offset: "-1", status: "CONFIRMED", wantLimit: -3, wantOffset: -1, wantStatus: PurchaseStatusConfirmed},
		{name: "limit não numérico", limit: "abc", wantErr: true},
		{name: "offset não numérico", offset: "1.5", wantErr: true},
		{name: "status inválido", status: "draft", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, o, s, err := ParsePurchaseListQuery(tt.limit, tt.offset, tt.status)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidPurchaseListQuery) {
					t.Fatalf("esperava ErrInvalidPurchaseListQuery, got %v", err)
				}
				return
			}
			if err != nil || l != tt.wantLimit || o != tt.wantOffset || s != tt.wantStatus {
				t.Fatalf("got limit=%d offset=%d status=%q err=%v", l, o, s, err)
			}
		})
	}
}
