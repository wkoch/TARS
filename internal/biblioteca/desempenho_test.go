package biblioteca

import (
	"context"
	"fmt"
	"path/filepath"
	"tars/internal/dados"
	"testing"
)

func BenchmarkBuscar500Documentos(b *testing.B) {
	dir := b.TempDir()
	db, err := dados.Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	repo := Novo(db, dir)
	for i := 0; i < 500; i++ {
		if _, err := repo.Enviar(context.Background(), 0, Metadados{Titulo: fmt.Sprintf("Manual %d", i)}, "manual.md", "", []byte(fmt.Sprintf("# Manual %d\n## Entrega\nPrazo de entrega do documento sintético %d.\n", i, i))); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		ts, err := Buscar(db, `"prazo de entrega"`, "", 30)
		if err != nil || len(ts) != 30 {
			b.Fatal(len(ts), err)
		}
	}
}
