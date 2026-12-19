# Une blocos repetidos emitidos por pacotes testados com -coverpkg.
NR > 1 {
    instrucoes[$1] = $2
    if ($3 > 0) atingido[$1] = 1
}
END {
    for (bloco in instrucoes) {
        total += instrucoes[bloco]
        cobertas += instrucoes[bloco] * atingido[bloco]
    }
    if (total == 0) {
        print "Perfil de cobertura Go vazio"
        exit 1
    }
    printf "Cobertura Go: %.2f%% (%d/%d instruções), mínimo %d%%\n", 100 * cobertas / total, cobertas, total, minimo
    if (100 * cobertas < minimo * total) exit 1
}
