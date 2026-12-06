package mask

import (
	"strings"
	"testing"
)

func TestMask_ThreeScriptsPhonesEmailsAmountsKept(t *testing.T) {
	terms := []Term{
		{Text: "Ramesh", Kind: "CUSTOMER_NAME"},
		{Text: "गुप्ता जी", Kind: "CUSTOMER_NAME"},
		{Text: "রমেশ", Kind: "CUSTOMER_NAME"},
		{Text: "Building 4", Kind: "CUSTOMER_LABEL"},
	}

	cases := []struct {
		name     string
		in       string
		mustHave []string
		mustNot  []string
	}{
		{
			name:     "latin name, label, amount kept",
			in:       "Building 4 Ramesh took rice for 450 rupees",
			mustHave: []string{"[CUSTOMER_1]", "[CUSTOMER_2]", "450", "rice"},
			mustNot:  []string{"Building 4", "Ramesh"},
		},
		{
			name:     "devanagari name and phone, amount kept",
			in:       "गुप्ता जी का 300 रुपये बाकी है, नंबर ९८७६५४३२१० है",
			mustHave: []string{"[CUSTOMER_1]", "300", "[PHONE_1]"},
			mustNot:  []string{"गुप्ता जी", "९८७६५४३२१०"},
		},
		{
			name:     "bengali name and phone, amount kept",
			in:       "রমেশের ৫০০ টাকা বাকি, ফোন ৯৮৭৬৫ ৪৩২১০",
			mustHave: []string{"[CUSTOMER_1]", "৫০০", "[PHONE_1]"},
			mustNot:  []string{"রমেশ", "৯৮৭৬৫ ৪৩২১০"},
		},
		{
			name:     "latin phone with +91 and email, large rupee amount kept",
			in:       "Call +91-9876543210 or mail owner@shop.in for 1,20,000 rupees",
			mustHave: []string{"[PHONE_1]", "[EMAIL_1]", "1,20,000"},
			mustNot:  []string{"9876543210", "owner@shop.in"},
		},
		{
			name:     "word boundary prevents partial latin masking",
			in:       "Rameshwar bought 50 rupees Maggi",
			mustHave: []string{"Rameshwar", "50", "Maggi"},
			mustNot:  []string{"[CUSTOMER_1]"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Mask(tc.in, terms)
			for _, w := range tc.mustHave {
				if !strings.Contains(got, w) {
					t.Errorf("Mask(%q) = %q, missing %q", tc.in, got, w)
				}
			}
			for _, bad := range tc.mustNot {
				if strings.Contains(got, bad) {
					t.Errorf("Mask(%q) = %q, still contains %q", tc.in, got, bad)
				}
			}
		})
	}
}
