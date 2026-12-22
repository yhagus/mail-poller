package extraction

import "strings"

// These are the words that the default rules know, in lower case. They match only whole
// words.
var (
	// codeWords announce an OTP. "code" and "kode" have conditions, see isCodeWord.
	codeWords = setOf("otp", "passcode", "pin", "token", "password", "sandi",
		"verification", "verify", "verifikasi", "memverifikasi")

	// otherLabels say that a number isn't an OTP when they are right before it, and that a
	// code isn't one: "order code", "kode pesanan".
	otherLabels = setOf(
		"order", "invoice", "receipt", "booking", "reservation", "transaction", "tracking", "reference", "ref", "ticket",
		"account", "customer", "product", "card", "ending", "promo", "discount", "coupon", "voucher", "referral",
		"postal", "post", "zip", "area", "country", "error", "qr", "call", "phone", "tel", "hotline", "center",
		"total", "amount", "year", "since",
		"pesanan", "pemesanan", "faktur", "tagihan", "transaksi", "pembayaran", "resi", "referensi", "tiket",
		"rekening", "akun", "pelanggan", "produk", "kartu", "berakhiran", "diskon", "kupon",
		"pos", "negara", "telepon", "telp", "hubungi", "jumlah", "tahun", "sejak")

	// linkingWords can come between a label and its number: "order no. 48291377", "call us
	// at 1500888".
	linkingWords = setOf("number", "no", "nomor", "id", "in", "at", "on", "us", "di", "ke", "kami")

	negations = setOf("not", "never", "cannot", "jangan", "tidak", "tak", "bukan")

	copyrightWords = setOf("copyright", "cipta")

	currencies = setOf("rp", "idr", "rupiah", "usd", "dollar", "dollars", "eur", "euro", "euros", "gbp", "sgd", "myr", "rm",
		"aud", "jpy", "yen")

	months = setOf(
		"january", "february", "march", "april", "may", "june",
		"july", "august", "september", "october", "november", "december",
		"januari", "februari", "maret", "mei", "juni",
		"juli", "agustus", "oktober", "desember",
		"jan", "feb", "mar", "apr", "jun", "jul", "aug", "agu", "agt", "sep", "sept", "oct", "okt", "nov", "dec", "des")
)

func setOf(words ...string) map[string]bool {
	set := make(map[string]bool, len(words))
	for _, w := range words {
		set[w] = true
	}
	return set
}

// isCodeWord reports whether w announces an OTP, given the words next to it.
func isCodeWord(around neighbours, w word) bool {
	switch {
	case isCode(w.text):
		return !otherLabels[around.previous.text]
	case w.text == "kode" || w.text == "kodenya":
		return !otherLabels[around.next.text]
	}
	return codeWords[w.text]
}

func isCode(text string) bool {
	return text == "code" || text == "codes"
}

func isNegation(text string) bool {
	return negations[text] || strings.HasSuffix(text, "n't") || strings.HasSuffix(text, "n’t")
}
