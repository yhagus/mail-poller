package service_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// otpResult is what a Poll says about the OTP in its Message.
type otpResult struct {
	Status     string   `json:"status"`
	Value      *string  `json:"value"`
	Candidates []string `json:"candidates"` // Nil when the response has null instead of a list.
}

func foundOTP(value string) otpResult {
	return otpResult{Status: "found", Value: &value, Candidates: []string{}}
}

func ambiguousOTP(candidates ...string) otpResult {
	return otpResult{Status: "ambiguous", Candidates: candidates}
}

var noOTP = otpResult{Status: "none", Candidates: []string{}}

func (o otpResult) String() string {
	if o.Value != nil {
		return o.Status + " " + *o.Value
	}
	return fmt.Sprintf("%s %q", o.Status, o.Candidates)
}

// textMessage returns a Message with only plain text.
func textMessage(subject, text string) string {
	return "From: Toko Contoh <noreply@shop.example>\nTo: qa@example.test\nSubject: " + subject +
		"\nContent-Type: text/plain; charset=utf-8\n\n" + text
}

// htmlMessage returns a Message with only HTML.
func htmlMessage(subject, html string) string {
	return "From: Toko Contoh <noreply@shop.example>\nTo: qa@example.test\nSubject: " + subject +
		"\nContent-Type: text/html; charset=utf-8\n\n" + html
}

// extracted is what a Poll finds in its Message.
type extracted struct {
	OTP   *otpResult `json:"otp"`
	Links []link     `json:"links"` // Nil when the response has null instead of a list.
}

type link struct {
	URL  string  `json:"url"`
	Text *string `json:"text"`
}

// pollMessage delivers a Message and returns what a Poll with these options finds in it.
func (f *pollFixture) pollMessage(raw string, options map[string]any) extracted {
	f.t.Helper()
	res := f.pollOnce(func() { f.deliver("INBOX", raw) }, options)
	res.wantStatus(http.StatusOK)
	var got extracted
	res.decode(&got)
	if got.OTP == nil || got.Links == nil {
		f.t.Fatalf("body = %s, want an OTP status and a list of links", res.body)
	}
	return got
}

func TestOTPIsFoundOrNotOrAmbiguous(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	tests := map[string]struct {
		raw  string
		want otpResult
	}{
		"found":          {textMessage("Sign in", "Your code is 482913.\n"), foundOTP("482913")},
		"written twice":  {textMessage("482913 is your code", "Your code is 482913.\n"), foundOTP("482913")},
		"none":           {textMessage("Welcome", "Thanks for joining Toko Contoh.\n"), noOTP},
		"equally likely": {textMessage("Sign in", "Your code is 482913 or 571204.\n"), ambiguousOTP("482913", "571204")},
	}
	for name, tt := range tests {
		if got := f.pollMessage(tt.raw, nil).OTP; !reflect.DeepEqual(*got, tt.want) {
			t.Errorf("%s: OTP = %v, want %v", name, got, tt.want)
		}
	}
}

// otpTest is a Message and the OTP it should give.
type otpTest struct {
	subject, body string
	want          otpResult
}

// checkOTPs delivers a Message for every test and polls for it. compose makes one from a
// subject and a body.
func checkOTPs(t *testing.T, compose func(subject, body string) string, tests map[string]otpTest) {
	t.Helper()
	f := startPolling(t)
	for name, tt := range tests {
		if got := f.pollMessage(compose(tt.subject, tt.body), nil).OTP; !reflect.DeepEqual(*got, tt.want) {
			t.Errorf("%s: OTP = %v, want %v", name, got, tt.want)
		}
	}
}

func TestOTPInRealisticMessages(t *testing.T) {
	t.Parallel()
	checkOTPs(t, textMessage, map[string]otpTest{
		"English sign-in": {"Your sign-in code", `Hi Budi,

Use the code below to sign in to Example Shop. It is valid for 10
minutes and works only once.

    482913

Never share this code. Our staff will not ask for it. If you did not request
this code, call 1500888 or write to help@shop.example.

(c) 2019-2026 Example Shop, 1200 Market Street, Springfield 62704
`, foundOTP("482913")},
		"Indonesian registration": {"Verifikasi akun Anda", `Halo Budi,

482913 adalah kode verifikasi Anda. Kode berlaku sampai 24 Desember 2026
pukul 14.30 WIB.

Jangan berikan kode ini kepada siapa pun, termasuk petugas kami di 1500888.

© 2026 PT Toko Contoh
Jl. Contoh Raya No. 1200, Jakarta 12190
`, foundOTP("482913")},
		"Indonesian payment": {"Konfirmasi pembayaran INV-20261224", `Nomor pesanan: 48291377
Total: Rp 1.250.000
Tanggal: 24/12/2026 14:30
Kode OTP: 571204

Kartu Anda berakhiran 4821. Butuh bantuan? Telepon +62 812-3456-7890.
`, foundOTP("571204")},
		"English payment": {"Confirm your payment", `Your code is 571204 for order 48291377 of $1,250.00 with the card ending in 4821.
It expires on December 24, 2026 at 14:30.
`, foundOTP("571204")},
		"code in the subject only": {"[Example] 482913 is your verification code", "Open the app and type it there.\n\nJakarta 12190\n",
			foundOTP("482913")},
		"no code word at all": {"Welcome back", "Enter 482913 on the page to continue.\n", foundOTP("482913")},
		"order confirmation": {"Pesanan Anda dikirim", `Pesanan 48291377 sudah dikirim pada 24 Desember 2026.
Total: Rp 150.000. Kode pos: 12190. Hubungi kami di 1500888.
© 2026 Toko Contoh
`, noOTP},
	})
}

