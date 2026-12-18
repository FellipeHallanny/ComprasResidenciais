package domain

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// CatalogMaxLimit é o teto de itens por página do catálogo com preços
const CatalogMaxLimit = 100

// ErrInvalidCatalogQuery indica parâmetro de paginação/filtro inválido no catálogo
var ErrInvalidCatalogQuery = errors.New("parâmetro inválido no catálogo")

// CatalogSorts são os valores aceitos de ordenação do catálogo (whitelist)
var CatalogSorts = []string{"alpha-asc", "alpha-desc", "date-desc", "date-asc", "price-asc", "purchases-desc"}

// CatalogQuery filtra e pagina o catálogo; Limit nil devolve a lista completa (comportamento legado)
type CatalogQuery struct {
	Limit    *int
	Offset   int
	Search   string
	Category string
	Sort     string
}

// ParseCatalogQuery valida os parâmetros brutos da requisição: limit/offset não numéricos,
// limit <= 0, offset < 0 ou sort fora da whitelist são erro; limit acima do teto vira o teto.
func ParseCatalogQuery(limit, offset, search, category, sort string) (CatalogQuery, error) {
	q := CatalogQuery{Search: strings.TrimSpace(search), Category: strings.TrimSpace(category), Sort: "alpha-asc"}

	if limit != "" {
		n, err := strconv.Atoi(limit)
		if err != nil || n <= 0 {
			return q, fmt.Errorf("%w: limit deve ser inteiro positivo", ErrInvalidCatalogQuery)
		}
		n = min(n, CatalogMaxLimit)
		q.Limit = &n
	}
	if offset != "" {
		n, err := strconv.Atoi(offset)
		if err != nil || n < 0 {
			return q, fmt.Errorf("%w: offset deve ser inteiro maior ou igual a zero", ErrInvalidCatalogQuery)
		}
		q.Offset = n
	}
	if sort != "" {
		if !slices.Contains(CatalogSorts, sort) {
			return q, fmt.Errorf("%w: sort inválido", ErrInvalidCatalogQuery)
		}
		q.Sort = sort
	}
	return q, nil
}
