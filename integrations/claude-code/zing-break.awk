# Reads announced.tsv, then new.tsv. Writes the new announced.tsv to the file "out".
# Prints a systemMessage only: the user sees it, but it does not go into Claude's context.
# Writes the same text to the file "note" for the desktop notification: the summary, then one item a line.

BEGIN {
	if (!wanted(ENVIRON["ZING_HOOK"])) {
		skip = 1
		exit
	}
}

FILENAME == told_file {
	told[$1 FS $2] = 1
	next
}

NF >= 6 {
	print $2 FS $5 > out
	if (($2 FS $5) in told)
		next
	addTool(pretty($3))
	if ($1 == "urgent")
		urgent[nu++] = "⚑ " phrase($3, $2, $4, $6)
	else
		mine[nm++] = phrase($3, $2, $4, $6)
}

END {
	if (skip)
		exit
	printf "" > out
	close(out)
	if (nu + nm == 0)
		exit
	if (plain != "") {
		text = "zing: " summary() " (" tools ")."
		printf "{\"systemMessage\": \"%s\"}\n", json(text)
		if (note != "")
			print text > note
		exit
	}
	text = "zing: " summary() "."
	items = ""
	for (i = 0; i < nu + nm && i < 5; i++)
		items = items " " (i < nu ? urgent[i] : mine[i - nu]) "."
	if (nu + nm > 5)
		items = items " And " (nu + nm - 5) " more."
	text = text (length(text items) > 100 ? "\n" substr(items, 2) : items)
	printf "{\"systemMessage\": \"%s\"}\n", json(text)
	writeNote()
}

function wanted(hook,   c) {
	if (hook !~ /"hook_event_name"[ \t]*:[ \t]*"PostToolUse"/)
		return 1
	if (!match(hook, /"command"[ \t]*:[ \t]*"([^"\\]|\\.)*"/))
		return 0
	c = substr(hook, RSTART, RLENGTH)
	return c ~ /([^A-Za-z0-9_.\/-]|\\n)git( +-[^ ]+( +[^ -][^ ]*)?)* +(commit|push)/
}

function addTool(name) {
	if (name in named)
		return
	named[name] = 1
	tools = tools (tools == "" ? "" : ", ") name
}

function writeNote(   i) {
	if (note == "")
		return
	print "zing: " summary() > note
	for (i = 0; i < nu + nm && i < 5; i++)
		print markup((i < nu ? urgent[i] : mine[i - nu]) ".") > note
	if (nu + nm > 5)
		print "And " (nu + nm - 5) " more." > note
	close(note)
}

# Notification servers read the body as markup, so a title could add a link or change the text.
function markup(s) {
	gsub(/&/, "\\&amp;", s)
	gsub(/</, "\\&lt;", s)
	gsub(/>/, "\\&gt;", s)
	return s
}

function summary(   s) {
	if (nu)
		s = nu " urgent"
	if (nm)
		s = s (s == "" ? "" : ", ") nm " new for you"
	return s
}

function json(s,   i, c, r) {
	r = ""
	for (i = 1; i <= length(s); i++) {
		c = substr(s, i, 1)
		if (c == "\\" || c == "\"")
			r = r "\\" c
		else if (c == "\n")
			r = r "\\n"
		else if (byte[c] < 32 || byte[c] == 127)
			r = r sprintf("\\u%04x", byte[c])
		else
			r = r c
	}
	return r
}
