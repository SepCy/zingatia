# Shared by zing-break.sh and zing-badge.sh. Run with LC_ALL=C, so lengths count bytes.
# new.tsv columns: priority, key, source, container, updated, title.

BEGIN {
	FS = "\t"
	for (i = 1; i < 256; i++)
		byte[sprintf("%c", i)] = i
}

function phrase(src, key, container, title,   r, t) {
	r = ref(src, key)
	t = cut(clean(title), 40)
	if (index(t, clean(container) ": ") == 1)
		return pretty(src) " " t
	if (r != "")
		return pretty(src) " " r ": " t
	return pretty(src) ": " t
}

function label(src, key, container, title, n,   r) {
	r = ref(src, key)
	if (r != "")
		return r
	if (container != "" && container != "inbox")
		return cut(clean(container), n)
	return cut(clean(title), n)
}

function ref(src, key) {
	if (match(key, /[#!][0-9]+$/))
		return substr(key, RSTART)
	if (src == "sentry" && key ~ /^sentry:/)
		return cut(clean(substr(key, 8)), 20)
	return ""
}

# Titles come from other people: remove control characters, so they cannot move the cursor or change colors.
function clean(s) {
	gsub(/\302[\200-\237]|[\001-\037\177]/, " ", s)
	return s
}

# Cuts at n bytes, but never in the middle of a UTF-8 character.
function cut(s, n,   j, b, need) {
	if (length(s) <= n)
		return s
	s = substr(s, 1, n)
	j = n
	while (j > 0 && (b = byte[substr(s, j, 1)]) >= 128 && b < 192)
		j--
	if (j > 0 && b >= 192) {
		need = b >= 240 ? 4 : b >= 224 ? 3 : 2
		if (n - j + 1 < need)
			s = substr(s, 1, j - 1)
	}
	sub(/ +$/, "", s)
	return s "…"
}

function pretty(src) {
	if (src == "github") return "GitHub"
	if (src == "gitlab") return "GitLab"
	if (src == "gmail") return "Gmail"
	if (src == "jmap") return "Mail"
	if (src == "outlook") return "Outlook"
	if (src == "sentry") return "Sentry"
	if (src == "slack") return "Slack"
	if (src == "telegram") return "Telegram"
	return toupper(substr(src, 1, 1)) substr(src, 2)
}
