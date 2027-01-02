package reconciliation

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/encoding/charmap"
)

// The first thing a customer does is to send what the bank and the shop exported. Each file here
// has the shape of a kind of export, written from what is public about it: no order number on the
// bank lines, lines before the header, totals at the end, and money and dates in every style.
// The answer has to be the same for all of them.
func TestTheFirstFilesOfACustomer(t *testing.T) {
	old, err := charmap.Windows1252.NewEncoder().String(`Extrato de: Ag: 1234 | CC: 0012345-6 | Entre 01/12/2026 e 31/12/2026
Data;Histórico;Docto.;Crédito (R$);Débito (R$);Saldo (R$);
30/11/2026;SALDO ANTERIOR;;;;5.000,00;
01/12/2026;PIX RECEBIDO ANA SOUZA;7001;1.157,78;;6.157,78;
02/12/2026;PIX RECEBIDO BRUNO LIMA;7002;79,90;;6.237,68;
02/12/2026;PIX RECEBIDO CARLA DIAS;7003;79,90;;6.317,58;
03/12/2026;TARIFA PACOTE SERVICOS;7004;;-45,90;6.271,68;
Total;;;1.317,58;-45,90;6.271,68;
`)
	require.NoError(t, err)
	banks := map[string]string{
		"nubank.csv": `Data,Valor,Identificador,Descrição
01/12/2026,1157.78,a1,Transferência recebida pelo Pix - Ana Souza
02/12/2026,79.90,a2,Transferência recebida pelo Pix - Bruno Lima
02/12/2026,79.90,a3,Transferência recebida pelo Pix - Carla Dias
03/12/2026,-45.90,a4,Tarifa
`,
		"inter.csv": `Extrato Conta Corrente
Conta ;1234567
Período ;01/12/2026 a 31/12/2026
Saldo ;5.000,00

Data Lançamento;Histórico;Descrição;Valor;Saldo
01/12/2026;Pix recebido;Ana Souza;1.157,78;6.157,78
02/12/2026;Pix recebido;Bruno Lima;79,90;6.237,68
02/12/2026;Pix recebido;Carla Dias;79,90;6.317,58
03/12/2026;Tarifa;Pacote;-45,90;6.271,68
`,
		"bradesco.csv": old,
		"itau.ofx": `OFXHEADER:100
DATA:OFXSGML
ENCODING:USASCII
CHARSET:1252

<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL
<BANKTRANLIST>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20261201100000[-03:EST]<TRNAMT>1157.78<FITID>1<MEMO>PIX TRANSF ANA S01/12</STMTTRN>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20261202100000[-03:EST]<TRNAMT>79.90<FITID>2<MEMO>PIX TRANSF BRUNO02/12</STMTTRN>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20261202100000[-03:EST]<TRNAMT>79.90<FITID>3<MEMO>PIX TRANSF CARLA02/12</STMTTRN>
<STMTTRN><TRNTYPE>DEBIT<DTPOSTED>20261203100000[-03:EST]<TRNAMT>-45.90<FITID>4<MEMO>TAR PACOTE</STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>
`,
	}
	shops := map[string]string{
		"planilha.csv": "RELATÓRIO DE VENDAS\n\nData;Pedido;Cliente;Valor\n01/12/2026;1001;Ana Souza;1.157,78\n02/12/2026;1002;Bruno Lima;79,90\n02/12/2026;1003;Carla Dias;79,90\n03/12/2026;1004;Davi Reis;310,00\n;;TOTAL;1.627,58\n",
		"sistema.csv":  "Data da venda;Nº do pedido;Cliente;Valor total (R$)\n01/12/2026 09:15;#1001;Ana Souza;R$ 1.157,78\n02/12/26 10:30;#1002;Bruno Lima;R$ 79,90\n2 de dezembro de 2026 11:00 hs.;#1003;Carla Dias;R$ 79,90\n03/dez/2026;#1004;Davi Reis;R$ 310,00\n",
		"shopify.csv":  "Name,Email,Financial Status,Paid at,Currency,Subtotal,Shipping,Total,Created at\n#1001,a@x.test,paid,2026-12-01 10:12:00 -0300,BRL,1157.78,0.00,1157.78,2026-12-01 10:11:00 -0300\n#1002,b@x.test,paid,2026-12-02 10:12:00 -0300,BRL,79.90,0.00,79.90,2026-12-02 10:11:00 -0300\n#1003,c@x.test,paid,2026-12-02 10:12:00 -0300,BRL,79.90,0.00,79.90,2026-12-02 10:11:00 -0300\n#1004,d@x.test,paid,2026-12-03 10:12:00 -0300,BRL,310.00,0.00,310.00,2026-12-03 10:11:00 -0300\n",
		"bling.csv":    "\"ID\";\"Número do pedido\";\"Data\";\"Nome do contato\";\"Valor total\";\"Situação\"\n\"91\";\"1001\";\"01/12/2026\";\"Ana Souza\";\"1.157,78\";\"Atendido\"\n\"92\";\"1002\";\"02/12/2026\";\"Bruno Lima\";\"79,90\";\"Atendido\"\n\"93\";\"1003\";\"02/12/2026\";\"Carla Dias\";\"79,90\";\"Atendido\"\n\"94\";\"1004\";\"03/12/2026\";\"Davi Reis\";\"310,00\";\"Atendido\"\n",
	}
	for bank, statement := range banks {
		for shop, sales := range shops {
			t.Run(strings.TrimSuffix(bank, ".csv")+" "+shop, func(t *testing.T) {
				report, err := ReconcileLocalFiles(LocalFile{Name: bank, Data: []byte(statement)}, LocalFile{Name: shop, Data: []byte(sales)},
					LocalOptions{Now: localNow()}, "auto")
				require.NoError(t, err)
				assert.Equal(t, 3, report.Stats.Matched, "three payments have their sale")
				assert.Zero(t, report.Stats.Review+report.Stats.Ambiguous, "and nobody has to look at them")
				require.Len(t, report.Cases, 2, "the fee, and the sale that was not paid")
				for _, c := range report.Cases {
					for _, e := range c.Ledger {
						assert.NotEmpty(t, e.Reference+e.Description, "a sale is called by something")
					}
				}
			})
		}
	}
}

func TestSpreadsheetNumbersAreWhatIsShown(t *testing.T) {
	for raw, want := range map[string]string{
		"79.90000000000001": "79.9", "66.65000000000001": "66.65", "1234567.8900000001": "1234567.89", "0.30000000000000004": "0.3",
		"100": "100", "12345678901234567890": "12345678901234600000", "1.005": "1.005", "66.123456789012": "66.123456789012",
	} {
		assert.Equal(t, want, shownNumber(raw), raw)
	}
}
