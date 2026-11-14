package ia

import (
	"context"
	"sync"
)

// filaChamadas libera uma chamada por vez. Um prompt esperando tem preferência;
// dentro da mesma prioridade a ordem é a de chegada. Nunca interrompe quem já roda.
type filaChamadas struct {
	mu      sync.Mutex
	ocupada bool
	espera  []*vagaChamada
}

type vagaChamada struct {
	ctx       context.Context
	prompt    bool
	pronta    chan struct{}
	concedida bool // protegido por filaChamadas.mu
}

func (f *filaChamadas) entrar(ctx context.Context, prompt bool) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v := &vagaChamada{ctx: ctx, prompt: prompt, pronta: make(chan struct{})}
	f.mu.Lock()
	if !f.ocupada {
		f.ocupada, v.concedida = true, true
		close(v.pronta)
	} else {
		f.espera = append(f.espera, v)
	}
	f.mu.Unlock()

	select {
	case <-ctx.Done():
		f.mu.Lock()
		if v.concedida {
			f.avancar()
		} else {
			for i, esperando := range f.espera {
				if esperando == v {
					f.retirar(i)
					break
				}
			}
		}
		f.mu.Unlock()
		return nil, ctx.Err()
	case <-v.pronta:
		liberar := func() {
			f.mu.Lock()
			f.avancar()
			f.mu.Unlock()
		}
		// A vaga pode ser concedida no mesmo instante em que o contexto é cancelado.
		if err := ctx.Err(); err != nil {
			liberar()
			return nil, err
		}
		return liberar, nil
	}
}

// avancar e retirar são chamados somente com mu adquirido.
func (f *filaChamadas) avancar() {
	for len(f.espera) > 0 {
		i := 0
		for j, v := range f.espera {
			if v.prompt {
				i = j
				break
			}
		}
		v := f.espera[i]
		f.retirar(i)
		if v.ctx.Err() != nil {
			continue
		}
		v.concedida = true
		close(v.pronta)
		return
	}
	f.ocupada = false
}

func (f *filaChamadas) retirar(i int) {
	copy(f.espera[i:], f.espera[i+1:])
	f.espera[len(f.espera)-1] = nil
	f.espera = f.espera[:len(f.espera)-1]
}
