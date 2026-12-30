# Reads urgent.tsv, then new.tsv. Prints the urgent items in an apricot badge, then the new items for you.
# urgent.tsv has the seen urgent items too, so the badge names them until they are done.

FILENAME ~ /urgent\.tsv$/ && NF >= 6 {
	urgent[nu++] = label($3, $2, $4, $6, 20)
	next
}

NF >= 6 && $1 == "for_you" {
	mine[nm++] = label($3, $2, $4, $6, 14)
}

END {
	if (nu)
		printf "\033[1;38;2;36;55;61;48;2;217;154;91m ⚑ %s \033[0m ", names(urgent, nu)
	if (nm)
		printf "✉ %s ", names(mine, nm)
}

function names(list, n) {
	return list[0] (n > 1 ? " · " list[1] : "") (n > 2 ? " +" (n - 2) : "")
}
