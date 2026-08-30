package mailer

import (
	"fmt"
	"html"
)

const brandName = "ระบบลงทะเบียนสวัสดิการ"

// shell wraps body content in a minimal branded HTML email. Inline styles
// only: email clients don't reliably support <style> blocks or external CSS.
// Colors mirror the design tokens in src/styles/main.css.
func shell(preheader, bodyHTML string) string {
	return fmt.Sprintf(`<!doctype html>
<html lang="th">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
</head>
<body style="margin:0;padding:0;background-color:#f5f7fa;font-family:'Noto Sans Thai',Tahoma,sans-serif;">
<span style="display:none;max-height:0;overflow:hidden;">%s</span>
<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" style="background-color:#f5f7fa;padding:24px 0;">
<tr><td align="center">
<table role="presentation" width="480" cellpadding="0" cellspacing="0" style="background-color:#ffffff;border-radius:14px;overflow:hidden;">
<tr><td style="background-color:#0b2d57;padding:20px 32px;">
<span style="color:#ffffff;font-size:16px;font-weight:600;">%s</span>
</td></tr>
<tr><td style="padding:32px;color:rgb(23,32,51);font-size:15px;line-height:1.6;">
%s
</td></tr>
<tr><td style="padding:16px 32px;border-top:1px solid #c9d3e1;">
<span style="color:#52627a;font-size:12px;">อีเมลนี้ส่งโดยระบบอัตโนมัติ กรุณาอย่าตอบกลับ</span>
</td></tr>
</table>
</td></tr>
</table>
</body>
</html>`, html.EscapeString(preheader), brandName, bodyHTML)
}

// OTPEmail renders the one-time-password login email.
func OTPEmail(code string) (subject, body string) {
	subject = "รหัสยืนยันของคุณ"
	inner := fmt.Sprintf(`
<p style="margin:0 0 16px;">รหัสยืนยัน (OTP) ของคุณคือ</p>
<p style="margin:0 0 16px;font-size:32px;font-weight:700;letter-spacing:6px;color:#0b2d57;">%s</p>
<p style="margin:0;font-size:13px;color:#52627a;">รหัสนี้จะหมดอายุใน 5 นาที กรุณาอย่าเปิดเผยรหัสนี้กับผู้อื่น</p>`,
		html.EscapeString(code))
	return subject, shell("รหัสยืนยันของคุณคือ "+code, inner)
}

// ApprovedEmail renders the application-approved notification email.
func ApprovedEmail(firstName, applicationNo string) (subject, body string) {
	subject = "ใบสมัครของท่านได้รับการอนุมัติ"
	inner := fmt.Sprintf(`
<p style="margin:0 0 16px;">เรียนคุณ %s</p>
<p style="margin:0 0 16px;">ใบสมัครหมายเลข <strong>%s</strong> ของท่านได้รับการอนุมัติแล้ว</p>
<p style="margin:0;font-size:13px;color:#52627a;">ขอบคุณที่ใช้บริการระบบลงทะเบียนสวัสดิการ</p>`,
		html.EscapeString(firstName), html.EscapeString(applicationNo))
	return subject, shell("ใบสมัครของท่านได้รับการอนุมัติแล้ว", inner)
}

// RejectedEmail renders the application-rejected notification email. note is
// the admin's review note and may be empty.
func RejectedEmail(firstName, applicationNo, note string) (subject, body string) {
	subject = "ผลการพิจารณาใบสมัครของท่าน"
	noteHTML := ""
	if note != "" {
		noteHTML = fmt.Sprintf(`
<p style="margin:0 0 16px;padding:12px 16px;background-color:#f5f7fa;border-radius:10px;font-size:14px;">
<strong>หมายเหตุจากเจ้าหน้าที่:</strong><br>%s
</p>`, html.EscapeString(note))
	}
	inner := fmt.Sprintf(`
<p style="margin:0 0 16px;">เรียนคุณ %s</p>
<p style="margin:0 0 16px;">ใบสมัครหมายเลข <strong>%s</strong> ของท่านไม่ผ่านการพิจารณาในครั้งนี้</p>%s
<p style="margin:0;font-size:13px;color:#52627a;">หากมีข้อสงสัย กรุณาติดต่อเจ้าหน้าที่ผู้ดูแลระบบ</p>`,
		html.EscapeString(firstName), html.EscapeString(applicationNo), noteHTML)
	return subject, shell("ผลการพิจารณาใบสมัครของท่าน", inner)
}
