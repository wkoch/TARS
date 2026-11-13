package conciliador

import "tars/internal/fonte/eprotocolo"

func eprotocoloNorm(s string) string { return eprotocolo.NormalizarNome(s) }
