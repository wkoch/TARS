package ia

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// CaminhoModelos é a lista pública de modelos do OpenRouter (com preços); não leva chave.
const CaminhoModelos = "/api/v1/models"

// Preco é o preço de um modelo em dólares por milhão de tokens.
type Preco struct{ Entrada, Saida float64 }

var (
	cachePrecos   map[string]Preco
	cachePrecosAt time.Time
	muPrecos      sync.Mutex
)

// Precos devolve os preços atuais (US$ por milhão de tokens), com cache de 24 h. Os preços vêm
// sempre do OpenRouter; nenhuma tabela fixa no código. O Jev não consta dessa lista.
func (c *Cliente) Precos(ctx context.Context) (map[string]Preco, error) {
	muPrecos.Lock()
	defer muPrecos.Unlock()
	if cachePrecos != nil && time.Since(cachePrecosAt) < 24*time.Hour {
		return cachePrecos, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, BaseOpenRouter+CaminhoModelos, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Title", "TARS")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("lista de modelos: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("lista de modelos: OpenRouter respondeu %d", resp.StatusCode)
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	var lista struct {
		Data []struct {
			ID      string `json:"id"`
			Pricing struct {
				Prompt     string `json:"prompt"`
				Completion string `json:"completion"`
			} `json:"pricing"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &lista); err != nil {
		return nil, fmt.Errorf("lista de modelos ilegível: %w", err)
	}
	out := map[string]Preco{}
	for _, m := range lista.Data {
		e, _ := strconv.ParseFloat(m.Pricing.Prompt, 64)
		s, _ := strconv.ParseFloat(m.Pricing.Completion, 64)
		out[m.ID] = Preco{Entrada: e * 1e6, Saida: s * 1e6}
	}
	cachePrecos, cachePrecosAt = out, time.Now()
	return out, nil
}
