# Ends the programs that the agent in the sandbox started, and says their numbers. The agent itself
# goes on, and hears that they failed. The argument is the mark that its environment has, and that
# of all it starts. Whatever has the mark and was started by something that has it too is not the
# agent.
set -eu
marked=" $(sudo grep -slzxF "$1" /proc/[0-9]*/environ | cut -d/ -f3 | tr '\n' ' ')"
started=
for one in $marked; do
	parent=$(sed 's/.*) [A-Za-z] \([0-9]*\) .*/\1/' "/proc/$one/stat" 2>/dev/null) || continue
	case $marked in *" $parent "*) started="$started $one" ;; esac
done
[ -n "$started" ] || exit 0
echo "$started"
sudo kill $started 2>/dev/null || :
sleep 1
sudo kill -9 $started 2>/dev/null || : # those that did not listen
