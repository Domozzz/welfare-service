package application

import (
	"encoding/json"
	"time"

	"github.com/domozzz/welfare/internal/citizenid"
	"github.com/domozzz/welfare/internal/validation"
)

func Validate(f ApplicationForm) []FieldError {
	var errs []FieldError
	add := func(field, msg string) { errs = append(errs, FieldError{Field: field, Message: msg}) }

	normalizedID := citizenid.Normalize(f.CitizenID)
	if !citizenid.ValidateChecksum(normalizedID) {
		add("citizenId", "เลขประจำตัวประชาชนไม่ถูกต้อง")
	}
	if !validation.OneOf(f.Title, Titles) {
		add("title", "กรุณาเลือกคำนำหน้าชื่อ")
	}
	if len(f.FirstName) == 0 || len(f.FirstName) > 100 {
		add("firstName", "กรุณากรอกชื่อ")
	}
	if len(f.LastName) == 0 || len(f.LastName) > 100 {
		add("lastName", "กรุณากรอกนามสกุล")
	}
	if bd, err := time.Parse("2006-01-02", f.BirthDate); err != nil || bd.After(time.Now()) {
		add("birthDate", "วันเดือนปีเกิดไม่ถูกต้อง")
	}
	if len(f.Phone) != 10 || f.Phone[0] != '0' {
		add("phone", "เบอร์โทรศัพท์ไม่ถูกต้อง")
	}
	if len(f.Address) == 0 {
		add("address", "กรุณากรอกที่อยู่")
	}
	if !validation.OneOf(f.ProvinceCode, ProvinceCodes) {
		add("provinceCode", "กรุณาเลือกจังหวัด")
	}
	if !f.IsThaiCitizen {
		add("isThaiCitizen", "ต้องมีสัญชาติไทย")
	}

	if len(f.DisqualifyingStatuses) == 0 {
		add("disqualifyingStatuses", "กรุณาเลือกสถานะอย่างน้อยหนึ่งรายการ (หรือเลือก 'ไม่มี')")
	}

	hasNone := false
	hasOther := false
	needsCompensation := false
	for _, s := range f.DisqualifyingStatuses {
		if !validation.OneOf(s, DisqualifyingStatuses) {
			add("disqualifyingStatuses", "สถานะไม่ถูกต้อง")
		}
		if s == "NONE" {
			hasNone = true
		} else {
			hasOther = true
		}
		if validation.OneOf(s, GovernmentCompensationStatuses) {
			needsCompensation = true
		}
	}
	if hasNone && hasOther {
		add("disqualifyingStatuses", "ไม่สามารถเลือก 'ไม่มี' ร่วมกับสถานะอื่นได้")
	}
	if needsCompensation {
		if _, ok := validation.Decimal(f.AnnualGovernmentCompensation); !ok {
			add("annualGovernmentCompensation", "กรุณากรอกค่าตอบแทนจากหน่วยงานราชการ")
		}
	}

	decimalFields := map[string]json.Number{
		"annualIncome":               f.AnnualIncome,
		"annualPaymentToOthers":      f.AnnualPaymentToOthers,
		"financialAssetsTotal":       f.FinancialAssetsTotal,
		"totalCreditLimit":           f.TotalCreditLimit,
		"annualLifeInsurancePremium": f.AnnualLifeInsurancePremium,
		"condominiumAreaSqm":         f.CondominiumAreaSqm,
		"residentialLandAreaSqWa":    f.ResidentialLandAreaSqWa,
		"totalLandAreaRai":           f.TotalLandAreaRai,
	}
	for field, raw := range decimalFields {
		if _, ok := validation.Decimal(raw); !ok {
			add(field, "กรุณากรอกจำนวนเงินหรือพื้นที่ให้ถูกต้อง")
		}
	}

	if !validation.OneOf(f.VehicleDeclaration, VehicleDeclarations) {
		add("vehicleDeclaration", "กรุณาเลือกสถานะการถือครองยานพาหนะ")
	}
	if !f.InformationCertified {
		add("informationCertified", "ต้องยืนยันว่าข้อมูลถูกต้อง")
	}
	if !f.PrivacyConsentAccepted {
		add("privacyConsentAccepted", "ต้องยินยอมให้ใช้ข้อมูล")
	}

	return errs
}
