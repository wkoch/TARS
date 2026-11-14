package ia

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Reserva: modelo de reserva opcional (ia.fallback_modelo), vazio por padrão.
// Falha de modelo nunca é silenciosa: a falha do principal já fica registrada e aparece na
// faixa de todas as telas; a reserva só roda se o dono configurou, só com modelo da lista
// aprovada e, a menos que ele tenha liberado, nunca mais cara por token que o principal.

// modeloDeReserva devolve o modelo de reserva permitido para este principal, ou "".
func (c *Cliente) modeloDeReserva(ctx context.Context, principal string) string {
	cfg := c.cfg()
	r := strings.TrimSpace(cfg["ia.fallback_modelo"])
	if r == "" || r == principal || !aprovado(cfg, r) || ehModeloDecisoes(r) || ehModeloDecisoes(principal) {
		return ""
	}
	if cfg["ia.fallback_mais_caro"] == "true" {
		return r
	}
	cctx, cancelar := context.WithTimeout(ctx, 10*time.Second)
	defer cancelar()
	precos, err := c.Precos(cctx)
	if err != nil {
		return "" // sem preços não dá para garantir que não é mais cara
	}
	pp, ok1 := precos[principal]
	rp, ok2 := precos[r]
	if !ok1 || !ok2 || rp.Entrada+rp.Saida > pp.Entrada+pp.Saida {
		return ""
	}
	return r
}

// vale diz se o erro justifica tentar a reserva (falha do modelo ou do provedor, não do TARS).
func justificaReserva(err error) bool {
	return err != nil && !errors.Is(err, ErrContabilizacao) && !errors.Is(err, ErrTeto) && !errors.Is(err, ErrDesligada) && !errors.Is(err, ErrSemChave) &&
		!errors.Is(err, ErrModeloFora) && !errors.Is(err, context.Canceled)
}