// The next three tests hold what a person makes of a Message, whatever the rules are.
// 12190 is always a postcode.

func TestOTPIsTheOneThatAReaderWouldTake(t *testing.T) {
	t.Parallel()
	const footer = "\n\nExample Shop\nJl. Contoh Raya No. 1200, Jakarta 12190\n"
	checkOTPs(t, textMessage, map[string]otpTest{
		// Security warnings.
		"warning around the code": {"Hi", "Do not share your OTP 482913 with anyone. This code expires in 3600 seconds." + footer, foundOTP("482913")},
		"warning around the code, Indonesian": {"Hi", "Jangan bagikan kode OTP 482913 kepada siapapun. Kode berlaku 3600 detik." + footer,
			foundOTP("482913")},
		"warning that ends in the code": {"Hi", "Do not share this code with anyone: 482913" + footer, foundOTP("482913")},
		"warning before the code": {"Hi", "RAHASIA! Jangan berikan kode ini kepada siapa pun, termasuk petugas kami di 1500888.\nKode OTP Anda: 482913" + footer,
			foundOTP("482913")},
		"warning after the code": {"Hi", "Enter 482913 to verify your email. Never give this code to anyone, not even to our staff at 1500888." + footer,
			foundOTP("482913")},
		"warning after the code, Indonesian": {"Hi", "Masukkan 482913 untuk verifikasi akun Anda. Jangan berikan kode ini kepada siapa pun, " +
			"termasuk petugas kami di 1500888." + footer, foundOTP("482913")},
		"unrelated negation": {"Hi", "Don't worry, your new code is 482913." + footer, foundOTP("482913")},
		"not requested":      {"Hi", "Your code: 482913\n\nIf you did not request this code, contact us at 1500888." + footer, foundOTP("482913")},

		// Validity periods.
		"seconds":                   {"Hi", "Masukkan 482913 di aplikasi. Kode ini berlaku 1800 detik.", foundOTP("482913")},
		"minutes":                   {"Hi", "Enter 482913 in the app. The code is valid for 1440 minutes.", foundOTP("482913")},
		"time without a colon":      {"Hi", "Enter 482913 in the app. The code is valid until 2359.", foundOTP("482913")},
		"time in Indonesian":        {"Hi", "Kode berlaku sampai pukul 2359 WIB.\n\nMasukkan 482913 di aplikasi.", foundOTP("482913")},
		"date on a line of its own": {"Hi", "Kode verifikasi Anda berlaku sampai:\n24-12-2026\n\nMasukkan 482913 di aplikasi.", foundOTP("482913")},
		"period inside brackets":    {"Hi", "Kode OTP (berlaku 3600 detik): 482913" + footer, foundOTP("482913")},
		"today":                     {"Hi", "Gunakan kode 482913 hari ini." + footer, foundOTP("482913")},

		// Amounts and limits.
		"limit":             {"Hi", "OTP transaksi: 482913. Verifikasi di aplikasi, batas 5000000." + footer, foundOTP("482913")},
		"limit in between":  {"Hi", "Kode verifikasi untuk limit transaksi harian 10000000 adalah 571204." + footer, foundOTP("571204")},
		"limit in English":  {"Hi", "To verify your new daily limit of 5000000, enter 482913 in the app." + footer, foundOTP("482913")},
		"limit elsewhere":   {"Hi", "Your new limit is 5000000, and it needs verification.\n\nEnter 482913 in the app.", foundOTP("482913")},
		"amount":            {"Hi", "Gunakan 482913 untuk verifikasi transfer sebesar 2500000 ke rekening 48291377." + footer, foundOTP("482913")},
		"amount and points": {"Hi", "Verify the use of 5000 points with 482913." + footer, foundOTP("482913")},
		"payment by card": {"Konfirmasi pembayaran", `Yth. Nasabah,

JANGAN BERIKAN KODE INI KEPADA SIAPA PUN TERMASUK PIHAK BANK.
Kode OTP untuk transaksi Anda di TOKO CONTOH sebesar Rp1.250.000 dengan kartu berakhiran 4821 adalah 571204.
Berlaku 5 menit. Info: 1500888.
`, foundOTP("571204")},

		// Numbers of orders, accounts and the like.
		"account in between":    {"Hi", "Verification code for your account: 482913" + footer, foundOTP("482913")},
		"payment in between":    {"Hi", "Kode OTP untuk pembayaran: 482913" + footer, foundOTP("482913")},
		"phone in between":      {"Hi", "Kode verifikasi nomor telepon: 482913" + footer, foundOTP("482913")},
		"order in between":      {"Hi", "Your code for order 48291377 is 571204." + footer, foundOTP("571204")},
		"account number":        {"Hi", "Kode verifikasi akun 48291377 adalah 571204." + footer, foundOTP("571204")},
		"user ID":               {"Hi", "Kode OTP untuk User ID 48291377: 571204" + footer, foundOTP("571204")},
		"transaction to verify": {"Hi", "To verify transaction 48291377, enter 571204." + footer, foundOTP("571204")},
		"order before the code": {"Hi", "Order number: 48291377, verification code: 571204" + footer, foundOTP("571204")},
		"order after the code":  {"Hi", "Verification code: 571204, order number: 48291377" + footer, foundOTP("571204")},
		"order number on a line of its own": {"Hi", "Masukkan 482913 untuk verifikasi pesanan Anda.\n\nNo. pesanan\n48291377" + footer,
			foundOTP("482913")},
		"hidden phone number":      {"Hi", "Kode OTP untuk 0812****3456: 482913" + footer, foundOTP("482913")},
		"customer in the greeting": {"Hi", "Dear customer 48291377,\n\nYour one-time password is 571204." + footer, foundOTP("571204")},

		// "OTP transaksi", "kode referensi" and older codes.
		"OTP transaksi":              {"Hi", "OTP transaksi 482913, berlaku 5 menit.", foundOTP("482913")},
		"OTP transaksi and a number": {"Hi", "OTP transaksi 48291377:\n\n571204" + footer, foundOTP("571204")},
		"kode referensi":             {"Hi", "Kode referensi: 48291377\nKode OTP: 571204" + footer, foundOTP("571204")},
		"kode referensi alone":       {"Hi", "Kode referensi Anda adalah 48291377. Masukkan 571204 untuk melanjutkan.", foundOTP("571204")},
		"OTP reference":              {"Hi", "OTP reference: 48291377\nOTP: 571204" + footer, foundOTP("571204")},
		"reference in brackets":      {"Hi", "Kode OTP 571204 (ref 48291377)" + footer, foundOTP("571204")},
		"previous code":              {"Hi", "Your previous code 571204 no longer works. Enter 482913 to continue.", foundOTP("482913")},
		"previous code, Indonesian":  {"Hi", "Masukkan 482913. Kode lama Anda 571204 sudah hangus.", foundOTP("482913")},

		// Several numbers in one sentence.
		"everything at once": {"Hi", "Gunakan kode 571204 untuk pesanan 48291377 senilai 1250000 sebelum pukul 1430." + footer, foundOTP("571204")},

		// The code in the subject, or below it.
		"subject":              {"Kode verifikasi: 482913", "Kode berlaku 3600 detik. Jangan bagikan kode ini, hubungi 1500888." + footer, foundOTP("482913")},
		"subject in English":   {"482913 is your Example code", "It expires in 3600 seconds. Never share the code with anyone." + footer, foundOTP("482913")},
		"below the subject":    {"Your code for order 48291377", "571204\n\nIt works only once." + footer, foundOTP("571204")},
		"on a line of its own": {"Hi", "Kode verifikasi akun Anda:\n\n482913\n\nBerlaku 3600 detik. Jangan bagikan kode ini." + footer, foundOTP("482913")},
	})
}

