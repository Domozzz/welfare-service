package application

import (
	"encoding/json"
	"testing"
)

func validForm() ApplicationForm {
	return ApplicationForm{
		CitizenID:     "1101700207366",
		Title:         "นาย",
		FirstName:     "สมชาย",
		LastName:      "ใจดี",
		BirthDate:     "1990-01-01",
		Phone:         "0812345678",
		Address:       "123 หมู่ 1",
		ProvinceCode:  "10",
		IsThaiCitizen: true,

		DisqualifyingStatuses:   []string{"NONE"},
		IsCompanyRelatedPerson:  false,
		HasSecuritiesOrBonds:    false,
		IsClaimedAsTaxDependent: false,

		AnnualIncome:               json.Number("50000"),
		AnnualPaymentToOthers:      json.Number("0"),
		FinancialAssetsTotal:       json.Number("0"),
		TotalCreditLimit:           json.Number("0"),
		AnnualLifeInsurancePremium: json.Number("0"),
		HasCreditCard:              false,

		IsRegisteredFarmer:      false,
		CondominiumAreaSqm:      json.Number("0"),
		ResidentialLandAreaSqWa: json.Number("0"),
		TotalLandAreaRai:        json.Number("0"),
		VehicleDeclaration:      "NO_VEHICLE",

		InformationCertified:   true,
		PrivacyConsentAccepted: true,
	}
}

func TestValidate_ValidFormHasNoErrors(t *testing.T) {
	if errs := Validate(validForm()); len(errs) != 0 {
		t.Fatalf("expected no errors, got %+v", errs)
	}
}

func TestValidate_BadCitizenIDFormat(t *testing.T) {
	f := validForm()
	f.CitizenID = "12345"
	errs := Validate(f)
	if !hasFieldError(errs, "citizenId") {
		t.Fatalf("expected citizenId error, got %+v", errs)
	}
}

func TestValidate_DisqualifyingStatusesRequired(t *testing.T) {
	f := validForm()
	f.DisqualifyingStatuses = []string{}
	errs := Validate(f)
	if !hasFieldError(errs, "disqualifyingStatuses") {
		t.Fatalf("expected disqualifyingStatuses error, got %+v", errs)
	}
}

func TestValidate_NoneMutuallyExclusive(t *testing.T) {
	f := validForm()
	f.DisqualifyingStatuses = []string{"NONE", "STUDENT"}
	errs := Validate(f)
	if !hasFieldError(errs, "disqualifyingStatuses") {
		t.Fatalf("expected disqualifyingStatuses error, got %+v", errs)
	}
}

func TestValidate_GovernmentCompensationRequiredWhenApplicable(t *testing.T) {
	f := validForm()
	f.DisqualifyingStatuses = []string{"GOVERNMENT_OFFICER"}
	f.AnnualGovernmentCompensation = ""
	errs := Validate(f)
	if !hasFieldError(errs, "annualGovernmentCompensation") {
		t.Fatalf("expected annualGovernmentCompensation error, got %+v", errs)
	}
}

func TestValidate_PrivateEmployeeIsValidAndNeedsNoCompensationField(t *testing.T) {
	f := validForm()
	f.DisqualifyingStatuses = []string{"PRIVATE_EMPLOYEE"}
	f.AnnualGovernmentCompensation = ""
	errs := Validate(f)
	if hasFieldError(errs, "disqualifyingStatuses") || hasFieldError(errs, "annualGovernmentCompensation") {
		t.Fatalf("expected no errors for a private employee, got %+v", errs)
	}
}

func TestValidate_MustCertifyAndConsent(t *testing.T) {
	f := validForm()
	f.InformationCertified = false
	errs := Validate(f)
	if !hasFieldError(errs, "informationCertified") {
		t.Fatalf("expected informationCertified error, got %+v", errs)
	}
}

func TestValidate_FutureBirthDateRejected(t *testing.T) {
	f := validForm()
	f.BirthDate = "2999-01-01"
	errs := Validate(f)
	if !hasFieldError(errs, "birthDate") {
		t.Fatalf("expected birthDate error, got %+v", errs)
	}
}

func hasFieldError(errs []FieldError, field string) bool {
	for _, e := range errs {
		if e.Field == field {
			return true
		}
	}
	return false
}
