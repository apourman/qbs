# Says every few seconds how many MB of disk there are and are free, and of memory.
while :; do
	df -m --output=size,avail . | tail -1 | tr '\n' ' '
	awk '/^MemTotal/ { all = $2 } /^MemAvailable/ { free = $2 } END { print int(all / 1024), int(free / 1024) }' /proc/meminfo || exit 0 # nobody listens
	sleep 3
done
