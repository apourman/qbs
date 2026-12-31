# Gets a sandbox ready in which an agent's command signs in with a browser of the computer that the
# sandbox is on. $1 and $2 are the first and the last of the ports that a browser there reaches: what
# runs here gets no others, unless there is only one, which the command then takes by itself. $3 becomes
# the browser of that command, which only writes down in $3.link what it is to open.
set -eu
[ "$1" = "$2" ] || echo "$1 $2" | sudo tee /proc/sys/net/ipv4/ip_local_port_range >/dev/null
cat >"$3" <<END
#!/bin/sh
printf '%s\n' "\$1" >"$3.new" && mv "$3.new" "$3.link"
END
chmod 755 "$3"