func TestDoubtfulOTPIsAmbiguous(t *testing.T) {
	t.Parallel()
	checkOTPs(t, textMessage, map[string]otpTest{
		// Not even a reader can tell.
		"two in one sentence": {"Hi", "Masukkan 482913 atau 571204 untuk verifikasi.", ambiguousOTP("482913", "571204")},
		"code for a transaction, or its number": {"Hi", "Kode OTP untuk transaksi 482913 berlaku 5 menit.\n\nJakarta 12190",
			ambiguousOTP("482913", "12190")},

		// A reader can tell, but what gives it away isn't something that the rules know.
		"warning with more to it": {"Hi", "Do not share this code with anyone, not even with our staff: 482913.\n\nJakarta 12190",
			ambiguousOTP("482913", "12190")},
		"warning, and a number near the word": {"Hi", "A login from branch 5712 needs a verification code. Never share the code, not even with us: 482913.",
			ambiguousOTP("5712", "482913")},
		"OTP transaksi above a postcode": {"Hi", "OTP transaksi 482913, berlaku 5 menit.\n\nJakarta 12190", ambiguousOTP("482913", "12190")},
		"no code word near it":           {"Hi", "Kode untuk pesanan 48291377 sudah dibuat.\n\nMasukkan 571204 di aplikasi.", ambiguousOTP("48291377", "571204")},
		"code word only in the subject": {"Kode verifikasi Anda", "Halo Budi,\n\nMasukkan angka ini:\n\n482913\n\nJakarta 12190",
			ambiguousOTP("482913", "12190")},
		"other number near the word": {"Hi", "Verification required for payment 48291377. Enter 571204 to approve.",
			ambiguousOTP("48291377", "571204")},
		"other kind of code":           {"Hi", "Kode toko: 5712\n\nMasukkan 482913 untuk melanjutkan.", ambiguousOTP("5712", "482913")},
		"other kind of code, directly": {"Hi", "Your store code is 5712. Enter 482913 to continue.", ambiguousOTP("5712", "482913")},
		"transaction after a colon": {"Hi", "Verifikasi transaksi: 48291377\n\nGunakan 571204 untuk menyetujui.",
			ambiguousOTP("48291377", "571204")},
		"address near the word": {"Hi", "Example Shop, Jakarta 12190, asks you to verify your email.\n\n482913\n\nIt expires soon.",
			ambiguousOTP("12190", "482913")},
		"account number after a colon": {"Hi", "Verification code requested for account: 48291377\n\n571204", ambiguousOTP("48291377", "571204")},
		"code that stopped working":    {"Hi", "Kode 571204 sudah tidak berlaku. Kode baru Anda 482913.", ambiguousOTP("571204", "482913")},
	})
}

