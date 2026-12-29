# Leitura de extrato em PDF — plano

**Goal:** aceitar extrato em PDF quando os lançamentos batem com o saldo impresso.

**Architecture:** o PDF vira uma tabela CSV (`data;descrição;documento;valor;saldo`)
e segue pelo caminho que `.xls` e `.xlsx` já usam. A conferência de saldo acontece
antes de qualquer linha entrar.

**Spec:** `docs/superpowers/specs/2026-12-29-leitura-de-pdf-design.md`

## Global Constraints

- Arquivo recusado por inteiro quando não dá para conferir; nunca importação parcial.
- Go puro, sem cgo nem programa externo; dependência com licença permissiva.
- Mesmo limite de tamanho dos outros envios; no máximo 200 páginas; limite no
  conteúdo descompactado; limite de tempo; `recover` em volta da biblioteca.
- Mensagens ao usuário em pt-BR no CLI e console; a API segue a convenção dela.
- Arquivos novos abaixo de 500 linhas; commits sem `Co-Authored-By`; sem push.
- Fixtures geradas por nós, fictícias. O extrato do usuário não entra no repositório.

## Review Focus

1. PDF hostil (laço de objetos, fluxo gigante, fontes quebradas) num envio público.
2. Lançamento partido entre duas páginas ou descrição em duas linhas.
3. Extrato em ordem decrescente de data (saldo conferido de trás para frente).
4. Valor com sufixo `D`/`C` em vez de sinal: recusar se não der para saber o sinal.
5. Dois blocos de conta ou um resumo com cara de tabela no mesmo arquivo.

## Tarefas

1. **Biblioteca e texto com posição.** `reconciliation/pdf_text.go`: escolher a
   biblioteca testando fontes incorporadas com ToUnicode; produzir, por página, os
   trechos com coordenadas; limites e erros `ErrPDFEncrypted`, `ErrPDFNoText`,
   `ErrPDFTooLarge`. Se nenhuma biblioteca servir com segurança, parar e relatar.
2. **Tabela.** `reconciliation/pdf_table.go`: achar o cabeçalho, separar colunas
   pela posição, juntar descrições quebradas, pular cabeçalho repetido e resumo.
   Erro `ErrPDFNoTable`.
3. **Conferência.** `reconciliation/pdf_balance.go`: saldo anterior, pontos de saldo
   (linha, dia ou final), totais de créditos e débitos; erro `PDFBalanceError` com
   página, data e diferença. Sem saldo para conferir: recusa.
4. **Ligação.** `pdfLocalCSV(data, opts, amountFormat) ([]byte, string, error)`, no
   formato de `xlsLocalCSV`; detecção por `%PDF-` e `.pdf`; envio na API
   (`IngestFile`, `formatFromFilename`), CLI e wasm; livro recusa PDF com mensagem;
   console aceita `.pdf` e mostra as mensagens em pt-BR; `/try` aceita `.pdf`;
   OpenAPI e README.
5. **Prova.** Três layouts gerados nos testes (valor único, crédito e débito, saldo
   por dia) e um teste por recusa; rodar o extrato local do usuário e conferir 24
   lançamentos e saldo final 129.681,40.

Cada tarefa: teste primeiro, implementação, um commit.
