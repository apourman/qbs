# Says what the qbs in the sandbox asks of the one on the computer: a line for each, with a name
# for it and then the question. The answers come back as files. The argument is the folder for both.
set -eu
rm -rf "$1"
mkdir -p "$1"
cd "$1"
while :; do
	for asked in *.ask; do
		[ -f "$asked" ] || continue
		printf '%s ' "${asked%.ask}"
		head -c 8000000 "$asked" | tr -d '\r\n'
		echo
		rm -f "$asked"
	done
	sleep 0.2
done