func TestMessageWithoutAReadableOTPHasNone(t *testing.T) {
	t.Parallel()
	const footer = "\n\nExample Shop, Jakarta 12190\n"
	checkOTPs(t, textMessage, map[string]otpTest{
		"order number":              {"Hi", "Your code for order 48291377 is ready in the app.", noOTP},
		"phone number":              {"Password changed", "We never ask for your password. Contact our staff at 1500888.", noOTP},
		"phone number in a warning": {"Password changed", "Never tell anyone your password, not even our staff at 1500888.", noOTP},
		"reference code":            {"Hi", "Your reference code is 48291377.", noOTP},
		"limit":                     {"Hi", "Limit transaksi harian Anda: 5000000. Verifikasi di aplikasi.", noOTP},

		// The code has a form that needs a pattern. The postcode must not take its place.
		"letters and digits":                 {"Hi", "Your code is K7QX2M." + footer, noOTP},
		"letters and digits, on its own":     {"Hi", "Kode verifikasi Anda:\n\nK7QX2M" + footer, noOTP},
		"prefix":                             {"Hi", "G-482913 is your Example verification code." + footer, noOTP},
		"in two groups":                      {"Hi", "Kode Anda: 482 913" + footer, noOTP},
		"in two groups, on its own":          {"Hi", "Your code is below.\n\n  482-913" + footer, noOTP},
		"in two groups, next to other words": {"Hi", "Kode OTP untuk akun Anda adalah 482 913, berlaku 5 menit di perangkat 5712." + footer, noOTP},
	})
}

func TestNumbersThatAreNotAnOTP(t *testing.T) {
	t.Parallel()
	// Each has a code word next to the number, so that only the number itself decides.
	tests := map[string]otpTest{}
	for _, number := range []string{
		"482", "482913775", "A482913", "482913B", "INV-482913", "482913/A", "INV_482913", "#482913", "v2.4829", "482-913",
		"Rp 150.000", "Rp150.000,00", "Rp 150000", "Rp. 150000", "150000 rupiah", "$1,250.00", "$1250", "€ 1250", "1250 USD", "IDR 150000,-",
		"+62 812-3456-7890", "+6281234567", "0812 3456 7890", "(021) 5550123", "(021)5550123", "0800 1234",
		"2026-12-24", "24/12/2026", "24.12.2026", "24 December 2026", "24 Des 2026", "Dec 24, 2026", "May 24th, 2026", "Desember 2026", "2025–2026",
		"14:30:4829", "**** 4821", "****4821", "•••• 4821", "482913@shop.example", "user4829@shop.example",
		"https://shop.example/code/482913", "HTTPS://shop.example/verify?code=482913&kode=571204.", "shop.example/kode/482913",
		"www.shop.example/?code=482913", "４８２９１３",
	} {
		tests[number] = otpTest{"Kode", "Kode: " + number + "\n", noOTP}
	}
	checkOTPs(t, textMessage, tests)
}

func TestNumbersThatCanBeAnOTP(t *testing.T) {
	t.Parallel()
	tests := map[string]otpTest{}
	for _, number := range []string{
		"482913", "482913.", "482913, valid for 10 minutes", "482913!", "(482913)", "[482913]", "<482913>", `"482913."`, "“482913”", "'482913'",
		"*482913*", "**482913**", "482913**", "_482913_", "482913—keep it", "482913 (10 minutes)", "\u200b482913\u200b", "482\u200b913", "\u00a0482913\u00a0",
	} {
		tests[number] = otpTest{"Example", "Code:" + number + "\n", foundOTP("482913")}
	}
	tests["4 digits"] = otpTest{"Example", "Code: 0042\n", foundOTP("0042")}
	tests["8 digits"] = otpTest{"Example", "Code: 48291377\n", foundOTP("48291377")}
	checkOTPs(t, textMessage, tests)
}

