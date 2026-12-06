package match

import "testing"

func TestNormalize_HonorificsThreeScripts(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Ramesh ji", "ramesh"},
		{"Ramesh-da", "ramesh"},
		{"Gupta Babu", "gupta"},
		{"Suresh bhai", "suresh"},
		{"Meena didi", "meena"},
		{"Harish kaka", "harish"},
		{"Harish kaku", "harish"},
		{"  Ramesh   Ji  ", "ramesh"},
		{"गुप्ता जी", "गुप्ता"},
		{"रमेश बाबू", "रमेश"},
		{"सुरेश भाई", "सुरेश"},
		{"मीना दीदी", "मीना"},
		{"রমেশ দা", "রমেশ"},
		{"শ্যাম বাবু", "শ্যাম"},
		{"গুপ্তা জী", "গুপ্তা"},
		{"হরি কাকু", "হরি"},
		{"মীনা দিদি", "মীনা"},
		// Honorific alone stays non-empty.
		{"ji", "ji"},
	}
	for _, tc := range cases {
		if got := Normalize(tc.in); got != tc.want {
			t.Errorf("Normalize(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMatch_NoneAndOne(t *testing.T) {
	customers := []Customer{
		{ID: "cus-1", Name: "Ramesh", AlternativeNames: []string{"Building 4"}},
		{ID: "cus-2", Name: "गुप्ता", AlternativeNames: []string{"Shop corner"}},
	}

	r0 := Match("Suresh bhai", customers, Hints{Hour: -1})
	if r0.Outcome != MatchNone || r0.Customer != nil {
		t.Fatalf("want MatchNone, got %+v", r0)
	}

	r1 := Match("Ramesh-da", customers, Hints{Hour: -1})
	if r1.Outcome != MatchOne || r1.Customer == nil || r1.Customer.ID != "cus-1" {
		t.Fatalf("want cus-1, got %+v", r1)
	}

	r2 := Match("गुप्ता जी", customers, Hints{Hour: -1})
	if r2.Outcome != MatchOne || r2.Customer == nil || r2.Customer.ID != "cus-2" {
		t.Fatalf("want cus-2, got %+v", r2)
	}
}

func TestMatch_LabelResolvesSameName(t *testing.T) {
	customers := []Customer{
		{ID: "cus-shyam-b4", Name: "শ্যাম", AlternativeNames: []string{"Building 4", "Doodhwala"}},
		{ID: "cus-shyam-mkt", Name: "শ্যাম", AlternativeNames: []string{"Market"}},
	}

	// Direct label + name in spoken phrase picks the unique customer.
	r := Match("Building 4 শ্যাম", customers, Hints{Hour: -1})
	if r.Outcome != MatchOne || r.Customer == nil || r.Customer.ID != "cus-shyam-b4" {
		t.Fatalf("label+name match: got %+v", r)
	}

	// Direct alternative_name match ("Doodhwala") picks the unique customer.
	rAlt := Match("Doodhwala", customers, Hints{Hour: -1})
	if rAlt.Outcome != MatchOne || rAlt.Customer == nil || rAlt.Customer.ID != "cus-shyam-b4" {
		t.Fatalf("direct label match: got %+v", rAlt)
	}
}

func TestMatch_SameNameCandidatesAndRanking(t *testing.T) {
	customers := []Customer{
		{ID: "cus-a", Name: "Shyam", AlternativeNames: []string{"Market"}, BalancePaise: 10000, UsualItems: []string{"rice"}, UsualHours: []int{19}},
		{ID: "cus-b", Name: "Shyam", AlternativeNames: []string{"Building 4"}, BalancePaise: 30000, UsualItems: []string{"milk", "bread"}, UsualHours: []int{8}},
		{ID: "cus-c", Name: "Shyam", AlternativeNames: []string{"Tailor"}, BalancePaise: 50000, UsualItems: []string{"oil"}, UsualHours: []int{14}},
	}

	amt := int64(30000)
	res := Match("Shyam babu", customers, Hints{
		AmountPaise: &amt,
		Type:        "PAYMENT",
		Items:       []string{"Milk"},
		Hour:        9,
	})
	if res.Outcome != MatchAmbiguous {
		t.Fatalf("want MatchAmbiguous, got %+v", res)
	}
	if len(res.Candidates) != 3 {
		t.Fatalf("want 3 candidates, got %d", len(res.Candidates))
	}
	// cus-b matches open balance (+50), usual item milk (+20), and ±1 hour (+10) -> ranked #1.
	if res.Candidates[0].CustomerID != "cus-b" {
		t.Fatalf("expected cus-b ranked first, got %+v", res.Candidates)
	}
	// Between cus-c and cus-a (both score 0), higher balance (cus-c: 50000) comes before cus-a (10000).
	if res.Candidates[1].CustomerID != "cus-c" || res.Candidates[2].CustomerID != "cus-a" {
		t.Fatalf("unexpected tie-break order: %+v", res.Candidates)
	}
}
