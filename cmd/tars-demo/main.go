// Gera um backup importável sem tocar na instalação do usuário.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"tars/internal/dados"
	"tars/internal/demonstracao"
	"tars/internal/transferencia"
	"time"
)

func main() {
	saida := flag.String("saida", "tars-demonstracao-45-dias.zip", "arquivo ZIP a criar")
	data := flag.String("data", dados.Hoje(), "último dia da demonstração (AAAA-MM-DD)")
	flag.Parse()
	if err := gerar(*saida, *data); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func gerar(saida, data string) error {
	hoje, err := time.ParseInLocation("2006-01-02", data, dados.Local())
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "tars-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err = demonstracao.Criar(context.Background(), dir, hoje); err != nil {
		return err
	}
	db, err := dados.Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	m, err := transferencia.Exportar(context.Background(), db, dir, saida)
	if err == nil {
		fmt.Printf("Backup fictício: %s\n%d itens, %d projetos, %d dias, %d documentos e %d versões.\n", saida, m.Quantidades.Itens, m.Quantidades.Projetos, m.Quantidades.Dias, m.Quantidades.Documentos, m.Quantidades.Versoes)
	}
	return err
}