func TestOTPNearACodeWordIsPreferred(t *testing.T) {
	t.Parallel()
	// 12190 is a number that could be the OTP if there were no better one.
	const footer = "\n\nExample Shop, Jakarta 12190\n"
	checkOTPs(t, textMessage, map[string]otpTest{
		"word before":           {"Hi", "Your code is 482913." + footer, foundOTP("482913")},
		"word after":            {"Hi", "482913 adalah kode verifikasi Anda." + footer, foundOTP("482913")},
		"word further away":     {"Hi", "Use 482913 as your Example Shop verification code." + footer, foundOTP("482913")},
		"OTP":                   {"Hi", "OTP Anda 482913" + footer, foundOTP("482913")},
		"one-time password":     {"Hi", "One-time password: 482913" + footer, foundOTP("482913")},
		"verify":                {"Hi", "Enter 482913 to verify your email address." + footer, foundOTP("482913")},
		"on the next line":      {"Hi", "KODE ANDA:\n482913\nBerlaku 10 menit." + footer, foundOTP("482913")},
		"below a blank line":    {"Hi", "Your code is below. It is valid for\n10 minutes.\n\n\n  482913  \n\nThanks!" + footer, foundOTP("482913")},
		"below a ruler":         {"Hi", "Kode Anda:\n\n----------\n482913\n----------" + footer, foundOTP("482913")},
		"end of a wrapped line": {"Hi", "Your verification code for Example Shop is\n482913. It is valid for 10 minutes." + footer, foundOTP("482913")},
		"below the subject":     {"Your verification code", "482913" + footer, foundOTP("482913")},
		"list of labels":        {"Hi", "Order number\n48291377\nVerification code\n482913\nCustomer\n5712" + footer, foundOTP("482913")},
		"two below the word":    {"Hi", "Kode Anda:\n\n482913\n\n571204" + footer, ambiguousOTP("482913", "571204")},
		"two in one sentence":   {"Hi", "Your codes are 482913 for email and 571204 for SMS." + footer, ambiguousOTP("482913", "571204")},
		"two sentences":         {"Hi", "Email code: 482913.\nSMS code: 571204." + footer, ambiguousOTP("482913", "571204")},
		"code already given":    {"Hi", "Your code is 482913. It is valid for 10 minutes.\n\n5712" + footer, foundOTP("482913")},

		"part of a word":      {"Hi", "Barcode 4829. Postcode 5712.", ambiguousOTP("4829", "5712")},
		"other kinds of code": {"Hi", "Kode promo 4829. Kode pos 5712. Postal code 6601. Kode 482913.", foundOTP("482913")},
		"other label":         {"Hi", "Masukkan kode untuk pesanan nomor 48291377: 482913." + footer, foundOTP("482913")},
		"warning": {"Hi", "Enter 482913 to continue.\n\nNever share your code, not even with our staff at 5712.\n\n6601",
			ambiguousOTP("482913", "5712", "6601")},
		"warning in Indonesian": {"Hi", "Jangan bagikan kode ini, hubungi 5712.\n\nMasukkan 482913.", foundOTP("482913")},
		"code before a warning": {"Hi", "Your code is 482913, don’t share it with 5712." + footer, foundOTP("482913")},
	})
}

func TestYearIsAnOTPOnlyNearACodeWord(t *testing.T) {
	t.Parallel()
	checkOTPs(t, textMessage, map[string]otpTest{
		"alone":               {"Hello", "Looking back at 2026.\n", noOTP},
		"copyright":           {"Hello", "Welcome!\n\n© 2026 Code Shop\n", noOTP},
		"copyright in words":  {"Hello", "Hak cipta 2026 Toko Kode. Copyright 2026 Code Shop\n", noOTP},
		"below a warning":     {"Hello", "Never share your code.\n\n2026\n", noOTP},
		"next to a code word": {"Hello", "Your code is 2026.\n\n© 2025 Example Shop\n", foundOTP("2026")},
		"further away":        {"Hello", "Your sign-in code for Example Shop is 1984.\n", foundOTP("1984")},
		"below a code word":   {"Hello", "Kode verifikasi Anda:\n\n2026\n", foundOTP("2026")},
		"not a year":          {"Hello", "Enter 2100 to continue.\n", foundOTP("2100")},
	})
}

func TestOTPInHTMLOnlyMessages(t *testing.T) {
	t.Parallel()
	const footer = "<p>Toko Contoh, Jakarta 12190</p>"
	checkOTPs(t, htmlMessage, map[string]otpTest{
		"realistic": {"Verifikasi akun", `<!DOCTYPE html>
<html><head><title>Kode 5712</title><style>.kode { color: #482000; width: 6000px }</style>
<!--[if mso]><xml><o:PixelsPerInch>9600</o:PixelsPerInch></xml><![endif]--></head>
<body bgcolor="#112233">
<div style="display:none; max-height:0">Kode lama Anda: 571204 &zwnj;&nbsp;&zwnj;&nbsp;</div>
<table role="presentation" width="6000"><tr><td>
  <img src="https://shop.example/4829.png" alt="Kode 8800">
  <h1>Kode verifikasi&nbsp;Anda</h1>
  <table><tr><td align="center"><b>48</b><b>29</b><span>13</span></td></tr></table>
  <p>Berlaku sampai 24 Desember 2026. Jangan bagikan kode ini.</p>
  <a href="https://shop.example/kode/660123">Verifikasi</a>
</td></tr></table>
<script>var code = 990011;</script>
<p>&copy; 2026 Toko Contoh, Jakarta 12190</p>
</body></html>`, foundOTP("482913")},
		"cells in a row":         {"Hi", "<table><tr><td>Verification code</td><td>482913</td></tr></table>" + footer, foundOTP("482913")},
		"cells above each other": {"Hi", "<table><tr><td>Kode</td></tr><tr><td>482913</td></tr></table>" + footer, foundOTP("482913")},
		"labels in rows": {"Hi", "<table><tr><td>Order</td><td>48291377</td></tr><tr><td>Code</td><td>571204</td></tr></table>" + footer,
			foundOTP("571204")},
		"headings above two columns": {"Hi", "<table><tr><th><p>Shop</p></th><th><p>Code</p></th></tr>" +
			"<tr><td><p>5712</p></td><td><p>482913</p></td></tr></table>", ambiguousOTP("5712", "482913")},
		"one digit in each cell": {"Hi", "Code: <table><tr><td>4</td><td>8</td><td>2</td><td>9</td></tr></table>", noOTP},
		"digits in two blocks":   {"Hi", "Code: <div>48</div><div>29</div>", noOTP},
		"thing in between": {"Hi", "<table><tr><td>Kode verifikasi akun</td><td>482913</td></tr>" +
			"<tr><td>Batas transaksi</td><td>5000000</td></tr></table>" + footer, foundOTP("482913")},
		"order in the same row": {"Hi", "<table><tr><td>Order</td><td>48291377</td><td>OTP</td><td>571204</td></tr></table>" + footer, foundOTP("571204")},
		"order at the end of the row": {"Hi", "<table><tr><td>OTP</td><td>571204</td><td>Order</td><td>48291377</td></tr></table>" + footer,
			foundOTP("571204")},
		"one digit in each cell, and a postcode": {"Hi", "<table><tr><td>Kode</td><td>4</td><td>8</td><td>2</td><td>9</td></tr></table>" + footer, noOTP},
		"line break":                             {"Hi", "Your code:<br>482913<br/>" + footer, foundOTP("482913")},
		"entities":                               {"Hi", "Your code: &#52;&#x38;2913&period;" + footer, foundOTP("482913")},
	})
}

