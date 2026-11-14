package ia

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tars/internal/dados"
)

func esperarNaFila(t *testing.T, f *filaChamadas, n int) {
	t.Helper()
	limite := time.NewTimer(5 * time.Second)
	defer limite.Stop()
	tique := time.NewTicker(time.Millisecond)
	defer tique.Stop()
	for {
		f.mu.Lock()
		atual := len(f.espera)
		f.mu.Unlock()
		if atual == n {
			return
		}
		select {
		case <-limite.C:
			t.Fatalf("esperando %d chamadas na fila, há %d", n, atual)
		case <-tique.C:
		}
	}
}

func TestFilaCompartilhadaPriorizaPromptSemInterromperChamadaAtual(t *testing.T) {
	ctx, cancelar := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelar()
	primeira := make(chan struct{})
	iniciou := make(chan struct{})
	var umaVez sync.Once
	liberarPrimeira := func() { umaVez.Do(func() { close(primeira) }) }
	defer liberarPrimeira()
	var ativas atomic.Int32
	var sobreposicao atomic.Bool
	var mu sync.Mutex
	var ordem []string
	c := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		if ativas.Add(1) != 1 {
			sobreposicao.Store(true)
		}
		defer ativas.Add(-1)
		b, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		var pedido struct {
			State    []string `json:"state"`
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.Unmarshal(b, &pedido); err != nil {
			return nil, err
		}
		nome := "triagem"
		if len(pedido.Messages) > 0 {
			nome = pedido.Messages[0].Content
		}
		mu.Lock()
		ordem = append(ordem, nome)
		mu.Unlock()
		if nome == "ativa" {
			close(iniciou)
			select {
			case <-primeira:
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
		}
		if len(pedido.State) > 0 {
			return resp(200, `{"answers":{"q":{"type":"noul","noul":0.5}},"usage":{"cost":0.00001}}`), nil
		}
		return resp(200, respChat), nil
	}))
	if err := dados.GravarConfig(c.db, map[string]string{"ia.modelos_aprovados": modeloOK + "\n~typesafe/jev-latest"}); err != nil {
		t.Fatal(err)
	}
	erros := make(chan error, 4)
	go func() {
		_, err := c.Chat(ctx, Pedido{Finalidade: "teste", Modelo: modeloOK, Usuario: "ativa"})
		erros <- err
	}()
	select {
	case <-iniciou:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	go func() {
		_, err := c.Decidir(ctx, "triagem", "~typesafe/jev-latest", []string{"triagem"}, map[string]Pergunta{"q": {Tipo: "noul"}}, nil)
		erros <- err
	}()
	esperarNaFila(t, &c.fila, 1)
	go func() {
		_, err := c.chamarComFerramentas(ctx, modeloOK, []Mensagem{{"role": "user", "content": "agente"}}, 0)
		erros <- err
	}()
	esperarNaFila(t, &c.fila, 2)
	go func() {
		_, err := c.Chat(ctx, Pedido{Finalidade: "prompt", Modelo: modeloOK, Usuario: "prompt"})
		erros <- err
	}()
	esperarNaFila(t, &c.fila, 3)
	mu.Lock()
	antes := append([]string(nil), ordem...)
	mu.Unlock()
	if !reflect.DeepEqual(antes, []string{"ativa"}) {
		t.Fatalf("interrompeu a chamada atual: %v", antes)
	}
	liberarPrimeira()
	for i := 0; i < 4; i++ {
		select {
		case err := <-erros:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if sobreposicao.Load() {
		t.Fatal("mais de uma chamada em andamento")
	}
	mu.Lock()
	defer mu.Unlock()
	if !reflect.DeepEqual(ordem, []string{"ativa", "prompt", "triagem", "agente"}) {
		t.Fatalf("ordem: %v", ordem)
	}
}

func TestChamadaCanceladaNaFilaNaoEnviaNemRegistraCusto(t *testing.T) {
	var chamadas atomic.Int32
	c := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		chamadas.Add(1)
		return resp(200, respChat), nil
	}))
	liberar, err := c.fila.entrar(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer liberar()
	ctx, cancelar := context.WithCancel(context.Background())
	defer cancelar()
	fim := make(chan error, 1)
	go func() {
		_, err := c.Chat(ctx, Pedido{Finalidade: "prompt", Modelo: modeloOK, Usuario: "cancelada"})
		fim <- err
	}()
	esperarNaFila(t, &c.fila, 1)
	cancelar()
	select {
	case err := <-fim:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancelamento não liberou a espera")
	}
	esperarNaFila(t, &c.fila, 0)
	if chamadas.Load() != 0 || linhas(t, c, "") != 0 {
		t.Fatal("chamada cancelada consumiu rede ou deixou gasto")
	}
}

func TestContextoJaCanceladoRecusaTextoDecisoesEAgente(t *testing.T) {
	var chamadas atomic.Int32
	c := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		chamadas.Add(1)
		return resp(200, respChat), nil
	}))
	ctx, cancelar := context.WithCancel(context.Background())
	cancelar()
	_, textoErr := c.Chat(ctx, Pedido{Finalidade: "teste", Modelo: modeloOK, Usuario: "cancelada"})
	_, decisoesErr := c.Decidir(ctx, "triagem", "~typesafe/jev-latest", []string{"cancelada"}, nil, nil)
	_, agenteErr := c.chamarComFerramentas(ctx, modeloOK, nil, 0)
	for _, err := range []error{textoErr, decisoesErr, agenteErr} {
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
	if chamadas.Load() != 0 || linhas(t, c, "") != 0 {
		t.Fatal("contexto cancelado disparou chamada")
	}
	if _, err := c.Chat(context.Background(), Pedido{Finalidade: "teste", Modelo: modeloOK, Usuario: "válida"}); err != nil {
		t.Fatal(err)
	}
	if chamadas.Load() != 1 {
		t.Fatal("recusa deixou a fila presa")
	}
}

func TestFilaCancelamentoDuranteConcessaoNaoPrendeProximaVaga(t *testing.T) {
	for i := 0; i < 30; i++ {
		var f filaChamadas
		liberar, err := f.entrar(context.Background(), false)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancelar := context.WithCancel(context.Background())
		fim := make(chan struct{})
		go func() {
			defer close(fim)
			soltar, err := f.entrar(ctx, true)
			if err == nil {
				soltar()
			}
		}()
		esperarNaFila(t, &f, 1)
		go cancelar()
		liberar()
		select {
		case <-fim:
		case <-time.After(5 * time.Second):
			t.Fatal("fila presa durante cancelamento")
		}
		proximo, encerrar := context.WithTimeout(context.Background(), 5*time.Second)
		soltar, err := f.entrar(proximo, false)
		encerrar()
		if err != nil {
			t.Fatal(err)
		}
		soltar()
	}
}
