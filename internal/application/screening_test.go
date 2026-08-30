package application

import (
	"encoding/json"
	"testing"
	"time"
)

func TestScreen_PassesWhenWithinAllThresholds(t *testing.T) {
	f := validForm()
	cutoff := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	result, failed := Screen(f, cutoff)
	if result != "PASS" || len(failed) != 0 {
		t.Fatalf("result=%s failed=%v, want PASS/[]", result, failed)
	}
}

func TestScreen_FailsWhenUnder18AtCutoff(t *testing.T) {
	f := validForm()
	f.BirthDate = "2020-01-01"
	cutoff := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	result, failed := Screen(f, cutoff)
	if result != "FAIL" || !contains(failed, "MIN_AGE") {
		t.Fatalf("result=%s failed=%v, want FAIL with MIN_AGE", result, failed)
	}
}

func TestScreen_FailsWhenIncomeOverThreshold(t *testing.T) {
	f := validForm()
	f.AnnualIncome = json.Number("100001")
	cutoff := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	result, failed := Screen(f, cutoff)
	if result != "FAIL" || !contains(failed, "MAX_ANNUAL_INCOME") {
		t.Fatalf("result=%s failed=%v, want FAIL with MAX_ANNUAL_INCOME", result, failed)
	}
}

func TestScreen_FailsWhenHasCreditCard(t *testing.T) {
	f := validForm()
	f.HasCreditCard = true
	cutoff := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	result, failed := Screen(f, cutoff)
	if result != "FAIL" || !contains(failed, "NO_CREDIT_CARD") {
		t.Fatalf("result=%s failed=%v, want FAIL with NO_CREDIT_CARD", result, failed)
	}
}

func TestScreen_LandLimitDependsOnFarmerStatus(t *testing.T) {
	f := validForm()
	f.IsRegisteredFarmer = false
	f.TotalLandAreaRai = json.Number("2")
	cutoff := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	result, failed := Screen(f, cutoff)
	if result != "FAIL" || !contains(failed, "MAX_TOTAL_LAND") {
		t.Fatalf("non-farmer over 1 rai: result=%s failed=%v", result, failed)
	}

	f2 := validForm()
	f2.IsRegisteredFarmer = true
	f2.TotalLandAreaRai = json.Number("2")
	result2, failed2 := Screen(f2, cutoff)
	if result2 != "PASS" || len(failed2) != 0 {
		t.Fatalf("farmer with 2 rai should pass: result=%s failed=%v", result2, failed2)
	}
}

func contains(list []string, item string) bool {
	for _, i := range list {
		if i == item {
			return true
		}
	}
	return false
}
