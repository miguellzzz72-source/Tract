package reconciliation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"reflect"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Contract is the fee and payout agreement with a PSP, as used by the offline
// reconciliation.
type Contract struct {
	FeeTerms []string         // termos_taxa, folded
	Holidays map[string]bool  // "2006-01-02"
	Methods  []ContractMethod // meios
}

// ContractMethod is what was agreed for one payment method.
type ContractMethod struct {
	Name         string
	Terms        []string // reconhecer, folded
	RateBps      int
	Fixed, Min   *big.Int // minor units; zero when absent
	TermDays     *int     // nil checks the fee only
	BusinessDays bool
	// From and To are the first and last sale day, "2006-01-02", the terms were
	// in force. Empty means no limit on that side.
	From, To string
	// MinInstallments and MaxInstallments bound the sales the terms apply to.
	// Both zero means any number.
	MinInstallments, MaxInstallments int
}

// maxTermDays is ten years. Due dates are counted day by day, so a mistyped
// huge term would look like a hang.
const maxTermDays = 3650

type contractFile struct {
	FeeTerms []string `json:"termos_taxa"`
	Holidays []string `json:"feriados"`
	Methods  []struct {
		Name     string   `json:"nome"`
		Terms    []string `json:"reconhecer"`
		Rate     string   `json:"percentual"`
		Fixed    string   `json:"fixo"`
		Min      string   `json:"minimo"`
		TermDays *int     `json:"prazo_dias"`
		Days     string   `json:"dias"`
		From     string   `json:"vigencia_inicio"`
		To       string   `json:"vigencia_fim"`
		MinN     *int     `json:"parcelas_de"`
		MaxN     *int     `json:"parcelas_ate"`
	} `json:"meios"`
}

func contractError(format string, args ...any) error {
	return fmt.Errorf("%w: contrato: %s", ErrInvalidSource, fmt.Sprintf(format, args...))
}