func TestPlainTextIsPreferredToHTMLForTheOTP(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	compose := func(text string) string {
		return "Subject: Hi\nContent-Type: multipart/alternative; boundary=b\n\n--b\nContent-Type: text/plain\n\n" + text +
			"\n--b\nContent-Type: text/html\n\n<p>Code: 571204</p>\n--b--\n"
	}
	for text, want := range map[string]otpResult{
		"Code: 482913":             foundOTP("482913"),
		"Open this email in HTML.": noOTP,
		" \n":                      foundOTP("571204"), // As good as no plain text.
	} {
		if got := f.pollMessage(compose(text), nil).OTP; !reflect.DeepEqual(*got, want) {
			t.Errorf("text %q: OTP = %v, want %v", text, got, want)
		}
	}
}

func TestOTPInOtherCharacterSets(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	for name, tt := range map[string]struct{ contentType, body string }{
		// Each has "Café: kode Anda" and the code, with a no-break space before it.
		"ISO 8859-1":       {"text/plain; charset=iso-8859-1", "Caf\xe9: kode Anda\xa0482913. \xa9 2026 Toko Kode"},
		"Windows-1252":     {"text/html; charset=windows-1252", "<p>Caf\xe9: kode Anda\xa0\x93482913\x94</p><p>\xa9 2026 Toko Kode</p>"},
		"UTF-16 in base64": {"text/plain; charset=utf-16le\nContent-Transfer-Encoding: base64", "SwBvAGQAZQA6AKAANAA4ADIAOQAxADMA"},
		"unknown":          {"text/plain; charset=x-invented", "Caf\xe9: kode Anda 482913"},
	} {
		got := f.pollMessage("Subject: =?iso-8859-1?q?Caf=E9?=\nContent-Type: "+tt.contentType+"\n\n"+tt.body, nil).OTP
		if want := foundOTP("482913"); !reflect.DeepEqual(*got, want) {
			t.Errorf("%s: OTP = %v, want %v", name, got, want)
		}
	}
}

func TestOTPPattern(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	const text = "Your code is 482913.\nBooking: QX-77-ab / Resi: QX-88-cd / Resi: QX-88-cd\nPIN\u00a0Anda: 12\u200b34567890\n"
	for pattern, want := range map[string]otpResult{
		`QX-\d+-ab`:                foundOTP("QX-77-ab"),
		`Booking: (\S+)`:           foundOTP("QX-77-ab"),
		`(QX)-(\d+)-ab`:            foundOTP("QX"),
		`(?:Resi|Booking): (\S+)`:  ambiguousOTP("QX-77-ab", "QX-88-cd"),
		`Resi: (\S+)`:              foundOTP("QX-88-cd"), // Written twice.
		`resi`:                     noOTP,
		`(?i)(resi)`:               foundOTP("Resi"),
		`PIN Anda: (\d+)`:          foundOTP("1234567890"), // As a reader sees it.
		`(?s)code.*?Booking: (..)`: foundOTP("QX"),
		`Subject-(\w+)`:            foundOTP("x9"),
		`Subject-.*?Your`:          noOTP, // The subject and the body are searched apart.
		`\d*`:                      ambiguousOTP("9", "482913", "77", "88", "1234567890"),
		`^\s*`:                     noOTP,
		`()code`:                   noOTP,
		`(nothing)?code`:           noOTP,
		`no such code`:             noOTP,
	} {
		got := f.pollMessage(textMessage("Subject-x9", text), map[string]any{"otpPattern": pattern}).OTP
		if !reflect.DeepEqual(*got, want) {
			t.Errorf("%s: OTP = %v, want %v", pattern, got, want)
		}
	}

	inHTML := htmlMessage("Hi", "<p>Kode: <b>AB</b><b>12</b></p>")
	if got := f.pollMessage(inHTML, map[string]any{"otpPattern": `Kode: (\w+)`}).OTP; !reflect.DeepEqual(*got, foundOTP("AB12")) {
		t.Errorf("OTP in HTML = %v, want AB12", got)
	}
}

