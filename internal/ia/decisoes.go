package ia

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Pergunta é uma pergunta tipada para um modelo de decisões como o Jev:
// "noul" (sim/não de 0 a 1), "choice" (uma opção) ou "score" (nível numa escala).
type Pergunta struct {
	Tipo       string // noul | choice | score
	Instrucoes string
	Criterios  any // noul: map[string]string{"true":..,"false":..}; choice: map[string]string; score: []string
}

// Resp é a resposta a uma pergunta, no formato devolvido pela Decisions API.
type Resp struct {
	Tipo           string             `json:"type"`
	Noul           *float64           `json:"noul"`
	Choice         string             `json:"choice"`
	Score          *float64           `json:"score"`
	Probabilidades map[string]float64 `json:"probabilities"`
	Confianca      float64            `json:"confidence"`
}

// RespDecisoes é o resultado de uma chamada de decisões.
type RespDecisoes struct {
	Respostas map[string]Resp
	Provedor  string
	Modelo    string
	TokensIn  int
	TokensOut int
	CustoUSD  float64
	Duracao   time.Duration
}

// Decidir faz uma chamada à Decisions API (Jev). O estado vai mascarado.
// Resposta fora do formato (pergunta sem resposta, tipo trocado) vira "json_invalido".
func (c *Cliente) Decidir(ctx context.Context, finalidade, modelo string, estado []string, perguntas map[string]Pergunta, itemID *int64) (*RespDecisoes, error) {
	liberar, err := c.fila.entrar(ctx, finalidade == "prompt")
	if err != nil {
		return nil, err
	}
	defer liberar()
	chave, _, err := c.prepara(finalidade, modelo, itemID, nil)
	if err != nil {
		return nil, err
	}
	est := make([]string, len(estado))
	for i, e := range estado {
		est[i] = Mascarar(e)
	}
	qs := map[string]any{}
	for id, p := range perguntas {
		qs[id] = map[string]any{"type": p.Tipo, "instructions": p.Instrucoes, "criteria": p.Criterios}
	}
	corpo := map[string]any{
		"model": modelo, "state": est, "questions": qs,
		"provider": map[string]any{"zdr": true, "data_collection": "deny"},
	}
	var saida struct {
		Answers  map[string]Resp `json:"answers"`
		Provider string          `json:"provider"`
		Model    string          `json:"model"`
		Usage    usoResp         `json:"usage"`
	}
	ini := c.agora()
	if err := c.enviar(ctx, CaminhoDecisoes, chave, corpo, &saida); err != nil {
		_, registroErr := c.registrar(finalidade, modelo, saida.Provider, saida.Usage, c.agora().Sub(ini), "erro", err.Error(), itemID, nil)
		return nil, errors.Join(err, registroErr)
	}
	dur := c.agora().Sub(ini)
	for id, p := range perguntas {
		r, ok := saida.Answers[id]
		if !ok || r.Tipo != p.Tipo || !respostaCompleta(r) {
			msg := fmt.Sprintf("pergunta %q sem resposta válida", id)
			_, registroErr := c.registrar(finalidade, modelo, saida.Provider, saida.Usage, dur, "json_invalido", msg, itemID, nil)
			return nil, errors.Join(errors.New(msg), registroErr)
		}
	}
	if _, err := c.registrar(finalidade, modelo, saida.Provider, saida.Usage, dur, "ok", "", itemID, nil); err != nil {
		return nil, err
	}
	return &RespDecisoes{Respostas: saida.Answers, Provedor: saida.Provider, Modelo: saida.Model,
		TokensIn: saida.Usage.entrada(), TokensOut: saida.Usage.saida(), CustoUSD: saida.Usage.Cost, Duracao: dur}, nil
}

func respostaCompleta(r Resp) bool {
	switch r.Tipo {
	case "noul":
		return r.Noul != nil
	case "score":
		return r.Score != nil
	case "choice":
		return r.Choice != ""
	}
	return false
}
