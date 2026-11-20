package domain

// CEPDetails representa as informações completas de um endereço obtidas via ViaCEP.
type CEPDetails struct {
	CEP              string `json:"cep"`
	FormattedCEP     string `json:"formatted_cep"`
	Logradouro       string `json:"logradouro"`
	Complemento      string `json:"complemento,omitempty"`
	Bairro           string `json:"bairro"`
	Localidade       string `json:"localidade"`
	UF               string `json:"uf"`
	Estado           string `json:"estado,omitempty"`
	Regiao           string `json:"regiao,omitempty"`
	IBGE             string `json:"ibge,omitempty"`
	DDD              string `json:"ddd,omitempty"`
	FormattedAddress string `json:"formatted_address"`
}
