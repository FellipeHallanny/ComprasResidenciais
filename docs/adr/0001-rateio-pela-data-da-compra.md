# Rateio pela data da compra

O saldo era calculado dividindo todo o histórico de compras compartilhadas pelos pesos atuais, então quem entrava na casa passava a dever compras antigas e quem saía redistribuía o passado. Decidimos que cada compra é dividida entre quem era morador na **data da compra** (não a do lançamento), com o peso vigente nessa data; para isso é preciso guardar o período de permanência e o histórico de pesos de cada morador. Na migração, os moradores atuais contam desde o início com o peso atual, e nenhum saldo muda.
