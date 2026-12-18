package domain

import (
	"errors"
	"fmt"
	"strconv"
)

// ErrInvalidPurchaseListQuery indica parâmetro inválido na listagem de compras
var ErrInvalidPurchaseListQuery = errors.New("parâmetro inválido na listagem de compras")

// ParsePurchaseListQuery valida os parâmetros brutos de GET /purchases: limit/offset não numéricos
// e status fora de DRAFT/CONFIRMED são erro; ausentes usam limit 20, offset 0 e todos os status.
// Faixas (limit <= 0, teto, offset negativo) continuam normalizadas em PurchaseService.ListPurchases.
func ParsePurchaseListQuery(limit, offset, status string) (int, int, PurchaseStatus, error) {
	l, o := 20, 0
	var err error
	if limit != "" {
		if l, err = strconv.Atoi(limit); err != nil {
			return 0, 0, "", fmt.Errorf("%w: limit deve ser inteiro", ErrInvalidPurchaseListQuery)
		}
	}
	if offset != "" {
		if o, err = strconv.Atoi(offset); err != nil {
			return 0, 0, "", fmt.Errorf("%w: offset deve ser inteiro", ErrInvalidPurchaseListQuery)
		}
	}
	s := PurchaseStatus(status)
	if s != "" && s != PurchaseStatusDraft && s != PurchaseStatusConfirmed {
		return 0, 0, "", fmt.Errorf("%w: status deve ser DRAFT ou CONFIRMED", ErrInvalidPurchaseListQuery)
	}
	return l, o, s, nil
}
