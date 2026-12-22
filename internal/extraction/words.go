package extraction

import "strings"

// These are the words that the default rules know, in lower case. They match only whole
// words.
var (
	// codeNames are what a code is called. "code" and "kode" are too, but have conditions,
	// see codeKindOf.
	codeNames = setOf("otp", "passcode", "pin", "token", "password", "sandi")

	// codeUses say what a code is for. They announce an OTP as well.
	codeUses = setOf("verification", "verify", "verifikasi", "memverifikasi")

	// things have numbers, and a number right after one of them is its own. They can also
	// say what an OTP is for, as in "verification code for your account". A code of them
	// isn't an OTP: "order code", "kode pesanan".
	things = setOf(
		"order", "invoice", "booking", "reservation", "transaction", "ticket",
		"account", "customer", "member", "user", "product", "card", "phone", "tel",
		"pesanan", "pemesanan", "faktur", "tagihan", "transaksi", "pembayaran", "tiket",
		"rekening", "akun", "pelanggan", "nasabah", "anggota", "produk", "kartu", "telepon", "telp")

	// otherCodes make a code something else than the OTP: "postal code", "kode promo",
	// "previous code".
	otherCodes = setOf(
		"receipt", "tracking", "reference", "ref", "promo", "discount", "coupon", "voucher", "referral",
		"postal", "post", "zip", "area", "country", "error", "qr", "previous", "old",
		"resi", "referensi", "diskon", "kupon", "pos", "negara", "lama", "sebelumnya")

	// askingWords ask the reader for the number after them, and askingLinks can come between.
	askingWords = setOf("enter", "type", "input", "insert", "use", "using", "masukkan", "masukan", "gunakan", "ketik", "pakai")
	askingLinks = setOf("the", "number", "angka", "nomor")

	// quantityWords come before numbers that can't be an OTP: amounts and limits, times and
	// years, phone numbers, and the end of a card number.
	quantityWords = setOf(
		"total", "amount", "limit", "maximum", "max", "minimum", "balance", "price", "fee", "worth",
		"jumlah", "batas", "maksimum", "maksimal", "maks", "minimal", "saldo", "nominal", "sebesar", "senilai",
		"harga", "seharga", "biaya",
		"until", "till", "before", "after", "year", "since",
		"sampai", "hingga", "sebelum", "setelah", "selama", "pukul", "jam", "tahun", "sejak",
		"call", "contact", "hotline", "center", "hubungi",
		"ending", "berakhiran")

	// units come after a number that is a quantity. "jam" and "hari" are missing, because
	// "482913 hari ini" is "482913 today".
	units = setOf("seconds", "second", "secs", "sec", "minutes", "minute", "mins", "min", "hours", "hrs", "days", "points",
		"detik", "menit", "poin")

	// placeWords come before the number of a place, a phone or a time: "our staff at 1500888".
	placeWords = setOf("at", "di")

	// numberWords and linkingWords can come between a word and its number: "order no.
	// 48291377", "call us at 1500888".
	numberWords  = setOf("number", "no", "nomor", "id")
	linkingWords = setOf("number", "no", "nomor", "id", "in", "at", "on", "us", "di", "ke", "kami")

	// quantityLinks can come between one of quantityWords and its number, besides things,
	// copulas and smallWords: "daily limit of 5000000".
	quantityLinks = setOf("of", "your", "daily", "monthly", "harian", "bulanan")

	copulas = setOf("is", "are", "adalah", "ialah", "yaitu")

	// smallWords can come between a code word and the OTP, besides copulas: "kode baru Anda
	// 482913".
	smallWords = setOf("anda", "kamu", "ini", "baru", "berikut")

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

// codeKindOf returns what kind of code w announces, given the words next to it, or noCode.
func codeKindOf(around neighbours, w word) codeKind {
	switch {
	case codeNames[w.text] || codeUses[w.text]:
		return otpCode
	case isCode(w.text) && !isOfSomethingElse(around.previous),
		(w.text == "kode" || w.text == "kodenya") && !isOfSomethingElse(around.next):
		return someCode
	}
	return noCode
}

// isOfSomethingElse reports whether a code isn't an OTP when w says what code it is.
func isOfSomethingElse(w word) bool {
	return things[w.text] || otherCodes[w.text]
}

func isCode(text string) bool {
	return text == "code" || text == "codes"
}

func isNegation(text string) bool {
	return negations[text] || strings.HasSuffix(text, "n't") || strings.HasSuffix(text, "n’t")
}
