// Package openrouter faz inferência textual com roteamento ZDR e coleta só os
// metadados de cobrança necessários ao TARS.
package openrouter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	Modelo              = "openrouter/auto"
	NanoUSD             = 1_000_000_000
	promptPorMilhao     = 2
	completionPorMilhao = 10
	taxaMaximaNano      = 1_000_000 // US$ 0,001 por chamada.
	maxSaida            = 700
)

type Mensagem struct {
	Papel string `json:"role"`
	Texto string `json:"content"`
}

type Resultado struct {
	Texto    string
	ID       string
	Custo    *int64
	Recusada bool
}

type Cliente struct {
	base string
	http *http.Client
}

func Novo() *Cliente {
	return &Cliente{base: "https://openrouter.ai/api/v1", http: &http.Client{
		Timeout: 55 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Reserva usa bytes como aproximação conservadora de tokens de entrada, com
// margem para a formatação e a contagem do provedor. Valores em nano-USD.
func Reserva(msg []Mensagem) int64 {
	entrada := int64(768)
	for _, m := range msg {
		entrada += int64(len(m.Texto) + len(m.Papel))
	}
	return entrada*promptPorMilhao*(NanoUSD/1_000_000) + maxSaida*completionPorMilhao*(NanoUSD/1_000_000) + taxaMaximaNano
}

func (c *Cliente) requisitar(ctx context.Context, metodo, path, chave string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, metodo, c.base+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+chave)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-OpenRouter-Cache", "false")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.http.Do(req)
}

func (c *Cliente) Validar(ctx context.Context, chave string) error {
	resp, err := c.requisitar(ctx, http.MethodGet, "/key", chave, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var out struct {
		Data *struct {
			Management   bool `json:"is_management_key"`
			Provisioning bool `json:"is_provisioning_key"`
		} `json:"data"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out) != nil ||
		out.Data == nil || out.Data.Management || out.Data.Provisioning {
		return errors.New("chave de inferência indisponível")
	}
	return nil
}

func (c *Cliente) Responder(ctx context.Context, chave string, msg []Mensagem) (Resultado, error) {
	body, err := json.Marshal(map[string]any{
		"model": Modelo, "messages": msg, "stream": false, "max_completion_tokens": maxSaida,
		"usage": map[string]bool{"include": true},
		"provider": map[string]any{
			"zdr": true, "data_collection": "deny", "require_parameters": true,
			"max_price": map[string]any{"prompt": promptPorMilhao, "completion": completionPorMilhao, "request": json.Number("0.001")},
		},
		"plugins": []map[string]any{
			{"id": "web", "enabled": false}, {"id": "file-parser", "enabled": false},
			{"id": "response-healing", "enabled": false}, {"id": "context-compression", "enabled": false},
		},
	})
	if err != nil {
		return Resultado{Recusada: true}, err
	}
	resp, err := c.requisitar(ctx, http.MethodPost, "/chat/completions", chave, bytes.NewReader(body))
	if err != nil {
		return Resultado{}, err
	}
	defer resp.Body.Close()
	result := Resultado{ID: resp.Header.Get("X-Generation-Id")}
	var out struct {
		ID    string `json:"id"`
		Usage struct {
			Cost json.Number `json:"cost"`
		} `json:"usage"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	// Nunca propaga o corpo de erros externos, que pode citar o conteúdo enviado.
	decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
	if out.ID != "" {
		result.ID = out.ID
	}
	result.Custo = custoNano(out.Usage.Cost)
	if resp.StatusCode != http.StatusOK {
		switch resp.StatusCode {
		case 400, 401, 402, 403, 404, 413, 415, 422, 429:
			result.Recusada = result.Custo == nil
		}
		return result, fmt.Errorf("OpenRouter respondeu HTTP %d", resp.StatusCode)
	}
	if decodeErr != nil || len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return result, errors.New("OpenRouter sem resposta textual")
	}
	result.Texto = strings.TrimSpace(out.Choices[0].Message.Content)
	return result, nil
}

func (c *Cliente) CustoGeracao(ctx context.Context, chave, id string) (*int64, error) {
	resp, err := c.requisitar(ctx, http.MethodGet, "/generation?"+url.Values{"id": {id}}.Encode(), chave, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out struct {
		Data struct {
			Custo json.Number `json:"total_cost"`
		} `json:"data"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) != nil {
		return nil, errors.New("custo da geração indisponível")
	}
	custo := custoNano(out.Data.Custo)
	if custo == nil {
		return nil, errors.New("custo da geração ausente")
	}
	return custo, nil
}

// Preserva subcentavos e representa custos positivos abaixo da menor unidade
// como um nano-USD. Null e custo zero têm significados diferentes.
func custoNano(n json.Number) *int64 {
	if len(n) == 0 || len(n) > 40 {
		return nil
	}
	s := string(n)
	if pos := strings.IndexAny(s, "eE"); pos >= 0 {
		exp := s[pos+1:]
		if len(strings.TrimLeft(exp, "+-0")) > 2 {
			return nil
		}
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok || r.Sign() < 0 {
		return nil
	}
	r.Mul(r, big.NewRat(NanoUSD, 1))
	var q, resto big.Int
	q.QuoRem(r.Num(), r.Denom(), &resto)
	if resto.Sign() > 0 {
		q.Add(&q, big.NewInt(1))
	}
	if !q.IsInt64() || q.Int64() > 1_000_000*NanoUSD {
		return nil
	}
	valor := q.Int64()
	return &valor
}