func TestInvalidOTPPattern(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	bookmark := f.bookmark(nil)
	for _, tt := range []struct {
		pattern any
		says    string // Something the message has to mention.
	}{
		{"", "empty"},
		{"hidden(", "missing closing )"},
		{"hidden[z-a]", "invalid character class range"},
		{"(?=hidden)", "invalid or unsupported Perl syntax"},
		{`hidden\y`, "invalid escape sequence"},
		{strings.Repeat("x", 301), "300 characters"},
		{"hidden" + strings.Repeat(".{1000}", 10), "too large"},
		{7, "type"},
	} {
		res := f.poll(map[string]any{"bookmark": bookmark, "timeoutSeconds": 0, "otpPattern": tt.pattern})
		if details := res.wantError(http.StatusBadRequest, "invalid_request"); details["field"] != "otpPattern" {
			t.Errorf("%.20v: details = %v, want the field otpPattern", tt.pattern, details)
		}
		if body := string(res.body); !strings.Contains(body, tt.says) || strings.Contains(body, "hidden") || strings.Contains(body, "xxx") {
			t.Errorf("%.20v: body = %s, want %q and not the pattern", tt.pattern, body, tt.says)
		}
	}
	f.poll(map[string]any{"bookmark": bookmark, "timeoutSeconds": 0, "otpPattern": strings.Repeat("é", 300)}).wantTimeout(0)
}

// textAndHTMLMessage returns a Message with plain text and HTML.
func textAndHTMLMessage(text, html string) string {
	return "From: noreply@shop.example\nTo: qa@example.test\nSubject: Verify your email\n" +
		"Content-Type: multipart/alternative; boundary=b\n\n--b\nContent-Type: text/plain; charset=utf-8\n\n" + text +
		"\n--b\nContent-Type: text/html; charset=utf-8\n\n" + html + "\n--b--\n"
}

// wantLinks checks the links that a Poll returned.
func (e extracted) wantLinks(t *testing.T, name string, want ...link) {
	t.Helper()
	if len(e.Links) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(e.Links, want) {
		got, err := json.Marshal(e.Links)
		if err != nil {
			t.Fatal(err)
		}
		expected, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		t.Errorf("%s: links = %s, want %s", name, got, expected)
	}
}

func TestLinksInOrderWithoutDuplicates(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	const html = `<a href="https://shop.example/"><img src="https://cdn.example/logo.png" alt="Shop"></a>
<p>Hi Budi, <a class="button" href="https://shop.example/verify?token=a1&amp;next=%2F"><b>Verify</b>
  your&nbsp;<span>email</span></a></p>
<p>Or open https://shop.example/verify?token=a1&amp;next=%2F or https://shop.example/help.</p>
<p><a href="https://shop.example/">Home</a> <a href="https://shop.example/">Again</a> <a href="mailto:help@shop.example">Mail us</a></p>`
	const text = `Hi Budi,

Verify your email: https://shop.example/verify?token=a1&next=%2F
Unsubscribe: https://shop.example/unsubscribe
Home: https://shop.example/
`
	verify := link{"https://shop.example/verify?token=a1&next=%2F", new("Verify your email")}
	home := link{"https://shop.example/", new("Home")}
	help := link{"https://shop.example/help", nil}
	unsubscribe := link{"https://shop.example/unsubscribe", nil}

	f.pollMessage(textAndHTMLMessage(text, html), nil).wantLinks(t, "both", home, verify, help, unsubscribe)
	f.pollMessage(htmlMessage("Hi", html), nil).wantLinks(t, "HTML", home, verify, help)
	f.pollMessage(textMessage("Hi", text), nil).wantLinks(t, "text", link{verify.URL, nil}, unsubscribe, link{home.URL, nil})
	f.pollMessage(textMessage("https://shop.example/subject", "Hi"), nil).wantLinks(t, "none")

	got := f.pollMessage(textMessage("Hi", "Codes: 482913 and 571204\nhttps://shop.example/"), nil)
	got.wantLinks(t, "ambiguous OTP", link{home.URL, nil})
	if got.OTP.Status != "ambiguous" {
		t.Errorf("OTP = %v, want it ambiguous", got.OTP)
	}
}

func TestLinksInPlainText(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	for text, want := range map[string]string{
		"Open https://shop.example/a.":                  "https://shop.example/a",
		"(see https://shop.example/a).":                 "https://shop.example/a",
		"(https://shop.example/a_(b))":                  "https://shop.example/a_(b)",
		"[Verify](https://shop.example/a)!":             "https://shop.example/a",
		"[https://shop.example/a?b[]=c]":                "https://shop.example/a?b[]=c",
		"<https://shop.example/a>":                      "https://shop.example/a",
		`"https://shop.example/a",`:                     "https://shop.example/a",
		"“https://shop.example/a”…":                     "https://shop.example/a",
		"*https://shop.example/a*":                      "https://shop.example/a",
		"Open https://shop.example/a?":                  "https://shop.example/a",
		"HTTPS://Shop.example/A":                        "HTTPS://Shop.example/A",
		"http://127.0.0.1:3000/a?b=c&d=e#f-":            "http://127.0.0.1:3000/a?b=c&d=e#f-",
		"https://shop.example/a?next=https://b.example": "https://shop.example/a?next=https://b.example",
		"https://shop.example/verifikasi/é":             "https://shop.example/verifikasi/é",
		"https:// http://. http:/shop.example shop.example www.shop.example ftp://shop.example mailto:a@shop.example": "",
	} {
		var links []link
		if want != "" {
			links = []link{{want, nil}}
		}
		f.pollMessage(textMessage("Hi", text), nil).wantLinks(t, text, links...)
	}
}

