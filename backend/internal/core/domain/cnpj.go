package domain

// CNPJDetails representa as informações cadastrais consolidadas de um estabelecimento obtidas via OpenCNPJ.
type CNPJDetails struct {
	CNPJ                  string `json:"cnpj"`
	FormattedCNPJ         string `json:"formatted_cnpj"`
	RazaoSocial           string `json:"razao_social"`
	NomeFantasia          string `json:"nome_fantasia,omitempty"`
	SituacaoCadastral     string `json:"situacao_cadastral,omitempty"`
	DataSituacaoCadastral string `json:"data_situacao_cadastral,omitempty"`
	MatrizFilial          string `json:"matriz_filial,omitempty"`
	TipoLogradouro        string `json:"tipo_logradouro,omitempty"`
	Logradouro            string `json:"logradouro,omitempty"`
	Numero                string `json:"numero,omitempty"`
	Complemento           string `json:"complemento,omitempty"`
	Bairro                string `json:"bairro,omitempty"`
	CEP                   string `json:"cep,omitempty"`
	FormattedCEP          string `json:"formatted_cep,omitempty"`
	UF                    string `json:"uf,omitempty"`
	Municipio             string `json:"municipio,omitempty"`
	FormattedAddress      string `json:"formatted_address"`
	Telefone              string `json:"telefone,omitempty"`
	Email                 string `json:"email,omitempty"`
	CNAEPrincipal         string `json:"cnae_principal,omitempty"`
}

// DisplayName retorna o Nome Fantasia se disponível e não vazio; caso contrário, a Razão Social.
func (c *CNPJDetails) DisplayName() string {
	if c.NomeFantasia != "" {
		return c.NomeFantasia
	}
	return c.RazaoSocial
}