// ParseContract reads and validates a contract file. Anything it does not fully
// understand is an error: a guessed rate would accuse the PSP of overcharging.
func ParseContract(data []byte, precision int) (*Contract, error) {
	// Notepad and PowerShell save with a BOM, as UTF-16 or as Windows-1252.
	dec := json.NewDecoder(bytes.NewReader(decodeStatementText(data)))
	dec.DisallowUnknownFields()
	var file contractFile
	if err := dec.Decode(&file); err != nil {
		var wrongType *json.UnmarshalTypeError
		if errors.As(err, &wrongType) && wrongType.Field != "" {
			return nil, contractError("%s: %s", strings.TrimPrefix(wrongType.Field, "."), expectedJSON(wrongType.Type.Kind()))
		}
		return nil, contractError("JSON inválido: %v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, contractError("há conteúdo depois do fim do JSON")
	}

	feeTerms, err := foldTerms(file.FeeTerms)
	if err != nil {
		return nil, contractError("termos_taxa: %v", err)
	}
	c := &Contract{FeeTerms: feeTerms, Holidays: map[string]bool{}}
	for _, day := range file.Holidays {
		if _, err := time.Parse("2006-01-02", day); err != nil {
			return nil, contractError("feriados: %q não é uma data AAAA-MM-DD", day)
		}
		c.Holidays[day] = true
	}
	if len(file.Methods) == 0 {
		return nil, contractError("meios: informe ao menos um meio de pagamento")
	}
	for i, raw := range file.Methods {
		name := strings.TrimSpace(raw.Name)
		if name == "" {
			return nil, contractError("meios[%d]: nome é obrigatório", i)
		}
		m := ContractMethod{Name: name, TermDays: raw.TermDays}
		if m.Terms, err = foldTerms(raw.Terms); err != nil {
			return nil, contractError("meio %q: reconhecer: %v", name, err)
		}
		if strings.Contains(raw.Rate, ",") {
			return nil, contractError("meio %q: percentual: use ponto como separador decimal, não vírgula", name)
		}
		if strings.TrimSpace(raw.Rate) == "" {
			return nil, contractError("meio %q: percentual é obrigatório (use \"0\" se não houver)", name)
		}
		if m.RateBps, err = ParseTolerancePercent(raw.Rate); err != nil {
			return nil, contractError("meio %q: percentual: use um número de 0 a 100 com no máximo duas casas decimais, como \"0.99\" (recebido %q)", name, raw.Rate)
		}
		if m.Fixed, err = contractAmount(raw.Fixed, precision); err != nil {
			return nil, contractError("meio %q: fixo: %v", name, err)
		}
		if m.Min, err = contractAmount(raw.Min, precision); err != nil {
			return nil, contractError("meio %q: minimo: %v", name, err)
		}
		if m.TermDays != nil && *m.TermDays < 0 {
			return nil, contractError("meio %q: prazo_dias não pode ser negativo", name)
		}
		if m.TermDays != nil && *m.TermDays > maxTermDays {
			return nil, contractError("meio %q: prazo_dias não pode passar de %d", name, maxTermDays)
		}
		switch raw.Days {
		case "", "corridos":
		case "uteis":
			m.BusinessDays = true
		default:
			return nil, contractError("meio %q: dias deve ser \"corridos\" ou \"uteis\"", name)
		}
		if err := m.setRange(raw.From, raw.To, raw.MinN, raw.MaxN); err != nil {
			return nil, contractError("meio %q: %v", name, err)
		}
		for _, other := range c.Methods {
			if m.clashes(other) {
				return nil, contractError("meio %q: há duas linhas valendo para as mesmas datas e parcelas", name)
			}
		}
		c.Methods = append(c.Methods, m)
	}
	return c, nil
}

// expectedJSON says in Portuguese what a contract field should have held.
func expectedJSON(kind reflect.Kind) string {
	switch kind {
	case reflect.String:
		return `deve ser um texto entre aspas, como "0.99"`
	case reflect.Int:
		return "deve ser um número inteiro, sem aspas"
	case reflect.Slice:
		return "deve ser uma lista, entre colchetes"
	default:
		return "tem o tipo errado"
	}
}

// contractAmount parses an optional non-negative amount; absent means zero.
func contractAmount(raw string, precision int) (*big.Int, error) {
	if raw == "" {
		return new(big.Int), nil
	}
	if strings.Contains(raw, ",") {
		return nil, fmt.Errorf("use ponto como separador decimal, não vírgula")
	}
	amount, err := ParseAmount(raw, precision, FormatPlain)
	if err != nil {
		return nil, err
	}
	if amount.Sign() < 0 {
		return nil, fmt.Errorf("não pode ser negativo")
	}
	return amount, nil
}

// foldTerms folds a list of search terms. An empty term would match every
// description, so it is rejected.
func foldTerms(terms []string) ([]string, error) {
	if len(terms) == 0 {
		return nil, fmt.Errorf("informe ao menos um termo")
	}
	out := make([]string, len(terms))
	for i, term := range terms {
		if out[i] = strings.TrimSpace(foldText(term)); out[i] == "" {
			return nil, fmt.Errorf("termo vazio")
		}
	}
	return out, nil
}

// ExpectedFee is max(Min, gross × rate + Fixed) in minor units, the
// proportional part rounded half up. gross is the positive sale amount.
func (m ContractMethod) ExpectedFee(gross *big.Int) *big.Int {
	fee := new(big.Int).Mul(gross, big.NewInt(int64(m.RateBps)))
	fee.Add(fee, big.NewInt(5000))
	fee.Quo(fee, big.NewInt(10000))
	fee.Add(fee, m.Fixed)
	if fee.Cmp(m.Min) < 0 {
		fee.Set(m.Min)
	}
	return fee
}

// MethodFor picks the method whose term is the longest one found in the
// description. It reports false when nothing matches or two methods tie.
func (c *Contract) MethodFor(description string) (ContractMethod, bool) {
	i := c.methodIndex(description)
	if i < 0 {
		return ContractMethod{}, false
	}
	return c.Methods[i], true
}

// methodIndex is MethodFor as a position in Methods, or -1. Names may repeat,
// so they do not identify a method.
func (c *Contract) methodIndex(description string) int {
	text := foldText(description)
	best, length, tied := -1, 0, false
	for i, m := range c.Methods {
		for _, term := range m.Terms {
			n := utf8.RuneCountInString(term)
			if n < length || !strings.Contains(text, term) {
				continue
			}
			tied = n == length && (tied || best != i)
			best, length = i, n
		}
	}
	if tied {
		return -1
	}
	return best
}

// foldText lowercases and drops accents, so "Cartão" and "CARTAO" compare equal.
func foldText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(s))
}
