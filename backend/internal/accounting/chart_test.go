package accounting

import (
	"os"
	"regexp"
	"testing"
)

func TestStandardChartIsWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range StandardChart {
		if a.Number == "" || a.Name == "" {
			t.Fatalf("account has empty number or name: %+v", a)
		}
		if seen[a.Number] {
			t.Fatalf("duplicate account number %s", a.Number)
		}
		seen[a.Number] = true

		wantPrefix := map[AccountType]byte{
			TypeAsset: '1', TypeLiability: '2', TypeEquity: '3', TypeRevenue: '4',
		}
		if p, ok := wantPrefix[a.Type]; ok && a.Number[0] != p {
			t.Errorf("%s (%s) type %s does not match its number range", a.Number, a.Name, a.Type)
		}
		if a.Type == TypeExpense && a.Number[0] != '5' && a.Number[0] != '6' {
			t.Errorf("%s (%s) expense must be in 5xxx/6xxx", a.Number, a.Name)
		}
	}

	// Every account number the posting code looks up must exist in the chart.
	for _, n := range []string{
		AcctCash, AcctBank, AcctReceivable, AcctInventory, AcctAccumDepreciation,
		AcctPayable, AcctSalesTaxPayable, AcctOwnerCapital, AcctRetainedEarnings,
		AcctPOSRevenue, AcctB2BRevenue, AcctFXGain, AcctCOGS, AcctFXLoss, AcctDepreciationExpense,
		AcctInventoryShrinkage, AcctGainOnAssetDisposal, AcctLossOnAssetDisposal,
	} {
		if !seen[n] {
			t.Errorf("account constant %s is not in StandardChart", n)
		}
	}
}

// The SQL seed and the Go chart must define the same accounts, so an organization
// gets identical account numbers whether it is created by onboarding or by seed-essential.
func TestSeedEssentialMatchesStandardChart(t *testing.T) {
	raw, err := os.ReadFile("../../seeds/02_essential_seed.sql")
	if err != nil {
		t.Fatalf("reading seed: %v", err)
	}
	re := regexp.MustCompile(`\(v_org_id, '(\d+)', '([^']*)', '(\w+)'\)`)
	matches := re.FindAllStringSubmatch(string(raw), -1)

	got := map[string][2]string{}
	for _, m := range matches {
		if _, dup := got[m[1]]; dup {
			t.Fatalf("seed defines account %s twice", m[1])
		}
		got[m[1]] = [2]string{m[2], m[3]}
	}

	if len(got) != len(StandardChart) {
		t.Fatalf("seed defines %d accounts, StandardChart has %d", len(got), len(StandardChart))
	}
	for _, a := range StandardChart {
		s, ok := got[a.Number]
		if !ok {
			t.Errorf("seed is missing account %s %s", a.Number, a.Name)
			continue
		}
		if s[0] != a.Name || s[1] != string(a.Type) {
			t.Errorf("account %s differs: seed=(%q,%s) go=(%q,%s)", a.Number, s[0], s[1], a.Name, a.Type)
		}
	}
}
