package sefaz

import (
	"context"
	"fmt"
	"strings"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"
)

// SefazAdapter implementa a porta SefazAdapterPort.
// A consulta direta mTLS à SEFAZ (NfeConsultaProtocolo v4.00) ainda não foi implementada.
type SefazAdapter struct {
	certPath     string
	certPassword string
}

// NewSefazAdapter inicializa o adaptador SEFAZ
func NewSefazAdapter(certPath, certPassword string) *SefazAdapter {
	return &SefazAdapter{
		certPath:     certPath,
		certPassword: certPassword,
	}
}

// ConsultarChave valida a chave de 44 dígitos e retorna ErrSefazNotImplemented enquanto o cliente mTLS não existe.
func (a *SefazAdapter) ConsultarChave(ctx context.Context, chaveNFe string) (*ports.ParsedReceipt, error) {
	chave := strings.TrimSpace(chaveNFe)
	if !domain.ValidateFiscalKey(chave) {
		return nil, fmt.Errorf("chave de acesso inválida: deve conter 44 dígitos numéricos com UF, mês e dígito verificador (módulo 11) válidos")
	}
	return nil, domain.ErrSefazNotImplemented
}
