package application

import (
	"encoding/json"
	"strconv"
	"time"
)

const RuleSetVersion = "WELFARE_RULESET_2569_V1"

const (
	maxAnnualIncome           = 100000
	maxAnnualPaymentToOthers  = 100000
	maxFinancialAssetsTotal   = 100000
	maxTotalCreditLimit       = 100000
	maxAnnualLifeInsurance    = 12000
	maxCondominiumAreaSqm     = 35
	maxResidentialLandSqWa    = 25
	maxTotalLandRaiFarmer     = 10
	maxTotalLandRaiNonFarmer  = 1
	minAgeYears               = 18
)

func decimalOf(n json.Number) float64 {
	v, _ := strconv.ParseFloat(string(n), 64)
	return v
}

var excludedStatuses = map[string]bool{
	"MONK_OR_CLERGY": true, "PRISONER": true, "STATE_WELFARE_RESIDENT": true,
	"STUDENT": true, "GOVERNMENT_OFFICER": true, "GOVERNMENT_EMPLOYEE": true,
	"PENSIONER": true, "POLITICAL_OFFICER": true, "MP_OR_SENATOR": true,
}

func Screen(f ApplicationForm, cutoff time.Time) (string, []string) {
	var failed []string
	fail := func(rule string) { failed = append(failed, rule) }

	if !f.IsThaiCitizen {
		fail("THAI_NATIONALITY_REQUIRED")
	}
	if bd, err := time.Parse("2006-01-02", f.BirthDate); err == nil {
		age := cutoff.Year() - bd.Year()
		if cutoff.Month() < bd.Month() || (cutoff.Month() == bd.Month() && cutoff.Day() < bd.Day()) {
			age--
		}
		if age < minAgeYears {
			fail("MIN_AGE")
		}
	}
	for _, s := range f.DisqualifyingStatuses {
		if excludedStatuses[s] {
			fail("EXCLUDED_STATUS")
			break
		}
	}
	if decimalOf(f.AnnualIncome) > maxAnnualIncome {
		fail("MAX_ANNUAL_INCOME")
	}
	if decimalOf(f.AnnualPaymentToOthers) > maxAnnualPaymentToOthers {
		fail("MAX_ANNUAL_PAYMENT_TO_OTHERS")
	}
	if decimalOf(f.FinancialAssetsTotal) > maxFinancialAssetsTotal {
		fail("MAX_FINANCIAL_ASSETS")
	}
	if decimalOf(f.TotalCreditLimit) > maxTotalCreditLimit {
		fail("MAX_CREDIT_LIMIT")
	}
	if f.HasCreditCard {
		fail("NO_CREDIT_CARD")
	}
	if f.HasSecuritiesOrBonds {
		fail("NO_SECURITIES_OR_BONDS")
	}
	if decimalOf(f.AnnualLifeInsurancePremium) >= maxAnnualLifeInsurance {
		fail("MAX_LIFE_INSURANCE_PREMIUM")
	}
	if decimalOf(f.CondominiumAreaSqm) > maxCondominiumAreaSqm {
		fail("MAX_CONDOMINIUM_AREA")
	}
	if decimalOf(f.ResidentialLandAreaSqWa) > maxResidentialLandSqWa {
		fail("MAX_RESIDENTIAL_LAND")
	}
	landLimit := maxTotalLandRaiNonFarmer
	if f.IsRegisteredFarmer {
		landLimit = maxTotalLandRaiFarmer
	}
	if decimalOf(f.TotalLandAreaRai) > float64(landLimit) {
		fail("MAX_TOTAL_LAND")
	}
	if f.VehicleDeclaration == "DISALLOWED_OR_OVER_LIMIT" {
		fail("VEHICLE_NOT_ALLOWED")
	}

	if len(failed) == 0 {
		return "PASS", failed
	}
	return "FAIL", failed
}
