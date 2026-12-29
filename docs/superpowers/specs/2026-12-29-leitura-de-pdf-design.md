# Leitura de extrato em PDF — desenho

Data: 29/12/2026. Estado: aprovado.

## Intenção

Muitos bancos entregam o extrato só em PDF. O Tract passa a aceitar esse formato como
aceita CSV ou OFX. Um valor lido errado é pior que um arquivo recusado.

## Abordagens

1. **Ler dentro do Tract (escolhida).** O arquivo não sai do servidor, o resultado é
   sempre o mesmo e funciona no servidor, na linha de comando e no navegador. Só PDF
   com texto.
2. IA externa. Aceita mais layouts e fotos, mas envia o extrato a um terceiro, cobra
   por página e pode inventar valores.
3. Programa externo (`pdftotext`). Extração madura, mas é mais uma instalação e não
   funciona no navegador.

## Como funciona

O PDF vira uma tabela e entra no mesmo caminho do CSV. Assim valem as regras que já
existem: linhas de saldo, linhas repetidas, formato dos valores, deduplicação.

1. Extrai o texto com a posição de cada trecho.
2. Acha o cabeçalho da tabela pelos nomes das colunas: data, histórico ou descrição,
   documento, valor (ou crédito e débito, ou entrada e saída) e saldo.
3. Distribui o texto nas colunas pela posição. Descrição quebrada em duas linhas é
   uma só; cabeçalho repetido a cada página é ignorado; o resumo depois da tabela não
   vira lançamento.
4. **Confere o saldo antes de aceitar.**

## A conferência de saldo

- Partindo do saldo anterior, cada saldo impresso tem que ser igual ao saldo anterior
  mais os lançamentos desde então. Vale saldo por linha, por dia ou só o final.
- Totais de créditos e débitos, quando impressos, também têm que bater.
- Falhou: **o arquivo inteiro é recusado**, com a página, a data e a diferença.
- Sem saldo anterior ou sem nenhum saldo posterior não há como conferir: recusa.

A conferência pega linha perdida, valor lido errado e sinal trocado. Não pega erro na
data ou na descrição, nem dois erros de valor que se anulam entre dois saldos.

## Recusas com mensagem própria

PDF com senha; PDF escaneado (sem texto); tabela não reconhecida; saldo que não
fecha.

## Segurança

Arquivo de terceiro, inclusive de contas do cadastro público: mesmo limite de tamanho
dos outros envios, no máximo 200 páginas, limite no conteúdo descompactado, limite de
tempo, e uma falha da biblioteca vira recusa, nunca queda do servidor.

## Onde aparece

- Envio de extrato na API e no console (o seletor passa a aceitar `.pdf`).
- `tract reconcile` e a página `/try`.
- **Não** no lado do livro: um razão em PDF não tem como ser conferido do mesmo jeito.

## Biblioteca

Uma biblioteca Go sem componentes nativos e com licença permissiva, escolhida na
primeira tarefa testando contra PDFs com fontes incorporadas, como o de exemplo. Se
nenhuma servir com segurança, o trabalho para e volto com as opções.

## Testes

PDFs gerados por nós, com dados fictícios, em três layouts: coluna única de valor,
colunas de crédito e débito, e saldo só por dia. Mais os casos de recusa. O seu
extrato é conferido à mão no fim (24 lançamentos, saldo final R$ 129.681,40) e não
entra no repositório.

## Fora desta versão

PDF escaneado, PDF com senha, fatura de cartão, e ajuste por banco.

## Decisões minhas, para você conferir

1. Sem saldo para conferir, o arquivo é recusado.
2. PDF só no extrato, não no livro.
3. PDF com senha é recusado; você salva uma cópia sem senha.
