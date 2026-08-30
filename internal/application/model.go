package application

import "encoding/json"

var Titles = []string{"นาย", "นาง", "นางสาว"}

var ProvinceCodes = []string{ // 77 provinces; abbreviated here, full list from Thai ISO 3166-2:TH codes
	"10", "11", "12", "13", "14", "15", "16", "17", "18", "19", "20",
	"21", "22", "23", "24", "25", "26", "27", "30", "31", "32", "33",
	"34", "35", "36", "37", "38", "39", "40", "41", "42", "43", "44",
	"45", "46", "47", "48", "49", "50", "51", "52", "53", "54", "55",
	"56", "57", "58", "60", "61", "62", "63", "64", "65", "66", "67",
	"70", "71", "72", "73", "74", "75", "76", "77", "80", "81", "82",
	"83", "84", "85", "86", "90", "91", "92", "93", "94", "95", "96",
	"99",
}

// PRIVATE_EMPLOYEE is deliberately not in excludedStatuses (screening.go):
// it exists only so private-sector applicants have an honest option to pick
// instead of guessing that "NONE" applies to them. It carries no screening
// consequence of its own.
var DisqualifyingStatuses = []string{
	"MONK_OR_CLERGY", "PRISONER", "STATE_WELFARE_RESIDENT", "STUDENT",
	"GOVERNMENT_OFFICER", "GOVERNMENT_EMPLOYEE", "PENSIONER",
	"POLITICAL_OFFICER", "MP_OR_SENATOR", "PRIVATE_EMPLOYEE", "NONE",
}

var GovernmentCompensationStatuses = []string{
	"GOVERNMENT_OFFICER", "GOVERNMENT_EMPLOYEE", "PENSIONER", "POLITICAL_OFFICER", "MP_OR_SENATOR",
}

var VehicleDeclarations = []string{"NO_VEHICLE", "ALLOWED_VEHICLE_ONLY"}

type ApplicationForm struct {
	CitizenID     string `json:"citizenId"`
	Title         string `json:"title"`
	FirstName     string `json:"firstName"`
	LastName      string `json:"lastName"`
	BirthDate     string `json:"birthDate"`
	Phone         string `json:"phone"`
	Address       string `json:"address"`
	ProvinceCode  string `json:"provinceCode"`
	IsThaiCitizen bool   `json:"isThaiCitizen"`

	DisqualifyingStatuses        []string    `json:"disqualifyingStatuses"`
	AnnualGovernmentCompensation json.Number `json:"annualGovernmentCompensation,omitempty"`
	IsCompanyRelatedPerson       bool        `json:"isCompanyRelatedPerson"`
	HasSecuritiesOrBonds         bool        `json:"hasSecuritiesOrBonds"`
	IsClaimedAsTaxDependent      bool        `json:"isClaimedAsTaxDependent"`

	AnnualIncome               json.Number `json:"annualIncome"`
	AnnualPaymentToOthers      json.Number `json:"annualPaymentToOthers"`
	FinancialAssetsTotal       json.Number `json:"financialAssetsTotal"`
	TotalCreditLimit           json.Number `json:"totalCreditLimit"`
	AnnualLifeInsurancePremium json.Number `json:"annualLifeInsurancePremium"`
	HasCreditCard              bool        `json:"hasCreditCard"`

	IsRegisteredFarmer      bool        `json:"isRegisteredFarmer"`
	CondominiumAreaSqm      json.Number `json:"condominiumAreaSqm"`
	ResidentialLandAreaSqWa json.Number `json:"residentialLandAreaSqWa"`
	TotalLandAreaRai        json.Number `json:"totalLandAreaRai"`
	VehicleDeclaration      string      `json:"vehicleDeclaration"`

	InformationCertified   bool `json:"informationCertified"`
	PrivacyConsentAccepted bool `json:"privacyConsentAccepted"`
}

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}