func TestLinksInHTML(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	const url = "https://shop.example/a"
	for html, want := range map[string][]link{
		"<A HREF='" + url + "'>a</A>":                             {{url, new("a")}},
		"<a href=\" \n" + url + "\t\">a</a>":                      {{url, new("a")}},
		"<a href=\"https://shop.\nexample/a\">a</a>":              {{url, new("a")}}, // As browsers do.
		"<a href=" + url + ">a<a href=" + url + "b>b":             {{url, new("a")}, {url + "b", new("b")}},
		"<a href=" + url + "><div>Verify</div><p>now</p></a>":     {{url, new("Verify now")}},
		"<a href=" + url + "></a>":                                {{url, nil}},
		"<a href=" + url + ">https://shop.example/shown</a>":      {{url, new("https://shop.example/shown")}},
		"<a href=" + url + "><i hidden>x</i>a</a>":                {{url, new("a")}},
		"<div hidden><a href=" + url + ">a</a></div>":             {{url, nil}},
		"<a name=x>" + url + "</a>":                               {{url, nil}},
		"<a href='#top'>" + url + "</a>":                          {{url, nil}},
		"https://shop.example/<b>a</b><br>b":                      {{url, nil}},
		"<style>@import '" + url + "'</style><!-- " + url + "-->": nil,
		"<a href='JavaScript:alert(1)//https://shop.example'>a</a>" +
			"<a href='data:text/html,x'>b</a><a href='java\nscript:alert(1)'>c</a><a href='ftp://shop.example/'>d</a>" +
			"<a href='/a'>e</a><a href='//shop.example/a'>f</a><a href='https:///a'>g</a><a href='https:shop.example'>h</a><a href=''>i</a>": nil,
	} {
		f.pollMessage(htmlMessage("Hi", html), nil).wantLinks(t, html, want...)
	}
}

func TestLinkFilters(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	const html = `<a href="https://shop.example/verify">Verifikasi Email</a>
<a href="https://mail.Shop.example:8443/verify">Verifikasi lagi</a>
<a href="https://shop.example/help">Bantuan</a> https://shop.example./plain
<a href="https://workshop.example/">Verifikasi</a>
<a href="https://shop.example.evil.example/">Verifikasi</a>
<a href="https://shop.example@evil.example/">Verifikasi</a>
<a href="https://evil.example/shop.example?shop.example#shop.example">Verifikasi</a>`
	verify := link{"https://shop.example/verify", new("Verifikasi Email")}
	mail := link{"https://mail.Shop.example:8443/verify", new("Verifikasi lagi")}
	help := link{"https://shop.example/help", new("Bantuan")}
	plain := link{"https://shop.example./plain", nil}

	for name, tt := range map[string]struct {
		filters map[string]any
		want    []link
	}{
		"domain":                 {map[string]any{"linkDomain": "shop.example"}, []link{verify, mail, help, plain}},
		"domain in another case": {map[string]any{"linkDomain": "SHOP.Example."}, []link{verify, mail, help, plain}},
		"subdomain":              {map[string]any{"linkDomain": "mail.shop.example"}, []link{mail}},
		"other domain":           {map[string]any{"linkDomain": "other.example"}, nil},
		"text":                   {map[string]any{"linkText": "verifikasi EMAIL"}, []link{verify}},
		"both":                   {map[string]any{"linkDomain": "shop.example", "linkText": "verifikasi"}, []link{verify, mail}},
		"URL as the text":        {map[string]any{"linkText": "shop.example"}, nil},
	} {
		got := f.pollMessage(htmlMessage("Kode 482913", html), tt.filters)
		got.wantLinks(t, name, tt.want...)
		if want := foundOTP("482913"); !reflect.DeepEqual(*got.OTP, want) {
			t.Errorf("%s: OTP = %v, want %v", name, got.OTP, want)
		}
	}
}

func TestInvalidLinkFilters(t *testing.T) {
	t.Parallel()
	f := startPolling(t)
	bookmark := f.bookmark(nil)
	for field, values := range map[string][]any{
		"linkDomain": {"", " ", "https://shop.example", "shop.example/a", "shop.example:443", "*.shop.example", ".shop.example", "a..example",
			"qa@shop.example", "-shop.example", strings.Repeat("a", 64) + ".example", strings.Repeat("a.", 130) + "example", 7},
		"linkText": {"", " ", strings.Repeat("a", 1001), 7},
	} {
		for _, value := range values {
			res := f.poll(map[string]any{"bookmark": bookmark, "timeoutSeconds": 0, field: value})
			if details := res.wantError(http.StatusBadRequest, "invalid_request"); details["field"] != field {
				t.Errorf("%s = %v: details = %v, want that field", field, value, details)
			}
		}
	}
	for _, valid := range []string{"localhost", "127.0.0.1", "a-b.shop.example", "toko-é.example"} {
		f.poll(map[string]any{"bookmark": bookmark, "timeoutSeconds": 0, "linkDomain": valid}).wantTimeout(0)
	}
}
