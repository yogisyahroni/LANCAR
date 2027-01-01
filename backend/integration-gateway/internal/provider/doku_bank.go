package provider

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// dokuBankAccount is the DOKU destination bank identity. ChannelCode is the
// channel override required by the e-wallet list (all e-wallets use 07).
type dokuBankAccount struct {
	Code      string
	Channel   string
	IsEWallet bool
}

// Bank codes come from the DOKU Kirim (transfer bank) supported bank list.
// Keys are normalized upper-case names without the leading "BANK ".
var dokuBankCodes = map[string]string{
	"BRI":                    "002",
	"MANDIRI":                "008",
	"BNI":                    "009",
	"DANAMON":                "011",
	"PERMATA":                "013",
	"BCA":                    "014",
	"MAYBANK":                "016",
	"PANIN":                  "019",
	"CIMB":                   "022",
	"CIMB NIAGA":             "022",
	"UOB":                    "023",
	"OCBC":                   "028",
	"OCBC NISP":              "028",
	"CITIBANK":               "031",
	"DBS":                    "046",
	"HSBC":                   "087",
	"MAYAPADA":               "097",
	"JABAR":                  "110",
	"DKI":                    "111",
	"DIY":                    "112",
	"JATENG":                 "113",
	"JATIM":                  "114",
	"ACEH":                   "116",
	"SUMUT":                  "117",
	"NAGARI":                 "118",
	"RIAU":                   "119",
	"SUMSEL BABEL":           "120",
	"LAMPUNG":                "121",
	"KALSEL":                 "122",
	"KALBAR":                 "123",
	"KALTIMTARA":             "124",
	"KALTENG":                "125",
	"SULSELBAR":              "126",
	"SULUTGO":                "127",
	"NTB":                    "128",
	"BALI":                   "129",
	"NTT":                    "130",
	"PAPUA":                  "132",
	"BANTEN":                 "137",
	"MUAMALAT":               "147",
	"SHINHAN":                "152",
	"SINARMAS":               "153",
	"BTN":                    "200",
	"KB BUKOPIN":             "441",
	"BUKOPIN":                "441",
	"BSI":                    "451",
	"BANK SYARIAH INDONESIA": "451",
	"MEGA":                   "426",
	"NEO":                    "490",
	"DIGITAL BCA":            "501",
	"NOBU":                   "503",
	"SEABANK":                "535",
	"BCA SYARIAH":            "536",
	"JAGO":                   "542",
	"ALLO":                   "567",
}

var dokuEWallets = map[string]string{
	"GOPAY":     "GOPAY",
	"DANA":      "DANA",
	"SHOPEEPAY": "SHOPEEPAY",
	"OVO":       "OVO",
	"LINKAJA":   "911",
	"911":       "911",
}

func normalizeDokuBankName(raw string) string {
	upper := strings.ToUpper(strings.TrimSpace(raw))
	var b strings.Builder
	space := false
	for _, r := range upper {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
			continue
		}
		if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	name := strings.Join(strings.Fields(b.String()), " ")
	return strings.TrimPrefix(name, "BANK ")
}

// resolveDokuBank maps a LANCAR bank code (name or numeric BI code) to the
// DOKU Kirim destination. Unknown names fail closed instead of guessing.
func resolveDokuBank(raw string) (dokuBankAccount, error) {
	name := normalizeDokuBankName(raw)
	if name == "" {
		return dokuBankAccount{}, errors.New("DOKU payout requires a beneficiary bank code")
	}
	if code, ok := dokuEWallets[name]; ok {
		return dokuBankAccount{Code: code, Channel: "07", IsEWallet: true}, nil
	}
	if code, ok := dokuBankCodes[name]; ok {
		return dokuBankAccount{Code: code}, nil
	}
	if len(name) == 3 {
		numeric := true
		for _, r := range name {
			if r < '0' || r > '9' {
				numeric = false
				break
			}
		}
		if numeric {
			return dokuBankAccount{Code: name}, nil
		}
	}
	return dokuBankAccount{}, fmt.Errorf("unsupported DOKU payout bank code %q", strings.TrimSpace(raw))
}
