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

// PRIVATE_EMPLOYEE is a valid disqualifyingStatuses entry (see model.go) that
// exists purely so private-sector applicants have an honest option instead
// of guessing "NONE" applies to them — it must never actually disqualify.
func TestScreen_PrivateEmployeeDoesNotExclude(t *testing.T) {
	f := validForm()
	f.DisqualifyingStatuses = []string{"PRIVATE_EMPLOYEE"}
	cutoff := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	result, failed := Screen(f, cutoff)
	if result != "PASS" || contains(failed, "EXCLUDED_STATUS") {
		t.Fatalf("result=%s failed=%v, want PASS without EXCLUDED_STATUS", result, failed)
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

func TestScreen_LeapYearBirthdateExactAnniversaryPasses(t *testing.T) {
	// Regression for leap-year off-by-one: birth year 2008 is a leap year, so
	// YearDay(2008-03-01)=61 while YearDay(2026-03-01)=60 in the non-leap
	// cutoff year, even though this is the exact 18th-birthday anniversary.
	// The old YearDay() comparison wrongly decremented age to 17 (FAIL);
	// the fixed month/day comparison correctly computes age 18 (PASS).
	f := validForm()
	f.BirthDate = "2008-03-01"
	cutoff := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	result, failed := Screen(f, cutoff)
	if result != "PASS" || contains(failed, "MIN_AGE") {
		t.Fatalf("result=%s failed=%v, want PASS without MIN_AGE (age should be exactly 18)", result, failed)
	}
}

func TestScreen_FailsWhenBirthdayNotYetReachedInCutoffYear(t *testing.T) {
	f := validForm()
	f.BirthDate = "2008-12-31"
	cutoff := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) // birthday not yet reached -> still 17
	result, failed := Screen(f, cutoff)
	if result != "FAIL" || !contains(failed, "MIN_AGE") {
		t.Fatalf("result=%s failed=%v, want FAIL with MIN_AGE (age should be 17)", result, failed)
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
