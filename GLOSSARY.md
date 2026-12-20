# Pechincha

Controle das compras de uma casa: notas, despensa, preços e divisão das despesas entre os moradores.

## Language

**Casa**:
Grupo de moradores que divide compras. Nada de uma casa é visível para outra.
_Evitar_: household, residência, lar

**Morador**:
Pessoa que pertence a uma casa por vez e participa da divisão das despesas dela, com ou sem acesso ao app. Ao sair, seu nome permanece no histórico da casa.
_Evitar_: usuário, membro

**Peso**:
Cota relativa de um morador no rateio. Peso zero significa que mora na casa, mas não divide despesas.
_Evitar_: porcentagem, split weight

**Saída**:
Fim da permanência de um morador na casa, mesmo com saldo pendente. Ele deixa de entrar no rateio das compras posteriores.
_Evitar_: exclusão, bloqueio

**Retirada de acesso**:
O morador deixa de entrar no app, mas continua na casa e no rateio.
_Evitar_: bloqueio

**Casa arquivada**:
Casa que ficou sem nenhum morador com acesso. Seus dados são preservados.

**Acesso**:
Possibilidade de um morador entrar no app. É opcional e só se obtém por convite.
_Evitar_: conta, cadastro

**Admin da casa**:
Morador que gerencia os moradores, as lojas e os convites da própria casa.
_Evitar_: administrador da residência

**Operador**:
Morador da própria casa que também pode convidar casas novas. Não vê os dados das outras casas.
_Evitar_: administrador da plataforma, superadmin

**Convite**:
Autorização de uso único para alguém ganhar acesso, seja numa casa existente, seja criando uma casa nova.

**Rateio**:
Divisão de cada compra compartilhada entre quem era morador na data dela, conforme o peso de cada um naquela data. Compras anteriores a todas as entradas são divididas entre os primeiros moradores da casa.
_Evitar_: split
